// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package tunnel manages external tunnel-server sidecars that run next to the
// Xray core: protocols the panel serves through standalone upstream binaries
// rather than Xray itself. Cores:
//   - NaiveProxy — Caddy + klzgrad/forwardproxy (HTTP/2 padding)
//   - olcRTC — ghostlane-project/olcrtc, fork of openlibrecommunity/olcrtc (TCP-over-WebRTC via meet rooms)
//   - qWDTT — SpaceNeuroX wdtt-server (WireGuard over VK TURN)
//   - CSQTT — amurcanov/csqtt rust-server (TURN/RTP; not qWDTT)
//   - OpenFlux — p1neappleXpress/OpenFlux exit (l4 gVisor; GPL-3.0 external process)
//   - AIVPN — infosave2007/aivpn anti-DPI UDP VPN gateway (MIT; external process)
//
// Each core is one supervised process with a panel-rendered config file (or
// CLI args), an isolated data directory and a health probe (process alive;
// TCP/TLS when the core listens). Design references: elector1337/3x-ui-naive,
// Bebrik2283555/Ex3-ui (olcRTC / qWDTT panel integration).
package tunnel

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/config"
)

// Name identifies a managed tunnel core.
type Name string

// Naive is the NaiveProxy core: Caddy + klzgrad/forwardproxy serving an
// HTTP/2 (and optionally HTTP/3) CONNECT forward proxy whose traffic is
// padded to resemble ordinary browser HTTPS.
const Naive Name = "naive"

// Olcrtc is the olcRTC core: TCP-over-WebRTC tunnel riding a legal video-
// call room (Jitsi / Yandex Telemost / WB Stream) as camouflage. Binary
// from ghostlane-project/olcrtc (Apache-2.0; the maintained fork of the
// archived openlibrecommunity/olcrtc, which was WTFPL).
const Olcrtc Name = "olcrtc"

// Qwdtt is the qWDTT core: WireGuard tunnelled through VK Calls TURN
// relays (SpaceNeuroX/proxy-turn-vk-android server.go, GPL-3.0). Needs
// root / CAP_NET_ADMIN (creates TUN + MASQUERADE). Binary ships as an
// external process — not linked into the panel.
const Qwdtt Name = "qwdtt"

// Csqtt is the CSQTT core: TURN/RTP tunnel (amurcanov/csqtt rust-server,
// PolyForm NC). Not wire-compatible with qWDTT. Needs root (TUN csqtt1).
// Binary is an external process — not linked into the panel.
const Csqtt Name = "csqtt"

// Aivpn is the AIVPN core: infosave2007/aivpn aivpn-server (MIT) — an
// anti-DPI UDP VPN gateway whose packets are masked as STUN / QUIC / ICE
// media flows. Multi-client, clients are managed through the core's
// management unix-socket HTTP API. Needs root (TUN + NAT, installed by the
// core itself). Binary is an external process — not linked into the panel.
const Aivpn Name = "aivpn"

// Masterdns is the MasterDNSVPN DNS-tunnel server (masterking32/MasterDnsVPN,
// MIT-family license). UDP authoritative-DNS sidecar: the tunnel domain's NS
// record delegates to the panel host, queries carry the encrypted egress. The
// decoded SOCKS egress goes through the Xray loopback bridge (routed) or out
// of the host directly. Binary name masterdns-os-arch.
const Masterdns Name = "masterdns"

// Openflux is the OpenFlux exit (p1neappleXpress/OpenFlux, GPL-3.0).
// External process, not linked. l4 only — no kernel RST drop. One active
// client per process. Binary name openflux-os-arch.
const Openflux Name = "openflux"

// Mieru is the mieru core: mita server (enfein/mieru, GPL-3.0) — a
// censorship-resistant SOCKS/HTTP proxy over a custom TCP/UDP protocol
// (XChaCha20-Poly1305, no TLS). Multi-user; per-panel-client credentials.
const Mieru Name = "mieru"

// TrustTunnel is the TrustTunnel core: trusttunnel_endpoint
// (TrustTunnel/TrustTunnel, Apache-2.0) — VPN protocol by AdGuard VPN,
// traffic indistinguishable from HTTPS (HTTP/1.1 + HTTP/2 + QUIC). Requires
// a trusted TLS certificate (panel ACME certs are reused); multi-client.
const TrustTunnel Name = "trusttunnel"

// Anytls is the AnyTLS core: anytls-server (anytls/anytls-go reference
// implementation) — TLS proxy that splits the outer TLS handshake to dodge
// TLS-in-TLS fingerprints. Single shared password per instance; clients are
// sing-box / mihomo / Shadowrocket / Stash / Loon.
const Anytls Name = "anytls"

// Tproxy is Telegram Desktop WEB proxy (tproxy-server + official MTProxy
// + Caddy TLS reverse_proxy). Share: https://t.me/webproxy?server=&secret=.
// Mtproxy / TproxyCaddy are the companion processes of one tproxy inbound.

// Wgo is the wgobfs engine serving WireGuard transport obfuscation presets
// on a kernel WireGuard inbound (mode=wireguard sections). Wgosocks is the
// same binary as a SOCKS5-exit inbound (mode=socks5, role=server). Engine:
// Ground-Zerro/Phobos src/phobos-obfuscator (GPL-3.0 external process,
// derived from ClusterM/wg-obfuscator) — the qWDTT/MTProxy precedent. Both
// cores share one binary (wgobfs-os-arch), the caddy-naive precedent.
const (
	Wgo        Name = "wgo"
	Wgosocks   Name = "wgosocks"
	Telemt     Name = "telemt"
	MtprotoZig Name = "mtprotozig"
)

// Client-mode cores (outbound sidecars). Distinct Name values so BinaryName
// never collides with inbound servers (caddy-naive / mita / trusttunnel_endpoint)
// and ReconcileWanted prefixes (naive- / mieru- / trusttunnel-) never sweep
// outbound keys (naiveout- / mieruout- / ttout-).
const (
	NaiveClient       Name = "naiveclient"
	MieruClient       Name = "mieruclient"
	TrustTunnelClient Name = "ttclient"
)

// Mrtt is the MRTT core: ttrroyy/MRTT mrtt-server (GPL-3.0) — TCP-over-
// WebRTC media tunnel riding VK Teams/MAX call relays, raw-IP datapath over
// one kernel TUN. Panel-managed instance mode (-instance -no-nat -no-web);
// per-client passwords ride the polled desired file. Needs root /
// CAP_NET_ADMIN (TUN; NAT/firewall stay panel-owned). One inbound per host.
const Mrtt Name = "mrtt"

// All returns the supported INBOUND core names in display order.
func All() []Name {
	return []Name{Naive, Olcrtc, Qwdtt, Csqtt, Mrtt, Masterdns, Aivpn, Mieru, TrustTunnel, Anytls, Tproxy, Mtproxy, Telemt, MtprotoZig, TproxyCaddy, Cover, Gateway, Openflux, Wgosocks}
}

// ClientCores returns outbound-client binary names (orphan sweep + Cores UI).
func ClientCores() []Name {
	return []Name{NaiveClient, MieruClient, TrustTunnelClient}
}

// Valid reports whether n is one of the supported core names.
func (n Name) Valid() bool {
	switch n {
	case Naive, Olcrtc, Qwdtt, Csqtt, Mrtt, Masterdns, Aivpn, Openflux, Mieru, TrustTunnel, Anytls, Tproxy, Mtproxy, Telemt, MtprotoZig, TproxyCaddy, Cover, Gateway, Wgo, Wgosocks, NaiveClient, MieruClient, TrustTunnelClient:
		return true
	}
	return false
}

// DisplayName returns the human-readable core name for UI and logs.
func (n Name) DisplayName() string {
	switch n {
	case Naive:
		return "NaiveProxy"
	case Olcrtc:
		return "olcRTC"
	case Qwdtt:
		return "qWDTT"
	case Csqtt:
		return "CSQTT"
	case Mrtt:
		return "MRTT"
	case Masterdns:
		return "MasterDnsVPN"
	case Aivpn:
		return "AIVPN"
	case Openflux:
		return "OpenFlux"
	case Mieru:
		return "mieru"
	case TrustTunnel:
		return "TrustTunnel"
	case Anytls:
		return "AnyTLS"
	case Tproxy:
		return "Telegram WEB proxy"
	case Mtproxy:
		return "MTProxy"
	case Telemt:
		return "Telemt (LucX)"
	case MtprotoZig:
		return "MTProto Zig WEB"
	case TproxyCaddy:
		return "Caddy (tproxy)"
	case Cover:
		return "Cover site"
	case Gateway:
		return "SNI gateway"
	case NaiveClient:
		return "NaiveProxy client"
	case MieruClient:
		return "mieru client"
	case TrustTunnelClient:
		return "TrustTunnel client"
	case Wgo:
		return "WG obfuscator"
	case Wgosocks:
		return "WG obfuscator SOCKS5"
	default:
		return string(n)
	}
}

// BinaryName returns the core binary filename for the current platform,
// following the xray/mtg naming scheme (name-os-arch). Release pipelines
// place the binary under that name in the bin folder.
func (n Name) BinaryName() string {
	var name string
	switch n {
	case Naive, TproxyCaddy, Cover:
		name = fmt.Sprintf("caddy-naive-%s-%s", runtime.GOOS, runtime.GOARCH)
	case Gateway:
		name = fmt.Sprintf("caddy-layer4-%s-%s", runtime.GOOS, runtime.GOARCH)
	case NaiveClient:
		name = fmt.Sprintf("naive-client-%s-%s", runtime.GOOS, runtime.GOARCH)
	case MieruClient:
		name = fmt.Sprintf("mieru-client-%s-%s", runtime.GOOS, runtime.GOARCH)
	case TrustTunnelClient:
		name = fmt.Sprintf("trusttunnel-client-%s-%s", runtime.GOOS, runtime.GOARCH)
	case Wgo, Wgosocks:
		// One wgobfs binary serves both cores (Phobos fork of wg-obfuscator).
		name = fmt.Sprintf("wgobfs-%s-%s", runtime.GOOS, runtime.GOARCH)
	case Telemt:
		name = fmt.Sprintf("telemt-%s-%s", runtime.GOOS, runtime.GOARCH)
	case MtprotoZig:
		name = fmt.Sprintf("mtproto-zig-%s-%s", runtime.GOOS, runtime.GOARCH)
	default:
		name = fmt.Sprintf("%s-%s-%s", string(n), runtime.GOOS, runtime.GOARCH)
	}
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}

// BinaryPath returns the expected location of the core binary, alongside the
// Xray binary.
func (n Name) BinaryPath() string {
	return filepath.Join(config.GetBinFolderPath(), n.BinaryName())
}

// tunnelDir is the per-package state directory (configs + data dirs). It is a
// variable so tests can redirect it into a temp dir.
var tunnelDir = func() string {
	return filepath.Join(config.GetBinFolderPath(), "tunnel")
}

// workDir returns the directory holding the rendered config files.
func workDir() string {
	return tunnelDir()
}

// mkdirPrivate creates a sidecar's private (0700) dir under workDir. The
// shared workDir is created first with 0755: MkdirAll would otherwise give a
// missing workDir the same 0700, and a sidecar running under another uid
// (routed AnyTLS, lucx-mtproxy) could no longer reach its files in it. Seen
// on fresh installs, where an AnyTLS data dir is the first thing created.
func mkdirPrivate(dir string) error {
	if err := os.MkdirAll(workDir(), 0o755); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o700)
}

// ensureWorkDirTraversable lets another uid enter workDir (execute bit for
// group and others, no listing) when an earlier build created it 0700.
func ensureWorkDirTraversable() error {
	st, err := os.Stat(workDir())
	if err != nil {
		return err
	}
	if m := st.Mode().Perm(); m&0o011 != 0o011 {
		return os.Chmod(workDir(), m|0o011)
	}
	return nil
}

// absWorkDir resolves workDir() against the process working directory. The
// default XUI_BIN_FOLDER is the relative "bin" (install.sh resolves it the
// same way), so LucX-managed dirs must be absolutized before any
// rejectLocalPath check such as RequireIndexHTML.
func absWorkDir() string {
	if abs, err := filepath.Abs(workDir()); err == nil {
		return abs
	}
	return workDir()
}

// configPath returns the rendered config file path of one core (legacy single-
// instance layout used by olcRTC / qWDTT and the pre-inbound global Naive).
func configPath(n Name) string {
	switch n {
	case Naive:
		return filepath.Join(workDir(), "naive.caddyfile")
	case Olcrtc:
		return filepath.Join(workDir(), "olcrtc.yaml")
	case Aivpn:
		return filepath.Join(workDir(), "aivpn.json")
	default:
		return filepath.Join(workDir(), string(n)+".conf")
	}
}

// trustTunnelHostsFileName is the companion hosts.toml filename of one
// TrustTunnel instance (ExtraFiles key; the endpoint takes it as argv[2]).
func trustTunnelHostsFileName(key string) string {
	return key + "-hosts.toml"
}

// configPathFor returns the config path for a managed instance. Multi-inbound
// Naive keys (naive-12) get their own Caddyfile so N inbounds never share one
// process config; legacy single-core keys keep the historical filename.
func configPathFor(key string, n Name) string {
	if key != "" && key != string(n) {
		switch n {
		case Naive, TproxyCaddy, Cover, Gateway:
			return filepath.Join(workDir(), key+".caddyfile")
		case Olcrtc:
			return filepath.Join(workDir(), key+".yaml")
		case Mieru, MieruClient, NaiveClient, Tproxy:
			return filepath.Join(workDir(), key+".json")
		case TrustTunnel, TrustTunnelClient:
			return filepath.Join(workDir(), key+".toml")
		default:
			return filepath.Join(workDir(), key+".conf")
		}
	}
	return configPath(n)
}

// dataDir returns the isolated state directory of one core. For NaiveProxy it
// is exported to the child as XDG_DATA_HOME so multiple panels/instances on
// one host never fight over the ACME certificate storage. For olcRTC it is
// written into the server YAML `data:` field.
func dataDir(n Name) string {
	return filepath.Join(workDir(), string(n)+"-data")
}

// dataDirFor returns the ACME/state dir for a managed instance. Multi-key
// Naive inbounds each get their own XDG_DATA_HOME so certificates never clash.
func dataDirFor(key string, n Name) string {
	if key != "" && key != string(n) {
		return filepath.Join(workDir(), key+"-data")
	}
	return dataDir(n)
}

// absPath resolves p to an absolute path. mita's gRPC client treats a
// relative MITA_UDS_PATH like "bin/tunnel/…/mita.sock" as host "bin"
// ("invalid (non-empty) authority: bin") and every `get users` scrape fails
// silently — per-client traffic stays at 0 forever (E2E lucx.117).
func absPath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" || filepath.IsAbs(p) {
		return p
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return abs
}

// DataDir is the exported form of dataDir for the web layer (YAML render).
func DataDir(n Name) string {
	return dataDir(n)
}

// AccessLogPath is the JSON access_log file for a Naive instance key
// (legacy "naive" or "naive-{id}"). RenderCaddyfile writes here; CollectNaiveTraffic
// tails it for online/traffic.
func AccessLogPath(key string) string {
	return filepath.Join(dataDirFor(key, Naive), "access.json")
}
