// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	Tproxy      Name = "tproxy"
	Mtproxy     Name = "mtproxy"
	TproxyCaddy Name = "tproxycaddy"
)

const (
	tproxyDefaultPort       = 443
	tproxySocksRedirectPort = 23990
	tproxyTokenKeyBytes     = 32
)

func TproxySocksRedirectPort() int { return tproxySocksRedirectPort }

// TproxySitePrompt is the operator-facing generator prompt from
// telegramdesktop/tproxy-server PUBLIC_SITE.md. Copied to the clipboard so
// each install gets a unique site; LucX does not ship a shared stub.
const TproxySitePrompt = `Create a distinctive, self-contained static website with three to five HTML pages, shared external CSS, an SVG favicon, a custom 404 page, and no remote resources. Use plain HTML/CSS and optional same-origin external JavaScript. Do not use inline script, inline CSS, forms, analytics, service workers, frames, or a client-side router. Output only deployable files, with index.html at the root and ordinary .html files for clean extensionless links. Do not mention Telegram or a proxy.`

// TproxyConfig is one Telegram WEB proxy inbound (tproxy-server + official
// MTProxy + Caddy TLS reverse_proxy). Share link: t.me/webproxy?server=&secret=.
type TproxyConfig struct {
	Remark           string `json:"remark"`
	Enabled          bool   `json:"enabled"`
	Port             int    `json:"port"`
	Hostname         string `json:"hostname"`
	Secret           string `json:"secret"`
	SiteSource       string `json:"siteSource"` // zip | dir | upstream
	SiteDir          string `json:"siteDir"`
	SiteUpstream     string `json:"siteUpstream"`
	CarrierMode      string `json:"carrierMode"`
	CertFile         string `json:"certFile"`
	KeyFile          string `json:"keyFile"`
	RouteThroughXray bool   `json:"routeThroughXray"`
	RouteXrayPort    int    `json:"routeXrayPort"`
	OutboundTag      string `json:"outboundTag"`
	ExternalTLS      bool   `json:"externalTLS"`
	BehindCover      bool   `json:"behindCover"`
	Backend          string `json:"backend"` // legacy | mtproto-zig
}

func DefaultTproxyConfig() TproxyConfig {
	return TproxyConfig{Port: tproxyDefaultPort, SiteSource: "zip", CarrierMode: "https"}
}

func (c TproxyConfig) Merge() TproxyConfig {
	if c.Port <= 0 {
		c.Port = tproxyDefaultPort
	}
	if strings.TrimSpace(c.SiteSource) == "" {
		c.SiteSource = "zip"
	}
	if strings.TrimSpace(c.CarrierMode) == "" {
		c.CarrierMode = "https"
	}
	c.Hostname = strings.ToLower(strings.TrimSpace(c.Hostname))
	c.Secret = strings.ToLower(strings.TrimSpace(c.Secret))
	c.CarrierMode = strings.ToLower(strings.TrimSpace(c.CarrierMode))
	if c.Backend == "" {
		c.Backend = "legacy"
	}
	return c
}

func (c TproxyConfig) Validate() error {
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("tproxy: port must be in 1..65535")
	}
	if err := validateTproxyHostname(c.Hostname); err != nil {
		return err
	}
	if err := validateTproxySecret(c.Secret); err != nil {
		return err
	}
	switch c.CarrierMode {
	case "https", "https-lanes", "websocket", "websocket-lanes":
	default:
		return fmt.Errorf("tproxy: unknown carrier_mode %q", c.CarrierMode)
	}
	switch c.SiteSource {
	case "zip", "dir", "upstream":
	default:
		return fmt.Errorf("tproxy: siteSource must be zip, dir, or upstream")
	}
	if c.SiteSource == "upstream" {
		if err := validateTproxyUpstream(c.SiteUpstream); err != nil {
			return err
		}
	}
	return nil
}

func validateTproxyHostname(h string) error {
	h = strings.ToLower(strings.TrimSpace(h))
	if h == "" {
		return errors.New("tproxy: hostname is required")
	}
	if len(h) > 253 || strings.HasPrefix(h, ".") || strings.HasSuffix(h, ".") || strings.Contains(h, "..") {
		return errors.New("tproxy: hostname must be a bare lowercase DNS name")
	}
	for _, r := range h {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			continue
		}
		return errors.New("tproxy: hostname must be a bare lowercase DNS name")
	}
	return nil
}

func validateTproxySecret(secret string) error {
	secret = strings.ToLower(strings.TrimSpace(secret))
	if len(secret) != 32 {
		return errors.New("tproxy: secret must be 32 hex characters (16 bytes)")
	}
	for _, r := range secret {
		if r < '0' || (r > '9' && r < 'a') || r > 'f' {
			return errors.New("tproxy: secret must be 32 hex characters (16 bytes)")
		}
	}
	return nil
}

func validateTproxyUpstream(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "http" || u.Path != "" || u.RawQuery != "" {
		return errors.New("tproxy: siteUpstream must be http://127.0.0.1:port")
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil || port == "" {
		return errors.New("tproxy: siteUpstream must be http://127.0.0.1:port")
	}
	if host != "127.0.0.1" && host != "::1" {
		return errors.New("tproxy: siteUpstream must be loopback")
	}
	return nil
}

func (c TproxyConfig) EnsureSecret() (TproxyConfig, error) {
	if strings.TrimSpace(c.Secret) != "" {
		return c, nil
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return c, err
	}
	c.Secret = hex.EncodeToString(b[:])
	return c, nil
}

func (c TproxyConfig) ResolveCertPaths(panelCert, panelKey string) (cert, key string) {
	cert = strings.TrimSpace(c.CertFile)
	if cert == "" {
		cert = strings.TrimSpace(panelCert)
	}
	key = strings.TrimSpace(c.KeyFile)
	if key == "" {
		key = strings.TrimSpace(panelKey)
	}
	return cert, key
}

func (c TproxyConfig) ValidateCert(panelCert, panelKey string) error {
	cert, key := c.ResolveCertPaths(panelCert, panelKey)
	return validatePEMCert("tproxy", cert, key, strings.TrimSpace(c.Hostname))
}

func (c TproxyConfig) ClientLink() string {
	host := strings.TrimSpace(c.Hostname)
	secret := strings.TrimSpace(c.Secret)
	if host == "" || secret == "" {
		return ""
	}
	return "https://t.me/webproxy?server=" + url.QueryEscape(host) + "&secret=" + url.QueryEscape(secret)
}

func tproxyLoopback(id, offset int) int {
	return 24000 + id*4 + offset
}

func tproxyXrayComment() string { return "lucx-tproxy-xray" }

// mtproxyRedirectUIDOK rejects root: a NAT OUTPUT REDIRECT on uid 0
// hijacks every locally generated TCP (Xray, Caddy, the panel).
func mtproxyRedirectUIDOK(uid string) bool {
	return uid != "" && uid != "0"
}

func mtproxyXrayRedirectArgs(uid string, port int) []string {
	return []string{
		"-t", "nat", "-I", "OUTPUT",
		"-m", "owner", "--uid-owner", uid,
		"-p", "tcp", "!", "-d", "127.0.0.0/8",
		"-m", "comment", "--comment", tproxyXrayComment(),
		"-j", "REDIRECT", "--to-ports", strconv.Itoa(port),
	}
}

// mtproxyXrayRedirectArgs6 is the IPv6 half of the same bridge: without it the
// routed sidecar's v6 TCP dials bypassed Xray and exited straight from the
// ingress IP (tester report, anytls IPv6 leak).
func mtproxyXrayRedirectArgs6(uid string, port int) []string {
	return []string{
		"-t", "nat", "-I", "OUTPUT",
		"-m", "owner", "--uid-owner", uid,
		"-p", "tcp", "!", "-d", "::1/128",
		"-m", "comment", "--comment", tproxyXrayComment(),
		"-j", "REDIRECT", "--to-ports", strconv.Itoa(port),
	}
}

// tproxyUdpMark / tproxyUdpTable is the tunnel's own UDP TPROXY plumbing —
// distinct from the per-inbound AWG marks (0x40000000+N, tables 40000+N) and
// from the lucx.208-211 leftovers (29120/1800) that clearTproxyTunLeftovers
// still removes.
const (
	tproxyUdpMark  = "0x71c2"
	tproxyUdpTable = "1802"
)

// mtproxyTproxyUdpMarkArgs marks the sidecar's non-loopback UDP egress for the
// shared uid: the policy rule sends it back into PREROUTING, where it is
// TPROXYed into the hidden udp dokodeme-door. nat REDIRECT cannot carry UDP
// and the sidecar binaries have no SOCKS-UDP upstream (tester 26.11.2026: the
// relayed STUN/QUIC leaked the ingress IP), so this is the pass-through.
func mtproxyTproxyUdpMarkArgs(uid, notDst string) []string {
	return []string{
		"-t", "mangle", "-I", "OUTPUT", "1",
		"-p", "udp", "-m", "udp", "!", "-d", notDst,
		"-m", "owner", "--uid-owner", uid,
		"-m", "comment", "--comment", tproxyXrayComment(),
		"-j", "MARK", "--set-xmark", tproxyUdpMark + "/0xffffffff",
	}
}

// mtproxyTproxyPreroutingArgs TPROXYes the marked return path (locally marked
// packets re-enter PREROUTING off lo) into the hidden udp dokodeme; on-IP
// selects the family: 127.0.0.1 for iptables, ::1 for ip6tables.
// ponytail: one shared on-port (last Ensure wins) — two routed inbounds with
// different routeXrayPorts flap the udp target like the socks bridge; split
// per-owner listeners if that combination shows up in the field.
func mtproxyTproxyPreroutingArgs(onIp string, port int) []string {
	return []string{
		"-t", "mangle", "-I", "PREROUTING",
		"-i", "lo", "-p", "udp",
		"-m", "mark", "--mark", tproxyUdpMark + "/0xffffffff",
		"-m", "comment", "--comment", tproxyXrayComment(),
		"-j", "TPROXY", "--on-ip", onIp, "--on-port", strconv.Itoa(port),
		"--tproxy-mark", tproxyUdpMark + "/0xffffffff",
	}
}

// mtproxyKillSwitchArgs is the fail-closed filter OUTPUT for the shared
// routed-sidecar uid, both families: nat REDIRECT cannot catch TCP that
// escapes it and anything fresh and unmarked that is not loopback is dropped
// instead of leaking the ingress IP. UDP 53 is no longer accepted directly
// (lucx.370 half-measure): with the UDP TPROXY in place DNS rides the tunnel,
// and when the TPROXY plumbing is missing the udp drop still fails closed.
// Drops are scoped to NEW (+INVALID datagrams) so accepted inbound sessions
// keep flowing; marked (TPROXY-bound) udp bypasses the udp drop.
func mtproxyKillSwitchArgs(uid string) (v4, v6 [][]string) {
	dropTcpNew := func(notDst string) []string {
		return []string{
			"-t", "filter", "-I", "OUTPUT", "1",
			"-p", "tcp", "-m", "tcp",
			"!", "-d", notDst,
			"-m", "owner", "--uid-owner", uid,
			"-m", "conntrack", "--ctstate", "NEW",
			"-m", "comment", "--comment", tproxyXrayComment(),
			"-j", "DROP",
		}
	}
	dropUdp := func(notDst string) []string {
		return []string{
			"-t", "filter", "-I", "OUTPUT", "2",
			"-p", "udp", "-m", "udp",
			"!", "-d", notDst,
			"-m", "mark", "!", "--mark", tproxyUdpMark + "/0xffffffff",
			"-m", "owner", "--uid-owner", uid,
			"-m", "conntrack", "--ctstate", "NEW,INVALID",
			"-m", "comment", "--comment", tproxyXrayComment(),
			"-j", "DROP",
		}
	}
	return [][]string{dropTcpNew("127.0.0.0/8"), dropUdp("127.0.0.0/8")},
		[][]string{dropTcpNew("::1/128"), dropUdp("::1/128")}
}

func RenderTproxyCaddyfile(hostname string, port int, cert, key string, relayPort int, loopback bool, panel []CoverRoute) string {
	var b strings.Builder
	b.WriteString("{\n\tadmin off\n\tauto_https off\n\tgrace_period 1s\n")
	// h1+h2 only: the relay speaks HTTP/1 and the WEB proxy client uses
	// HTTPS-over-TCP, so QUIC buys nothing but a UDP listener on a public
	// port (scanner handshakes, 0-RTT timers). The loopback site and the
	// cover-hosted relay already pin h1/h2.
	writeCaddyServers(&b, true, loopback)
	b.WriteString("}\n")
	writeTproxySite(&b, hostname, port, cert, key, relayPort, loopbackBind(loopback), panel, nil, nil)
	return b.String()
}

// RenderTproxySite emits only the tproxy site block for the unified gateway
// Caddyfile — chanName is the l4chan listener it binds.
func RenderTproxySite(hostname string, port int, cert, key string, relayPort int, chanName string, panel []CoverRoute, naive *NaiveConfig, auth []AuthPair) string {
	var b strings.Builder
	writeTproxySite(&b, hostname, port, cert, key, relayPort, "l4chan/"+chanName, panel, naive, auth)
	return b.String()
}

func loopbackBind(loopback bool) string {
	if loopback {
		return "127.0.0.1"
	}
	return ""
}

func writeTproxySite(b *strings.Builder, hostname string, port int, cert, key string, relayPort int, bind string, panel []CoverRoute, naive *NaiveConfig, auth []AuthPair) {
	b.WriteString(hostname + ":" + strconv.Itoa(port))
	b.WriteString(" {\n")
	if bind != "" {
		b.WriteString("\tbind " + bind + "\n")
	}
	if strings.TrimSpace(cert) != "" && strings.TrimSpace(key) != "" {
		b.WriteString("\ttls ")
		b.WriteString(caddyToken(cert))
		b.WriteString(" ")
		b.WriteString(caddyToken(key))
		b.WriteString("\n")
	}
	writeSiteEncode(b, panel, "\t")
	writeSiteHeaders(b, "\t")
	writeHTTPPanelRoutes(b, panel, "\t")
	if naive != nil {
		b.WriteString("\troute {\n")
		naive.appendForwardProxy(b, auth, "\t\t")
		b.WriteString("\t}\n")
	}
	b.WriteString("\treverse_proxy 127.0.0.1:")
	b.WriteString(strconv.Itoa(relayPort))
	b.WriteString(" {\n")
	writeReverseProxyCamouflage(b, "\t\t")
	b.WriteString("\t\ttransport http {\n\t\t\tresponse_header_timeout 40s\n\t\t}\n\t}\n}\n")
}

func tproxyTokenKeyPath() string {
	return filepath.Join(workDir(), "token.key")
}

// ensureTproxyTokenKey writes a persistent 32-byte HMAC key once (tproxy-server
// f7a6acc4+ refuses to start without it). Existing bytes are never replaced.
func ensureTproxyTokenKey() (string, error) {
	path := tproxyTokenKeyPath()
	if err := os.MkdirAll(workDir(), 0o755); err != nil {
		return "", err
	}
	if _, err := os.Stat(path); err == nil {
		return keepTproxyTokenKey(path)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	var key [tproxyTokenKeyBytes]byte
	if _, err := rand.Read(key[:]); err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			return keepTproxyTokenKey(path)
		}
		return "", err
	}
	_, werr := f.Write(key[:])
	cerr := f.Close()
	if werr != nil {
		_ = os.Remove(path)
		return "", werr
	}
	if cerr != nil {
		return "", cerr
	}
	_ = os.Chmod(path, 0o600)
	return absPath(path), nil
}

func keepTproxyTokenKey(path string) (string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !st.Mode().IsRegular() || st.Size() != tproxyTokenKeyBytes {
		return "", fmt.Errorf("tproxy: token.key must be a regular file of %d bytes", tproxyTokenKeyBytes)
	}
	_ = os.Chmod(path, 0o600)
	return absPath(path), nil
}

func RenderTproxyConfigJSON(hostname, listen, admin, publicDir, publicUpstream, profilesFile, tokenKeyFile string) (string, error) {
	cfg := map[string]any{
		"public_hostname": hostname,
		"listen":          listen,
		"admin_listen":    admin,
		"public_dir":      publicDir,
		"public_upstream": publicUpstream,
		"profiles_file":   profilesFile,
		"token_key_file":  tokenKeyFile,
		"enable_pprof":    false,
		"limits": map[string]any{
			"max_header_bytes":              16384,
			"max_body_bytes":                2097152,
			"max_frame_payload":             1048576,
			"carrier_batch_bytes":           2097152,
			"max_streams_per_session":       128,
			"max_closed_stream_ids":         4096,
			"max_pending_per_session":       33554432,
			"max_pending_global":            536870912,
			"max_pending_items_per_session": 16384,
			"max_pending_items_global":      262144,
			"max_sessions_per_ip":           0,
			"max_sessions_global":           128,
			"max_streams_global":            4096,
			"max_backend_dials_in_flight":   256,
			"new_sessions_per_minute":       600,
			"new_sessions_burst":            128,
			"new_streams_per_minute":        6000,
			"new_streams_burst":             512,
			"max_bootstraps_per_ip":         0,
			"max_bootstraps_global":         512,
			"new_bootstraps_per_minute":     1200,
			"new_bootstraps_burst":          256,
			"max_profiles":                  32,
		},
		"timeouts": map[string]string{
			"backend_dial":       "5s",
			"long_poll":          "25s",
			"reconnect_grace":    "2m",
			"bootstrap_lifetime": "2m",
			"read_header":        "10s",
			"idle":               "75s",
			"shutdown":           "15s",
		},
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw) + "\n", nil
}

func RenderTproxyProfilesJSON(name, secret, backend, carrier string) (string, error) {
	doc := map[string]any{
		"profiles": []map[string]string{{
			"name":         name,
			"secret":       secret,
			"backend":      backend,
			"carrier_mode": carrier,
		}},
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return "", err
	}
	return string(raw) + "\n", nil
}
