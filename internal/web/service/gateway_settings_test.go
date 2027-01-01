package service

import (
	"encoding/json"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)

// TestNormalizeGatewaySettings_PreservesAppliedStateOnDrawerEdit guards the
// masking wipe (tester VladufQa, 26.11.2026): the inbound drawer round-trips
// only {publicHost} for a gateway, and saving it (the tester toggled
// balancer-only) reset the settings blob — the applied snapshot vanished,
// the masking site came down and the panel fronted by the gateway dropped
// the operator's session. A drawer edit of an applied gateway must carry the
// applied state forward; a payload that already carries it (GatewayApply)
// is left untouched.
func TestNormalizeGatewaySettings_PreservesAppliedStateOnDrawerEdit(t *testing.T) {
	_ = initTrafficTestDB(t)
	svc := &InboundService{}

	applied := `{"enabled":true,"publicHost":"mask.example.com","snapshot":[{"inboundId":11,"listen":"","port":443}],"appliedSettings":"{}","hidePanel":true}`
	ib := model.Inbound{UserId: 1, Tag: "gateway-1", Enable: true, Port: 443, Protocol: model.Gateway, Settings: applied}
	if err := database.GetDB().Create(&ib).Error; err != nil {
		t.Fatalf("create gateway inbound: %v", err)
	}

	// The drawer edit: bare settings from the form round-trip.
	edit := model.Inbound{Id: ib.Id, UserId: 1, Tag: "gateway-1", Enable: true, Port: 443, Protocol: model.Gateway, Settings: `{"publicHost":"mask2.example.com"}`}
	if err := svc.normalizeGatewaySettings(&edit); err != nil {
		t.Fatalf("normalizeGatewaySettings: %v", err)
	}

	var stored model.Inbound
	if err := database.GetDB().First(&stored, ib.Id).Error; err != nil {
		t.Fatalf("reload: %v", err)
	}
	var cfg tunnel.GatewayConfig
	if json.Unmarshal([]byte(edit.Settings), &cfg) != nil {
		t.Fatalf("settings unparsable: %s", edit.Settings)
	}
	if cfg.PublicHost != "mask2.example.com" {
		t.Fatalf("publicHost = %q, want the edited value", cfg.PublicHost)
	}
	if !cfg.Applied() {
		t.Fatalf("applied state wiped by the drawer edit, settings = %s", edit.Settings)
	}
	if len(cfg.Snapshot) != 1 || cfg.Snapshot[0].InboundID != 11 {
		t.Fatalf("snapshot = %+v, want the applied one", cfg.Snapshot)
	}
	if !cfg.HidePanel {
		t.Fatal("hidePanel lost in the drawer round-trip")
	}
	if !cfg.Enabled {
		t.Fatal("enabled flipped to false in the drawer round-trip")
	}

	// A payload that already carries the applied state (GatewayApply) wins.
	reapply := model.Inbound{Id: ib.Id, UserId: 1, Tag: "gateway-1", Enable: true, Port: 443, Protocol: model.Gateway, Settings: `{"publicHost":"mask3.example.com","snapshot":[{"inboundId":12}]}`}
	if err := svc.normalizeGatewaySettings(&reapply); err != nil {
		t.Fatalf("normalizeGatewaySettings reapply: %v", err)
	}
	var cfg2 tunnel.GatewayConfig
	if json.Unmarshal([]byte(reapply.Settings), &cfg2) != nil {
		t.Fatalf("settings unparsable: %s", reapply.Settings)
	}
	if len(cfg2.Snapshot) != 1 || cfg2.Snapshot[0].InboundID != 12 {
		t.Fatalf("gateway apply state must not be second-guessed, snapshot = %+v", cfg2.Snapshot)
	}
}

func TestNormalizeGatewaySettingsRejectsInvalidRoute(t *testing.T) {
	_ = initTrafficTestDB(t)
	payload := "127.0.0.1:1\\n}"
	ib := model.Inbound{
		UserId: 1, Tag: "gateway-1", Enable: true, Port: 443, Protocol: model.Gateway,
		Settings: `{"enabled":true,"routes":[{"sni":"bench.invalid","dest":"` + payload + `","noProxy":true}]}`,
	}
	if err := (&InboundService{}).normalizeGatewaySettings(&ib); err == nil {
		t.Fatal("invalid Gateway settings accepted")
	}
}

func TestNormalizeCsqttAndMasterdnsPreservesBackendFieldsOnDrawerEdit(t *testing.T) {
	_ = initTrafficTestDB(t)
	svc := &InboundService{}

	csqttInit := model.Inbound{
		UserId:   1,
		Tag:      "csqtt-1",
		Enable:   true,
		Port:     46000,
		Protocol: model.Csqtt,
		Settings: `{"listenAddr":"0.0.0.0:46000","password":"pw1","webPass":"fixed-web-pass","configDir":"/opt/csqtt"}`,
	}
	if err := database.GetDB().Create(&csqttInit).Error; err != nil {
		t.Fatalf("create csqtt inbound: %v", err)
	}
	csqttEdit := model.Inbound{
		Id:       csqttInit.Id,
		UserId:   1,
		Tag:      "csqtt-1",
		Enable:   true,
		Port:     46000,
		Protocol: model.Csqtt,
		Settings: `{"listenAddr":"0.0.0.0:46000","password":"pw1"}`,
	}
	svc.normalizeCsqttSettings(&csqttEdit)
	var csqttCfg tunnel.CsqttConfig
	if err := json.Unmarshal([]byte(csqttEdit.Settings), &csqttCfg); err != nil {
		t.Fatalf("unmarshal csqtt: %v", err)
	}
	if csqttCfg.WebPass != "fixed-web-pass" {
		t.Fatalf("csqtt webPass rotated/lost = %q, want fixed-web-pass", csqttCfg.WebPass)
	}
	if csqttCfg.ConfigDir != "/opt/csqtt" {
		t.Fatalf("csqtt configDir lost = %q, want /opt/csqtt", csqttCfg.ConfigDir)
	}

	mdnsInit := model.Inbound{
		UserId:   1,
		Tag:      "masterdns-1",
		Enable:   true,
		Port:     53,
		Protocol: model.Masterdns,
		Settings: `{"domains":"t.example.com","secret":"sec","configDir":"/opt/mdns"}`,
	}
	if err := database.GetDB().Create(&mdnsInit).Error; err != nil {
		t.Fatalf("create masterdns inbound: %v", err)
	}
	mdnsEdit := model.Inbound{
		Id:       mdnsInit.Id,
		UserId:   1,
		Tag:      "masterdns-1",
		Enable:   true,
		Port:     53,
		Protocol: model.Masterdns,
		Settings: `{"domains":"t.example.com","secret":"sec"}`,
	}
	svc.normalizeMasterdnsSettings(&mdnsEdit)
	var mdnsCfg tunnel.MasterdnsConfig
	if err := json.Unmarshal([]byte(mdnsEdit.Settings), &mdnsCfg); err != nil {
		t.Fatalf("unmarshal masterdns: %v", err)
	}
	if mdnsCfg.ConfigDir != "/opt/mdns" {
		t.Fatalf("masterdns configDir lost = %q, want /opt/mdns", mdnsCfg.ConfigDir)
	}
}
