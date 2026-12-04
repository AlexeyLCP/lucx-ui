package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)

func naiveGuardFixture(id int, remark, domain string, behindCover bool) *model.Inbound {
	m := map[string]any{
		"domain": domain, "behindCover": behindCover,
		"probeResistance": true, "authUser": remark, "authPass": "test",
		"routeThroughXray": true, "routeXrayPort": 30000 + id,
	}
	if behindCover {
		m["hideOn443"] = true
	}
	raw, _ := json.Marshal(m)
	return &model.Inbound{Id: id, Protocol: model.Naive, Remark: remark, Tag: remark, Enable: true, Settings: string(raw)}
}

func TestGuardCoverNaives(t *testing.T) {
	host := "site.example.com"
	byID := map[int]*model.Inbound{
		4: naiveGuardFixture(4, "NaiveFI", host, true),
		7: naiveGuardFixture(7, "NaiveNLv", "", false),
	}
	secret := []byte("test-secret")
	original := byID[7].Settings
	if err := guardCoverNaives(byID, host, []int{7}, secret); err != nil {
		t.Fatalf("compatible Naives must be accepted: %v", err)
	}
	if byID[7].Settings != original {
		t.Fatal("preflight changed live inbound settings")
	}
	byID[7].Settings = strings.ReplaceAll(original, `"NaiveNLv"`, `"NaiveFI"`)
	err := guardCoverNaives(byID, host, []int{7}, secret)
	if err == nil || !strings.Contains(err.Error(), "duplicate credentials") {
		t.Fatalf("expected a credential conflict, got %v", err)
	}
}

func TestSelectedNaiveSiteHost(t *testing.T) {
	rows := []tunnel.PreviewRow{
		{InboundID: 10, Protocol: string(model.Cover), SNI: "id.example.com"},
		{InboundID: 32, Protocol: string(model.Cover), SNI: "xid.example.com"},
		{InboundID: 40, Protocol: string(model.Tproxy), SNI: "tg.example.com"},
		{InboundID: 50, Protocol: string(model.VLESS), SNI: "vless.example.com"},
	}
	selected := map[int]bool{10: true, 32: true, 40: true, 50: true}

	// Default (0) keeps backwards-compatible first-cover behavior.
	host, cover, err := selectedNaiveSiteHost(rows, selected, 0)
	if err != nil || host != "id.example.com" || !cover {
		t.Fatalf("default: got (%q, %v, %v)", host, cover, err)
	}

	// Explicit cover ID picks the second Cover.
	host, cover, err = selectedNaiveSiteHost(rows, selected, 32)
	if err != nil || host != "xid.example.com" || !cover {
		t.Fatalf("explicit cover 32: got (%q, %v, %v)", host, cover, err)
	}

	// Explicit WEB proxy ID picks Tproxy with cover=false.
	host, cover, err = selectedNaiveSiteHost(rows, selected, 40)
	if err != nil || host != "tg.example.com" || cover {
		t.Fatalf("explicit tproxy 40: got (%q, %v, %v)", host, cover, err)
	}

	// Unselected cover ID must be rejected.
	if _, _, err := selectedNaiveSiteHost(rows, map[int]bool{10: true}, 32); err == nil {
		t.Fatal("expected error for unselected cover ID")
	}

	// Non-site inbound ID must be rejected.
	if _, _, err := selectedNaiveSiteHost(rows, selected, 50); err == nil {
		t.Fatal("expected error for non-site inbound ID")
	}
}
