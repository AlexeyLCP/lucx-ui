package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/mhsanaei/3x-ui/v3/internal/amneziawg"
	"github.com/mhsanaei/3x-ui/v3/internal/amneziawgkern"
	"github.com/mhsanaei/3x-ui/v3/internal/amneziawgnet"
	"github.com/mhsanaei/3x-ui/v3/internal/awg" // LUCX-HOOK: AWG sidecar
	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"             // LUCX-HOOK: Naive inbound sidecar
	kernelwg "github.com/mhsanaei/3x-ui/v3/internal/lucx/wireguard" // LUCX-HOOK: kernel WireGuard
	"github.com/mhsanaei/3x-ui/v3/internal/mtproto"
	"github.com/mhsanaei/3x-ui/v3/internal/tuic"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

type LocalDeps struct {
	APIPort          func() int
	SetNeedRestart   func()
	RequestReconcile func()
	// InboundApplied keeps the applied config in sync with successful adds.
	InboundApplied          func(*xray.InboundConfig)
	InboundMayHaveBeenAdded func(*xray.InboundConfig)
	// UserMutationProcess resolves the current owner of the API endpoint
	// before and after a removal RPC or user mutation, including port reuse.
	UserMutationProcess func(port int) *xray.Process
}

type Local struct {
	deps            LocalDeps
	rwMu            sync.RWMutex
	epochMu         sync.Mutex
	activeMutations int
	credentialEpoch atomic.Uint64
}

func NewLocal(deps LocalDeps) *Local {
	return &Local{deps: deps}
}

func (l *Local) Name() string { return "local" }

func (l *Local) beginCredentialMutation() {
	l.epochMu.Lock()
	l.activeMutations++
	if l.activeMutations == 1 {
		l.credentialEpoch.Add(1)
	} else {
		l.credentialEpoch.Add(2)
	}
	l.epochMu.Unlock()
}

func (l *Local) endCredentialMutation() {
	l.epochMu.Lock()
	l.activeMutations--
	if l.activeMutations == 0 {
		l.credentialEpoch.Add(1)
	} else {
		l.credentialEpoch.Add(2)
	}
	l.epochMu.Unlock()
}

func (l *Local) withAPI(fn func(api *xray.XrayAPI) error) error {
	return l.withExclusiveAPIPort(func(port int) error {
		var process *xray.Process
		if l.deps.UserMutationProcess != nil {
			process = l.deps.UserMutationProcess(port)
			if process == nil || process.Retired() {
				return xray.ErrXrayNotRunning
			}
		}
		return withAPIForProcess(port, process, l.deps.UserMutationProcess, true, fn)
	})
}

func (l *Local) withExclusiveAPIPort(fn func(int) error) error {
	l.rwMu.Lock()
	defer l.rwMu.Unlock()
	l.beginCredentialMutation()
	defer l.endCredentialMutation()
	return fn(l.deps.APIPort())
}

func (l *Local) withLockedAPI(fn func(api *xray.XrayAPI) error) error {
	port := l.deps.APIPort()
	resolve := l.deps.UserMutationProcess
	var process *xray.Process
	if resolve != nil {
		process = resolve(port)
		if process == nil || process.Retired() {
			return xray.ErrXrayNotRunning
		}
	}
	return withAPIForProcess(port, process, resolve, true, func(api *xray.XrayAPI) error {
		if err := fn(api); err != nil {
			return err
		}
		if resolve != nil && (process.Retired() || resolve(port) != process) {
			return xray.ErrXrayNotRunning
		}
		return nil
	})
}

func withAPIForProcess(port int, process *xray.Process, resolve func(int) *xray.Process, retryOnUnavailable bool, fn func(api *xray.XrayAPI) error) error {
	if port <= 0 {
		return errors.New("local xray is not running")
	}
	api, err := localAPIForProcess(port, process)
	if err != nil {
		return err
	}
	err = fn(api)
	if status.Code(err) != codes.Unavailable {
		return err
	}
	// Drop a dead pooled channel; only retry when the same non-retired process still owns port.
	evictLocalAPIClient(api)
	if !retryOnUnavailable {
		return err
	}
	if process != nil && (process.Retired() || (resolve != nil && resolve(port) != process)) {
		return xray.ErrXrayNotRunning
	}
	api, err = localAPIForProcess(port, process)
	if err != nil {
		return err
	}
	return fn(api)
}

// withUserAPI shares the channel across user mutations. An unavailable reply
// can follow a committed mutation, so evict the channel without replaying it.
func (l *Local) withUserAPI(fn func(api *xray.XrayAPI, target userMutationTarget) error) error {
	port := l.deps.APIPort()
	if port <= 0 {
		return errors.New("local xray is not running")
	}
	l.rwMu.RLock()
	l.beginCredentialMutation()
	target := userMutationTarget{port: port, resolve: l.deps.UserMutationProcess}
	if l.deps.UserMutationProcess != nil {
		target.process = target.resolve(port)
		if target.process == nil || target.process.Retired() {
			l.endCredentialMutation()
			l.rwMu.RUnlock()
			return xray.ErrXrayNotRunning
		}
	}
	api, err := localAPIForProcess(port, target.process)
	if err != nil {
		l.endCredentialMutation()
		l.rwMu.RUnlock()
		return err
	}
	err = fn(api, target)
	l.endCredentialMutation()
	l.rwMu.RUnlock()
	if status.Code(err) != codes.Unavailable {
		return err
	}

	l.rwMu.Lock()
	evictLocalAPIClient(api)
	l.rwMu.Unlock()

	return err
}

type userMutationTarget struct {
	port    int
	process *xray.Process
	resolve func(int) *xray.Process
}

func (t userMutationTarget) recordAdd(tag, protocol string, user map[string]any, err error) {
	if t.resolve == nil || !xray.UserAddMayHaveApplied(err) {
		return
	}
	t.process.RecordServedUser(tag, protocol, user)
	// A pooled channel may have reconnected to a different child on the same
	// port. Keep the possible grant on both owners until it is reconciled.
	if current := t.resolve(t.port); current != t.process {
		current.RecordServedUser(tag, protocol, user)
	}
}

func (t userMutationTarget) ownerChanged() bool {
	return t.resolve != nil && (t.process == nil || t.process.Retired() || t.resolve(t.port) != t.process)
}

func (t userMutationTarget) confirmRemoval(tag, email string) func() {
	confirm := t.process.ConfirmUserRemoval(tag, email)
	return func() {
		if t.resolve != nil && !t.ownerChanged() {
			confirm()
		}
	}
}

// ClientCredentialEpoch snapshots the core and sidecar mutation counters.
func (l *Local) ClientCredentialEpoch() [5]uint64 {
	return [5]uint64{
		l.credentialEpoch.Load(),
		tuic.GetManager().CredentialEpoch(),
		mtproto.GetManager().CredentialEpoch(),
		amneziawgnet.GetManager().CredentialEpoch(),
		amneziawgkern.GetManager().CredentialEpoch(),
	}
}

func (l *Local) AddInbound(_ context.Context, ib *model.Inbound) error {
	// LUCX-HOOK: opt-in standard kernel WireGuard.
	if kernelwg.IsKernel(ib) {
		inst, err := kernelwg.Parse(ib)
		if err != nil {
			return err
		}
		return kernelwg.GetManager().Ensure(inst)
	}
	// END LUCX-HOOK
	if ib.Protocol == model.MTProto {
		inst, ok := mtproto.InstanceFromInbound(ib)
		if !ok {
			return nil
		}
		return mtproto.GetManager().Ensure(inst)
	}
	if ib.Protocol == model.Telemt {
		insts, ok := tunnel.TelemtInstancesFromInbound(ib)
		if !ok {
			return nil
		}
		for _, inst := range insts {
			if err := tunnel.GetManager().Ensure(inst); err != nil {
				return err
			}
		}
		return nil
	}
	// LUCX-HOOK: AWG — delegate to the kernel-interface sidecar manager.
	if ib.Protocol == model.AWG {
		inst, ok := awg.InstanceFromInbound(ib)
		if !ok {
			return nil
		}
		return awg.GetManager().Ensure(inst)
	}
	// LUCX-HOOK: tunnel sidecars as inbounds (not Xray protocols).
	if ib.Protocol == model.Naive {
		return l.ensureNaiveInbound(ib)
	}
	if ib.Protocol == model.Olcrtc {
		return l.ensureOlcrtcInbound(ib)
	}
	if ib.Protocol == model.Qwdtt {
		return l.ensureQwdttInbound(ib)
	}
	if ib.Protocol == model.Csqtt {
		return l.ensureCsqttInbound(ib)
	}
	if ib.Protocol == model.Mrtt {
		return l.ensureMrttInbound(ib)
	}
	if ib.Protocol == model.Masterdns {
		return l.ensureMasterdnsInbound(ib)
	}
	if ib.Protocol == model.Aivpn {
		return l.ensureAivpnInbound(ib)
	}
	if ib.Protocol == model.Openflux {
		return l.ensureOpenfluxInbound(ib)
	}
	if ib.Protocol == model.Mieru {
		return l.ensureMieruInbound(ib)
	}
	if ib.Protocol == model.TrustTunnel {
		return l.ensureTrustTunnelInbound(ib)
	}
	if ib.Protocol == model.Anytls {
		return l.ensureAnytlsInbound(ib)
	}
	if ib.Protocol == model.Tproxy {
		return l.ensureTproxyInbound(ib)
	}
	if ib.Protocol == model.Cover {
		return l.ensureCoverInbound(ib)
	}
	if ib.Protocol == model.Gateway {
		return l.ensureGatewayInbound(ib)
	}
	if ib.Protocol == model.Wgosocks {
		inst, ok := tunnel.WgosocksInstanceFromInbound(ib)
		if !ok {
			return nil
		}
		return tunnel.GetManager().Ensure(inst)
	}
	// END LUCX-HOOK
	if ib.Protocol == model.AmneziaWG {
		inst, ok := amneziawg.InstanceFromInbound(ib)
		if !ok {
			return nil
		}
		err := ensureAmneziaWG(inst)
		// A brand new inbound can be the first one to qualify for
		// injectAmneziawgnetSocks's Xray-side relay inbound (e.g. its first
		// valid peer). Ensure only updates the embedded Device -- flag Xray
		// for a resync so the relay actually gets created within the next
		// ApplyPendingRestart tick instead of only at the next full restart.
		if l.deps.SetNeedRestart != nil {
			l.deps.SetNeedRestart()
		}
		return err
	}
	if ib.Protocol == model.TUIC {
		inst, ok := tuic.InstanceFromInbound(ib)
		if !ok {
			return nil
		}
		err := tuic.GetManager().Ensure(inst)
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return err
	}
	add, err := l.PrepareAddInbound(ib)
	if err != nil {
		return err
	}
	return add()
}

// PrepareAddInbound snapshots the gRPC request before a caller removes a handler.
func (l *Local) PrepareAddInbound(ib *model.Inbound) (func() error, error) {
	config := ib.GenXrayInboundConfig()
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return nil, err
	}
	add, err := xray.PrepareAddInbound(body)
	if err != nil {
		return nil, err
	}
	return func() error {
		return l.withExclusiveAPIPort(func(port int) error {
			resolve := l.deps.UserMutationProcess
			var process *xray.Process
			if resolve != nil {
				process = resolve(port)
				if process == nil || process.Retired() {
					return xray.ErrXrayNotRunning
				}
			}
			// An Unavailable reply retries only if the exact same non-retired process still owns port.
			return withAPIForProcess(port, process, resolve, true, func(api *xray.XrayAPI) error {
				err := add(api)
				if err == nil && (resolve == nil || (!process.Retired() && resolve(port) == process)) {
					if l.deps.InboundApplied != nil {
						l.deps.InboundApplied(config)
					}
					return nil
				}
				if err == nil {
					process.RecordServedInbound(config)
					if current := resolve(port); current != process {
						current.RecordServedInbound(config)
					}
					return xray.ErrXrayNotRunning
				}
				if xray.InboundAddMayHaveApplied(err) {
					if process != nil {
						process.RecordServedInbound(config)
						if current := resolve(port); current != process {
							current.RecordServedInbound(config)
						}
					} else if l.deps.InboundMayHaveBeenAdded != nil {
						l.deps.InboundMayHaveBeenAdded(config)
					}
				}
				return err
			})
		})
	}, nil
}

func (l *Local) DelInbound(_ context.Context, ib *model.Inbound) error {
	// LUCX-HOOK: kernel WireGuard owns its interface rather than an Xray listener.
	if kernelwg.IsKernel(ib) {
		return kernelwg.GetManager().Remove(ib.Id)
	}
	// END LUCX-HOOK
	if ib.Protocol == model.MTProto {
		mtproto.GetManager().Remove(ib.Id)
		return nil
	}
	// LUCX-HOOK: AWG — delegate removal to the sidecar manager.
	if ib.Protocol == model.AWG {
		awg.GetManager().Remove(ib.Id)
		return nil
	}
	// LUCX-HOOK: tunnel inbound teardown.
	if ib.Protocol == model.Naive {
		tunnel.GetManager().Remove(tunnel.NaiveKey(ib.Id))
		l.refreshCoverFronts()
		return nil
	}
	if ib.Protocol == model.Olcrtc {
		tunnel.GetManager().Remove(tunnel.OlcrtcKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Qwdtt {
		tunnel.GetManager().Remove(tunnel.QwdttKey)
		return nil
	}
	if ib.Protocol == model.Csqtt {
		tunnel.GetManager().Remove(tunnel.CsqttKey)
		return nil
	}
	if ib.Protocol == model.Mrtt {
		tunnel.GetManager().Remove(tunnel.MrttKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Telemt {
		tunnel.GetManager().Remove(tunnel.TelemtKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Wgosocks {
		tunnel.GetManager().Remove(tunnel.WgosocksKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Masterdns {
		tunnel.GetManager().Remove(tunnel.MasterdnsKey)
		return nil
	}
	if ib.Protocol == model.Aivpn {
		tunnel.GetManager().Remove(tunnel.AivpnKey)
		return nil
	}
	if ib.Protocol == model.Openflux {
		tunnel.GetManager().Remove(tunnel.OpenfluxKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Mieru {
		tunnel.GetManager().Remove(tunnel.MieruKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.TrustTunnel {
		tunnel.GetManager().Remove(tunnel.TrustTunnelKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Anytls {
		tunnel.GetManager().Remove(tunnel.AnytlsKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Tproxy {
		id := ib.Id
		tunnel.GetManager().Remove(tunnel.TproxyCaddyKey(id))
		tunnel.GetManager().Remove(tunnel.TproxyKey(id))
		tunnel.GetManager().Remove(tunnel.MtproxyKey(id))
		tunnel.ClearMtproxyLocalOnly(id)
		l.refreshCoverFronts()
		return nil
	}
	if ib.Protocol == model.Cover {
		tunnel.GetManager().Remove(tunnel.CoverKey(ib.Id))
		return nil
	}
	if ib.Protocol == model.Gateway {
		tunnel.GetManager().Remove(tunnel.GatewayKey(ib.Id))
		return nil
	}
	// END LUCX-HOOK
	if ib.Protocol == model.AmneziaWG {
		removeAmneziaWG(ib.Id)
		// The removed inbound may have been the only one backing Xray's
		// injectAmneziawgnetSocks relay inbound for this tag -- flag a
		// resync so the now-stale relay gets torn down promptly.
		if l.deps.SetNeedRestart != nil {
			l.deps.SetNeedRestart()
		}
		return nil
	}
	if ib.Protocol == model.TUIC {
		tuic.GetManager().Remove(ib.Id)
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return nil
	}
	return l.withExclusiveAPIPort(func(port int) error {
		resolve := l.deps.UserMutationProcess
		var process *xray.Process
		if resolve != nil {
			process = resolve(port)
			if process == nil || process.Retired() {
				return xray.ErrXrayNotRunning
			}
		}
		return withAPIForProcess(port, process, resolve, true, func(api *xray.XrayAPI) error {
			// A retry must still address the original process if the port was reused.
			if resolve != nil && (process.Retired() || resolve(port) != process) {
				return xray.ErrXrayNotRunning
			}
			err := api.DelInbound(ib.Tag)
			if !xray.HandlerRemovalConfirmed(err) {
				return err
			}
			if resolve != nil {
				if process.Retired() || resolve(port) != process {
					return xray.ErrXrayNotRunning
				}
				process.DropInbound(ib.Tag)
			}
			return nil
		})
	})
}

func (l *Local) UpdateInbound(ctx context.Context, oldIb, newIb *model.Inbound) error {
	// LUCX-HOOK: peer-only edits retain kernel WireGuard sessions.
	if kernelwg.IsKernel(oldIb) || kernelwg.IsKernel(newIb) {
		if !kernelwg.IsKernel(newIb) || !newIb.Enable {
			if kernelwg.IsKernel(oldIb) {
				if err := kernelwg.GetManager().Remove(oldIb.Id); err != nil {
					return err
				}
			}
			if !newIb.Enable {
				return nil
			}
			return l.AddInbound(ctx, newIb)
		}
		if !kernelwg.IsKernel(oldIb) {
			if err := l.DelInbound(ctx, oldIb); err != nil {
				return err
			}
		}
		return l.AddInbound(ctx, newIb)
	}
	// END LUCX-HOOK
	if oldIb.Protocol == model.MTProto || newIb.Protocol == model.MTProto {
		return l.updateMtprotoInbound(ctx, oldIb, newIb)
	}
	// LUCX-HOOK: AWG — keep the kernel interface across an inbound edit.
	if oldIb.Protocol == model.AWG || newIb.Protocol == model.AWG {
		return l.updateAwgInbound(ctx, oldIb, newIb)
	}
	if oldIb.Protocol == model.Tproxy || newIb.Protocol == model.Tproxy {
		return l.updateTproxyInbound(ctx, oldIb, newIb)
	}
	// LUCX-HOOK: tunnel inbound update. Same-protocol enable goes through Ensure
	// so an unchanged fingerprint does not SIGTERM the process. Del+Add drops
	// that fingerprint and restarts on every push — fatal when the panel API is
	// served by the sidecar (gateway on :443): the master's update POST dies
	// with EOF and retries every 5s (Gennady, lucx.286).
	if isTunnelInboundProto(oldIb.Protocol) || isTunnelInboundProto(newIb.Protocol) {
		if tunnelUpdateDropsRunning(oldIb.Protocol, newIb.Protocol, newIb.Enable) {
			_ = l.DelInbound(ctx, oldIb)
		}
		if !newIb.Enable || !isTunnelInboundProto(newIb.Protocol) {
			if !isTunnelInboundProto(newIb.Protocol) && newIb.Enable {
				return l.AddInbound(ctx, newIb)
			}
			return nil
		}
		return l.AddInbound(ctx, newIb)
	}
	// END LUCX-HOOK
	if oldIb.Protocol == model.AmneziaWG || newIb.Protocol == model.AmneziaWG {
		return l.updateAmneziaWGInbound(ctx, oldIb, newIb)
	}
	if oldIb.Protocol == model.TUIC || newIb.Protocol == model.TUIC {
		return l.updateTuicInbound(ctx, oldIb, newIb)
	}
	if !newIb.Enable {
		_ = l.DelInbound(ctx, oldIb)
		return nil
	}
	add, err := l.PrepareAddInbound(newIb)
	if err != nil {
		return err
	}
	_ = l.DelInbound(ctx, oldIb)
	return add()
}

func isTunnelInboundProto(p model.Protocol) bool {
	return p == model.Naive || p == model.Olcrtc || p == model.Qwdtt || p == model.Csqtt || p == model.Masterdns || p == model.Aivpn || p == model.Openflux || p == model.Mieru || p == model.TrustTunnel || p == model.Anytls || p == model.Tproxy || p == model.Cover || p == model.Gateway || p == model.Telemt || p == model.Mrtt || p == model.Wgosocks
}

// tunnelUpdateDropsRunning reports whether an update must stop the old sidecar
// before Ensure. Same protocol staying enabled keeps the process so an
// unchanged config is a no-op.
func tunnelUpdateDropsRunning(oldProto, newProto model.Protocol, newEnable bool) bool {
	if !isTunnelInboundProto(oldProto) {
		return true
	}
	return oldProto != newProto || !newEnable || !isTunnelInboundProto(newProto)
}

// ensureNaiveInbound builds and Ensures a Naive sidecar instance. Panel secret
// is required for per-client basic_auth derivation (read from settings table
// without importing service — avoids an import cycle with runtime).
func (l *Local) ensureNaiveInbound(ib *model.Inbound) error {
	l.refreshCoverFronts()
	secret := panelSecretBytes()
	inst, ok := tunnel.InstanceFromInbound(ib, secret)
	if !ok {
		return nil
	}
	cert, key := panelCertFilesForRuntime()
	if tunnel.NaiveFrontedByCover(ib, listLocalInboundsForCover(), secret, cert, key) {
		inst.Enabled = false
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureOlcrtcInbound(ib *model.Inbound) error {
	inst, ok := tunnel.OlcrtcInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureQwdttInbound(ib *model.Inbound) error {
	inst, ok := tunnel.QwdttInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureCsqttInbound(ib *model.Inbound) error {
	inst, ok := tunnel.CsqttInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

// ensureMrttInbound converges the process only; the desired members file is
// written by the service layer (mutation hooks + reconcile tick), so
// membership changes never restart the process.
func (l *Local) ensureMrttInbound(ib *model.Inbound) error {
	inst, ok := tunnel.MrttInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureMasterdnsInbound(ib *model.Inbound) error {
	inst, ok := tunnel.MasterdnsInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureAivpnInbound(ib *model.Inbound) error {
	inst, ok := tunnel.AivpnInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureOpenfluxInbound(ib *model.Inbound) error {
	inst, ok := tunnel.OpenfluxInstanceFromInbound(ib)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureMieruInbound(ib *model.Inbound) error {
	inst, ok := tunnel.MieruInstanceFromInbound(ib, panelSecretBytes())
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureTrustTunnelInbound(ib *model.Inbound) error {
	cert, key := panelCertFilesForRuntime()
	inst, ok := tunnel.TrustTunnelInstanceFromInbound(ib, panelSecretBytes(), cert, key)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureAnytlsInbound(ib *model.Inbound) error {
	cert, key := panelCertFilesForRuntime()
	inst, ok := tunnel.AnytlsInstanceFromInbound(ib, panelSecretBytes(), cert, key)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) updateTproxyInbound(ctx context.Context, oldIb, newIb *model.Inbound) error {
	if oldIb.Protocol == model.Tproxy && newIb.Protocol != model.Tproxy {
		_ = l.DelInbound(ctx, oldIb)
		if !newIb.Enable {
			return nil
		}
		return l.AddInbound(ctx, newIb)
	}
	if oldIb.Protocol != model.Tproxy {
		_ = l.DelInbound(ctx, oldIb)
	}
	return l.ensureTproxyInbound(newIb)
}

func (l *Local) ensureCoverInbound(ib *model.Inbound) error {
	cert, key := panelCertFilesForRuntime()
	inst, ok := tunnel.StandaloneCoverInstance(ib, listLocalInboundsForCover(), panelSecretBytes(), cert, key)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func (l *Local) ensureGatewayInbound(ib *model.Inbound) error {
	cert, key := panelCertFilesForRuntime()
	inst, ok := tunnel.GatewayInstanceFromInbound(ib, listLocalInboundsForCover(), panelSecretBytes(), cert, key)
	if !ok {
		return nil
	}
	return tunnel.GetManager().Ensure(inst)
}

func listLocalInboundsForCover() []*model.Inbound {
	var rows []*model.Inbound
	_ = database.GetDB().Where("node_id IS NULL").Find(&rows).Error
	return rows
}

func (l *Local) refreshCoverFronts() {
	cert, key := panelCertFilesForRuntime()
	others := listLocalInboundsForCover()
	secret := panelSecretBytes()
	mgr := tunnel.GetManager()
	for _, ib := range others {
		if ib == nil || ib.Protocol != model.Cover {
			continue
		}
		inst, ok := tunnel.StandaloneCoverInstance(ib, others, secret, cert, key)
		if ok {
			_ = mgr.Ensure(inst)
		}
	}
	for _, ib := range others {
		if ib == nil || ib.Protocol != model.Naive {
			continue
		}
		inst, ok := tunnel.InstanceFromInbound(ib, secret)
		if !ok {
			continue
		}
		if tunnel.NaiveFrontedByCover(ib, others, secret, cert, key) {
			inst.Enabled = false
		}
		_ = mgr.Ensure(inst)
	}
}

func (l *Local) ensureTproxyInbound(ib *model.Inbound) error {
	cert, key := panelCertFilesForRuntime()
	insts, ok := tunnel.TproxyInstancesFromInbound(ib, cert, key, listLocalInboundsForCover()...)
	if !ok {
		return nil
	}
	mgr := tunnel.GetManager()
	for _, inst := range insts {
		if err := mgr.Ensure(inst); err != nil {
			return err
		}
	}
	l.refreshCoverFronts()
	if ib.Enable {
		tunnel.EnsureMtproxyLocalOnly(ib.Id)
	} else {
		tunnel.ClearMtproxyLocalOnly(ib.Id)
	}
	return nil
}

// panelCertFilesForRuntime reads webCertFile/webKeyFile settings (TrustTunnel
// default cert source), mirroring service.panelCertFiles without the import.
func panelCertFilesForRuntime() (cert, key string) {
	var rows []model.Setting
	if err := database.GetDB().Where("key IN ?", []string{"webCertFile", "webKeyFile"}).Find(&rows).Error; err != nil {
		return "", ""
	}
	for _, r := range rows {
		switch r.Key {
		case "webCertFile":
			cert = strings.TrimSpace(r.Value)
		case "webKeyFile":
			key = strings.TrimSpace(r.Value)
		}
	}
	return cert, key
}

func panelSecretBytes() []byte {
	var row model.Setting
	if err := database.GetDB().Where("key = ?", "secret").First(&row).Error; err != nil {
		return nil
	}
	if strings.TrimSpace(row.Value) == "" {
		return nil
	}
	return []byte(row.Value)
}

// updateMtprotoInbound applies an inbound update without the Del+Add sequence
// the xray path uses: Remove would drop the manager's fingerprint state, which
// is what lets Ensure keep the running mtg process (and its live connections)
// when nothing in the generated config changed. The sidecar is only stopped
// when the inbound is disabled, loses its last active secret, or moves to a
// different protocol.
func (l *Local) updateMtprotoInbound(ctx context.Context, oldIb, newIb *model.Inbound) error {
	if oldIb.Protocol == model.MTProto && newIb.Protocol != model.MTProto {
		mtproto.GetManager().Remove(oldIb.Id)
		if !newIb.Enable {
			return nil
		}
		return l.AddInbound(ctx, newIb)
	}
	if oldIb.Protocol != model.MTProto {
		_ = l.DelInbound(ctx, oldIb)
	}
	if !newIb.Enable {
		mtproto.GetManager().Remove(newIb.Id)
		return nil
	}
	inst, ok := mtproto.InstanceFromInbound(newIb)
	if !ok {
		mtproto.GetManager().Remove(newIb.Id)
		return nil
	}
	return mtproto.GetManager().Ensure(inst)
}

// updateAwgInbound mirrors updateMtprotoInbound. Manager.Remove drops
// m.procs[id], the entry holding the fingerprint ensureLocked compares against.
func (l *Local) updateAwgInbound(ctx context.Context, oldIb, newIb *model.Inbound) error {
	if oldIb.Protocol == model.AWG && newIb.Protocol != model.AWG {
		awg.GetManager().Remove(oldIb.Id)
		if !newIb.Enable {
			return nil
		}
		return l.AddInbound(ctx, newIb)
	}
	if oldIb.Protocol != model.AWG {
		_ = l.DelInbound(ctx, oldIb)
	}
	if !newIb.Enable {
		awg.GetManager().Remove(newIb.Id)
		return nil
	}
	inst, ok := awg.InstanceFromInbound(newIb)
	if !ok {
		awg.GetManager().Remove(newIb.Id)
		return nil
	}
	return awg.GetManager().Ensure(inst)
}

// updateAmneziaWGInbound routes AmneziaWG CRUD through the active datapath managers.
func (l *Local) updateAmneziaWGInbound(ctx context.Context, oldIb, newIb *model.Inbound) error {
	if l.deps.SetNeedRestart != nil {
		l.deps.SetNeedRestart()
	}
	if oldIb.Protocol == model.AmneziaWG && newIb.Protocol != model.AmneziaWG {
		removeAmneziaWG(oldIb.Id)
		if !newIb.Enable {
			return nil
		}
		return l.AddInbound(ctx, newIb)
	}
	if oldIb.Protocol != model.AmneziaWG {
		_ = l.DelInbound(ctx, oldIb)
	}
	if !newIb.Enable {
		removeAmneziaWG(newIb.Id)
		return nil
	}
	inst, ok := amneziawg.InstanceFromInbound(newIb)
	if !ok {
		removeAmneziaWG(newIb.Id)
		return nil
	}
	return ensureAmneziaWG(inst)
}

// ensureAmneziaWG routes an inbound to its own datapath's manager and clears
// the other's: both bind the inbound's UDP port, so they must never overlap.
func ensureAmneziaWG(inst amneziawg.Instance) error {
	if inst.KernelMode {
		amneziawgnet.GetManager().Remove(inst.Id)
		return amneziawgkern.GetManager().Ensure(amneziawgkern.Desired{
			Instance:         inst,
			EgressInterface:  inst.ExternalInterface,
			RouteThroughXray: inst.RouteThroughXray,
		})
	}
	if err := amneziawgkern.GetManager().Remove(inst.Id); err != nil {
		return err
	}
	return amneziawgnet.GetManager().Ensure(amneziawgnet.Desired{
		Instance: inst,
		Options: amneziawgnet.DeviceOptions{
			HeaderProtectionKey:    inst.Obfuscation.HeaderProtectionKey,
			ContentPaddingAddition: inst.Obfuscation.ContentPaddingAddition,
			RekeyAfterTime:         inst.Obfuscation.RekeyAfterTime,
			RekeyTimeout:           inst.Obfuscation.RekeyTimeout,
			RejectAfterTime:        inst.Obfuscation.RejectAfterTime,
			KeepaliveTimeout:       inst.Obfuscation.KeepaliveTimeout,
			MaxHandshakeAttempts:   inst.Obfuscation.MaxHandshakeAttempts,
			RandomTrailers:         inst.Obfuscation.RandomTrailers,
			DisableCookies:         inst.Obfuscation.DisableCookies,
		},
	})
}

// removeAmneziaWG tears the inbound down on whichever datapath is holding it.
func removeAmneziaWG(id int) {
	amneziawgnet.GetManager().Remove(id)
	if err := amneziawgkern.GetManager().Remove(id); err != nil {
		logger.Warning("amneziawgkern: removing inbound ", id, ": ", err)
	}
}

func (l *Local) updateTuicInbound(ctx context.Context, oldIb, newIb *model.Inbound) error {
	// Account changes also need the generated Xray SOCKS relay refreshed after commit.
	if l.deps.RequestReconcile != nil {
		l.deps.RequestReconcile()
	}
	if oldIb.Protocol == model.TUIC && newIb.Protocol != model.TUIC {
		tuic.GetManager().Remove(oldIb.Id)
		if !newIb.Enable {
			return nil
		}
		return l.AddInbound(ctx, newIb)
	}
	if oldIb.Protocol != model.TUIC {
		_ = l.DelInbound(ctx, oldIb)
	}
	if !newIb.Enable {
		tuic.GetManager().Remove(newIb.Id)
		return nil
	}
	inst, ok := tuic.InstanceFromInbound(newIb)
	if !ok {
		tuic.GetManager().Remove(newIb.Id)
		return nil
	}
	return tuic.GetManager().Ensure(inst)
}

const localUserBatchConcurrency = 4

func (l *Local) withUserAPIBatch(n int, fn func(api *xray.XrayAPI, target userMutationTarget) []error) []error {
	if n == 0 {
		return []error{}
	}
	var errs []error
	err := l.withUserAPI(func(api *xray.XrayAPI, target userMutationTarget) error {
		errs = fn(api, target)
		for _, opErr := range errs {
			if status.Code(opErr) == codes.Unavailable {
				return opErr
			}
		}
		return nil
	})
	if errs != nil {
		return errs
	}
	// The pooled channel could not be opened, so no operation was attempted.
	errs = make([]error, n)
	for i := range errs {
		errs[i] = err
	}
	return errs
}

func (l *Local) AddUser(ctx context.Context, ib *model.Inbound, userMap map[string]any) error {
	if ib.Protocol == model.VLESS {
		userMap = xray.WithInboundTestseed(string(ib.Protocol), ib.Settings, userMap)
	}
	return l.addPreparedUser(ctx, ib, userMap)
}

// AddUserWithResolvedTestseed adds a user using a caller-resolved VLESS testseed;
// a nil seed is authoritative and does not re-parse ib.Settings.
func (l *Local) AddUserWithResolvedTestseed(ctx context.Context, ib *model.Inbound, userMap map[string]any, testseed []uint32) error {
	if ib.Protocol == model.VLESS {
		userMap = xray.WithTestseed(userMap, testseed)
	}
	return l.addPreparedUser(ctx, ib, userMap)
}

func (l *Local) addPreparedUser(_ context.Context, ib *model.Inbound, userMap map[string]any) error {
	if ib.Protocol == model.TUIC {
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return nil
	}
	if ib.Protocol == model.MTProto || ib.Protocol == model.AmneziaWG {
		return nil
	}
	// LUCX-HOOK: AWG — peer reconciliation is driven by the periodic awg job,
	// which reads the desired peer set from the DB. No live API call here.
	if ib.Protocol == model.AWG || kernelwg.IsKernel(ib) {
		return nil
	}
	// LUCX-HOOK: tunnel inbounds — no Xray users. Sidecar user sets converge
	// from the DB via TunnelJob.Reconcile (@every 10s): config-fingerprinted
	// protos restart on change, anytls's users file is rewritten by
	// AnytlsInstanceFromInbound and hot-reloaded by the running server
	// (settings JSON is updated by markClientsDisabledInSettings first).
	if isTunnelInboundProto(ib.Protocol) {
		return nil
	}
	// END LUCX-HOOK
	return l.withUserAPI(func(api *xray.XrayAPI, target userMutationTarget) error {
		if ib.Protocol == model.WireGuard {
			if keepAlive, ok := userMap["keepAlive"].(string); ok {
				userMap = maps.Clone(userMap)
				delete(userMap, "keepAlive")
				if keepAlive != "" {
					value := model.KeepAliveValue(keepAlive)
					if err := value.Validate(false); err != nil {
						return err
					}
					userMap["keepAlive"] = value.Seconds()
				}
			}
			data, err := json.Marshal(userMap)
			if err != nil {
				return err
			}
			var client model.Client
			if err := json.Unmarshal(data, &client); err != nil {
				return err
			}
			for _, peer := range model.WireguardClients(client) {
				user := model.WireguardPeerFromClient(peer)
				user["keepAlive"] = wgKeepAlive(peer.KeepAliveSeconds())
				err := api.AddUser(string(ib.Protocol), ib.Tag, user)
				target.recordAdd(ib.Tag, string(ib.Protocol), user, err)
				if err != nil {
					return err
				}
				if target.process != nil && target.process.Retired() {
					return xray.ErrXrayNotRunning
				}
			}
			return nil
		}
		err := api.AddUser(string(ib.Protocol), ib.Tag, userMap)
		target.recordAdd(ib.Tag, string(ib.Protocol), userMap, err)
		if err == nil && target.process != nil && target.process.Retired() {
			return xray.ErrXrayNotRunning
		}
		return err
	})
}

func (l *Local) AddUsers(ctx context.Context, ib *model.Inbound, ops []UserAddOp) []error {
	errs := make([]error, len(ops))
	if len(ops) == 0 {
		return errs
	}
	if ib.Protocol == model.TUIC {
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return errs
	}
	if ib.Protocol == model.MTProto || ib.Protocol == model.AmneziaWG {
		return errs
	}
	// LUCX-HOOK: AWG — peer reconciliation is driven by the periodic awg job;
	// tunnel inbounds — no Xray users (converge via TunnelJob.Reconcile).
	// Same skip as addPreparedUser, for the batch path.
	if ib.Protocol == model.AWG || kernelwg.IsKernel(ib) || isTunnelInboundProto(ib.Protocol) {
		return errs
	}
	// END LUCX-HOOK
	if ib.Protocol == model.WireGuard {
		for i, op := range ops {
			errs[i] = l.AddUser(ctx, ib, op.User)
		}
		return errs
	}
	testseed := xray.InboundTestseed(string(ib.Protocol), ib.Settings)
	xrayOps := make([]xray.UserAddOp, len(ops))
	for i, op := range ops {
		xrayOps[i] = xray.UserAddOp{User: xray.WithTestseed(op.User, testseed), Replace: op.Replace}
	}
	return l.withUserAPIBatch(len(ops), func(api *xray.XrayAPI, target userMutationTarget) []error {
		results := api.AddUsers(string(ib.Protocol), ib.Tag, xrayOps, localUserBatchConcurrency)
		retired := target.process != nil && target.process.Retired()
		for i, op := range xrayOps {
			target.recordAdd(ib.Tag, string(ib.Protocol), op.User, results[i])
			if results[i] == nil && retired {
				results[i] = xray.ErrXrayNotRunning
			}
		}
		return results
	})
}

func (l *Local) RemoveUser(ctx context.Context, ib *model.Inbound, email string) error {
	_, err := l.removeUser(ctx, ib, email, nil)
	return err
}

// RemoveUserWithCutoffEvidence reports whether the raw removal succeeded on the expected owner.
func (l *Local) RemoveUserWithCutoffEvidence(ctx context.Context, ib *model.Inbound, email string, expected *xray.Process) (bool, error) {
	return l.removeUser(ctx, ib, email, expected)
}

func (l *Local) removeUser(_ context.Context, ib *model.Inbound, email string, expected *xray.Process) (bool, error) {
	if ib.Protocol == model.TUIC {
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return false, nil
	}
	if ib.Protocol == model.MTProto || ib.Protocol == model.AmneziaWG {
		return false, nil
	}
	// LUCX-HOOK: AWG — peer removal is picked up by the next Reconcile tick;
	// tunnel inbounds — no Xray users, sidecar user sets converge via
	// TunnelJob.Reconcile (anytls hot-reloads its users file — lucx.342/366).
	if ib.Protocol == model.AWG || kernelwg.IsKernel(ib) || isTunnelInboundProto(ib.Protocol) {
		return false, nil
	}
	// END LUCX-HOOK
	confirmed := false
	err := l.withUserAPI(func(api *xray.XrayAPI, target userMutationTarget) error {
		confirmRemoval := target.confirmRemoval(ib.Tag, email)
		if ib.Protocol == model.WireGuard {
			err := api.RemoveWireguardUsers(ib.Tag, email)
			if target.process != nil && target.process.Retired() {
				if err == nil {
					return xray.ErrXrayNotRunning
				}
				return err
			}
			if err == nil {
				confirmRemoval()
			}
			return err
		}
		err := api.RemoveUser(ib.Tag, email)
		if target.process != nil && target.process.Retired() {
			if err == nil || xray.UserRemovalConfirmed(err) {
				return xray.ErrXrayNotRunning
			}
			return err
		}
		if xray.UserRemovalConfirmed(err) {
			confirmRemoval()
		}
		if err == nil && expected != nil && target.resolve != nil &&
			target.process == expected && !target.ownerChanged() &&
			!target.process.Retired() && target.process.IsRunning() {
			confirmed = true
		}
		return err
	})
	if err != nil {
		return false, err
	}
	return confirmed, nil
}

func (l *Local) RemoveUsers(ctx context.Context, ib *model.Inbound, emails []string) []error {
	errs := make([]error, len(emails))
	if len(emails) == 0 {
		return errs
	}
	if ib.Protocol == model.TUIC {
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return errs
	}
	if ib.Protocol == model.MTProto || ib.Protocol == model.AmneziaWG {
		return errs
	}
	// LUCX-HOOK: AWG — peer removal is picked up by the next Reconcile tick;
	// tunnel inbounds — no Xray users (converge via TunnelJob.Reconcile).
	// Same skip as removeUser, for the batch path.
	if ib.Protocol == model.AWG || kernelwg.IsKernel(ib) || isTunnelInboundProto(ib.Protocol) {
		return errs
	}
	// END LUCX-HOOK
	if ib.Protocol == model.WireGuard {
		for i, email := range emails {
			errs[i] = l.RemoveUser(ctx, ib, email)
		}
		return errs
	}
	return l.withUserAPIBatch(len(emails), func(api *xray.XrayAPI, target userMutationTarget) []error {
		confirmRemovals := make([]func(), len(emails))
		for i, email := range emails {
			confirmRemovals[i] = target.confirmRemoval(ib.Tag, email)
		}
		errs := api.RemoveUsers(ib.Tag, emails, localUserBatchConcurrency)
		retired := target.process != nil && target.process.Retired()
		for i, err := range errs {
			if retired {
				if err == nil || xray.UserRemovalConfirmed(err) {
					errs[i] = xray.ErrXrayNotRunning
				}
				continue
			}
			if xray.UserRemovalConfirmed(err) {
				confirmRemovals[i]()
			}
		}
		return errs
	})
}

func (l *Local) AddClient(ctx context.Context, ib *model.Inbound, client model.Client) (ClientApplyResult, error) {
	if !client.Enable {
		return ClientApplyResult{}, nil
	}
	user := map[string]any{
		"email":            client.Email,
		"id":               client.ID,
		"security":         client.Security,
		"flow":             client.Flow,
		"auth":             client.Auth,
		"password":         client.Password,
		"publicKey":        client.PublicKey,
		"allowedIPs":       client.AllowedIPs,
		"preSharedKey":     client.PreSharedKey,
		"keepAlive":        wgKeepAlive(client.KeepAliveSeconds()),
		"wireguardDevices": client.WireguardDevices,
	}
	return ClientApplyResult{}, l.AddUser(ctx, ib, user)
}

func (l *Local) DeleteUser(ctx context.Context, ib *model.Inbound, email string) (ClientApplyResult, error) {
	if email == "" {
		return ClientApplyResult{}, nil
	}
	if err := l.RemoveUser(ctx, ib, email); err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ClientApplyResult{}, nil
		}
		return ClientApplyResult{}, err
	}
	return ClientApplyResult{}, nil
}

func (l *Local) DeleteClient(context.Context, string) (ClientApplyResult, error) {
	return ClientApplyResult{}, nil
}

// RemoveBoundVLESSRemnants keeps the live identity check and removal in one core mutation turn.
func (l *Local) RemoveBoundVLESSRemnants(ctx context.Context, email, id string, requireDetached func() error) error {
	if !l.rwMu.TryLock() {
		return DeleteInventoryUnavailable
	}
	defer l.rwMu.Unlock()
	l.beginCredentialMutation()
	defer l.endCredentialMutation()
	return l.withLockedAPI(func(api *xray.XrayAPI) error {
		return api.RemoveBoundVLESSUsers(ctx, email, id, requireDetached)
	})
}

// VerifyClientAbsent checks the target against runtime credential inventories.
func (l *Local) VerifyClientAbsent(ctx context.Context, email string) (bool, error) {
	if tuic.GetManager().HasClient(email) || amneziawgnet.GetManager().HasClient(email) {
		return false, nil
	}
	if present, known := mtproto.GetManager().ClientPresence(email); !known {
		return false, errors.New("MTProto runtime inventory is still initializing")
	} else if present {
		return false, nil
	}
	if present, err := amneziawgkern.GetManager().HasClient(ctx, email); err != nil || present {
		return false, err
	}
	var present bool
	l.rwMu.Lock()
	defer l.rwMu.Unlock()
	err := l.withLockedAPI(func(api *xray.XrayAPI) error {
		var err error
		present, err = api.HasInboundUser(ctx, email)
		return err
	})
	return !present && err == nil, err
}

func (l *Local) UpdateUser(ctx context.Context, ib *model.Inbound, oldEmail string, payload model.Client) (ClientApplyResult, error) {
	if oldEmail != "" {
		if err := l.RemoveUser(ctx, ib, oldEmail); err != nil && !strings.Contains(err.Error(), "not found") {
			return ClientApplyResult{}, err
		}
	}
	if !payload.Enable {
		return ClientApplyResult{}, nil
	}
	user := map[string]any{
		"email":            payload.Email,
		"id":               payload.ID,
		"security":         payload.Security,
		"flow":             payload.Flow,
		"auth":             payload.Auth,
		"password":         payload.Password,
		"publicKey":        payload.PublicKey,
		"allowedIPs":       payload.AllowedIPs,
		"preSharedKey":     payload.PreSharedKey,
		"keepAlive":        wgKeepAlive(payload.KeepAliveSeconds()),
		"wireguardDevices": payload.WireguardDevices,
	}
	return ClientApplyResult{}, l.AddUser(ctx, ib, user)
}

func wgKeepAlive(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	return strconv.Itoa(seconds)
}

func (l *Local) RestartXray(_ context.Context) error {
	if l.deps.SetNeedRestart != nil {
		l.deps.SetNeedRestart()
	}
	return nil
}

func (l *Local) ResetClientTraffic(_ context.Context, _ *model.Inbound, _ string) error {
	return nil
}

func (l *Local) ResetInboundTraffic(_ context.Context, _ *model.Inbound) error {
	return nil
}
