// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"fmt"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

// Instance is the desired runtime state of one tunnel core, built by the web
// layer from the stored operator config. The Manager converges the actual
// process state toward it on every Ensure call.
//
// Key selects the manager slot and on-disk paths. Empty Key falls back to
// string(Core) (legacy single-core layout for olcRTC/qWDTT and the global
// Naive tunnel). Naive inbounds use "naive-{id}" so N panel inbounds map to
// N supervised caddy processes with isolated ACME storage.
type Instance struct {
	Core    Name
	Key     string
	Enabled bool

	// ConfigText is the fully rendered config file content (Caddyfile for
	// NaiveProxy, YAML for olcRTC). Empty means the core is CLI-only
	// (qWDTT) and writeConfigFile is a no-op.
	ConfigText string

	// Args, when non-empty, are the full argv passed to the binary
	// (qWDTT CLI flags). Takes precedence over the core-specific switch
	// in start().
	Args []string

	// ExtraFiles carries companion config files (filename → content) written
	// next to the main config (TrustTunnel hosts/credentials/rules TOML).
	// Covered by Fingerprint like ConfigText.
	ExtraFiles map[string]string

	// FingerprintExtra carries opaque material (e.g. the TLS cert content
	// hash) into the Fingerprint without being written to disk — a renewed
	// certificate restarts the core even though file paths are unchanged.
	FingerprintExtra string

	// ExtraArgs are additional CLI arguments appended after the standard
	// ones (operator escape hatch, space-separated). Ignored when Args is set.
	ExtraArgs string

	// ProbePort is the local TCP port used by the listening/responding
	// health probes. Zero disables the probes (running status only).
	ProbePort int

	// RunUid launches the child under this uid (Linux only). The routed
	// anytls shares the lucx-mtproxy uid so the shared uid-REDIRECT egress
	// bridge (23990) can match its outbound TCP; zero keeps the panel user.
	// Routed instances also carry the cert/key as ExtraFiles copies so the
	// uid can read them where the panel-side originals are root-only.
	RunUid int

	// RouteThroughXray (qWDTT): policy-route kernel TUN ifaces into an Xray
	// TUN inbound instead of the binary's MASQUERADE. TunName / RouteTable /
	// RouteIfaces are set only when true; Fingerprint includes them so a
	// toggle restarts the process (NAT rebuild).
	RouteThroughXray bool
	TunName          string
	RouteTable       int
	RouteIfaces      []string

	// CloseWebPort (CSQTT): reject external :46002 while the panel is routed
	// through the site; loopback stays open for the reverse proxy.
	CloseWebPort bool
}

// ManageKey returns the manager map key for this instance.
func (inst Instance) ManageKey() string {
	if k := strings.TrimSpace(inst.Key); k != "" {
		return k
	}
	return string(inst.Core)
}

// Fingerprint identifies the instance's rendered config plus CLI shape. Any
// change to either forces a restart on the next Ensure.
func (inst Instance) Fingerprint() string {
	extra := ""
	if len(inst.ExtraFiles) > 0 {
		names := make([]string, 0, len(inst.ExtraFiles))
		for name := range inst.ExtraFiles {
			names = append(names, name)
		}
		sort.Strings(names)
		var b strings.Builder
		for _, name := range names {
			b.WriteString(name)
			b.WriteByte('=')
			b.WriteString(inst.ExtraFiles[name])
			b.WriteByte(';')
		}
		extra = b.String()
	}
	sum := sha256.Sum256([]byte(
		inst.ConfigText + "\x00" +
			inst.ExtraArgs + "\x00" +
			strings.Join(inst.Args, "\x00") + "\x00" +
			extra + "\x00" +
			inst.FingerprintExtra + "\x00" +
			fmt.Sprintf("rtx=%v|tun=%s|tbl=%d|uid=%d", inst.RouteThroughXray, inst.TunName, inst.RouteTable, inst.RunUid),
	))
	return hex.EncodeToString(sum[:16])
}

// Status is the three-level health snapshot of one core, mirroring the
// elector1337/3x-ui-naive semantics: Running (process alive) -> Listening
// (TCP probe answered) -> Responding (TLS handshake completed). A process
// that is Running but not Responding is hung or misconfigured, which the UI
// renders as a distinct warning state.
type Status struct {
	Running    bool `json:"running"`
	Listening  bool `json:"listening"`
	Responding bool `json:"responding"`
}

// managed is one supervised key. opMu serialises the slow lifecycle operations
// (stop, config write, exec) of THIS key only, so a core that takes the full
// SIGTERM grace period to die cannot block status reads or the lifecycle of
// every other core the way a single manager-wide lock did.
type managed struct {
	opMu        sync.Mutex
	proc        *Proc
	fp          string
	routeCancel context.CancelFunc
	routeDone   chan struct{}
	routeCore   Name
	routeTable  int
	routeIfaces []string
	routeTun    string
}

func cancelManagedRoute(mc *managed) {
	if mc == nil {
		return
	}
	if mc.routeCancel != nil {
		mc.routeCancel()
		mc.routeCancel = nil
	}
	if mc.routeDone != nil {
		<-mc.routeDone
		mc.routeDone = nil
	}
}

func clearManagedRouting(key string, mc *managed) {
	cancelManagedRoute(mc)
	if mc != nil {
		switch {
		case mc.routeCore == Csqtt || key == CsqttKey:
			table := mc.routeTable
			if table <= 0 {
				table = csqttRouteTable
			}
			clearQwdttXrayRouting(table, []string{csqttIface})
			removeCsqttFirewall(mc.routeTun)
		case mc.routeCore == Mrtt || strings.HasPrefix(key, "mrtt-"):
			table := mc.routeTable
			if table <= 0 {
				table = mrttRouteTable
			}
			clearQwdttXrayRouting(table, []string{mrttIface})
			removeMrttFirewall(mc.routeTun)
		case mc.routeCore == Qwdtt || key == QwdttKey || strings.HasPrefix(key, "qwdtt-"):
			if mc.routeTable > 0 {
				clearQwdttXrayRouting(mc.routeTable, mc.routeIfaces)
			}
			clearQwdttRoutingForKey(key)
		default:
			clearQwdttRoutingForKey(key)
		}
		mc.routeCore = ""
		mc.routeTable = 0
		mc.routeIfaces = nil
		mc.routeTun = ""
		return
	}
	clearQwdttRoutingForKey(key)
}

// Manager owns the supervised tunnel-core processes keyed by ManageKey
// (legacy core name or "naive-{id}" for inbound instances).
//
// Locking: mu guards the maps and nothing else — every critical section under
// it is a map lookup or a field read, never process I/O. Per-key lifecycle
// work runs under managed.opMu, taken after mu has been released.
type Manager struct {
	mu       sync.Mutex
	sweepMu  sync.Mutex
	swept    bool
	sweepFn  func([]string) int
	keyLocks sync.Map
	// sweepEnabled is set only on the shared instance built by GetManager.
	// The orphan sweep SIGKILLs every process named like one of our cores,
	// which is right for the running panel and very wrong for `go test` on a
	// developer machine that happens to have a panel running next to it.
	sweepEnabled       bool
	cores              map[string]*managed
	naiveTraffic       map[string]*naiveLogCursor
	mieruTraffic       map[string]map[string]*mieruUserCursor
	trustTunnelTraffic map[string]*trustTunnelCursor
	anytlsTraffic      map[string]*anytlsCursor
	sidecarDelta       map[string]*deltaCursor
	mrttMemberDelta    map[string]map[string][2]int64
}

func (m *Manager) lockKey(key string) func() {
	value, _ := m.keyLocks.LoadOrStore(key, &sync.Mutex{})
	lock := value.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

func newManager() *Manager {
	return &Manager{
		cores:              make(map[string]*managed),
		mieruTraffic:       make(map[string]map[string]*mieruUserCursor),
		trustTunnelTraffic: make(map[string]*trustTunnelCursor),
		anytlsTraffic:      make(map[string]*anytlsCursor),
		sidecarDelta:       make(map[string]*deltaCursor),
		mrttMemberDelta:    make(map[string]map[string][2]int64),
	}
}

var (
	managerMu  sync.Mutex
	managerRef *Manager
)

// GetManager returns the shared manager instance.
func GetManager() *Manager {
	managerMu.Lock()
	defer managerMu.Unlock()
	if managerRef == nil {
		managerRef = newManager()
		managerRef.sweepEnabled = true
	}
	return managerRef
}

// slot returns the managed record for key, creating it on first use. Callers
// must hold m.mu.
func (m *Manager) slot(key string) *managed {
	mc, ok := m.cores[key]
	if !ok {
		// proc is created eagerly and never reassigned, so the read-only
		// accessors below can reach it under mu while a lifecycle operation
		// mutates the process under opMu, with no race on the pointer itself.
		mc = &managed{proc: NewProc(key)}
		m.cores[key] = mc
	}
	return mc
}

// acquire returns the managed record for key, holding m.mu only for the map
// lookup. The returned pointer stays valid after Remove deletes the key, so a
// lifecycle operation already in flight finishes against its own record.
func (m *Manager) acquire(key string) *managed {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.slot(key)
}

// sweepOrphans kills tunnel cores left running by a previous x-ui run, exactly
// once per process lifetime and before any of our own cores are started. The
// panel owns every one of these binaries, so anything alive at this point is a
// survivor of an ungraceful shutdown that is still holding an inbound port.
func (m *Manager) sweepOrphans() {
	m.mu.Lock()
	if m.swept || !m.sweepEnabled {
		m.mu.Unlock()
		return
	}
	m.mu.Unlock()

	// Serialize the startup sweep so concurrent Ensure() waits without
	// holding m.mu across /proc scanning.
	m.sweepMu.Lock()
	defer m.sweepMu.Unlock()

	m.mu.Lock()
	if m.swept || !m.sweepEnabled {
		m.mu.Unlock()
		return
	}
	sweepFn := m.sweepFn
	m.mu.Unlock()

	if sweepFn == nil {
		sweepFn = killStrayTunnelProcesses
	}
	cores := append(All(), ClientCores()...)
	paths := make([]string, 0, len(cores))
	for _, core := range cores {
		paths = append(paths, core.BinaryPath())
	}
	if n := sweepFn(paths); n > 0 {
		logger.Warningf("tunnel: terminated %d orphaned sidecar process(es) from a previous run", n)
	}

	m.mu.Lock()
	m.swept = true
	m.mu.Unlock()
}

// Ensure converges one core toward the desired instance: disabled -> stopped
// (config preserved); enabled with a changed fingerprint -> restarted;
// enabled but dead (crash or panel restart) -> started. It is the single
// entry point used by the reconcile job, the save flow and manual start.
func (m *Manager) Ensure(inst Instance) error {
	if !inst.Core.Valid() {
		return fmt.Errorf("tunnel: unknown core %q", inst.Core)
	}
	m.sweepOrphans()
	key := inst.ManageKey()
	unlock := m.lockKey(key)
	defer unlock()
	mc := m.acquire(key)
	mc.opMu.Lock()
	defer mc.opMu.Unlock()

	if !inst.Enabled {
		cancelManagedRoute(mc)
		var stopErr error
		if mc.proc != nil && mc.proc.IsRunning() {
			stopErr = mc.proc.Stop()
		}
		mc.fp = ""
		clearManagedRouting(key, mc)
		if stopErr != nil {
			return fmt.Errorf("tunnel: stop %s: %w", key, stopErr)
		}
		return nil
	}

	if err := writeConfigFile(inst); err != nil {
		return err
	}
	fp := inst.Fingerprint()
	if mc.proc != nil && mc.proc.IsRunning() {
		if fp == mc.fp {
			return nil
		}
		cancelManagedRoute(mc)
		if mc.fp != "" {
			logger.Infof("tunnel: %s config changed, restarting", key)
		}
		if err := mc.proc.Stop(); err != nil {
			logger.Warningf("tunnel: stop before restart of %s failed: %v", key, err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if err := m.start(inst, mc); err != nil {
		return err
	}
	mc.fp = fp
	// Route qWDTT/CSQTT via Xray TUN policy tables instead of binary MASQUERADE;
	// clear stale policy rules/tables when switching back to direct mode.
	cancelManagedRoute(mc)
	if inst.RouteThroughXray {
		if mc.routeTable > 0 && (mc.routeTable != inst.RouteTable || mc.routeTun != inst.TunName) {
			clearQwdttXrayRouting(mc.routeTable, mc.routeIfaces)
			if mc.routeCore == Csqtt && mc.routeTun != "" && mc.routeTun != inst.TunName {
				removeIptablesRules(csqttIfaceRules(mc.routeTun))
			}
			if mc.routeCore == Mrtt && mc.routeTun != "" && mc.routeTun != inst.TunName {
				removeIptablesRules(csqttIfaceRules(mc.routeTun))
			}
		}
		mc.routeCore = inst.Core
		mc.routeTable = inst.RouteTable
		mc.routeIfaces = append([]string(nil), inst.RouteIfaces...)
		mc.routeTun = inst.TunName
		rctx, rcancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		mc.routeCancel = rcancel
		mc.routeDone = done
		go func() {
			defer close(done)
			ensureQwdttXrayRoutingCtx(rctx, inst)
		}()
	} else if inst.Core == Qwdtt {
		clearManagedRouting(key, mc)
	} else if inst.Core == Csqtt {
		if mc.routeTun != "" {
			removeIptablesRules(csqttIfaceRules(mc.routeTun))
		}
		mc.routeCore = ""
		mc.routeTable = 0
		mc.routeIfaces = nil
		mc.routeTun = ""
		EnsureCsqttDirect(inst)
	} else if inst.Core == Mrtt {
		if mc.routeTun != "" {
			removeIptablesRules(csqttIfaceRules(mc.routeTun))
		}
		mc.routeCore = ""
		mc.routeTable = 0
		mc.routeIfaces = nil
		mc.routeTun = ""
		EnsureMrttDirect()
	}
	return nil
}

// EnsureQwdttRouting re-applies policy routes for a running routed qWDTT
// instance (reconcile cron + post-Xray-restart). No-op when not routed or
// process down.
func (m *Manager) EnsureQwdttRouting(inst Instance) {
	if !inst.RouteThroughXray || !inst.Enabled {
		return
	}
	if m.IsRunningKey(inst.ManageKey()) {
		ensureQwdttXrayRouting(inst)
	}
}

// Remove stops and forgets a managed key (inbound delete). For multi-instance
// inbound cores (trusttunnel-N, mieru-N, naive-N) companion config files and
// the data dir are removed so a re-created inbound does not leave orphans
// (tester bravn, lucx.122). CSQTT is a singleton key but its SQLite
// (main_device_id) must die with the inbound. Other legacy single-key cores
// keep files on disk.
func (m *Manager) Remove(key string) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}
	unlock := m.lockKey(key)
	defer unlock()
	m.mu.Lock()
	mc, ok := m.cores[key]
	delete(m.cores, key)
	delete(m.mrttMemberDelta, key)
	m.mu.Unlock()
	if ok {
		// The record is already out of the map, but a concurrent Ensure may
		// still hold it; opMu makes sure we stop the process after that
		// operation finished rather than in the middle of its exec.
		mc.opMu.Lock()
		cancelManagedRoute(mc)
		if mc.proc != nil && mc.proc.IsRunning() {
			if err := mc.proc.Stop(); err != nil {
				logger.Warningf("tunnel: remove stop %s: %v", key, err)
			}
		}
		mc.fp = ""
		removeManagedFiles(key)
		clearManagedRouting(key, mc)
		mc.opMu.Unlock()
		return
	}
	clearQwdttRoutingForKey(key)
}

// removeManagedFiles deletes on-disk configs/data for multi-instance keys.
// No-op for legacy single-core keys (naive / olcrtc / qwdtt without suffix).
// CSQTT is the exception: csqtt.db.main_device_id survives a delete otherwise.
func removeManagedFiles(key string) {
	if key == CsqttKey || key == MasterdnsKey || key == AivpnKey {
		name := Csqtt
		switch key {
		case MasterdnsKey:
			name = Masterdns
		case AivpnKey:
			name = Aivpn
		}
		p := dataDirFor(key, name)
		if err := os.RemoveAll(p); err != nil && !os.IsNotExist(err) {
			logger.Warningf("tunnel: remove %s: %v", p, err)
		}
		// Rendered server TOML/JSON + secret live in the work dir (not the data
		// dir); single-credential keys keep them until the inbound is gone.
		for _, extra := range workDirFilesForSingleInstanceKey(key) {
			if err := os.Remove(extra); err != nil && !os.IsNotExist(err) {
				logger.Warningf("tunnel: remove %s: %v", extra, err)
			}
		}
		return
	}
	if !isMultiInstanceKey(key) {
		return
	}
	var core Name
	switch {
	case strings.HasPrefix(key, "trusttunnel-"):
		core = TrustTunnel
	case strings.HasPrefix(key, "mieruout-"):
		core = MieruClient
	case strings.HasPrefix(key, "mieru-"):
		core = Mieru
	case strings.HasPrefix(key, "anytls-"):
		core = Anytls
	case strings.HasPrefix(key, "tproxycaddy-"):
		core = TproxyCaddy
	case strings.HasPrefix(key, "cover-"):
		core = Cover
	case strings.HasPrefix(key, "tproxy-"):
		core = Tproxy
	case strings.HasPrefix(key, "mtproxy-"):
		core = Mtproxy
	case strings.HasPrefix(key, "telemt-"):
		core = Telemt
	case strings.HasPrefix(key, "mtproto-zig-"):
		core = MtprotoZig
	case strings.HasPrefix(key, "naiveout-"):
		core = NaiveClient
	case strings.HasPrefix(key, "naive-"):
		core = Naive
	case strings.HasPrefix(key, "ttout-"):
		core = TrustTunnelClient
	case strings.HasPrefix(key, "olcrtc-"):
		core = Olcrtc
	case strings.HasPrefix(key, "openflux-"):
		core = Openflux
	case strings.HasPrefix(key, "gateway-"):
		core = Gateway
	case strings.HasPrefix(key, "wgo-"):
		core = Wgo
	case strings.HasPrefix(key, "wgosocks-"):
		core = Wgosocks
	default:
		return
	}
	paths := []string{configPathFor(key, core)}
	if core == Anytls {
		removeAnytlsAcct(key)
		paths = append(paths,
			filepath.Join(workDir(), key+"-cert.pem"),
			filepath.Join(workDir(), key+"-key.pem"),
		)
	}
	if core == TrustTunnel {
		paths = append(paths,
			filepath.Join(workDir(), trustTunnelHostsFileName(key)),
			filepath.Join(workDir(), key+"-credentials.toml"),
			filepath.Join(workDir(), key+"-rules.toml"),
		)
	}
	if core == Tproxy {
		paths = append(paths, filepath.Join(workDir(), key+"-profiles.json"))
	}
	if core == Mtproxy {
		paths = append(paths, filepath.Join(workDir(), key+"-secret"))
	}
	if core == Openflux {
		paths = append(paths, filepath.Join(workDir(), key+"-secret.txt"))
	}
	paths = append(paths, dataDirFor(key, core))
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil && !os.IsNotExist(err) {
			logger.Warningf("tunnel: remove %s: %v", p, err)
		}
	}
}

// workDirFilesForSingleInstanceKey returns rendered working files of the
// single-credential sidecars that live in the shared work dir.
func workDirFilesForSingleInstanceKey(key string) []string {
	if strings.HasPrefix(key, "masterdns") {
		return []string{
			filepath.Join(workDir(), key+".toml"),
			filepath.Join(workDir(), key+"-secret.txt"),
		}
	}
	if strings.HasPrefix(key, "aivpn") {
		return []string{filepath.Join(workDir(), key+".json")}
	}
	return nil
}

func isMultiInstanceKey(key string) bool {
	for _, p := range []string{
		"trusttunnel-", "mieru-", "naive-", "olcrtc-", "openflux-",
		"anytls-", "tproxycaddy-", "cover-", "tproxy-", "mtproxy-",
		"telemt-", "mtproto-zig-", "gateway-", "wgo-", "wgosocks-",
		"mrtt-",
		"naiveout-", "mieruout-", "ttout-",
	} {
		if strings.HasPrefix(key, p) && len(key) > len(p) {
			return true
		}
	}
	return false
}

// sweepOrphanConfigFiles removes on-disk multi-instance configs whose key is
// not in want (covers leftovers from older Removes that only stopped the proc).
func sweepOrphanConfigFiles(prefix string, want map[string]struct{}) {
	dir := workDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	seen := map[string]struct{}{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) {
			continue
		}
		key := orphanKeyFromFilename(prefix, name)
		if key == "" {
			continue
		}
		if _, ok := want[key]; ok {
			continue
		}
		if _, done := seen[key]; done {
			continue
		}
		seen[key] = struct{}{}
		removeManagedFiles(key)
	}
}

// orphanKeyFromFilename maps trusttunnel-3.toml / trusttunnel-3-hosts.toml →
// trusttunnel-3; mieru-5.json → mieru-5.
func orphanKeyFromFilename(prefix, name string) string {
	rest := strings.TrimPrefix(name, prefix)
	if rest == "" || rest == name {
		return ""
	}
	// "3.toml" / "3-hosts.toml" / "3-data" / "3.caddyfile"
	id := rest
	for _, sep := range []string{"-", "."} {
		if i := strings.Index(id, sep); i > 0 {
			id = id[:i]
			break
		}
	}
	if id == "" {
		return ""
	}
	for _, r := range id {
		if r < '0' || r > '9' {
			return ""
		}
	}
	return prefix + id
}

// Stop terminates the core process if it is running (legacy Name API).
func (m *Manager) Stop(core Name) error {
	return m.StopKey(string(core))
}

// StopKey terminates one managed key if running.
func (m *Manager) StopKey(key string) error {
	unlock := m.lockKey(key)
	defer unlock()
	mc := m.acquire(key)
	mc.opMu.Lock()
	defer mc.opMu.Unlock()
	mc.fp = ""
	if mc.proc == nil || !mc.proc.IsRunning() {
		return nil
	}
	return mc.proc.Stop()
}

// StopAll terminates every running core; wired into the panel shutdown.
// Cores are stopped concurrently: the panel shutdown path should not take
// (number of cores) x SIGTERM grace period before the process can exit.
func (m *Manager) StopAll() {
	m.mu.Lock()
	slots := make(map[string]*managed, len(m.cores))
	maps.Copy(slots, m.cores)
	m.mu.Unlock()

	var wg sync.WaitGroup
	for key, mc := range slots {
		wg.Add(1)
		go func(key string, mc *managed) {
			defer wg.Done()
			unlock := m.lockKey(key)
			defer unlock()
			m.mu.Lock()
			current := m.cores[key] == mc
			m.mu.Unlock()
			if !current {
				return
			}
			mc.opMu.Lock()
			defer mc.opMu.Unlock()
			if mc.proc != nil && mc.proc.IsRunning() {
				if err := mc.proc.Stop(); err != nil {
					logger.Warningf("tunnel: shutdown stop %s failed: %v", key, err)
				}
			}
			mc.fp = ""
		}(key, mc)
	}
	wg.Wait()
}

// IsRunning reports whether the core process is alive (legacy Name API).
func (m *Manager) IsRunning(core Name) bool {
	return m.IsRunningKey(string(core))
}

// IsRunningKey reports whether the managed key's process is alive.
func (m *Manager) IsRunningKey(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	mc, ok := m.cores[key]
	return ok && mc.proc != nil && mc.proc.IsRunning()
}

func (m *Manager) PidOf(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	mc, ok := m.cores[key]
	if !ok || mc.proc == nil {
		return 0
	}
	return mc.proc.Pid()
}

// AnyRunning reports whether any managed key carrying the prefix is alive
// (multi-instance cores on the Cores page: mieru-*, trusttunnel-*).
func (m *Manager) AnyRunning(prefix string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for key, mc := range m.cores {
		if strings.HasPrefix(key, prefix) && mc.proc != nil && mc.proc.IsRunning() {
			return true
		}
	}
	return false
}

// Logs returns up to max recent output lines of the core process.
func (m *Manager) Logs(core Name, max int) []string {
	return m.LogsKey(string(core), max)
}

// LogsPrefixed collects up to max recent lines of every managed key carrying
// the prefix, tagging each line with its key (multi-instance cores on the
// Cores page: mieru-*, trusttunnel-*).
func (m *Manager) LogsPrefixed(prefix string, max int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0)
	for key := range m.cores {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	var out []string
	for _, key := range keys {
		if mc := m.cores[key]; mc.proc != nil {
			for _, line := range mc.proc.Lines(max) {
				out = append(out, "["+key+"] "+line)
			}
		}
	}
	return out
}

// LastLogPrefixed returns the most recent line of any instance with the
// prefix (first in sorted key order that has output).
func (m *Manager) LastLogPrefixed(prefix string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0)
	for key := range m.cores {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		if mc := m.cores[key]; mc.proc != nil {
			if line := mc.proc.LastLine(); line != "" {
				return line
			}
		}
	}
	return ""
}

// StopPrefixed stops every running managed key with the prefix (binary
// deletion of a multi-instance core).
func (m *Manager) StopPrefixed(prefix string) {
	m.mu.Lock()
	var keys []string
	for key, mc := range m.cores {
		if strings.HasPrefix(key, prefix) && mc.proc != nil && mc.proc.IsRunning() {
			keys = append(keys, key)
		}
	}
	m.mu.Unlock()
	for _, key := range keys {
		if err := m.StopKey(key); err != nil {
			logger.Warningf("tunnel: stop %s: %v", key, err)
		}
	}
}

// LogsKey returns up to max recent output lines for a managed key.
func (m *Manager) LogsKey(key string, max int) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	mc, ok := m.cores[key]
	if !ok || mc.proc == nil {
		return nil
	}
	return mc.proc.Lines(max)
}

// LastLog returns the most recent output line of the core process.
func (m *Manager) LastLog(core Name) string {
	return m.LastLogKey(string(core))
}

// LastLogKey returns the most recent output line for a managed key.
func (m *Manager) LastLogKey(key string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	mc, ok := m.cores[key]
	if !ok || mc.proc == nil {
		return ""
	}
	return mc.proc.LastLine()
}

// StatusOf probes the core: process liveness first, then (when running and a
// probe port is known) the TCP listener and the TLS handshake.
func (m *Manager) StatusOf(inst Instance) Status {
	st := Status{Running: m.IsRunningKey(inst.ManageKey())}
	if !st.Running || inst.ProbePort <= 0 {
		return st
	}
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(inst.ProbePort))
	st.Listening = probeListening(addr)
	if st.Listening {
		st.Responding = probeResponding(addr)
	}
	return st
}

// ReconcileNaive drives every desired Naive inbound instance.
func (m *Manager) ReconcileNaive(want []Instance) {
	m.ReconcileWanted(Naive, "naive-", string(Naive), want)
}

// ReconcileOlcrtc drives every desired olcRTC inbound instance.
func (m *Manager) ReconcileOlcrtc(want []Instance) {
	m.ReconcileWanted(Olcrtc, "olcrtc-", string(Olcrtc), want)
}

func (m *Manager) ReconcileOpenflux(want []Instance) {
	m.ReconcileWanted(Openflux, "openflux-", string(Openflux), want)
}

// ReconcileMieru drives every desired mieru inbound instance.
func (m *Manager) ReconcileMieru(want []Instance) {
	m.ReconcileWanted(Mieru, "mieru-", string(Mieru), want)
}

// ReconcileTrustTunnel drives every desired TrustTunnel inbound instance.
func (m *Manager) ReconcileTrustTunnel(want []Instance) {
	m.ReconcileWanted(TrustTunnel, "trusttunnel-", string(TrustTunnel), want)
}

// ReconcileAnytls drives every desired AnyTls inbound instance.
func (m *Manager) ReconcileAnytls(want []Instance) {
	m.ReconcileWanted(Anytls, "anytls-", string(Anytls), want)
}

func (m *Manager) ReconcileTproxy(want []Instance) {
	m.ReconcileWanted(Tproxy, "tproxy-", string(Tproxy), want)
}

func (m *Manager) ReconcileMtproxy(want []Instance) {
	m.ReconcileWanted(Mtproxy, "mtproxy-", string(Mtproxy), want)
}

// ReconcileMtprotoZig drives every desired MTProto-Zig WEB backend instance
// (keys mtproto-zig-<id>). No legacy single-instance key exists for this core.
func (m *Manager) ReconcileMtprotoZig(want []Instance) {
	m.ReconcileWanted(MtprotoZig, "mtproto-zig-", "", want)
}

func (m *Manager) ReconcileTproxyCaddy(want []Instance) {
	m.ReconcileWanted(TproxyCaddy, "tproxycaddy-", string(TproxyCaddy), want)
}

func (m *Manager) ReconcileCover(want []Instance) {
	m.ReconcileWanted(Cover, "cover-", string(Cover), want)
}

func (m *Manager) ReconcileGateway(want []Instance) {
	m.ReconcileWanted(Gateway, "gateway-", string(Gateway), want)
}

// ReconcileWgo drives the WG-transport obfuscation processes of kernel
// WireGuard inbounds (keys wgo-<id>).
func (m *Manager) ReconcileWgo(want []Instance) {
	m.ReconcileWanted(Wgo, "wgo-", string(Wgo), want)
}

// ReconcileWgosocks drives every desired wgosocks SOCKS5-exit inbound.
func (m *Manager) ReconcileWgosocks(want []Instance) {
	m.ReconcileWanted(Wgosocks, "wgosocks-", string(Wgosocks), want)
}

// ReconcileWanted Ensures each wanted instance of core and Removes orphan
// keys that match prefix or legacyKey but are not in want.
func (m *Manager) ReconcileWanted(core Name, prefix, legacyKey string, want []Instance) {
	wantKeys := make(map[string]struct{}, len(want))
	for _, inst := range want {
		if inst.Core != core {
			continue
		}
		key := inst.ManageKey()
		wantKeys[key] = struct{}{}
		if err := m.Ensure(inst); err != nil {
			logger.Warningf("tunnel: reconcile %s: %v", key, err)
		}
	}
	m.mu.Lock()
	var orphans []string
	for key := range m.cores {
		if key != legacyKey && !strings.HasPrefix(key, prefix) {
			continue
		}
		if _, ok := wantKeys[key]; !ok {
			orphans = append(orphans, key)
		}
	}
	m.mu.Unlock()
	for _, key := range orphans {
		m.Remove(key)
	}
	// Disk orphan sweep: files left by pre-lucx.122 Removes (process gone,
	// configs still on disk). Only multi-instance prefixes.
	if prefix != "" {
		sweepOrphanConfigFiles(prefix, wantKeys)
	}
}

func probeListening(addr string) bool {
	dialer := &net.Dialer{Timeout: 300 * time.Millisecond}
	conn, err := dialer.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func probeResponding(addr string) bool {
	tlsDialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: time.Second},
		Config:    &tls.Config{InsecureSkipVerify: true}, // lgtm[go/disabled-certificate-check]
	}
	conn, err := tlsDialer.DialContext(context.Background(), "tcp", addr)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

func writeConfigFile(inst Instance) error {
	if strings.TrimSpace(inst.ConfigText) == "" && len(inst.ExtraFiles) == 0 {
		return nil
	}
	if err := os.MkdirAll(workDir(), 0o755); err != nil {
		return fmt.Errorf("tunnel: create config dir: %w", err)
	}
	if strings.TrimSpace(inst.ConfigText) != "" {
		path := configPathFor(inst.ManageKey(), inst.Core)
		if err := writeFileIfChanged(path, inst.ConfigText); err != nil {
			return fmt.Errorf("tunnel: write config: %w", err)
		}
	}
	for name, content := range inst.ExtraFiles {
		if err := writeFileIfChanged(filepath.Join(workDir(), name), content); err != nil {
			return fmt.Errorf("tunnel: write extra config %s: %w", name, err)
		}
	}
	return nil
}

func writeFileIfChanged(path, content string) error {
	if existing, err := os.ReadFile(path); err == nil && string(existing) == content {
		return nil
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// ensureExecutable adds the exec bits when the binary has none. chmod(2) on a
// file the caller does not own needs CAP_FOWNER, which the sandbox bounding
// set (install.sh drop-in) does not grant, and the release tarball unpacks
// sidecars owned by the CI runner uid. An executable binary needs no chmod,
// so a foreign-owned one must still start.
func ensureExecutable(bin string, info os.FileInfo, chmod func(string, os.FileMode) error) error {
	if info.Mode().Perm()&0o111 != 0 {
		return nil
	}
	return chmod(bin, 0o755)
}

func (m *Manager) start(inst Instance, mc *managed) error {
	bin := inst.Core.BinaryPath()
	info, err := os.Stat(bin)
	if err != nil || info.IsDir() {
		return fmt.Errorf("tunnel: %s binary not found at %s", inst.Core.DisplayName(), bin)
	}
	if runtime.GOOS != "windows" {
		if err := ensureExecutable(bin, info, os.Chmod); err != nil {
			return fmt.Errorf("tunnel: make %s executable: %w", bin, err)
		}
	}
	key := inst.ManageKey()
	if err := mkdirPrivate(dataDirFor(key, inst.Core)); err != nil {
		return fmt.Errorf("tunnel: create data dir: %w", err)
	}
	// Routed instance: chown its assets (extra files like the cert copies and
	// the data dir) to the bridge uid, then hand the uid to the process.
	// Chown failure = the sandbox lacks CAP_CHOWN (old unit): fall back to
	// running as root — egress stays direct until the unit is refreshed.
	if inst.RunUid > 0 {
		if err := ensureWorkDirTraversable(); err != nil {
			logger.Warningf("tunnel: %s: %s not reachable for the run-as uid: %v", key, workDir(), err)
		}
		paths := make([]string, 0, len(inst.ExtraFiles)+1)
		for name := range inst.ExtraFiles {
			paths = append(paths, filepath.Join(workDir(), name))
		}
		paths = append(paths, dataDirFor(key, inst.Core))
		gid, err := prepareRunAssets(paths, inst.RunUid)
		if err != nil {
			logger.Warningf("tunnel: %s routed egress: chown failed (%v), running as root with direct egress — refresh the unit/drop-in (CAP_CHOWN)", key, err)
			mc.proc.SetRunUid(0, 0)
		} else {
			mc.proc.SetRunUid(inst.RunUid, gid)
		}
	} else {
		// A previous routed lifecycle may have left credentials on the proc.
		mc.proc.SetRunUid(0, 0)
	}

	cfgPath := configPathFor(key, inst.Core)
	var args []string
	switch {
	case len(inst.Args) > 0:
		args = append(args, inst.Args...)
	case inst.Core == Naive:
		args = []string{"run", "--config", cfgPath, "--adapter", "caddyfile"}
		if extra := strings.TrimSpace(inst.ExtraArgs); extra != "" {
			more, err := extraArgsSafe(extra)
			if err != nil {
				return err
			}
			args = append(args, more...)
		}
	case inst.Core == Olcrtc:
		args = []string{cfgPath}
	case inst.Core == Mieru:
		args = []string{"run"}
	case inst.Core == NaiveClient:
		args = []string{cfgPath}
	case inst.Core == MieruClient:
		args = []string{"run"}
	case inst.Core == TrustTunnelClient:
		args = []string{"--config", cfgPath}
	case inst.Core == TrustTunnel:
		// trusttunnel_endpoint <vpn.toml> <hosts.toml>; companion files
		// (credentials/rules) are referenced from within vpn.toml.
		args = []string{cfgPath, filepath.Join(workDir(), trustTunnelHostsFileName(key))}
	case inst.Core == Wgo, inst.Core == Wgosocks:
		// wgobfs takes an INI config path (Phobos fork of wg-obfuscator).
		args = []string{"-c", cfgPath}
	case inst.Core == Telemt:
		args = []string{cfgPath}
	case inst.Core == MtprotoZig:
		args = []string{cfgPath}
	default:
		return fmt.Errorf("tunnel: no start args for core %q", inst.Core)
	}
	env := append(os.Environ(), "XDG_DATA_HOME="+absPath(dataDirFor(key, inst.Core)))
	env = fillEmptyHome(env, absPath(dataDirFor(key, inst.Core)))
	if inst.Core == Mieru {
		env = append(env,
			"MITA_CONFIG_JSON_FILE="+absPath(cfgPath),
			"MITA_UDS_PATH="+absPath(filepath.Join(dataDirFor(key, inst.Core), "mita.sock")),
			"MITA_INSECURE_UDS=1",
		)
	}
	if inst.Core == MieruClient {
		env = append(env, "MIERU_CONFIG_JSON_FILE="+absPath(cfgPath))
	}

	if err := mc.proc.Start(bin, args, env); err != nil {
		return fmt.Errorf("tunnel: start %s: %w", key, err)
	}
	return nil
}

func fillEmptyHome(env []string, home string) []string {
	home = strings.TrimSpace(home)
	if home == "" {
		return env
	}
	hasHome, hasXDG := false, false
	out := make([]string, 0, len(env)+2)
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if !ok {
			out = append(out, e)
			continue
		}
		switch k {
		case "HOME":
			if strings.TrimSpace(v) == "" {
				continue
			}
			hasHome = true
		case "XDG_CONFIG_HOME":
			if strings.TrimSpace(v) == "" {
				continue
			}
			hasXDG = true
		}
		out = append(out, e)
	}
	if !hasHome {
		out = append(out, "HOME="+home)
	}
	if !hasXDG && !hasHome {
		out = append(out, "XDG_CONFIG_HOME="+home)
	}
	return out
}

func extraArgsSafe(extra string) ([]string, error) {
	fields := strings.Fields(extra)
	blocked := map[string]struct{}{
		"-c": {}, "--config": {}, "--adapter": {},
	}
	for _, f := range fields {
		if strings.ContainsAny(f, "\n\r") {
			return nil, fmt.Errorf("tunnel: ExtraArgs contains invalid characters")
		}
		name, _, _ := strings.Cut(f, "=")
		if _, ok := blocked[name]; ok {
			return nil, fmt.Errorf("tunnel: ExtraArgs cannot override %s", name)
		}
	}
	return fields, nil
}
