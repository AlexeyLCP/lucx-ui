// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

// AuthPair is one basic_auth credential pair for the forward_proxy block.
// The panel renders its service-level pair plus one pair per enabled panel
// client (per-client subscription links).
type AuthPair struct {
	User string
	Pass string
}

// ClientAuth deterministically derives a client's NaiveProxy credentials from
// the panel secret and the client email (HMAC-SHA256). Nothing is stored: the
// Caddyfile renderer and the subscription link builder re-derive the same
// pair, so disabling a client drops their basic_auth line on the next
// reconcile without a migration. The username is opaque (no email leakage in
// logs/URLs); the password is 162 bits of HMAC output.
func ClientAuth(secret []byte, email string) AuthPair {
	return ClientAuthSalted(secret, email, "")
}

// ClientAuthSalted is ClientAuth with an optional per-client rotation salt
// (#272): a non-empty salt folds into the HMAC identity, so an operator can
// rotate one client's credentials without touching any other client. An empty
// salt is byte-identical to the legacy derivation.
func ClientAuthSalted(secret []byte, email string, salt string) AuthPair {
	id := email
	if salt = strings.TrimSpace(salt); salt != "" {
		id = email + ":" + salt
	}
	userMac := hmac.New(sha256.New, secret)
	userMac.Write([]byte("lucx-naive-user:" + id))
	passMac := hmac.New(sha256.New, secret)
	passMac.Write([]byte("lucx-naive-pass:" + id))
	return AuthPair{
		User: "nx" + hex.EncodeToString(userMac.Sum(nil))[:10],
		Pass: base64.RawURLEncoding.EncodeToString(passMac.Sum(nil))[:27],
	}
}

// NaiveConfig is the operator-facing configuration of the NaiveProxy core. It
// is persisted as JSON by the web layer and rendered into a Caddyfile by
// RenderCaddyfile. Field semantics follow the upstream Caddy + forward_proxy
// documentation; the rendering rules encode the pitfalls collected by the
// elector1337/3x-ui-naive project (admin off, bare :port bind normalization,
// isolated ACME storage).
type NaiveConfig struct {
	Remark    string `json:"remark"`
	Enabled   bool   `json:"enabled"`
	Listen    string `json:"listen"`
	Port      int    `json:"port"`
	Domain    string `json:"domain"`
	UseAcme   bool   `json:"useAcme"`
	AcmeEmail string `json:"acmeEmail"`
	CertFile  string `json:"certFile"`
	KeyFile   string `json:"keyFile"`
	AuthUser  string `json:"authUser"`
	AuthPass  string `json:"authPass"`

	EnableH3        bool   `json:"enableH3"`
	ProbeResistance bool   `json:"probeResistance"`
	LogLevel        string `json:"logLevel"`
	ExtraArgs       string `json:"extraArgs"`

	// RouteThroughXray makes caddy dial destinations through a hidden
	// loopback SOCKS bridge the panel injects into Xray (tag
	// NaiveEgressTag). forward_proxy's native `upstream socks5://…`
	// directive does the dial — no patched binary required. Backend-
	// owned RouteXrayPort is allocated on first enable and kept stable
	// across saves; OutboundTag optionally force-routes the bridge.
	// Incompatible with raw Caddyfile mode (operator owns the file).
	RouteThroughXray bool   `json:"routeThroughXray"`
	RouteXrayPort    int    `json:"routeXrayPort"`
	OutboundTag      string `json:"outboundTag"`

	UseRawConfig bool   `json:"useRawConfig"`
	RawConfig    string `json:"rawConfig"`

	// BehindCover: this inbound does not bind. Cover Caddy on :80/:443
	// owns TLS and injects forward_proxy. Own caddy stays down.
	BehindCover bool `json:"behindCover"`
	// HideOn443: masking fronts this inbound on the selected site (Cover or
	// WEB proxy). Own port stays unused. Share link is domain:443.
	HideOn443 bool `json:"hideOn443"`

	MigratedToInbound bool `json:"migratedToInbound,omitempty"`
	MigratedInboundId int  `json:"migratedInboundId,omitempty"`
}

// NaiveEgressTag is the stable Xray inbound tag of the hidden SOCKS
// bridge a routed NaiveProxy core dials. Operators can match it in
// routing rules the same way they match an mtproto inbound tag.
const NaiveEgressTag = "lucx-tunnel-naive"

// DefaultNaiveConfig returns sensible defaults for a fresh NaiveProxy core.
func DefaultNaiveConfig() NaiveConfig {
	return NaiveConfig{
		Port:            443,
		EnableH3:        true,
		ProbeResistance: true,
		LogLevel:        "WARN",
	}
}

// Merge fills zero fields of c from the defaults so a partial JSON document
// stored by an older panel version never wipes a field it does not know.
func (c NaiveConfig) Merge() NaiveConfig {
	def := DefaultNaiveConfig()
	if c.Port == 0 {
		c.Port = def.Port
	}
	if c.LogLevel == "" {
		c.LogLevel = def.LogLevel
	}
	return c
}

// Validate checks the config for internal consistency. Raw mode only
// requires a non-empty Caddyfile — everything else is the operator's
// responsibility there (the panel cannot parse arbitrary Caddyfiles).
func (c NaiveConfig) Validate() error {
	if c.UseRawConfig {
		if strings.TrimSpace(c.RawConfig) == "" {
			return errors.New("naive: raw Caddyfile is empty")
		}
		if c.RouteThroughXray {
			return errors.New("naive: Route through Xray is unavailable in raw Caddyfile mode")
		}
		return nil
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("naive: port must be in 1..65535")
	}
	if strings.TrimSpace(c.AuthUser) == "" || strings.TrimSpace(c.AuthPass) == "" {
		return errors.New("naive: auth user and password are required")
	}
	if err := c.checkCaddyFields(); err != nil {
		return err
	}
	if c.UseAcme {
		if strings.TrimSpace(c.Domain) == "" {
			return errors.New("naive: Auto TLS requires a domain")
		}
		if c.Port != 443 {
			return errors.New("naive: Auto TLS (Let's Encrypt HTTP-01) requires port 443")
		}
	} else {
		if strings.TrimSpace(c.CertFile) == "" || strings.TrimSpace(c.KeyFile) == "" {
			return errors.New("naive: certificate and key file paths are required (or enable Auto TLS)")
		}
	}
	switch strings.ToUpper(strings.TrimSpace(c.LogLevel)) {
	case "", "DEBUG", "INFO", "WARN", "ERROR":
	default:
		return errors.New("naive: log level must be one of DEBUG | INFO | WARN | ERROR")
	}
	return nil
}

// caddyToken quotes a value for the Caddyfile lexer, escaping embedded
// backslashes, quotes and newlines so operator input cannot break out of the
// token or inject directives.
func (c NaiveConfig) checkCaddyFields() error {
	if err := rejectCaddyInject("domain", c.Domain); err != nil {
		return err
	}
	if err := rejectCaddyInject("listen", c.Listen); err != nil {
		return err
	}
	if err := rejectCaddyInject("acme email", c.AcmeEmail); err != nil {
		return err
	}
	if listen := strings.TrimSpace(c.Listen); listen != "" && listen != "0.0.0.0" && listen != "::" {
		if net.ParseIP(listen) == nil {
			return errors.New("naive: listen must be an IP address")
		}
	}
	return nil
}

func rejectCaddyInject(name, v string) error {
	if strings.ContainsAny(v, "\n\r{}, ") {
		return fmt.Errorf("naive: %s contains invalid characters", name)
	}
	return nil
}

// Only a line whose first token is exactly admin: "admin.example.com {" is a
// site address and "basic_auth admin pw" is a credential, not the endpoint.
var caddyAdminStmt = regexp.MustCompile(`(?im)^[ \t]*admin(?:[ \t][^\n]*)?$`)

// caddyGlobalBraceIndex locates the opening brace of an existing global options
// block, or -1. Caddy takes it only ahead of every site, comments excepted.
func caddyGlobalBraceIndex(s string) int {
	off := 0
	for _, line := range strings.SplitAfter(s, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			off += len(line)
			continue
		}
		if strings.HasPrefix(trimmed, "{") {
			return off + strings.Index(line, "{")
		}
		return -1
	}
	return -1
}

func forceCaddySafeGlobal(raw string) string {
	s := caddyAdminStmt.ReplaceAllString(raw, "")
	s = strings.TrimRight(s, "\n") + "\n"
	const inject = "\n\tadmin off\n\tgrace_period 1s\n\tskip_install_trust\n"
	if brace := caddyGlobalBraceIndex(s); brace >= 0 {
		return s[:brace+1] + inject + s[brace+1:]
	}
	return "{\n\tadmin off\n\tgrace_period 1s\n\tskip_install_trust\n}\n\n" + s
}

// HardenRawCaddyfile is what a raw config becomes before caddy sees it, so the
// editor's Validate button can check the text the server will actually run.
func HardenRawCaddyfile(raw string) string { return forceCaddySafeGlobal(raw) }

func caddyToken(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	return "\"" + s + "\""
}

// RenderCaddyfile produces the Caddyfile served to the caddy binary.
// extraAuth carries the per-client credential pairs (one basic_auth line
// each) rendered after the service-level pair; nil for raw mode and
// previews. accessLogPath, when non-empty, enables a JSON site access_log
// used by CollectNaiveTraffic for online/traffic (best-effort); empty for
// previews and raw mode.
//
// Rendering rules (hard-won upstream lessons):
//   - admin off: several cores/panels on one host must not fight over the
//     Caddy admin port :2019.
//   - a wildcard listen address renders as a bare ":port" site address —
//     Caddy treats an explicit "0.0.0.0:port" as a host matcher, not a bind;
//     a concrete listen IP becomes a "bind" directive instead.
//   - Auto TLS puts the domain in the site address (Caddy then manages the
//     certificate itself); manual TLS lists cert/key paths in the tls
//     directive and adds the domain as a second site address for SNI.
//   - the HTTP/2 padding protocol has NO Caddyfile subdirective in the naive
//     forward_proxy fork: the server engages it per connection whenever the
//     client sends a Padding header (the naive client always does). E2E
//     caught a rendered `padding` line failing `caddy adapt` (lucx.91).
func (c NaiveConfig) RenderCaddyfile(extraAuth []AuthPair, accessLogPath string) string {
	if c.UseRawConfig {
		return forceCaddySafeGlobal(c.RawConfig)
	}

	level := strings.ToUpper(strings.TrimSpace(c.LogLevel))
	if level == "" {
		level = "WARN"
	}

	var b strings.Builder
	b.WriteString("{\n")
	b.WriteString("\tadmin off\n")
	b.WriteString("\tgrace_period 1s\n")
	// Caddy tries to install its internal CA root into the system trust
	// store whenever a localhost/internal cert appears — pointless for a
	// headless sidecar and noisy in the log.
	b.WriteString("\tskip_install_trust\n")
	if !c.UseAcme {
		// Manual TLS: disable automatic HTTPS entirely, otherwise Caddy
		// starts the ACME challenge/redirect listener on :80 for the
		// hostname site address and dies on "bind: permission denied"
		// when the panel runs unprivileged (caught by E2E, lucx.91).
		// ACME mode keeps auto HTTPS — that is the mechanism Let's
		// Encrypt HTTP-01 uses.
		b.WriteString("\tauto_https off\n")
	}
	b.WriteString("\tlog {\n\t\tlevel " + level + "\n\t}\n")
	writeCaddyServers(&b, !c.EnableH3, IsLoopbackListen(c.Listen))
	b.WriteString("}\n\n")

	listen := strings.TrimSpace(c.Listen)
	wildcard := listen == "" || listen == "0.0.0.0" || listen == "::"
	bind := ""
	if !wildcard {
		bind = caddyToken(listen)
	}
	c.writeSite(&b, bind, extraAuth, accessLogPath)
	if c.UseAcme {
		writeHTTPRedirectSite(&b, "http://", bind)
	}
	return b.String()
}

// RenderSite emits only the site block for embedding into the unified
// gateway Caddyfile: `bind` is the l4chan listener name instead of a socket.
// Callers must resolve ACME to cert files first — the gateway owns :80/:443.
func (c NaiveConfig) RenderSite(chanName string, extraAuth []AuthPair, accessLogPath string) string {
	if c.UseRawConfig {
		return ""
	}
	var b strings.Builder
	c.writeSite(&b, "l4chan/"+chanName, extraAuth, accessLogPath)
	return b.String()
}

func (c NaiveConfig) writeSite(b *strings.Builder, bind string, extraAuth []AuthPair, accessLogPath string) {
	domain := strings.TrimSpace(c.Domain)

	var addrs []string
	if c.UseAcme {
		// The catch-all :port must come FIRST: Caddy turns a hostname-only
		// site address into an implicit host matcher, and a naive CONNECT
		// carries the target host (api.example.org:443) — the matcher
		// rejects it before forward_proxy runs and the tunnel dies with
		// "padding type: None" (klzgrad/naiveproxy#639, #276). The domain
		// second still drives automatic certificate management. Validation
		// pins UseAcme to port 443; the gateway resolves ACME to cert files
		// before RenderSite (gatewaySiteBlock), so this branch is only for
		// the standalone site.
		addrs = append(addrs, ":"+strconv.Itoa(c.Port))
		addrs = append(addrs, caddyToken(domain))
	} else {
		addrs = append(addrs, ":"+strconv.Itoa(c.Port))
		if domain != "" {
			// The domain address must carry the port too: a bare hostname
			// defaults to :443 (automatic HTTPS) and Caddy opens an extra
			// listener there — E2E caught ":443 bind permission denied" on
			// a non-root panel with port 18443 (lucx.91).
			if c.Port == 443 {
				addrs = append(addrs, caddyToken(domain))
			} else {
				addrs = append(addrs, caddyToken(net.JoinHostPort(domain, strconv.Itoa(c.Port))))
			}
		}
	}
	b.WriteString(strings.Join(addrs, ", ") + " {\n")
	if bind != "" {
		b.WriteString("\tbind " + bind + "\n")
	}
	if c.UseAcme {
		if email := strings.TrimSpace(c.AcmeEmail); email != "" {
			b.WriteString("\ttls " + caddyToken(email) + "\n")
		}
	} else {
		b.WriteString("\ttls " + caddyToken(strings.TrimSpace(c.CertFile)) + " " +
			caddyToken(strings.TrimSpace(c.KeyFile)) + "\n")
	}
	// JSON access log → CollectNaiveTraffic (online last-seen + best-effort
	// per-client bytes). Path is per-instance under dataDir so multi-inbound
	// hosts never share a log. Omitted for previews (empty path).
	if p := strings.TrimSpace(accessLogPath); p != "" {
		b.WriteString("\tlog {\n")
		b.WriteString("\t\toutput file " + caddyToken(p) + "\n")
		b.WriteString("\t\tformat json\n")
		b.WriteString("\t}\n")
	}
	b.WriteString("\troute {\n")
	c.appendForwardProxy(b, extraAuth, "\t\t")
	b.WriteString("\t}\n")
	b.WriteString("}\n")
}

// forwardProxyAuth returns the credential pairs emitted by the renderer.
func (c NaiveConfig) forwardProxyAuth(extra []AuthPair) []AuthPair {
	pairs := make([]AuthPair, 0, len(extra)+1)
	if u := strings.TrimSpace(c.AuthUser); u != "" {
		pairs = append(pairs, AuthPair{User: u, Pass: strings.TrimSpace(c.AuthPass)})
	}
	for _, pair := range extra {
		if strings.TrimSpace(pair.User) != "" {
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

func (c NaiveConfig) appendForwardProxy(b *strings.Builder, extra []AuthPair, indent string) {
	c.appendForwardProxyMatched(b, extra, indent, "")
}

func (c NaiveConfig) appendForwardProxyMatched(b *strings.Builder, extra []AuthPair, indent, matcher string) {
	b.WriteString(indent + "forward_proxy")
	if matcher != "" {
		b.WriteString(" " + matcher)
	}
	b.WriteString(" {\n")
	in := indent + "\t"
	for _, pair := range c.forwardProxyAuth(extra) {
		b.WriteString(in + "basic_auth " + caddyToken(pair.User) + " " + caddyToken(pair.Pass) + "\n")
	}
	b.WriteString(in + "hide_ip\n")
	b.WriteString(in + "hide_via\n")
	if c.ProbeResistance {
		b.WriteString(in + "probe_resistance\n")
	}
	if c.RouteThroughXray && c.RouteXrayPort > 0 {
		user, pass := SocksBridgeAuth()
		b.WriteString(in + "upstream socks5://" + url.UserPassword(user, pass).String() +
			"@127.0.0.1:" + strconv.Itoa(c.RouteXrayPort) + "\n")
	}
	b.WriteString(indent + "}\n")
}

// ClientURL renders the share link consumed by naive-compatible clients
// (NekoBox, husi, Exclave, awgm, v2rayN):
//
//	naive+https://USER:PASS@DOMAIN:PORT
//
// The port is always written, including 443 — awgm/v2rayN fail to import
// a naive+https URL without an explicit authority port. Empty domain or
// user yields "".
func (c NaiveConfig) ClientURL() string {
	domain := strings.TrimSpace(c.Domain)
	user := strings.TrimSpace(c.AuthUser)
	if domain == "" || user == "" {
		return ""
	}
	port := c.Port
	if port <= 0 {
		port = 443
	}
	host := net.JoinHostPort(domain, strconv.Itoa(port))
	u := url.URL{
		Scheme: "https",
		User:   url.UserPassword(user, strings.TrimSpace(c.AuthPass)),
		Host:   host,
	}
	return "naive+" + u.String()
}

var (
	socksBridgeOnce     sync.Once
	socksBridgeUser     = "lucx"
	socksBridgePass     string
	socksBridgeRandRead = rand.Read
)

// SocksBridgeAuth derives the loopback bridge credentials shared by the Caddy
// upstream and the hidden Xray socks inbound. A crypto/rand failure must fail
// closed, not ship the known "lucx-bridge" password (audit #272): both sides
// then see an empty secret, no account is registered on the inbound and every
// routed dial is rejected instead of authenticating with a public constant.
// The generated pair is stored in package vars: named returns assigned only
// inside Once.Do are empty on every later call, which rendered
// socks5://:@127.0.0.1 and an Xray inbound with password auth and no accounts.
func SocksBridgeAuth() (string, string) {
	socksBridgeOnce.Do(func() {
		user, pass := socksBridgeCreds(socksBridgeRandRead)
		if pass == "" {
			logger.Warning("tunnel: naive socks bridge: crypto/rand failed — routed egress stays closed until the panel restarts")
			socksBridgeUser = ""
			socksBridgePass = ""
			return
		}
		socksBridgeUser = user
		socksBridgePass = pass
	})
	return socksBridgeUser, socksBridgePass
}

func socksBridgeCreds(read func([]byte) (int, error)) (string, string) {
	var b [18]byte
	if _, err := read(b[:]); err != nil {
		return "", ""
	}
	return socksBridgeUser, base64.RawURLEncoding.EncodeToString(b[:])
}
