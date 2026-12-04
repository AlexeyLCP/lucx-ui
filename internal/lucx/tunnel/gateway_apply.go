// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"encoding/json"
	"net"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// PreviewRow is one inbound the wizard may change.
type PreviewRow struct {
	InboundID   int      `json:"inboundId"`
	Remark      string   `json:"remark"`
	Protocol    string   `json:"protocol"`
	Class       string   `json:"class"`
	SNI         string   `json:"sni"`
	SNIs        []string `json:"snis,omitempty"`
	OldListen   string   `json:"oldListen"`
	NewListen   string   `json:"newListen"`
	OldPort     int      `json:"oldPort"`
	NewPort     int      `json:"newPort"`
	HostAddress string   `json:"hostAddress"`
	HostPort    int      `json:"hostPort"`
	StealDest   string   `json:"stealDest,omitempty"`
	NoProxy     bool     `json:"noProxy,omitempty"`
	Chan        string   `json:"chan,omitempty"` // l4chan listener name for unified mode (caddy class)
	Note        string   `json:"note,omitempty"`
	CanInside   bool     `json:"canInside,omitempty"`
	Path        string   `json:"path,omitempty"`
	SNILocked   bool     `json:"sniLocked,omitempty"`
}

// ownIPListen: listen is a specific IP that the gateway binds itself.
func ownIPListen(listen string, bindIPs []string) bool {
	ip := net.ParseIP(strings.TrimSpace(listen))
	if ip == nil || ip.IsUnspecified() {
		return false
	}
	for _, b := range bindIPs {
		if ip.Equal(net.ParseIP(strings.TrimSpace(b))) {
			return true
		}
	}
	return false
}

func publicListen(listen string) string {
	s := strings.TrimSpace(listen)
	if s == "" || s == "0.0.0.0" || s == "::" || s == "0.0.0.0/0" {
		return "0.0.0.0"
	}
	return s
}

func IsLoopbackListen(listen string) bool {
	s := strings.TrimSpace(listen)
	return s == "127.0.0.1" || s == "::1"
}

func parseStream(raw string) (network, security string) {
	var s struct {
		Network  string `json:"network"`
		Security string `json:"security"`
	}
	_ = json.Unmarshal([]byte(raw), &s)
	return strings.ToLower(strings.TrimSpace(s.Network)), strings.ToLower(strings.TrimSpace(s.Security))
}

func streamServerName(raw string) string {
	ns := streamServerNames(raw)
	if len(ns) == 0 {
		return ""
	}
	return ns[0]
}

func streamServerNames(raw string) []string {
	var s struct {
		RealitySettings struct {
			ServerNames []string `json:"serverNames"`
			Dest        string   `json:"dest"`
			Target      string   `json:"target"`
		} `json:"realitySettings"`
		TLSSettings struct {
			ServerName string `json:"serverName"`
		} `json:"tlsSettings"`
	}
	_ = json.Unmarshal([]byte(raw), &s)
	var out []string
	seen := map[string]bool{}
	add := func(n string) {
		n = sniMapKey(n)
		if n == "" || seen[n] {
			return
		}
		seen[n] = true
		out = append(out, n)
	}
	for _, n := range s.RealitySettings.ServerNames {
		add(n)
	}
	dest := s.RealitySettings.Dest
	if dest == "" {
		dest = s.RealitySettings.Target
	}
	add(destHost(dest))
	add(s.TLSSettings.ServerName)
	return out
}

func destHost(dest string) string {
	dest = strings.ToLower(strings.TrimSpace(dest))
	if dest == "" {
		return ""
	}
	if i := strings.LastIndex(dest, ":"); i > 0 {
		dest = dest[:i]
	}
	return dest
}

// Classified is what the SNI gateway needs to know about one inbound: route
// class, SNI, PROXY-v1 capability (NoProxy) and a note for the preview table.
type Classified struct {
	Class   string
	SNI     string
	NoProxy bool
	Note    string
}

// udpOnlyNetwork marks Xray stream transports that never see a TCP listener.
func udpOnlyNetwork(netw string) bool {
	switch netw {
	case "kcp", "mkcp", "quic":
		return true
	}
	return false
}

// InboundUsesTCP reports whether the inbound holds a TCP listener that would
// fight the gateway for :443. UDP-only and behindCover inbounds own none.
func InboundUsesTCP(ib *model.Inbound) bool {
	if ib == nil || SettingsBehindCover(ib.Protocol, ib.Settings) {
		return false
	}
	switch ib.Protocol {
	case model.WireGuard, model.AmneziaWG, model.AWG, model.Hysteria, model.TUIC,
		model.Olcrtc, model.Qwdtt, model.Csqtt, model.Masterdns, model.Protocol("tun"):
		return false
	}
	netw, _ := parseStream(ib.StreamSettings)
	return !udpOnlyNetwork(netw)
}

// ClassifyInbound classifies one inbound for the SNI gateway.
func ClassifyInbound(ib *model.Inbound) Classified {
	if ib == nil {
		return Classified{}
	}
	switch ib.Protocol {
	case model.Cover:
		cfg, _ := CoverConfigFromInbound(ib)
		return Classified{Class: ClassCaddy, SNI: cfg.Hostname}
	case model.Naive:
		cfg, ok := ConfigFromInbound(ib)
		if !ok {
			return Classified{}
		}
		if cfg.BehindCover {
			return Classified{Note: "fronted by its cover site"}
		}
		if cfg.UseRawConfig {
			return Classified{Note: "raw Caddyfile owns its listener"}
		}
		// naive-client has no separate SNI and times out behind the TCP mux
		// (HTTP/3 Alt-Svc, matching timeout). It stays on its own public port.
		return Classified{Note: "own port — refresh the subscription after Apply"}
	case model.Tproxy:
		cfg, ok := TproxyConfigFromInbound(ib)
		if !ok || cfg.BehindCover {
			return Classified{Note: "fronted by its cover site"}
		}
		return Classified{Class: ClassCaddy, SNI: cfg.Hostname}
	case model.Anytls:
		cfg, ok := AnytlsConfigFromInbound(ib)
		if !ok {
			return Classified{}
		}
		if AnytlsSupportsProxyProtocol() {
			return Classified{Class: ClassPassthrough, SNI: cfg.SNI}
		}
		return Classified{
			Class: ClassPassthrough, SNI: cfg.SNI, NoProxy: true,
			Note: "backend can't parse PROXY — client IP hidden",
		}
	case model.TrustTunnel:
		cfg, ok := TrustTunnelConfigFromInbound(ib)
		if !ok {
			return Classified{}
		}
		if TrustTunnelSupportsProxyProtocol() {
			return Classified{Class: ClassPassthrough, SNI: cfg.Hostname}
		}
		return Classified{
			Class: ClassPassthrough, SNI: cfg.Hostname, NoProxy: true,
			Note: "backend can't parse PROXY — client IP hidden",
		}
	case model.Openflux:
		return Classified{Note: "own TCP port — not an SNI backend"}
	case model.AWG, model.AmneziaWG, model.WireGuard, model.Hysteria, model.TUIC,
		model.Olcrtc, model.Qwdtt, model.Csqtt, model.Masterdns:
		return Classified{Note: "UDP — not behind the site"}
	case model.Gateway, model.Mieru, model.MTProto, model.Tunnel:
		return Classified{}
	}
	netw, sec := parseStream(ib.StreamSettings)
	if sec == "reality" || sec == "tls" {
		if udpOnlyNetwork(netw) {
			return Classified{Note: "UDP transport — SNI mux is TCP only"}
		}
		c := Classified{Class: ClassPassthrough, SNI: streamServerName(ib.StreamSettings)}
		if netw == "xhttp" || netw == "splithttp" || !XrayAcceptsProxyProtocol(ib.Protocol) {
			c.NoProxy = true
			c.Note = "backend can't parse PROXY — client IP hidden"
		}
		return c
	}
	if sec == "" {
		switch netw {
		case "ws", "xhttp", "splithttp", "grpc", "httpupgrade":
			return Classified{Note: "no TLS — SNI can't route it"}
		}
	}
	return Classified{}
}

// Classify returns passthrough, caddy, or empty (skip).
func Classify(ib *model.Inbound) (class, sni string) {
	c := ClassifyInbound(ib)
	return c.Class, c.SNI
}

func XrayAcceptsProxyProtocol(p model.Protocol) bool {
	switch p {
	case model.VLESS, model.VMESS, model.Trojan, model.Shadowsocks:
		return true
	default:
		return false
	}
}

// IsRealityStream reports a REALITY inbound stream.
func IsRealityStream(stream string) bool {
	_, sec := parseStream(stream)
	return sec == "reality"
}

// RealityDest reads realitySettings.target, falling back to the legacy alias
// dest (the panel form saves target only). Empty if the stream is not Reality.
func RealityDest(stream string) string {
	var m map[string]any
	if json.Unmarshal([]byte(stream), &m) != nil || m == nil {
		return ""
	}
	raw, _ := m["realitySettings"].(map[string]any)
	if raw == nil {
		return ""
	}
	if t, _ := raw["target"].(string); strings.TrimSpace(t) != "" {
		return strings.TrimSpace(t)
	}
	d, _ := raw["dest"].(string)
	return strings.TrimSpace(d)
}

// SetRealityDest writes dest+target in stream JSON. Empty dest is a no-op.
func SetRealityDest(stream, dest string) string {
	dest = strings.TrimSpace(dest)
	if dest == "" || strings.TrimSpace(stream) == "" {
		return stream
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(stream), &m); err != nil || m == nil {
		return stream
	}
	raw, _ := m["realitySettings"].(map[string]any)
	if raw == nil {
		raw = map[string]any{}
	}
	raw["dest"] = dest
	raw["target"] = dest
	m["realitySettings"] = raw
	out, err := json.Marshal(m)
	if err != nil {
		return stream
	}
	return string(out)
}

func clearSettingsListen(ib *model.Inbound) {
	if ib == nil || strings.TrimSpace(ib.Settings) == "" {
		return
	}
	var m map[string]any
	if json.Unmarshal([]byte(ib.Settings), &m) != nil || m == nil {
		return
	}
	if _, ok := m["listen"]; !ok {
		return
	}
	delete(m, "listen")
	out, err := json.Marshal(m)
	if err != nil {
		return
	}
	ib.Settings = string(out)
}

func setSettingsBool(ib *model.Inbound, key string, val bool) {
	var m map[string]any
	_ = json.Unmarshal([]byte(ib.Settings), &m)
	if m == nil {
		m = map[string]any{}
	}
	m[key] = val
	out, err := json.Marshal(m)
	if err != nil {
		return
	}
	ib.Settings = string(out)
}

// HideNaiveOnSite fronts naive on the masking site. cover=true uses Cover's
// existing behindCover path. Otherwise the WEB proxy site injects forward_proxy.
func HideNaiveOnSite(ib *model.Inbound, host string, cover bool) {
	if ib == nil {
		return
	}
	setSettingsKey(ib, "domain", host)
	setSettingsBool(ib, "hideOn443", true)
	setSettingsBool(ib, "behindCover", cover)
	setSettingsBool(ib, "enableH3", false)
}

func setSettingsKey(ib *model.Inbound, key, val string) {
	var m map[string]any
	_ = json.Unmarshal([]byte(ib.Settings), &m)
	if m == nil {
		m = map[string]any{}
	}
	m[key] = val
	out, err := json.Marshal(m)
	if err != nil {
		return
	}
	ib.Settings = string(out)
}

func setStreamServerName(stream, sni string, reality bool) string {
	raw := strings.TrimSpace(stream)
	if raw == "" {
		raw = "{}"
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return stream
	}
	if reality {
		rs, _ := m["realitySettings"].(map[string]any)
		if rs == nil {
			rs = map[string]any{}
		}
		rs["serverNames"] = []string{sni}
		m["realitySettings"] = rs
	} else {
		ts, _ := m["tlsSettings"].(map[string]any)
		if ts == nil {
			ts = map[string]any{}
		}
		ts["serverName"] = sni
		m["tlsSettings"] = ts
	}
	out, err := json.Marshal(m)
	if err != nil {
		return stream
	}
	return string(out)
}

// SetInboundSNI writes sni into the inbound's own settings (Cover/Naive/tproxy/AnyTLS)
// or stream (REALITY serverNames / TLS serverName). Empty sni is a no-op.
func SetInboundSNI(ib *model.Inbound, sni string) {
	sni = sniMapKey(sni)
	if ib == nil || sni == "" {
		return
	}
	switch ib.Protocol {
	case model.Cover, model.Tproxy, model.TrustTunnel:
		setSettingsKey(ib, "hostname", sni)
	case model.Naive:
		setSettingsKey(ib, "domain", sni)
	case model.Anytls:
		setSettingsKey(ib, "sni", sni)
	default:
		_, sec := parseStream(ib.StreamSettings)
		switch sec {
		case "reality":
			// serverNames and dest stay. The mux matches the SNI the client
			// already sends; rewriting them is what broke REALITY on Revert.
			return
		case "tls":
			ib.StreamSettings = setStreamServerName(ib.StreamSettings, sni, false)
		}
	}
}

// CanHideInside reports a stock client that can share the Cover hostname:
// WS, HTTPUpgrade, XHTTP, or SplitHTTP on VLESS/VMess/Trojan/Shadowsocks, or
// Naive. REALITY has no plain HTTP path. The returned path is the one already
// on the inbound.
func CanHideInside(ib *model.Inbound) (bool, string) {
	if ib == nil {
		return false, ""
	}
	if ib.Protocol == model.Naive {
		return true, ""
	}
	switch ib.Protocol {
	case model.VLESS, model.VMESS, model.Trojan, model.Shadowsocks:
	default:
		return false, ""
	}
	netw, sec := parseStream(ib.StreamSettings)
	if sec == "reality" || xrayPathSettingsKey(netw) == "" {
		return false, ""
	}
	return true, streamPath(ib.StreamSettings, netw)
}

func xrayPathSettingsKey(network string) string {
	switch strings.ToLower(strings.TrimSpace(network)) {
	case "ws":
		return "wsSettings"
	case "httpupgrade":
		return "httpupgradeSettings"
	case "xhttp":
		return "xhttpSettings"
	case "splithttp":
		return "splithttpSettings"
	default:
		return ""
	}
}

func streamPath(raw, network string) string {
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil || m == nil {
		return ""
	}
	key := xrayPathSettingsKey(network)
	if key == "" {
		return ""
	}
	ts, _ := m[key].(map[string]any)
	if ts == nil {
		return ""
	}
	p, _ := ts["path"].(string)
	return strings.TrimSpace(p)
}

// SetPlainPath points a WS/HTTPUpgrade/XHTTP/SplitHTTP inbound at path and
// drops TLS. Cover terminates the site certificate; the loopback hop is plain
// HTTP (or h2c for XHTTP/SplitHTTP).
func SetPlainPath(stream, path string) string {
	return SetPlainPathWithHost(stream, path, "")
}

// SetPlainPathWithHost is like SetPlainPath and also sets the transport host
// for XHTTP/SplitHTTP so Xray accepts the Cover hostname forwarded by Caddy.
func SetPlainPathWithHost(stream, path, host string) string {
	raw := strings.TrimSpace(stream)
	if raw == "" {
		raw = "{}"
	}
	var m map[string]any
	if json.Unmarshal([]byte(raw), &m) != nil || m == nil {
		return stream
	}
	netw, _ := m["network"].(string)
	key := xrayPathSettingsKey(netw)
	if key == "" {
		return stream
	}
	ts, _ := m[key].(map[string]any)
	if ts == nil {
		ts = map[string]any{}
	}
	ts["path"] = path
	if host = strings.TrimSpace(host); host != "" && (key == "xhttpSettings" || key == "splithttpSettings") {
		ts["host"] = host
	}
	m[key] = ts
	m["security"] = "none"
	delete(m, "tlsSettings")
	out, err := json.Marshal(m)
	if err != nil {
		return stream
	}
	return string(out)
}

// AppendCoverRoute adds one path → loopback hop to a Cover settings blob.
// Existing keys are kept. A duplicate path is left as-is.
func AppendCoverRoute(settings, path, dest string) (string, error) {
	if err := validateCoverRoute(CoverRoute{Path: path, Dest: dest}); err != nil {
		return settings, err
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(settings), &m); err != nil || m == nil {
		m = map[string]any{}
	}
	var routes []any
	if cur, ok := m["routes"].([]any); ok {
		routes = cur
	}
	for _, r := range routes {
		rm, _ := r.(map[string]any)
		if rm == nil {
			continue
		}
		if p, _ := rm["path"].(string); p == path {
			out, err := json.Marshal(m)
			if err != nil {
				return settings, err
			}
			return string(out), nil
		}
	}
	routes = append(routes, map[string]any{"path": path, "dest": dest})
	m["routes"] = routes
	out, err := json.Marshal(m)
	if err != nil {
		return settings, err
	}
	return string(out), nil
}

// MoveListen sets the envelope listen/port and clears settings.listen, which
// otherwise wins and leaves the inbound on its old address.
func MoveListen(ib *model.Inbound, listen string, port int) {
	if ib == nil {
		return
	}
	clearSettingsListen(ib)
	ib.Listen = listen
	ib.Port = port
}

// SNIClash returns the duplicated SNI of selected rows, if any.
func SNIClash(rows []PreviewRow, selected map[int]bool) string {
	return SNIClashAllow(rows, selected, "")
}

// SNIClashAllow is SNIClash with one exempted name (issue #171): the shared
// own-name of a REALITY+site pair is legal when the REALITY side steals from
// the site. Everything else still clashes.
func SNIClashAllow(rows []PreviewRow, selected map[int]bool, allow string) string {
	allowKey := sniMapKey(allow)
	seen := map[string]bool{}
	for _, r := range rows {
		if selected != nil && !selected[r.InboundID] {
			continue
		}
		if r.Class == ClassSkip {
			continue
		}
		k := sniMapKey(r.SNI)
		if k == "" {
			continue
		}
		if seen[k] && k != allowKey {
			return k
		}
		seen[k] = true
	}
	return ""
}

// SelfSniRealitySNI returns the shared SNI of a legal self-SNI masking pair
// (issue #171): exactly one selected SNI-locked (REALITY) row and exactly one
// selected site-front row carry the same name, and the REALITY side opts into
// stealing failed handshakes from the site (req.Steal, or its dest already
// points back at this server). Anything more ambiguous keeps the clash.
func SelfSniRealitySNI(rows []PreviewRow, selected map[int]bool, steal map[int]bool) string {
	picked := func(r PreviewRow) bool { return selected == nil || selected[r.InboundID] }
	siteKey := ""
	for _, r := range rows {
		if !picked(r) || r.Class != ClassCaddy {
			continue
		}
		if k := sniMapKey(r.SNI); k != "" {
			siteKey = k
			break
		}
	}
	if siteKey == "" {
		return ""
	}
	locked, fronts := 0, 0
	steals := false
	for _, r := range rows {
		if !picked(r) {
			continue
		}
		names := previewRouteNames(r)
		matches := false
		for _, n := range names {
			if sniMapKey(n) == siteKey {
				matches = true
				break
			}
		}
		if !matches {
			continue
		}
		if r.SNILocked {
			locked++
			if (steal != nil && steal[r.InboundID]) || r.StealDest != "" {
				steals = true
			}
		} else if r.Class == ClassCaddy {
			fronts++
		}
	}
	if locked != 1 || fronts != 1 || !steals {
		return ""
	}
	return siteKey
}

func xrayTransportSettingsKey(network string) string {
	switch strings.ToLower(strings.TrimSpace(network)) {
	case "ws":
		return "wsSettings"
	case "httpupgrade":
		return "httpupgradeSettings"
	case "tcp", "raw", "":
		return "tcpSettings"
	default:
		return ""
	}
}

// SetAcceptProxyProtocol toggles the transport flag Xray needs when the SNI mux
// sends PROXY protocol. Empty dest-like no-op if JSON is broken.
func SetAcceptProxyProtocol(stream string, on bool) string {
	raw := strings.TrimSpace(stream)
	if raw == "" {
		if !on {
			return stream
		}
		raw = "{}"
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m == nil {
		return stream
	}
	netw, _ := m["network"].(string)
	key := xrayTransportSettingsKey(netw)
	if key == "" {
		so, _ := m["sockopt"].(map[string]any)
		if on {
			if so == nil {
				so = map[string]any{}
			}
			so["acceptProxyProtocol"] = true
			m["sockopt"] = so
		} else if so != nil {
			delete(so, "acceptProxyProtocol")
			if len(so) == 0 {
				delete(m, "sockopt")
			} else {
				m["sockopt"] = so
			}
		}
	} else {
		tr, _ := m[key].(map[string]any)
		if tr == nil {
			tr = map[string]any{}
		}
		if on {
			tr["acceptProxyProtocol"] = true
		} else {
			delete(tr, "acceptProxyProtocol")
		}
		if len(tr) == 0 {
			delete(m, key)
		} else {
			m[key] = tr
		}
	}
	out, err := json.Marshal(m)
	if err != nil {
		return stream
	}
	return string(out)
}

func isSiteFront(protocol string) bool {
	return protocol == string(model.Cover) || protocol == string(model.Tproxy)
}

// siteFallbackRow is the decoy a browser probe should hit. Cover wins; WEB
// proxy is the same kind of site when Cover is not selected.
func siteFallbackRow(rows []PreviewRow, selected map[int]bool) (PreviewRow, bool) {
	var tproxy PreviewRow
	var haveTproxy bool
	for _, r := range rows {
		if !isSiteFront(r.Protocol) || r.NewPort <= 0 {
			continue
		}
		if selected != nil && !selected[r.InboundID] {
			continue
		}
		if r.Protocol == string(model.Cover) {
			return r, true
		}
		if !haveTproxy {
			tproxy = r
			haveTproxy = true
		}
	}
	return tproxy, haveTproxy
}

// ResolveGatewayPublicHost: request, then saved, then panel domain, then the
// Cover/site hostname. A REALITY decoy (serverNames / dest) is not a connect
// address — clients that dial it time out.
func ResolveGatewayPublicHost(req, saved, panel string, others []*model.Inbound) string {
	if h := normHost(req); h != "" {
		return h
	}
	site, decoys := siteAndDecoys(others)
	if h := normHost(saved); h != "" && !decoyHost(h, site, decoys) {
		return h
	}
	if h := normHost(panel); h != "" && !decoyHost(h, site, decoys) {
		return h
	}
	return site
}

func normHost(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// siteAndDecoys: Cover hostname, else the first site (naive/tproxy) SNI.
// Passthrough SNIs are decoys, not the public host.
func siteAndDecoys(others []*model.Inbound) (site string, decoys []string) {
	var other string
	for _, o := range others {
		if o == nil {
			continue
		}
		class, sni := Classify(o)
		sni = normHost(sni)
		if sni == "" {
			continue
		}
		if o.Protocol == model.Cover && site == "" {
			site = sni
		}
		if class == ClassCaddy && other == "" {
			other = sni
		}
		if class == ClassPassthrough {
			decoys = append(decoys, sni)
		}
	}
	if site == "" {
		site = other
	}
	return site, decoys
}

func decoyHost(saved, site string, decoys []string) bool {
	if site == "" || saved == site {
		return false
	}
	for _, d := range decoys {
		if d == saved {
			return true
		}
	}
	return false
}

// NaiveMove is a naive inbound that must listen publicly, off the gateway port.
type NaiveMove struct {
	ID     int
	Listen string
	Port   int
	HostID int
}

// Apply writes the public listen/port onto the inbound. Settings "listen"
// wins over the envelope, so it is cleared.
func (m NaiveMove) Apply(ib *model.Inbound) {
	MoveListen(ib, m.Listen, m.Port)
}

// PlanNaivePublic moves naive off the gateway port onto a free public port.
// Behind-cover and raw Caddyfile rows are left alone.
func PlanNaivePublic(gatewayPort int, others []*model.Inbound) []NaiveMove {
	if gatewayPort <= 0 {
		gatewayPort = gatewayDefaultPort
	}
	used := portsInUse(others, gatewayPort)
	var out []NaiveMove
	for _, ib := range others {
		if ib == nil || ib.Protocol != model.Naive || !ib.Enable || IsLoopbackListen(ib.Listen) {
			continue
		}
		if ib.Port != gatewayPort || !InboundUsesTCP(ib) {
			continue
		}
		cfg, ok := ConfigFromInbound(ib)
		if ok && (cfg.BehindCover || cfg.HideOn443 || cfg.UseRawConfig) {
			continue
		}
		port := nextFreePort(ClassCaddy, used)
		used[port] = true
		out = append(out, NaiveMove{ID: ib.Id, Listen: "", Port: port})
	}
	return out
}

// ReleaseMaskedNaive drops naive from an applied gateway snapshot and routes
// so a previous Apply that hid it on loopback is undone. The returned moves
// are the public listen/port to write. Other snapshot rows stay.
func ReleaseMaskedNaive(cfg GatewayConfig, others []*model.Inbound, gatewayPort int) (GatewayConfig, []NaiveMove, bool) {
	if gatewayPort <= 0 {
		gatewayPort = gatewayDefaultPort
	}
	if len(cfg.Snapshot) == 0 {
		return cfg, nil, false
	}
	byID := map[int]*model.Inbound{}
	for _, o := range others {
		if o != nil {
			byID[o.Id] = o
		}
	}
	used := portsInUse(others, gatewayPort)
	var moves []NaiveMove
	var snap []GatewaySnapshotRow
	dropDest := map[string]bool{}
	dropChan := map[string]bool{}
	for _, sr := range cfg.Snapshot {
		ib := byID[sr.InboundID]
		if ib == nil || ib.Protocol != model.Naive {
			snap = append(snap, sr)
			continue
		}
		ncfg, ok := ConfigFromInbound(ib)
		if ok && (ncfg.BehindCover || ncfg.HideOn443 || ncfg.UseRawConfig) {
			snap = append(snap, sr)
			continue
		}
		listen, port := sr.Listen, sr.Port
		if port <= 0 || port == gatewayPort || IsLoopbackListen(listen) || (used[port] && port != ib.Port) {
			listen = ""
			port = nextFreePort(ClassCaddy, used)
		}
		if IsLoopbackListen(listen) {
			listen = ""
		}
		used[port] = true
		moves = append(moves, NaiveMove{ID: ib.Id, Listen: listen, Port: port, HostID: sr.HostID})
		if ib.Port > 0 {
			dropDest[gatewayLoopbackDest(ib.Port)] = true
		}
		dropChan[NaiveKey(ib.Id)] = true
	}
	if len(moves) == 0 {
		return cfg, nil, false
	}
	var routes []GatewayRoute
	for _, r := range cfg.Routes {
		if dropChan[r.Chan] || dropDest[strings.TrimSpace(r.Dest)] {
			continue
		}
		routes = append(routes, r)
	}
	cfg.Snapshot = snap
	cfg.Routes = routes
	return cfg, moves, true
}

func portsInUse(others []*model.Inbound, gatewayPort int) map[int]bool {
	used := map[int]bool{}
	if gatewayPort > 0 {
		used[gatewayPort] = true
	}
	for _, ib := range others {
		if ib != nil && ib.Port > 0 {
			used[ib.Port] = true
		}
	}
	return used
}

// BuildPreview lists inbounds the mask may move behind 443.
// bindIP set → keep port 443 on loopback (Cover first if it is on 443).
func BuildPreview(gatewayPort int, publicHost string, others []*model.Inbound, bindIPs ...string) []PreviewRow {
	if gatewayPort <= 0 {
		gatewayPort = gatewayDefaultPort
	}
	publicHost = strings.ToLower(strings.TrimSpace(publicHost))
	binds := CleanBinds(bindIPs)
	keep443 := len(binds) > 0
	used := map[int]bool{}
	if !keep443 {
		used[gatewayPort] = true
	}
	// LUCX-HOOK: a masked inbound moves to 127.0.0.1:<free port>, so ports
	// already held on loopback (or on every interface) by inbounds that stay
	// where they are must not be handed out again — e.g. a VLESS-WS behind a
	// Cover on 127.0.0.1:1443 would collide with the first passthrough slot.
	for _, ib := range others {
		if ib == nil || !ib.Enable || ib.Port <= 0 || ib.Protocol == model.Gateway {
			continue
		}
		if IsLoopbackListen(ib.Listen) || publicListen(ib.Listen) == "0.0.0.0" {
			used[ib.Port] = true
		}
	}
	// END LUCX-HOOK
	cover443 := false
	if keep443 {
		for _, ib := range others {
			if ib != nil && ib.Protocol == model.Cover && ib.Port == gatewayPort {
				cover443 = true
				break
			}
		}
	}
	slot443 := false
	naiveMove := map[int]NaiveMove{}
	for _, m := range PlanNaivePublic(gatewayPort, others) {
		naiveMove[m.ID] = m
	}
	var rows []PreviewRow
	for _, ib := range others {
		if ib == nil || ib.Protocol == model.Gateway {
			continue
		}
		cf := ClassifyInbound(ib)
		class, sni := cf.Class, cf.SNI
		if class == "" {
			if ib.Enable && ib.Port > 0 && !IsLoopbackListen(ib.Listen) {
				listen := publicListen(ib.Listen)
				note := cf.Note
				if note == "" {
					note = "no SNI, stays public"
				}
				newListen, newPort := listen, ib.Port
				if m, ok := naiveMove[ib.Id]; ok {
					newListen = "0.0.0.0"
					newPort = m.Port
					note = "own port — refresh the subscription after Apply"
				} else if ib.Port == gatewayPort && InboundUsesTCP(ib) {
					note = "TCP :443 conflicts with the gateway port"
				}
				row := PreviewRow{
					InboundID: ib.Id, Remark: ib.Remark, Protocol: string(ib.Protocol),
					Class: ClassSkip, OldListen: listen, NewListen: newListen,
					OldPort: ib.Port, NewPort: newPort, Note: note,
				}
				markInside(&row, ib)
				if row.CanInside && row.Protocol != string(model.Naive) {
					row.NewListen = "127.0.0.1"
					row.NewPort = nextFreePort(ClassPassthrough, used)
					used[row.NewPort] = true
				}
				rows = append(rows, row)
			}
			continue
		}
		if sni == "" {
			sni = publicHost
		}
		oldListen := publicListen(ib.Listen)
		oldPort := ib.Port
		newListen := "127.0.0.1"
		newPort := oldPort
		if oldPort == gatewayPort {
			// Passthrough must leave public :443. Keeping the port on
			// 127.0.0.1 still shows as :443 and fights a gateway with no bind IP.
			take := keep443 && !slot443 && class != ClassPassthrough
			if take && cover443 {
				take = ib.Protocol == model.Cover
			}
			if take {
				newPort = gatewayPort
				slot443 = true
			} else {
				newPort = nextFreePort(class, used)
			}
		}
		if oldPort <= 0 {
			newPort = nextFreePort(class, used)
		}
		used[newPort] = true
		hostAddr := publicHost
		if hostAddr == "" {
			hostAddr = sni
		}
		if class != ClassCaddy && ownIPListen(oldListen, binds) {
			// The gateway now holds this inbound's own IP:443, so the link
			// the client already has stays valid — keep its address.
			hostAddr = oldListen
		}
		row := PreviewRow{
			InboundID:   ib.Id,
			Remark:      ib.Remark,
			Protocol:    string(ib.Protocol),
			Class:       class,
			SNI:         sni,
			SNIs:        streamServerNames(ib.StreamSettings),
			OldListen:   oldListen,
			NewListen:   newListen,
			OldPort:     oldPort,
			NewPort:     newPort,
			HostAddress: hostAddr,
			HostPort:    gatewayDefaultPort,
			NoProxy:     cf.NoProxy,
			Note:        cf.Note,
		}
		if class == ClassCaddy {
			row.Chan = GatewayChanKey(ib)
			if row.Note == "" {
				row.Note = "served inside the gateway — real client IP kept"
			}
		}
		if class == ClassCaddy && cf.SNI == "" && publicHost == "" {
			row.Note = "needs Cover or publicHost"
		}
		markInside(&row, ib)
		rows = append(rows, row)
	}
	// Mark the loop only when the dest actually points back at this server —
	// a healthy external dest (microsoft.com) must stay. Second pass so the
	// cover row's port is known; the inbound stream comes back by ID since
	// rows carry no settings.
	var coverPort int
	for _, r := range rows {
		if r.Class == ClassCaddy {
			coverPort = r.NewPort
			break
		}
	}
	byID := make(map[int]*model.Inbound, len(others))
	for _, o := range others {
		if o != nil {
			byID[o.Id] = o
		}
	}
	for i := range rows {
		row := &rows[i]
		if !row.SNILocked || coverPort <= 0 {
			continue
		}
		ib := byID[row.InboundID]
		if ib == nil || !RealitySelfDest(ib.StreamSettings, publicHost, binds...) {
			continue
		}
		row.StealDest = gatewayLoopbackDest(coverPort)
	}
	return rows
}

func markInside(row *PreviewRow, ib *model.Inbound) {
	if row == nil {
		return
	}
	_, sec := parseStream(ib.StreamSettings)
	row.SNILocked = sec == "reality"
	ok, path := CanHideInside(ib)
	row.CanInside = ok
	row.Path = path
}

// RealitySelfDest reports a REALITY dest that routes back into this very
// server: a loopback address, the gateway's own public host, the bind IP or
// the server's own IPv4. Xray dials dest on every incoming TLS conn — even a
// failed handshake — so a self-referencing dest turns each scanner probe into
// a Caddy→Xray→Caddy relay chain that multiplies sockets with no clients
// attached (tester lucx.275: 35k open sockets, zero clients).
func RealitySelfDest(stream, publicHost string, bindIPs ...string) bool {
	dest := RealityDest(stream)
	if dest == "" {
		return false
	}
	host := destHost(dest)
	if h, _, err := net.SplitHostPort(dest); err == nil {
		host = h
	}
	if host == "" {
		return false
	}
	host = strings.Trim(host, "[]")
	selves := []string{"127.0.0.1", "::1", "localhost", publicHost}
	for _, b := range bindIPs {
		selves = append(selves, strings.ToLower(strings.TrimSpace(b)))
	}
	for _, self := range selves {
		if self != "" && host == self {
			return true
		}
	}
	ip := net.ParseIP(host)
	return ip != nil && !ip.IsLoopback() && ip.Equal(net.ParseIP(LocalIPv4()))
}

func nextFreePort(class string, used map[int]bool) int {
	base := gatewayPassthroughBase
	if class == ClassCaddy {
		base = gatewayCaddyBase
	}
	for p := base; p < base+200; p++ {
		if !used[p] {
			return p
		}
	}
	return base
}

func CoverFallback(rows []PreviewRow, selected map[int]bool) string {
	r, ok := siteFallbackRow(rows, selected)
	if !ok {
		return ""
	}
	return gatewayLoopbackDest(r.NewPort)
}

// GatewayChanKey is the l4chan listener name serving a masked caddy-class
// inbound inside the unified gateway Caddyfile — the sidecar key it replaces.
func GatewayChanKey(ib *model.Inbound) string {
	if ib == nil {
		return ""
	}
	switch ib.Protocol {
	case model.Naive:
		return NaiveKey(ib.Id)
	case model.Cover:
		return CoverKey(ib.Id)
	case model.Tproxy:
		return TproxyCaddyKey(ib.Id)
	}
	return ""
}

// CoverFallbackChan is CoverFallback's unified-mode twin: the chan name of the
// first selected cover site, used as the l4http fallback for unknown SNI.
func CoverFallbackChan(rows []PreviewRow, selected map[int]bool) string {
	r, ok := siteFallbackRow(rows, selected)
	if !ok {
		return ""
	}
	return r.Chan
}

func previewRouteNames(r PreviewRow) []string {
	if len(r.SNIs) > 0 {
		return r.SNIs
	}
	if r.SNI != "" {
		return []string{r.SNI}
	}
	return nil
}

func appendPreviewRoutes(out []GatewayRoute, seen map[string]bool, rows []PreviewRow, selected map[int]bool, pred func(PreviewRow) bool) []GatewayRoute {
	for _, r := range rows {
		if selected != nil && !selected[r.InboundID] {
			continue
		}
		if !pred(r) {
			continue
		}
		dest := gatewayLoopbackDest(r.NewPort)
		for _, sni := range previewRouteNames(r) {
			sni = sniMapKey(sni)
			if sni == "" || seen[sni] {
				continue
			}
			seen[sni] = true
			out = append(out, GatewayRoute{SNI: sni, Dest: dest, Chan: r.Chan, NoProxy: r.NoProxy})
		}
	}
	return out
}

// RoutesFromPreview builds the L4 routes. SNI-locked (REALITY) rows come
// before the site front so a shared own-name goes to Xray and the site keeps
// serving through the REALITY fallback dest (issue #171 self-SNI masking).
// Pass order is a no-op for layouts without that (previously refused) overlap.
func RoutesFromPreview(rows []PreviewRow, selected map[int]bool) []GatewayRoute {
	predicates := []func(PreviewRow) bool{
		func(r PreviewRow) bool { return r.SNILocked && r.Class != ClassCaddy },
		func(r PreviewRow) bool { return !r.SNILocked && r.Class == ClassCaddy },
		func(r PreviewRow) bool { return !r.SNILocked && r.Class != ClassCaddy },
		func(r PreviewRow) bool { return r.SNILocked && r.Class == ClassCaddy },
	}
	seen := map[string]bool{}
	out := []GatewayRoute{}
	for _, pred := range predicates {
		out = appendPreviewRoutes(out, seen, rows, selected, pred)
	}
	return out
}
