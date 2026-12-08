// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package sub

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

// The TrustTunnel proxy type exists in mihomo from v1.19.21 (2026-03-09); an
// older core rejects the whole profile, not just the entry. The floor is read
// where the User-Agent names the core, or as the client version that first
// bundled a newer core.
func TestClashTrustTunnelGate(t *testing.T) {
	cases := []struct {
		ua   string
		want bool
	}{
		// Prizrak-Box names its core in both UA forms.
		{"prizrak-box/1.0.21 (Android Build; Prizrak-Core v1.19.33-r1)", true},
		{"Clash-Meta/Prizrak-Box (Android Build; Prizrak-Core v1.19.30)", true},
		{"prizrak-box/1.0.0 (Android Build; Prizrak-Core v1.19.20)", false},
		{"prizrak-box/1.0.0 (Android Build; Prizrak-Core v1.19.21)", true},
		// mihomo itself and clash.meta.
		{"mihomo/1.19.12", false},
		{"mihomo/1.19.21", true},
		{"clash.meta/v1.19.32", true},
		{"clash.meta/v1.19.20", false},
		// Clients that name only their own version.
		{"ClashMetaForAndroid/2.11.23", false},
		{"ClashMetaForAndroid/2.11.24", true},
		{"FlClash/v0.8.92 clash-verge Platform/android", false},
		{"FlClash/v0.8.93 clash-verge Platform/android", true},
		{"clash-verge/v2.4.6", false},
		{"clash-verge/v2.4.7", true},
		{"mihomo.party/v1.9.2", false},
		{"mihomo.party/v1.9.3", true},
		// A client that names no core keeps today's behavior (same as
		// the ungated mieru/AWG entries).
		{"", true},
		{"ClashforWindows/0.20.39", true},
	}
	for _, tc := range cases {
		if got := clashTrustTunnel(tc.ua); got != tc.want {
			t.Errorf("clashTrustTunnel(%q) = %v, want %v", tc.ua, got, tc.want)
		}
	}
}

func TestVersionAtLeast(t *testing.T) {
	if !versionAtLeast([]string{"1", "19", "33"}, 1, 19, 21) || !versionAtLeast([]string{"1", "20", "0"}, 1, 19, 21) {
		t.Fatal("newer versions must pass")
	}
	if versionAtLeast([]string{"1", "19", "20"}, 1, 19, 21) {
		t.Fatal("older version must fail")
	}
	if !versionAtLeast([]string{"1", "19", "21"}, 1, 19, 21) {
		t.Fatal("the floor itself must pass")
	}
}

func TestBuildProxy_DispatchesTrustTunnel(t *testing.T) {
	initSubDB(t)
	ib := &model.Inbound{
		Id:       11,
		Protocol: model.TrustTunnel,
		Port:     443,
		Listen:   "1.2.3.4",
		Remark:   "tt-test",
		Tag:      "tt-11",
		Enable:   true,
		Settings: `{"hostname":"tt.example.com","listen":"0.0.0.0","upstreamProtocol":"http2"}`,
	}
	client := model.Client{Email: "prizrak@test", Enable: true}

	subReq := (&SubService{}).ForRequest("sub.example.net")
	svc := NewSubClashService(false, "", false, subReq)
	svc.userAgent = "prizrak-box/1.0.21 (Android Build; Prizrak-Core v1.19.33-r1)"

	proxy := svc.buildProxy(subReq, ib, client, map[string]any{}, map[string]any{})
	if proxy == nil {
		t.Fatal("buildProxy must dispatch trusttunnel")
	}
	if proxy["type"] != "trusttunnel" {
		t.Fatalf("type = %v, want trusttunnel", proxy["type"])
	}
	if proxy["server"] != "1.2.3.4" {
		t.Fatalf("server = %v, want 1.2.3.4", proxy["server"])
	}
	if proxy["port"] != 443 {
		t.Fatalf("port = %v, want 443", proxy["port"])
	}
	if proxy["sni"] != "tt.example.com" {
		t.Fatalf("sni = %v, want tt.example.com", proxy["sni"])
	}
	if proxy["udp"] != true {
		t.Fatal("udp must be true — the entry carries _udp2 (Zwift's UDP)")
	}
	if proxy["username"] == "" || proxy["password"] == "" {
		t.Fatal("username/password must be the HMAC pair")
	}
	alpn, _ := proxy["alpn"].([]string)
	if len(alpn) != 1 || alpn[0] != "h2" {
		t.Fatalf("alpn = %v, want [h2]", proxy["alpn"])
	}
	if proxy["client-fingerprint"] != "chrome" {
		t.Fatalf("client-fingerprint = %v", proxy["client-fingerprint"])
	}
}

// An older core must not see the entry at all: mihomo rejects the whole
// profile on an unknown proxy type.
func TestBuildProxy_TrustTunnel_OldCoreSkipped(t *testing.T) {
	initSubDB(t)
	ib := &model.Inbound{
		Id:       12,
		Protocol: model.TrustTunnel,
		Port:     443,
		Listen:   "1.2.3.4",
		Enable:   true,
		Settings: `{"hostname":"tt.example.com","listen":"0.0.0.0","upstreamProtocol":"http2"}`,
	}
	client := model.Client{Email: "old@test", Enable: true}
	subReq := (&SubService{}).ForRequest("sub.example.net")

	for _, ua := range []string{"mihomo/1.19.20", "ClashMetaForAndroid/2.11.23"} {
		svc := NewSubClashService(false, "", false, subReq)
		svc.userAgent = ua
		if proxy := svc.buildProxy(subReq, ib, client, map[string]any{}, map[string]any{}); proxy != nil {
			t.Fatalf("%q must not get a trusttunnel entry: %+v", ua, proxy)
		}
	}
}

// An http3 inbound stays off the Clash profile: the mihomo entry mirrors the
// h2 lane of the tt:// deep link.
func TestBuildProxy_TrustTunnel_Http3Skipped(t *testing.T) {
	initSubDB(t)
	ib := &model.Inbound{
		Id:       13,
		Protocol: model.TrustTunnel,
		Port:     443,
		Listen:   "1.2.3.4",
		Enable:   true,
		Settings: `{"hostname":"tt.example.com","listen":"0.0.0.0","upstreamProtocol":"http3"}`,
	}
	client := model.Client{Email: "h3@test", Enable: true}
	subReq := (&SubService{}).ForRequest("sub.example.net")
	svc := NewSubClashService(false, "", false, subReq)
	svc.userAgent = "prizrak-box/1.0.21 (Android Build; Prizrak-Core v1.19.33-r1)"
	if proxy := svc.buildProxy(subReq, ib, client, map[string]any{}, map[string]any{}); proxy != nil {
		t.Fatalf("http3 inbound must not be exported: %+v", proxy)
	}
}

// End to end: a Prizrak-Box subscription must carry the entry in the YAML.
func TestGetClash_TrustTunnelEntry(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	if err := database.InitDB(filepath.Join(dbDir, "x-ui.db")); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = database.CloseDB() })

	const subId = "sub-tt-clash"
	const email = "tt@example.com"
	db := database.GetDB()
	ib := &model.Inbound{
		UserId:   1,
		Tag:      "tt-in",
		Enable:   true,
		Port:     8443,
		Protocol: model.TrustTunnel,
		Settings: `{"hostname":"tt.example.com","listen":"0.0.0.0:8443","upstreamProtocol":"http2",` +
			`"clients":[{"email":"` + email + `","enable":true}]}`,
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	client := &model.ClientRecord{Email: email, SubID: subId, Enable: true}
	if err := db.Create(client).Error; err != nil {
		t.Fatalf("seed client: %v", err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: client.Id, InboundId: ib.Id}).Error; err != nil {
		t.Fatalf("seed client_inbound: %v", err)
	}

	subReq := NewSubService("").ForRequest("sub.example.com")
	svc := NewSubClashService(false, "", false, subReq)
	svc.userAgent = "prizrak-box/1.0.21 (Android Build; Prizrak-Core v1.19.33-r1)"
	yaml, _, err := svc.GetClash(subId, "sub.example.com")
	if err != nil {
		t.Fatalf("GetClash: %v", err)
	}
	if !strings.Contains(yaml, "type: trusttunnel") {
		t.Fatalf("Prizrak-Box profile must carry the trusttunnel entry:\n%s", yaml)
	}

	// A pre-1.19.21 core keeps its profile clean.
	svcOld := NewSubClashService(false, "", false, subReq)
	svcOld.userAgent = "mihomo/1.19.20"
	yamlOld, _, err := svcOld.GetClash(subId, "sub.example.com")
	if err != nil {
		t.Fatalf("GetClash (old core): %v", err)
	}
	if strings.Contains(yamlOld, "trusttunnel") {
		t.Fatalf("old core must not see the trusttunnel entry:\n%s", yamlOld)
	}
}
