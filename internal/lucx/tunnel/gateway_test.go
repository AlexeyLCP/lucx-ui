// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestRenderGatewayCaddyfile_SNIAndDrop(t *testing.T) {
	got := RenderGatewayCaddyfile(443, []GatewayRoute{
		{SNI: "www.microsoft.com", Dest: "127.0.0.1:1443"},
		{SNI: "vpn.example.com", Dest: "127.0.0.1:8443"},
		{SNI: "www.microsoft.com", Dest: "127.0.0.1:9"},
	}, "", "")
	for _, need := range []string{
		"admin off",
		"layer4",
		":443",
		"matching_timeout 15s",
		"tls sni www.microsoft.com",
		"proxy 127.0.0.1:1443",
		"tls sni vpn.example.com",
		"proxy 127.0.0.1:8443",
		"proxy_protocol v1",
	} {
		if !strings.Contains(got, need) {
			t.Fatalf("missing %q:\n%s", need, got)
		}
	}
	if strings.Contains(got, "proxy 127.0.0.1:1\n") || strings.Contains(got, "proxy 127.0.0.1:1 {") {
		t.Fatalf("empty fallback dials a dead port and caddy logs every hit:\n%s", got)
	}
	if strings.Count(got, "tls sni www.microsoft.com") != 1 {
		t.Fatalf("duplicate SNI:\n%s", got)
	}
	got = RenderGatewayCaddyfile(443, []GatewayRoute{{SNI: "vpn.example.com", Dest: "127.0.0.1:8443"}}, "127.0.0.1:9", "")
	if !strings.Contains(got, "proxy 127.0.0.1:9") {
		t.Fatalf("real fallback must stay:\n%s", got)
	}
}

func TestClassify_RealityVsCoverVsUDP(t *testing.T) {
	reality := &model.Inbound{
		Protocol:       model.VLESS,
		StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"],"dest":"www.microsoft.com:443"}}`,
	}
	class, sni := Classify(reality)
	if class != ClassPassthrough || sni != "www.microsoft.com" {
		t.Fatalf("reality: %s %s", class, sni)
	}
	cover := &model.Inbound{
		Protocol: model.Cover,
		Settings: `{"hostname":"vpn.example.com"}`,
	}
	class, sni = Classify(cover)
	if class != ClassCaddy || sni != "vpn.example.com" {
		t.Fatalf("cover: %s %s", class, sni)
	}
	class, sni = Classify(&model.Inbound{Protocol: model.Anytls, Settings: `{"sni":"vpn.example.com"}`})
	if class != ClassPassthrough || sni != "vpn.example.com" {
		t.Fatalf("anytls: %s %s", class, sni)
	}
	class, sni = Classify(&model.Inbound{Protocol: model.TrustTunnel, Settings: `{"hostname":"tt.example.com","listen":"0.0.0.0:8443"}`})
	if class != ClassPassthrough || sni != "tt.example.com" {
		t.Fatalf("trusttunnel: %s %s", class, sni)
	}
	class, _ = Classify(&model.Inbound{Protocol: model.AWG})
	if class != "" {
		t.Fatalf("awg: %s", class)
	}
	ws := &model.Inbound{
		Protocol:       model.VLESS,
		StreamSettings: `{"network":"ws","security":"none"}`,
	}
	class, _ = Classify(ws)
	if class != "" {
		// A plaintext ws client never sends a TLS ClientHello — the SNI mux
		// can never route it; it must stay public, not die on loopback.
		t.Fatalf("ws+none must stay public: %s", class)
	}
}

func TestClassifyInbound_NoProxyAndSkip(t *testing.T) {
	// Backends that can't parse PROXY v1 must get a raw proxy route.
	for _, tc := range []struct {
		name    string
		ib      *model.Inbound
		class   string
		noProxy bool
	}{
		{"anytls", &model.Inbound{Protocol: model.Anytls, Settings: `{"sni":"a.ex.com"}`}, ClassPassthrough, true},
		{"trusttunnel", &model.Inbound{Protocol: model.TrustTunnel, Settings: `{"hostname":"t.ex.com"}`}, ClassPassthrough, true},
		{"xhttp+reality", &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"xhttp","security":"reality","realitySettings":{"serverNames":["x.ex.com"]}}`}, ClassPassthrough, true},
		{"tcp+reality", &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["x.ex.com"]}}`}, ClassPassthrough, false},
		{"grpc+reality", &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"grpc","security":"reality","realitySettings":{"serverNames":["x.ex.com"]}}`}, ClassPassthrough, false},
		{"kcp+tls", &model.Inbound{Protocol: model.VMESS, StreamSettings: `{"network":"kcp","security":"tls"}`}, "", false},
		{"naive", &model.Inbound{Protocol: model.Naive, Settings: `{"domain":"n.ex.com"}`}, "", false},
		{"naive behindCover", &model.Inbound{Protocol: model.Naive, Settings: `{"domain":"n.ex.com","behindCover":true}`}, "", false},
		{"naive raw", &model.Inbound{Protocol: model.Naive, Settings: `{"domain":"n.ex.com","useRawConfig":true}`}, "", false},
		{"tproxy behindCover", &model.Inbound{Protocol: model.Tproxy, Settings: `{"hostname":"p.ex.com","behindCover":true}`}, "", false},
	} {
		got := ClassifyInbound(tc.ib)
		if got.Class != tc.class || got.NoProxy != tc.noProxy {
			t.Fatalf("%s: class=%q noProxy=%v", tc.name, got.Class, got.NoProxy)
		}
	}
}

func TestPlanNaivePublic_Off443(t *testing.T) {
	naive := &model.Inbound{Id: 7, Protocol: model.Naive, Enable: true, Port: 443, Settings: `{"domain":"n.example.com"}`}
	got := PlanNaivePublic(443, []*model.Inbound{naive})
	if len(got) != 1 || got[0].Port == 443 || got[0].Listen != "" {
		t.Fatalf("%+v", got)
	}
	if PlanNaivePublic(443, []*model.Inbound{
		{Id: 8, Protocol: model.Naive, Enable: true, Port: 8443, Settings: `{"domain":"n.example.com"}`},
	}) != nil {
		t.Fatal("already off 443")
	}
}

func TestReleaseMaskedNaive(t *testing.T) {
	naive := &model.Inbound{
		Id: 7, Protocol: model.Naive, Enable: true, Listen: "127.0.0.1", Port: 54807,
		Settings: `{"domain":"n.example.com"}`,
	}
	cfg := GatewayConfig{
		Snapshot: []GatewaySnapshotRow{{InboundID: 7, Listen: "", Port: 8443, HostID: 3}},
		Routes: []GatewayRoute{
			{SNI: "n.example.com", Dest: "127.0.0.1:54807", Chan: "naive-7"},
			{SNI: "vpn.example.com", Dest: "127.0.0.1:1443"},
		},
	}
	next, moves, ok := ReleaseMaskedNaive(cfg, []*model.Inbound{naive}, 443)
	if !ok || len(moves) != 1 || moves[0].Port != 8443 || moves[0].Listen != "" {
		t.Fatalf("ok=%v moves=%+v", ok, moves)
	}
	if len(next.Snapshot) != 0 || len(next.Routes) != 1 || next.Routes[0].SNI != "vpn.example.com" {
		t.Fatalf("cfg=%+v", next)
	}
}

func TestBuildPreview_NaiveStaysPublic(t *testing.T) {
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 7, Protocol: model.Naive, Enable: true, Port: 443, Remark: "n", Settings: `{"domain":"n.example.com"}`},
	}, "203.0.113.5")
	if len(rows) != 1 || rows[0].Class != ClassSkip || rows[0].NewPort == 443 {
		t.Fatalf("%+v", rows)
	}
}

// TestBuildPreview_StealMarksSelfDest: a REALITY dest resolving back into
// this server (public host, bind IP, own IPv4, loopback) is marked for the
// steal — Xray dials dest on every failed handshake and a self-referencing
// dest recurses Caddy↔Xray (tester lucx.275: 35k sockets, zero clients).
func TestBuildPreview_StealMarksSelfDest(t *testing.T) {
	stream := func(dest string) string {
		return `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"],"dest":"` + dest + `"}}`
	}
	cover := &model.Inbound{Id: 2, Protocol: model.Cover, Port: 443, Enable: true, Settings: `{"hostname":"cov.example.com"}`}
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 1, Protocol: model.VLESS, Port: 443, Enable: true, StreamSettings: stream("node.example.com:443")},
		cover,
	}, "203.0.113.5")
	byID := map[int]PreviewRow{}
	for _, r := range rows {
		byID[r.InboundID] = r
	}
	if byID[1].StealDest == "" {
		t.Fatalf("public-host dest must be steal-marked: %+v", byID[1])
	}
	if byID[1].StealDest != "127.0.0.1:"+itoa(byID[2].NewPort) {
		t.Fatalf("steal dest must be the cover loopback: %+v", byID[1])
	}

	// Healthy external dest is never touched.
	rows = BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 1, Protocol: model.VLESS, Port: 443, Enable: true, StreamSettings: stream("www.microsoft.com:443")},
		cover,
	}, "203.0.113.5")
	if rows[0].StealDest != "" {
		t.Fatalf("healthy dest must stay: %+v", rows[0])
	}

	// Bind IP dest.
	rows = BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 1, Protocol: model.VLESS, Port: 443, Enable: true, StreamSettings: stream("203.0.113.5:443")},
		cover,
	}, "203.0.113.5")
	if rows[0].StealDest == "" {
		t.Fatalf("bind-IP dest must be steal-marked: %+v", rows[0])
	}

	// Loopback dest.
	rows = BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 1, Protocol: model.VLESS, Port: 443, Enable: true, StreamSettings: stream("127.0.0.1:443")},
		cover,
	}, "203.0.113.5")
	if rows[0].StealDest == "" {
		t.Fatalf("loopback dest must be steal-marked: %+v", rows[0])
	}

	// No cover → nothing to steal to.
	rows = BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 1, Protocol: model.VLESS, Port: 443, Enable: true, StreamSettings: stream("127.0.0.1:443")},
	}, "203.0.113.5")
	if rows[0].StealDest != "" {
		t.Fatalf("no cover, no steal: %+v", rows[0])
	}
}

func TestRealitySelfDest(t *testing.T) {
	cases := []struct {
		dest       string
		publicHost string
		bindIP     string
		want       bool
	}{
		{"node.example.com:443", "node.example.com", "203.0.113.5", true},
		{"203.0.113.5:443", "node.example.com", "203.0.113.5", true},
		{"127.0.0.1:443", "", "", true},
		{"[::1]:443", "", "", true},
		{"localhost:443", "", "", true},
		{"www.microsoft.com:443", "node.example.com", "203.0.113.5", false},
		{"some-other.site:443", "node.example.com", "203.0.113.5", false},
		{"", "", "", false},
	}
	// The panel's form saves "target" (Xray's current name); "dest" is the legacy alias.
	for _, field := range []string{"dest", "target"} {
		for _, tc := range cases {
			stream := `{"network":"tcp","security":"reality","realitySettings":{"` + field + `":"` + tc.dest + `"}}`
			if got := RealitySelfDest(stream, tc.publicHost, tc.bindIP); got != tc.want {
				t.Errorf("%s=%q host=%q bind=%q: got %v want %v", field, tc.dest, tc.publicHost, tc.bindIP, got, tc.want)
			}
		}
	}
	Local := LocalIPv4()
	if Local != "" {
		stream := `{"network":"tcp","security":"reality","realitySettings":{"dest":"` + Local + `:443"}}`
		if !RealitySelfDest(stream, "", "") {
			t.Fatalf("server's own IPv4 %s must be steal-marked", Local)
		}
	}
}

func itoa(i int) string {
	return strconv.Itoa(i)
}

func TestRenderGatewayCaddyfile_NoProxy(t *testing.T) {
	got := RenderGatewayCaddyfile(443, []GatewayRoute{
		{SNI: "raw.example.com", Dest: "127.0.0.1:1443", NoProxy: true},
		{SNI: "proxy.example.com", Dest: "127.0.0.1:1444"},
	}, "", "")
	if !strings.Contains(got, "proxy 127.0.0.1:1443\n") {
		t.Fatalf("NoProxy route must be a bare proxy line:\n%s", got)
	}
	if !strings.Contains(got, "proxy 127.0.0.1:1444 {\n\t\t\t\t\tproxy_protocol v1") {
		t.Fatalf("normal route must keep PROXY v1:\n%s", got)
	}
}

func TestInboundUsesTCP(t *testing.T) {
	if InboundUsesTCP(&model.Inbound{Protocol: model.Hysteria, Port: 443}) {
		t.Fatal("hysteria is UDP only")
	}
	if InboundUsesTCP(&model.Inbound{Protocol: model.Naive, Port: 443, Settings: `{"behindCover":true}`}) {
		t.Fatal("behindCover naive owns no listener")
	}
	if !InboundUsesTCP(&model.Inbound{Protocol: model.Mieru, Port: 443}) {
		t.Fatal("mieru holds TCP")
	}
	if !InboundUsesTCP(&model.Inbound{Protocol: model.VLESS, Port: 443, StreamSettings: `{"network":"tcp","security":"reality"}`}) {
		t.Fatal("vless tcp holds TCP")
	}
}

func TestSetNaiveCert(t *testing.T) {
	ib := &model.Inbound{Protocol: model.Naive, Settings: `{"domain":"n.ex.com","useAcme":true,"acmeEmail":"a@b.c"}`}
	SetNaiveCert(ib, "/c.pem", "/k.pem")
	if !strings.Contains(ib.Settings, `"useAcme":false`) ||
		!strings.Contains(ib.Settings, `"certFile":"/c.pem"`) ||
		!strings.Contains(ib.Settings, `"keyFile":"/k.pem"`) {
		t.Fatalf("%s", ib.Settings)
	}
}

func TestBuildPreview_MovesPublic443(t *testing.T) {
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{
			Id: 1, Protocol: model.VLESS, Port: 443, Remark: "R",
			StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"]}}`,
		},
		{Id: 2, Protocol: model.Cover, Port: 443, Settings: `{"hostname":"vpn.example.com"}`},
		{Id: 3, Protocol: model.AWG, Port: 443},
	}, "")
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	byID := map[int]PreviewRow{}
	for _, r := range rows {
		byID[r.InboundID] = r
	}
	r := byID[1]
	if r.NewListen != "127.0.0.1" || r.NewPort == 443 || r.Class != ClassPassthrough {
		t.Fatalf("reality row: %+v", r)
	}
	if r.HostAddress != "node.example.com" || r.HostPort != 443 {
		t.Fatalf("hosts: %+v", r)
	}
	if r.StealDest != "" || !r.SNILocked {
		t.Fatalf("reality must keep its dest and SNI, got %+v", r)
	}
	c := byID[2]
	if c.Class != ClassCaddy || c.NewPort == 443 {
		t.Fatalf("cover row: %+v", c)
	}
}

func TestBuildPreview_SkipPublicNonSNI(t *testing.T) {
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 3, Protocol: model.Hysteria, Enable: true, Port: 4443, Remark: "hy"},
		{Id: 4, Protocol: model.AWG, Enable: false, Port: 51820},
	}, "")
	if len(rows) != 1 || rows[0].Class != ClassSkip || rows[0].OldPort != 4443 {
		t.Fatalf("%+v", rows)
	}
}

func TestCoverFallback(t *testing.T) {
	rows := []PreviewRow{
		{InboundID: 1, Protocol: "vless", NewPort: 1443},
		{InboundID: 2, Protocol: "cover", NewPort: 8443},
	}
	if got := CoverFallback(rows, map[int]bool{2: true}); got != "127.0.0.1:8443" {
		t.Fatalf("%s", got)
	}
	if got := CoverFallback(rows, map[int]bool{1: true}); got != "" {
		t.Fatalf("no cover selected: %s", got)
	}
	web := []PreviewRow{{InboundID: 3, Protocol: "tproxy", NewPort: 8444, Chan: "tproxycaddy-3"}}
	if got := CoverFallback(web, map[int]bool{3: true}); got != "127.0.0.1:8444" {
		t.Fatalf("web proxy fallback: %s", got)
	}
	if got := CoverFallbackChan(web, map[int]bool{3: true}); got != "tproxycaddy-3" {
		t.Fatalf("web proxy chan: %s", got)
	}
}

func TestResolveGatewayPublicHost(t *testing.T) {
	cover := &model.Inbound{Protocol: model.Cover, Settings: `{"hostname":"vpn.example.com"}`}
	reality := &model.Inbound{
		Protocol:       model.VLESS,
		StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"],"dest":"www.microsoft.com:443"}}`,
	}
	if got := ResolveGatewayPublicHost(" Node.Example.com ", "saved.com", "", nil); got != "node.example.com" {
		t.Fatalf("req: %s", got)
	}
	if got := ResolveGatewayPublicHost("", "Saved.com", "", []*model.Inbound{cover}); got != "saved.com" {
		t.Fatalf("saved: %s", got)
	}
	if got := ResolveGatewayPublicHost("", "", "", []*model.Inbound{cover}); got != "vpn.example.com" {
		t.Fatalf("cover: %s", got)
	}
	if got := ResolveGatewayPublicHost("", "www.microsoft.com", "", []*model.Inbound{reality, cover}); got != "vpn.example.com" {
		t.Fatalf("decoy saved must not beat cover: %s", got)
	}
	if got := ResolveGatewayPublicHost("", "", "panel.example.com", []*model.Inbound{reality}); got != "panel.example.com" {
		t.Fatalf("panel domain over decoy: %s", got)
	}
	if got := ResolveGatewayPublicHost("", "", "", []*model.Inbound{reality}); got != "" {
		t.Fatalf("decoy alone is not a public host: %s", got)
	}
}

func TestSetRealityDest(t *testing.T) {
	in := `{"network":"tcp","security":"reality","realitySettings":{"dest":"www.microsoft.com:443"}}`
	got := SetRealityDest(in, "127.0.0.1:8443")
	if !strings.Contains(got, `"dest":"127.0.0.1:8443"`) || !strings.Contains(got, `"target":"127.0.0.1:8443"`) {
		t.Fatalf("%s", got)
	}
}

func TestSetAcceptProxyProtocol(t *testing.T) {
	in := `{"network":"tcp","security":"reality"}`
	got := SetAcceptProxyProtocol(in, true)
	if !strings.Contains(got, `"acceptProxyProtocol":true`) || !strings.Contains(got, `"tcpSettings"`) {
		t.Fatalf("%s", got)
	}
	off := SetAcceptProxyProtocol(got, false)
	if strings.Contains(off, "acceptProxyProtocol") {
		t.Fatalf("%s", off)
	}
	xh := SetAcceptProxyProtocol(`{"network":"xhttp","security":"reality","xhttpSettings":{"path":"/"}}`, true)
	if !strings.Contains(xh, `"sockopt"`) || !strings.Contains(xh, `"acceptProxyProtocol":true`) {
		t.Fatalf("xhttp: %s", xh)
	}
}

func TestRoutesFromPreview_Selected(t *testing.T) {
	rows := []PreviewRow{
		{InboundID: 1, SNI: "a.example.com", NewPort: 1443, NoProxy: true},
		{InboundID: 2, SNI: "b.example.com", NewPort: 8443},
	}
	got := RoutesFromPreview(rows, map[int]bool{1: true, 2: true})
	if len(got) != 2 || !got[0].NoProxy || got[1].NoProxy {
		t.Fatalf("%+v", got)
	}
}

func TestRoutesFromPreview_AllRealitySNIs(t *testing.T) {
	rows := []PreviewRow{{
		InboundID: 1, SNI: "www.microsoft.com",
		SNIs: []string{"www.microsoft.com", "microsoft.com"}, NewPort: 1443,
	}}
	got := RoutesFromPreview(rows, map[int]bool{1: true})
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
}

// Issue #171: one selected REALITY row + one selected site front sharing the
// operator's own name clash unless the REALITY side steals from the site;
// the route for that name then goes to Xray, not to the site front.
func TestSelfSniRealityPair(t *testing.T) {
	rows := []PreviewRow{
		{InboundID: 1, SNI: "node.example.com", SNILocked: true, NewPort: 1443},
		{InboundID: 2, Class: ClassCaddy, SNI: "node.example.com", NewPort: 8443},
	}
	sel := map[int]bool{1: true, 2: true}

	if got := SNIClash(rows, sel); got != "node.example.com" {
		t.Fatalf("no opt-in — must clash, got %q", got)
	}
	if got := SelfSniRealitySNI(rows, sel, nil); got != "" {
		t.Fatalf("no steal, no allowance: %q", got)
	}

	rows[0].StealDest = "127.0.0.1:8443"
	if got := SelfSniRealitySNI(rows, sel, nil); got != "node.example.com" {
		t.Fatalf("pre-marked steal (dest points back here) must allow the pair: %q", got)
	}
	if got := SNIClashAllow(rows, sel, SelfSniRealitySNI(rows, sel, nil)); got != "" {
		t.Fatalf("allowed pair must not clash: %q", got)
	}
	routes := RoutesFromPreview(rows, sel)
	if len(routes) != 1 || routes[0].Dest != gatewayLoopbackDest(1443) {
		t.Fatalf("REALITY row must win the shared SNI route: %+v", routes)
	}

	rows2 := append(append([]PreviewRow(nil), rows...), PreviewRow{InboundID: 3, SNI: "node.example.com", SNILocked: true, NewPort: 2443})
	if got := SelfSniRealitySNI(rows2, map[int]bool{1: true, 2: true, 3: true}, nil); got != "" {
		t.Fatalf("two REALITY rows on one name stay ambiguous: %q", got)
	}

	rows[0].StealDest = ""
	if got := SelfSniRealitySNI(rows, sel, map[int]bool{1: true}); got != "node.example.com" {
		t.Fatalf("explicit req.Steal must allow the pair: %q", got)
	}
}

func TestGatewayInstance_DisabledUntilSnapshot(t *testing.T) {
	ib := &model.Inbound{Id: 9, Protocol: model.Gateway, Enable: true, Port: 443, Settings: `{}`}
	inst, ok := GatewayInstanceFromInbound(ib, nil, nil, "", "")
	if !ok || inst.Enabled {
		t.Fatalf("ok=%v enabled=%v", ok, inst.Enabled)
	}
}

func TestRenderGatewayCaddyfile_BindIP(t *testing.T) {
	got := RenderGatewayCaddyfile(443, []GatewayRoute{{SNI: "vpn.example.com", Dest: "127.0.0.1:443"}}, "127.0.0.1:443", "203.0.113.5")
	if !strings.Contains(got, "203.0.113.5:443") {
		t.Fatalf("%s", got)
	}
}

func TestBuildPreview_BindIPKeepsCover443(t *testing.T) {
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{
			Id: 1, Protocol: model.VLESS, Port: 443,
			StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"]}}`,
		},
		{Id: 2, Protocol: model.Cover, Port: 443, Settings: `{"hostname":"vpn.example.com"}`},
	}, "203.0.113.5")
	byID := map[int]PreviewRow{}
	for _, r := range rows {
		byID[r.InboundID] = r
	}
	if byID[2].NewPort != 443 || byID[2].NewListen != "127.0.0.1" {
		t.Fatalf("cover should keep 443: %+v", byID[2])
	}
	if byID[1].NewPort == 443 {
		t.Fatalf("reality should leave 443: %+v", byID[1])
	}
}

func TestBuildPreview_BindIPKeepsSolo443(t *testing.T) {
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{
			Id: 1, Protocol: model.VLESS, Port: 443,
			StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"]}}`,
		},
	}, "203.0.113.5")
	if len(rows) != 1 || rows[0].NewPort == 443 || rows[0].NewListen != "127.0.0.1" {
		t.Fatalf("passthrough must leave public :443: %+v", rows)
	}
}

func TestSetInboundSNI(t *testing.T) {
	cover := &model.Inbound{Protocol: model.Cover, Settings: `{"hostname":"old.example.com"}`}
	SetInboundSNI(cover, "New.Example.com")
	if !strings.Contains(cover.Settings, `"hostname":"new.example.com"`) {
		t.Fatalf("%s", cover.Settings)
	}
	vless := &model.Inbound{
		Protocol:       model.VLESS,
		StreamSettings: `{"network":"tcp","security":"reality","realitySettings":{"serverNames":["www.microsoft.com"],"dest":"www.microsoft.com:443"}}`,
	}
	SetInboundSNI(vless, "vpn.example.com")
	if strings.Contains(vless.StreamSettings, "vpn.example.com") || !strings.Contains(vless.StreamSettings, "www.microsoft.com") {
		t.Fatalf("reality SNI must stay: %s", vless.StreamSettings)
	}
}

func TestSNIClash(t *testing.T) {
	rows := []PreviewRow{
		{InboundID: 1, Class: ClassPassthrough, SNI: "a.example.com"},
		{InboundID: 2, Class: ClassCaddy, SNI: "a.example.com"},
	}
	if got := SNIClash(rows, map[int]bool{1: true, 2: true}); got != "a.example.com" {
		t.Fatalf("%q", got)
	}
	if got := SNIClash(rows, map[int]bool{1: true}); got != "" {
		t.Fatalf("one selected: %q", got)
	}
}

func TestRoutesFromPreview_DestSNIToXray(t *testing.T) {
	rows := []PreviewRow{
		{InboundID: 1, Class: ClassPassthrough, SNI: "i.s-microsoft.com", SNIs: []string{"i.s-microsoft.com"}, NewPort: 1443},
		{InboundID: 2, Class: ClassCaddy, SNI: "vpn.example.com", NewPort: 443},
	}
	got := RoutesFromPreview(rows, map[int]bool{1: true, 2: true})
	by := map[string]string{}
	for _, r := range got {
		by[r.SNI] = r.Dest
	}
	if by["i.s-microsoft.com"] != "127.0.0.1:1443" || by["vpn.example.com"] != "127.0.0.1:443" {
		t.Fatalf("%+v", got)
	}
}

func TestRenderUnifiedGatewayCaddyfile(t *testing.T) {
	sites := []string{`:8443, "naive.example.com:8443" {
	bind l4chan/naive-1
	tls "/c.pem" "/k.pem"
	route {
		forward_proxy {
			basic_auth "u" "p"
		}
	}
}`}
	got := RenderUnifiedGatewayCaddyfile(443, []GatewayRoute{
		{SNI: "naive.example.com", Dest: "127.0.0.1:8443", Chan: "naive-1"},
		{SNI: "vless.example.com", Dest: "127.0.0.1:1443"},
		{SNI: "any.example.com", Dest: "127.0.0.1:1444", NoProxy: true},
	}, "cover-2", []string{"203.0.113.5"}, sites)
	for _, need := range []string{
		"auto_https off",
		"grace_period 1s",
		"protocols h1 h2",
		"203.0.113.5:443",
		"matching_timeout 15s",
		"tls sni naive.example.com",
		"l4http naive-1",
		"proxy 127.0.0.1:1443 {\n\t\t\t\t\tproxy_protocol v1",
		"proxy 127.0.0.1:1444\n",
		"l4http cover-2",
		"bind l4chan/naive-1",
		"forward_proxy",
	} {
		if !strings.Contains(got, need) {
			t.Fatalf("missing %q:\n%s", need, got)
		}
	}
}

func TestRenderUnifiedGatewayCaddyfile_NoFallbackDrops(t *testing.T) {
	got := RenderUnifiedGatewayCaddyfile(443, []GatewayRoute{
		{SNI: "a.example.com", Dest: "127.0.0.1:8443", Chan: "naive-1"},
	}, "", nil, nil)
	if strings.Contains(got, "proxy 127.0.0.1:1\n") || strings.Contains(got, "proxy 127.0.0.1:1 {") {
		t.Fatalf("empty fallback dials a dead port and caddy logs every hit:\n%s", got)
	}
	if !strings.Contains(got, "level ERROR") {
		t.Fatalf("default gateway log level must be ERROR:\n%s", got)
	}
}

func TestGatewayLogLevel(t *testing.T) {
	if got := NormalizeGatewayLogLevel(" warn "); got != "WARN" {
		t.Fatalf("normalize warn = %q", got)
	}
	if got := NormalizeGatewayLogLevel("LOUD"); got != "ERROR" {
		t.Fatalf("invalid level = %q, want ERROR", got)
	}
	if got := (GatewayConfig{}).Merge().LogLevel; got != "ERROR" {
		t.Fatalf("default merged log level = %q, want ERROR", got)
	}
	legacy := renderGatewayCaddyfile(443, []GatewayRoute{{SNI: "a.example.com", Dest: "127.0.0.1:8443"}}, "", "INFO", "")
	if !strings.Contains(legacy, "level INFO") {
		t.Fatalf("legacy render missing configured log level:\n%s", legacy)
	}
	unified := renderUnifiedGateway(443, []GatewayRoute{{SNI: "a.example.com", Chan: "cover-1"}}, "cover-1", nil, nil,
		[]string{":8443, a.example.com:8443 {\n}"}, "DEBUG")
	if !strings.Contains(unified, "level DEBUG") {
		t.Fatalf("unified render missing configured log level:\n%s", unified)
	}
}

func TestGatewayConfigValidateRejectsInvalidFields(t *testing.T) {
	payload := "127.0.0.1:1\n}"
	cfg := GatewayConfig{
		Enabled:  true,
		Snapshot: []GatewaySnapshotRow{{InboundID: 1}},
		Routes: []GatewayRoute{{
			SNI:     "bench.invalid",
			Dest:    payload,
			NoProxy: true,
		}},
	}
	if err := cfg.Validate(); err == nil {
		t.Fatal("GatewayConfig.Validate accepted a newline/brace route field")
	}
	for _, bad := range []GatewayRoute{
		{SNI: "bench.invalid\n}", Dest: "127.0.0.1:1"},
		{SNI: "bench.invalid", Dest: "127.0.0.1:1", Chan: "cover-1\n}"},
		{SNI: "bench.invalid", Dest: "127.0.0.1:1; evil"},
	} {
		if err := (GatewayConfig{Routes: []GatewayRoute{bad}}).Validate(); err == nil {
			t.Fatalf("malicious route accepted: %+v", bad)
		}
	}
	for _, bad := range []GatewayConfig{
		{Fallback: "127.0.0.1:1\n}"},
		{BindIP: "127.0.0.1\n}"},
		{BindIPs: []string{"127.0.0.1", "evil"}},
		{HTTPBinds: []string{"127.0.0.1\n}"}},
	} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("malicious gateway config accepted: %+v", bad)
		}
	}
	rendered := RenderGatewayCaddyfile(443, []GatewayRoute{{SNI: "bench.invalid", Dest: payload, NoProxy: true}}, "", "127.0.0.1\n}")
	if strings.Contains(rendered, "evil") || strings.Contains(rendered, payload) {
		t.Fatalf("renderer emitted injected Caddyfile:\n%s", rendered)
	}
	unified := renderUnifiedGateway(443, []GatewayRoute{{SNI: "bench.invalid", Dest: payload, NoProxy: true}}, "cover-1\n}", nil, nil, nil, "ERROR")
	if strings.Contains(unified, "evil") || strings.Contains(unified, payload) || strings.Contains(unified, "cover-1\n") {
		t.Fatalf("unified renderer emitted injected Caddyfile:\n%s", unified)
	}
}

func TestValidateTproxyHostnameRejectsInvalidChars(t *testing.T) {
	for _, bad := range []string{"shop.example.com\n}", "shop.example.com { evil", "shop example.com", "shop/example.com", "shop\"example.com"} {
		if err := validateTproxyHostname(bad); err == nil {
			t.Fatalf("hostname %q accepted", bad)
		}
	}
	if err := validateTproxyHostname("shop.example.com"); err != nil {
		t.Fatalf("valid hostname rejected: %v", err)
	}
}

func TestRenderGatewayCaddyfile_StripsChan(t *testing.T) {
	got := RenderGatewayCaddyfile(443, []GatewayRoute{
		{SNI: "a.example.com", Dest: "127.0.0.1:8443", Chan: "naive-1"},
	}, "", "")
	if strings.Contains(got, "l4http") || !strings.Contains(got, "proxy 127.0.0.1:8443") {
		t.Fatalf("legacy render leaked chan route:\n%s", got)
	}
}

func TestBuildPreview_SetsChan(t *testing.T) {
	rows := BuildPreview(443, "pub.example.com", []*model.Inbound{
		{
			Id: 1, Protocol: model.Naive, Port: 8443, Enable: true,
			Settings: `{"domain":"n.example.com","authUser":"u","authPass":"p","certFile":"/c","keyFile":"/k"}`,
		},
		{
			Id: 2, Protocol: model.Anytls, Port: 8444, Enable: true,
			Settings: `{"sni":"a.example.com","certFile":"/c","keyFile":"/k"}`,
		},
	}, "")
	byID := map[int]PreviewRow{}
	for _, r := range rows {
		byID[r.InboundID] = r
	}
	if byID[1].Class != ClassSkip || byID[1].Chan != "" {
		t.Fatalf("naive stays public: %+v", byID[1])
	}
	if byID[2].Chan != "" {
		t.Fatalf("passthrough row got chan: %+v", byID[2])
	}
	routes := RoutesFromPreview(rows, map[int]bool{1: true, 2: true})
	var n, a *GatewayRoute
	for i := range routes {
		switch routes[i].SNI {
		case "n.example.com":
			n = &routes[i]
		case "a.example.com":
			a = &routes[i]
		}
	}
	if n != nil {
		t.Fatalf("naive must not be a mux route: %+v", n)
	}
	if a == nil || a.Chan != "" || !a.NoProxy {
		t.Fatalf("anytls route: %+v", a)
	}
}

func TestFillEmptyHomeReplacesBlankHOME(t *testing.T) {
	got := fillEmptyHome([]string{"HOME=", "XDG_CONFIG_HOME=", "PATH=/bin"}, "/var/lib/x-ui")
	home, xdg := "", ""
	for _, e := range got {
		k, v, _ := strings.Cut(e, "=")
		switch k {
		case "HOME":
			if home != "" {
				t.Fatalf("duplicate HOME: %v", got)
			}
			home = v
		case "XDG_CONFIG_HOME":
			xdg = v
		}
	}
	if home != "/var/lib/x-ui" || xdg != "/var/lib/x-ui" {
		t.Fatalf("home=%q xdg=%q env=%v", home, xdg, got)
	}
	kept := fillEmptyHome([]string{"HOME=/root"}, "/var/lib/x-ui")
	if !strings.Contains(strings.Join(kept, "\n"), "HOME=/root") {
		t.Fatalf("must keep a set HOME: %v", kept)
	}
}

func TestGatewayInstance_DropsL4HTTPWhenSiteMissing(t *testing.T) {
	stubGatewayChan(t, true)
	cover := &model.Inbound{
		Id: 2, Protocol: model.Cover, Port: 8443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"hostname":"cov.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	gw := &model.Inbound{
		Id: 3, Protocol: model.Gateway, Port: 443, Enable: true,
		Settings: `{"enabled":true,"unified":true,"routes":[{"sni":"cov.example.com","dest":"127.0.0.1:8443","chan":"cover-2"},{"sni":"v.example.com","dest":"127.0.0.1:1443"}],"snapshot":[{"inboundId":2}]}`,
	}
	inst, ok := GatewayInstanceFromInbound(gw, []*model.Inbound{cover}, nil, "/no/such.crt", "/no/such.key")
	if !ok || !inst.Enabled {
		t.Fatalf("ok=%v enabled=%v", ok, inst.Enabled)
	}
	if strings.Contains(inst.ConfigText, "l4http cover-2") {
		t.Fatalf("dead cover still routed:\n%s", inst.ConfigText)
	}
	if !strings.Contains(inst.ConfigText, "tls sni v.example.com") {
		t.Fatalf("passthrough route dropped:\n%s", inst.ConfigText)
	}
}

func stubGatewayChan(t *testing.T, ok bool) {
	t.Helper()
	old := GatewaySupportsChan
	GatewaySupportsChan = func() bool { return ok }
	t.Cleanup(func() { GatewaySupportsChan = old })
}

func TestGatewayInstance_UnifiedSites(t *testing.T) {
	stubGatewayChan(t, true)
	dir := t.TempDir()
	cert, key := writeTestCert(t, dir, time.Now().Add(24*time.Hour), "cov.example.com", "n.example.com")
	cover := &model.Inbound{
		Id: 2, Protocol: model.Cover, Port: 8443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"hostname":"cov.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	naive := &model.Inbound{
		Id: 1, Protocol: model.Naive, Port: 8444, Enable: true, Listen: "127.0.0.1",
		Settings: `{"domain":"n.example.com","authUser":"u","authPass":"p"}`,
	}
	gw := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Port: 443, Enable: true,
		Settings: `{"enabled":true,"publicHost":"pub.example.com","unified":true,"routes":[{"sni":"n.example.com","dest":"127.0.0.1:8444","chan":"naive-1"},{"sni":"cov.example.com","dest":"127.0.0.1:8443","chan":"cover-2"}],"snapshot":[{"inboundId":1},{"inboundId":2}]}`,
	}
	inst, ok := GatewayInstanceFromInbound(gw, []*model.Inbound{naive, cover}, []byte("secret"), cert, key)
	if !ok || !inst.Enabled {
		t.Fatalf("ok=%v enabled=%v", ok, inst.Enabled)
	}
	for _, need := range []string{
		"l4http naive-1",
		"l4http cover-2",
		"bind l4chan/naive-1",
		"bind l4chan/cover-2",
		"forward_proxy",
		"basic_auth \"u\" \"p\"",
	} {
		if !strings.Contains(inst.ConfigText, need) {
			t.Fatalf("missing %q:\n%s", need, inst.ConfigText)
		}
	}
	if inst.FingerprintExtra == "" {
		t.Fatalf("no cert fingerprint")
	}
}

func TestGatewayInstance_UnifiedCoverWithMultipleNaives(t *testing.T) {
	stubGatewayChan(t, true)
	cert, key := writeTestCert(t, t.TempDir(), time.Now().Add(24*time.Hour), "cov.example.com")
	cover := &model.Inbound{
		Id: 2, Protocol: model.Cover, Port: 8443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"hostname":"cov.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	first := &model.Inbound{
		Id: 3, Protocol: model.Naive, Port: 3443, Enable: true, Tag: "naive-first",
		Settings: `{"domain":"cov.example.com","behindCover":true,"hideOn443":true,"authUser":"u1","authPass":"p1","probeResistance":true,"routeThroughXray":true,"routeXrayPort":34501}`,
	}
	second := &model.Inbound{
		Id: 4, Protocol: model.Naive, Port: 4443, Enable: true, Tag: "naive-second",
		Settings: `{"domain":"cov.example.com","behindCover":true,"hideOn443":true,"authUser":"u2","authPass":"p2","probeResistance":true,"routeThroughXray":true,"routeXrayPort":34502}`,
	}
	gw := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Port: 443, Enable: true,
		Settings: `{"enabled":true,"publicHost":"cov.example.com","unified":true,"routes":[{"sni":"cov.example.com","dest":"127.0.0.1:8443","chan":"cover-2"}],"snapshot":[{"inboundId":2}]}`,
	}
	inst, ok := GatewayInstanceFromInbound(gw, []*model.Inbound{cover, first, second}, []byte("secret"), cert, key)
	if !ok || !inst.Enabled {
		t.Fatal("gateway is not enabled")
	}
	if strings.Count(inst.ConfigText, "forward_proxy @naiveConnect {") != 2 {
		t.Fatal("expected two independent handlers in the gateway")
	}
	for _, port := range []string{"34501", "34502"} {
		if !strings.Contains(inst.ConfigText, "@127.0.0.1:"+port) {
			t.Fatalf("missing Xray bridge %s", port)
		}
	}
	if !strings.Contains(inst.ConfigText, "l4http cover-2") {
		t.Fatal("missing shared Cover listener")
	}
}

func TestGatewayInstance_UnifiedCoverServesStealDest(t *testing.T) {
	stubGatewayChan(t, true)
	dir := t.TempDir()
	cert, key := writeTestCert(t, dir, time.Now().Add(24*time.Hour), "cov.example.com")
	cover := &model.Inbound{
		Id: 2, Protocol: model.Cover, Port: 8443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"hostname":"cov.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	gw := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Port: 443, Enable: true,
		Settings: `{"enabled":true,"unified":true,"routes":[{"sni":"cov.example.com","dest":"127.0.0.1:8443","chan":"cover-2"}],"snapshot":[{"inboundId":2}]}`,
	}
	inst, ok := GatewayInstanceFromInbound(gw, []*model.Inbound{cover}, nil, cert, key)
	if !ok || !inst.Enabled {
		t.Fatalf("ok=%v enabled=%v", ok, inst.Enabled)
	}
	steal := gatewayLoopbackDest(cover.Port)
	host, port, _ := strings.Cut(steal, ":")
	// A bare hostname would also bind 127.0.0.1:443 — the gateway's own port.
	for _, need := range []string{
		"\tbind l4chan/cover-2 " + host + "\n",
		":" + port + ", \"cov.example.com:" + port + "\" {\n",
	} {
		if !strings.Contains(inst.ConfigText, need) {
			t.Fatalf("steal dest %s not served, missing %q:\n%s", steal, need, inst.ConfigText)
		}
	}
}

func TestStandaloneCoverInstance_OffWhileAbsorbed(t *testing.T) {
	stubGatewayChan(t, true)
	dir := t.TempDir()
	cert, key := writeTestCert(t, dir, time.Now().Add(24*time.Hour), "cov.example.com")
	cover := &model.Inbound{
		Id: 2, Protocol: model.Cover, Port: 443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"enabled":true,"hostname":"cov.example.com","siteSource":"upstream","siteUpstream":"http://127.0.0.1:8080"}`,
	}
	gw := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Port: 443, Enable: true,
		Settings: `{"enabled":true,"unified":true,"snapshot":[{"inboundId":2}]}`,
	}
	for _, tc := range []struct {
		name string
		all  []*model.Inbound
		want bool
	}{
		{"alone", []*model.Inbound{cover}, true},
		// Its 127.0.0.1:443 would share the gateway's socket via SO_REUSEPORT.
		{"absorbed by unified gateway", []*model.Inbound{cover, gw}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inst, ok := StandaloneCoverInstance(cover, tc.all, nil, cert, key)
			if !ok || inst.Enabled != tc.want {
				t.Fatalf("ok=%v enabled=%v, want enabled=%v", ok, inst.Enabled, tc.want)
			}
		})
	}
}

func TestGatewayInstance_LegacyIgnoresChan(t *testing.T) {
	stubGatewayChan(t, true)
	gw := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Port: 443, Enable: true,
		Settings: `{"enabled":true,"routes":[{"sni":"n.example.com","dest":"127.0.0.1:8444","chan":"naive-1"}],"snapshot":[{"inboundId":1}]}`,
	}
	inst, ok := GatewayInstanceFromInbound(gw, nil, nil, "", "")
	if !ok || !inst.Enabled {
		t.Fatalf("ok=%v enabled=%v", ok, inst.Enabled)
	}
	if strings.Contains(inst.ConfigText, "l4http") {
		t.Fatalf("legacy gateway emitted l4http:\n%s", inst.ConfigText)
	}
}

func TestGatewayAbsorbed(t *testing.T) {
	stubGatewayChan(t, true)
	naive := &model.Inbound{
		Id: 1, Protocol: model.Naive, Port: 8444, Listen: "127.0.0.1",
		Settings: `{"domain":"n.example.com"}`,
	}
	gwUnified := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Enable: true,
		Settings: `{"enabled":true,"unified":true,"snapshot":[{"inboundId":1}]}`,
	}
	gwLegacy := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Enable: true,
		Settings: `{"enabled":true,"snapshot":[{"inboundId":1}]}`,
	}
	if GatewayAbsorbed(naive, []*model.Inbound{gwUnified, naive}) {
		t.Fatalf("naive is never absorbed — it times out behind the mux")
	}
	if GatewayAbsorbed(naive, []*model.Inbound{gwLegacy, naive}) {
		t.Fatalf("legacy gateway must not absorb")
	}
	naive.Listen = ""
	if GatewayAbsorbed(naive, []*model.Inbound{gwUnified, naive}) {
		t.Fatalf("public-listen inbound is never absorbed")
	}
	naive.Listen = "127.0.0.1"
	any := &model.Inbound{
		Id: 3, Protocol: model.Anytls, Port: 8445, Listen: "127.0.0.1",
		Settings: `{"sni":"a.example.com"}`,
	}
	if GatewayAbsorbed(any, []*model.Inbound{gwUnified}) {
		t.Fatalf("passthrough inbound is never absorbed")
	}
}

// TestDumpUnifiedGatewayCaddyfile writes a rendered unified Caddyfile to
// $LUCX_DUMP for manual adapt/run verification with the merged binary.
func TestDumpUnifiedGatewayCaddyfile(t *testing.T) {
	stubGatewayChan(t, true)
	out := os.Getenv("LUCX_DUMP")
	if out == "" {
		t.Skip("LUCX_DUMP not set")
	}
	dir := t.TempDir()
	cert, key := writeTestCert(t, dir, time.Now().Add(24*time.Hour), "cov.test.local", "naive.test.local")
	cover := &model.Inbound{
		Id: 2, Protocol: model.Cover, Port: 8443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"hostname":"cov.test.local","siteSource":"upstream","siteUpstream":"http://127.0.0.1:18080"}`,
	}
	naive := &model.Inbound{
		Id: 1, Protocol: model.Naive, Port: 8444, Enable: true, Listen: "127.0.0.1",
		Settings: `{"domain":"naive.test.local","authUser":"u","authPass":"p"}`,
	}
	any := &model.Inbound{
		Id: 3, Protocol: model.Anytls, Port: 8445, Enable: true, Listen: "127.0.0.1",
		Settings: `{"sni":"any.test.local"}`,
	}
	gw := &model.Inbound{
		Id: 9, Protocol: model.Gateway, Port: 14443, Enable: true, Listen: "127.0.0.1",
		Settings: `{"enabled":true,"publicHost":"pub.test.local","unified":true,"bindIP":"127.0.0.1","routes":[{"sni":"naive.test.local","dest":"127.0.0.1:8444","chan":"naive-1"},{"sni":"cov.test.local","dest":"127.0.0.1:8443","chan":"cover-2"},{"sni":"any.test.local","dest":"127.0.0.1:8445","noProxy":true}],"snapshot":[{"inboundId":1},{"inboundId":2},{"inboundId":3}]}`,
	}
	inst, ok := GatewayInstanceFromInbound(gw, []*model.Inbound{naive, cover, any}, []byte("secret"), cert, key)
	if !ok || !inst.Enabled {
		t.Fatalf("ok=%v enabled=%v", ok, inst.Enabled)
	}
	// cert paths are inside t.TempDir — copy to stable paths for manual runs
	certStable := `C:/Temp/lucx-test.crt`
	keyStable := `C:/Temp/lucx-test.key`
	esc := func(p string) string { return strings.ReplaceAll(p, `\`, `\\`) }
	body := strings.ReplaceAll(inst.ConfigText, esc(cert), esc(certStable))
	body = strings.ReplaceAll(body, esc(key), esc(keyStable))
	cb, _ := os.ReadFile(cert)
	kb, _ := os.ReadFile(key)
	_ = os.WriteFile(certStable, cb, 0o644)
	_ = os.WriteFile(keyStable, kb, 0o644)
	if err := os.WriteFile(out, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s\n%s", out, body)
}

func TestBuildPreview_UDPNote(t *testing.T) {
	rows := BuildPreview(443, "node.example.com", []*model.Inbound{
		{Id: 1, Protocol: model.AWG, Enable: true, Port: 51820},
	}, "")
	if len(rows) != 1 || rows[0].Note != "UDP — not behind the site" || rows[0].CanInside {
		t.Fatalf("%+v", rows[0])
	}
}

func TestCanHideInside(t *testing.T) {
	ws := &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"ws","security":"tls","wsSettings":{"path":"/old"}}`}
	ok, path := CanHideInside(ws)
	if !ok || path != "/old" {
		t.Fatalf("ws: %v %q", ok, path)
	}
	xhttp := &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"xhttp","security":"tls","xhttpSettings":{"path":"/bridge-xh"}}`}
	if ok, path := CanHideInside(xhttp); !ok || path != "/bridge-xh" {
		t.Fatalf("xhttp: %v %q", ok, path)
	}
	xhttpRoot := &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"xhttp","security":"none","xhttpSettings":{"path":"/"}}`}
	if ok, path := CanHideInside(xhttpRoot); !ok || path != "/" {
		t.Fatalf("xhttp root: %v %q", ok, path)
	}
	xhttpReality := &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"xhttp","security":"reality","xhttpSettings":{"path":"/xh"}}`}
	if ok, _ := CanHideInside(xhttpReality); ok {
		t.Fatal("xhttp reality must not hide inside the site")
	}
	split := &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"splithttp","security":"none","splithttpSettings":{"path":"/sp"}}`}
	if ok, path := CanHideInside(split); !ok || path != "/sp" {
		t.Fatalf("splithttp: %v %q", ok, path)
	}
	reality := &model.Inbound{Protocol: model.VLESS, StreamSettings: `{"network":"tcp","security":"reality"}`}
	if ok, _ := CanHideInside(reality); ok {
		t.Fatal("reality must not hide inside the site")
	}
	if ok, _ := CanHideInside(&model.Inbound{Protocol: model.AWG}); ok {
		t.Fatal("awg")
	}
	if ok, _ := CanHideInside(&model.Inbound{Protocol: model.Naive}); !ok {
		t.Fatal("naive")
	}
}

func TestSetPlainPath(t *testing.T) {
	got := SetPlainPath(`{"network":"ws","security":"tls","tlsSettings":{"serverName":"a"},"wsSettings":{"path":"/"}}`, "/secret")
	if !strings.Contains(got, `"path":"/secret"`) || !strings.Contains(got, `"security":"none"`) || strings.Contains(got, "tlsSettings") {
		t.Fatalf("%s", got)
	}
	xh := SetPlainPathWithHost(
		`{"network":"xhttp","security":"tls","tlsSettings":{"serverName":"old.example"},"xhttpSettings":{"path":"/","host":"old.example"}}`,
		"/bridge-xh",
		"cover.example.com",
	)
	if !strings.Contains(xh, `"path":"/bridge-xh"`) ||
		!strings.Contains(xh, `"host":"cover.example.com"`) ||
		!strings.Contains(xh, `"security":"none"`) ||
		strings.Contains(xh, "tlsSettings") {
		t.Fatalf("xhttp SetPlainPathWithHost: %s", xh)
	}
}

func TestAppendCoverRoute(t *testing.T) {
	got, err := AppendCoverRoute(`{"hostname":"shop.example"}`, "/secret", "127.0.0.1:1443")
	if err != nil || !strings.Contains(got, `"path":"/secret"`) || !strings.Contains(got, "shop.example") {
		t.Fatalf("%v %s", err, got)
	}
	again, err := AppendCoverRoute(got, "/secret", "127.0.0.1:1443")
	if err != nil || strings.Count(again, `"/secret"`) != 1 {
		t.Fatalf("dup: %v %s", err, again)
	}
}

func TestRevertUpdates_EmptyListen(t *testing.T) {
	u := RevertUpdates(GatewaySnapshotRow{Listen: "", Port: 443, StreamSettings: `{"security":"reality"}`})
	if _, ok := u["listen"]; !ok || u["listen"] != "" {
		t.Fatalf("empty listen dropped: %#v", u)
	}
}
