package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strconv"
	"strings"
	"sync"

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
	// InboundApplied and InboundRemoved report what an op changed in the running core,
	// so the config snapshot a reconcile diffs against stays true.
	InboundApplied func(*xray.InboundConfig)
	InboundRemoved func(tag string)
}

type Local struct {
	deps LocalDeps
	mu   sync.Mutex
}

func NewLocal(deps LocalDeps) *Local {
	return &Local{deps: deps}
}

func (l *Local) Name() string { return "local" }

func (l *Local) withAPI(fn func(api *xray.XrayAPI) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	port := l.deps.APIPort()
	if port <= 0 {
		return errors.New("local xray is not running")
	}
	api, err := localAPIForPort(port)
	if err != nil {
		return err
	}
	err = fn(api)
	if status.Code(err) != codes.Unavailable {
		return err
	}
	// A pooled channel keeps grpc-go's reconnect backoff after a core restart and fails fast for
	// seconds; drop it and dial again, as a client per call did.
	evictLocalAPIClient(api)
	api, err = localAPIForPort(port)
	if err != nil {
		return err
	}
	return fn(api)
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
	// LUCX-HOOK: FreeTurn is reconciled from the shared client registry.
	if ib.Protocol == model.FreeTurn {
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return nil
	}
	// END LUCX-HOOK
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
	config := ib.GenXrayInboundConfig()
	body, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}
	err = l.withAPI(func(api *xray.XrayAPI) error {
		return api.AddInbound(body)
	})
	if err == nil && l.deps.InboundApplied != nil {
		l.deps.InboundApplied(config)
	}
	return err
}

// CheckAddInbound reports why AddInbound could not hand ib to the core, without
// touching the core: a replace asks it before removing the handler that still serves.
func (l *Local) CheckAddInbound(ib *model.Inbound) error {
	switch ib.Protocol {
	case model.MTProto, model.AmneziaWG, model.TUIC:
		return nil
	// LUCX-HOOK: FreeTurn is managed by the tunnel sidecar manager.
	case model.FreeTurn:
		return nil
	// END LUCX-HOOK
	}
	body, err := json.MarshalIndent(ib.GenXrayInboundConfig(), "", "  ")
	if err != nil {
		return err
	}
	return xray.CheckAddInbound(body)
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
	// LUCX-HOOK: FreeTurn sidecar teardown.
	if ib.Protocol == model.FreeTurn {
		tunnel.GetManager().Remove(tunnel.FreeTurnKey(ib.Id))
		return nil
	}
	// END LUCX-HOOK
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
	err := l.withAPI(func(api *xray.XrayAPI) error {
		return api.DelInbound(ib.Tag)
	})
	if err == nil && l.deps.InboundRemoved != nil {
		l.deps.InboundRemoved(ib.Tag)
	}
	return err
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
	_ = l.DelInbound(ctx, oldIb)
	if !newIb.Enable {
		return nil
	}
	return l.AddInbound(ctx, newIb)
}

func isTunnelInboundProto(p model.Protocol) bool {
	return p == model.Naive || p == model.Olcrtc || p == model.Qwdtt || p == model.Csqtt ||
		p == model.Masterdns || p == model.Aivpn || p == model.Openflux || p == model.Mieru ||
		p == model.TrustTunnel ||
		// LUCX-HOOK: FreeTurn is supervised as a sidecar, never sent to Xray.
		p == model.FreeTurn ||
		// END LUCX-HOOK
		p == model.Anytls || p == model.Tproxy || p == model.Cover || p == model.Gateway || p == model.Telemt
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

func (l *Local) AddUser(_ context.Context, ib *model.Inbound, userMap map[string]any) error {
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
	return l.withAPI(func(api *xray.XrayAPI) error {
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
				if err := api.AddUser(string(ib.Protocol), ib.Tag, user); err != nil {
					return err
				}
			}
			return nil
		}
		return api.AddUser(string(ib.Protocol), ib.Tag, userMap)
	})
}

func (l *Local) RemoveUser(_ context.Context, ib *model.Inbound, email string) error {
	if ib.Protocol == model.TUIC {
		if l.deps.RequestReconcile != nil {
			l.deps.RequestReconcile()
		}
		return nil
	}
	if ib.Protocol == model.MTProto || ib.Protocol == model.AmneziaWG {
		return nil
	}
	// LUCX-HOOK: AWG — peer removal is picked up by the next Reconcile tick.
	if ib.Protocol == model.AWG || kernelwg.IsKernel(ib) {
		return nil
	}
	// LUCX-HOOK: tunnel inbounds — no Xray users. Sidecar user sets converge
	// from the DB via TunnelJob.Reconcile (@every 10s); anytls additionally
	// rewrites + hot-reloads its users file (sessions of removed users are
	// closed by the overlay — lucx.342/366).
	if isTunnelInboundProto(ib.Protocol) {
		return nil
	}
	// END LUCX-HOOK
	return l.withAPI(func(api *xray.XrayAPI) error {
		if ib.Protocol == model.WireGuard {
			return api.RemoveWireguardUsers(ib.Tag, email)
		}
		return api.RemoveUser(ib.Tag, email)
	})
}

func (l *Local) AddClient(ctx context.Context, ib *model.Inbound, client model.Client) error {
	if !client.Enable {
		return nil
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
	return l.AddUser(ctx, ib, user)
}

func (l *Local) DeleteUser(ctx context.Context, ib *model.Inbound, email string) error {
	if email == "" {
		return nil
	}
	if err := l.RemoveUser(ctx, ib, email); err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil
		}
		return err
	}
	return nil
}

func (l *Local) DeleteClient(context.Context, string) error {
	return nil
}

func (l *Local) UpdateUser(ctx context.Context, ib *model.Inbound, oldEmail string, payload model.Client) error {
	if oldEmail != "" {
		if err := l.RemoveUser(ctx, ib, oldEmail); err != nil && !strings.Contains(err.Error(), "not found") {
			return err
		}
	}
	if !payload.Enable {
		return nil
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
	return l.AddUser(ctx, ib, user)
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

func (l *Local) ResetAllTraffics(_ context.Context) error {
	return nil
}

func (l *Local) ResetInboundTraffic(_ context.Context, _ *model.Inbound) error {
	return nil
}
