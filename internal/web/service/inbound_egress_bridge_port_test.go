package service

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)

// A stored egress port equal to the panel's own REDIRECT bridge listener
// (23990) must be re-allocated on save: the hidden socks inbound on that bind
// is refused by the bind guard ("another process holds it") and the refusal
// holds the whole Xray config back, so the routed sidecar never comes up.
func TestNormalizeSidecarXrayPortReallocatesPanelBridgePort(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))

	bridge := tunnel.TproxySocksRedirectPort()
	stale := `{"port":4444,"password":"p","sni":"vpn.example.test","routeThroughXray":true,"routeXrayPort":` + strconv.Itoa(bridge) + `}`
	ib := &model.Inbound{UserId: 1, Remark: "at", Port: 4444, Protocol: model.Anytls, Settings: stale, Enable: true}
	if err := database.GetDB().Create(ib).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	svc := InboundService{}
	if err := svc.normalizeSidecarXrayPort(ib, stale, model.Anytls, "anytls"); err != nil {
		t.Fatalf("normalize: %v", err)
	}

	port := parseRouteXrayPort(ib.Settings)
	if port <= 0 {
		t.Fatalf("no egress port allocated, settings: %s", ib.Settings)
	}
	if port == bridge {
		t.Fatalf("egress port still the panel bridge port %d", bridge)
	}

	taken := svc.takenXrayEgressPorts(0)
	if _, ok := taken[bridge]; !ok {
		t.Fatal("takenXrayEgressPorts must include the panel bridge port")
	}
	if _, ok := taken[port]; ok {
		t.Fatalf("freshly allocated port %d is reported taken", port)
	}
}
