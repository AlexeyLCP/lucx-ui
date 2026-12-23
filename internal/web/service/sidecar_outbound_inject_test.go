// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"

	"github.com/xtls/xray-core/infra/conf"
)

func TestProbeHTTP_SocksDown(t *testing.T) {
	_, err := (&SidecarOutboundService{}).ProbeHTTP(t.Context(), 1, "http://127.0.0.1/")
	if err == nil {
		t.Fatal("probe through a closed socks port must fail")
	}
}

func TestInjectSidecarOutbounds_DisabledBecomesBlackhole(t *testing.T) {
	cfg := awgOutboundTestConfig()
	rows := []*model.SidecarOutbound{
		{Id: 1, Protocol: "naive", Tag: "naive-up", Enable: false, Settings: `{"socksPort":39111,"host":"n.example.org","port":443,"user":"a","pass":"b"}`},
		{Id: 2, Protocol: "mieru", Tag: "mieru-up", Enable: true, Settings: `{"socksPort":39222,"host":"1.2.3.4","port":6666,"user":"a","pass":"b"}`},
	}
	injectSidecarOutbounds(cfg, rows)
	if proto := outboundProtocolByTag(t, cfg, "naive-up"); proto != "blackhole" {
		t.Fatalf("disabled sidecar must be blackhole, got %q", proto)
	}
	if proto := outboundProtocolByTag(t, cfg, "mieru-up"); proto != "socks" {
		t.Fatalf("enabled sidecar must be socks, got %q", proto)
	}
	out := serializeAwgOutbounds(t, cfg)
	if !strings.Contains(out, `"port":39222`) {
		t.Error("socks port missing")
	}
}

func TestInjectSidecarOutbounds_FlatSocksSettings(t *testing.T) {
	cfg := awgOutboundTestConfig()
	protocols := []string{tunnel.SidecarProtocolNaive, tunnel.SidecarProtocolMieru, tunnel.SidecarProtocolTrustTunnel}
	rows := make([]*model.SidecarOutbound, 0, len(protocols))
	for i, protocol := range protocols {
		rows = append(rows, &model.SidecarOutbound{
			Id:       i + 1,
			Protocol: protocol,
			Tag:      protocol + "-up",
			Enable:   true,
			Settings: tunnel.SettingsJSON(tunnel.SidecarSettings{
				SocksPort: 39111 + i,
				Host:      "sidecar.example.org",
				Port:      443,
				User:      "user",
				Pass:      "pass",
			}),
		})
	}
	injectSidecarOutbounds(cfg, rows)

	var outbounds []conf.OutboundDetourConfig
	if err := json.Unmarshal(cfg.OutboundConfigs, &outbounds); err != nil {
		t.Fatal(err)
	}
	if len(outbounds) != len(rows)+2 {
		t.Fatalf("got %d outbounds, want %d", len(outbounds), len(rows)+2)
	}
	for i, row := range rows {
		ob := outbounds[i+2]
		if ob.Tag != row.Tag || ob.Protocol != "socks" || ob.Settings == nil {
			t.Fatalf("unexpected outbound for tag %q: %+v", row.Tag, ob)
		}
		var settings map[string]any
		if err := json.Unmarshal(*ob.Settings, &settings); err != nil {
			t.Fatal(err)
		}
		// Exact flat settings are required by 26.12.22; no legacy servers
		// array or upstream sidecar credentials may be emitted.
		if len(settings) != 2 || settings["address"] != "127.0.0.1" || settings["port"] != float64(39111+i) {
			t.Fatalf("unexpected SOCKS settings for tag %q: %v", row.Tag, settings)
		}
		// The older Xray core pinned in go.mod must accept this format too.
		if _, err := ob.Build(); err != nil {
			t.Fatalf("Xray rejected outbound %q: %v", row.Tag, err)
		}
	}
}

func TestInjectSidecarOutbounds_IncompleteSkipped(t *testing.T) {
	cfg := awgOutboundTestConfig()
	before := string(cfg.OutboundConfigs)
	injectSidecarOutbounds(cfg, []*model.SidecarOutbound{
		{Id: 1, Protocol: "naive", Tag: "broken", Enable: true, Settings: `{"host":"h"}`},
	})
	if string(cfg.OutboundConfigs) != before {
		t.Fatalf("incomplete settings must be a no-op, got %s", cfg.OutboundConfigs)
	}
}

func TestInjectSidecarOutbounds_PreservesTemplate(t *testing.T) {
	cfg := awgOutboundTestConfig()
	injectSidecarOutbounds(cfg, []*model.SidecarOutbound{
		{Id: 1, Protocol: "naive", Tag: "nv", Enable: true, Settings: `{"socksPort":39111,"host":"n.example.org","port":443,"user":"a","pass":"b"}`},
	})
	out := serializeAwgOutbounds(t, cfg)
	if !strings.Contains(out, `"tag":"direct"`) || !strings.Contains(out, `"tag":"nv"`) {
		t.Fatalf("template + sidecar tags missing: %s", out)
	}
}
