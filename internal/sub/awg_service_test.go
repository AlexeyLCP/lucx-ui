// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package sub

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestAwgInboundWanted(t *testing.T) {
	t.Parallel()
	cases := []struct {
		id, filter int
		want       bool
	}{
		{4, 0, true},
		{4, -1, true},
		{4, 4, true},
		{4, 7, false},
		{0, 7, false},
	}
	for _, tc := range cases {
		if got := awgInboundWanted(tc.id, tc.filter); got != tc.want {
			t.Errorf("awgInboundWanted(%d, %d) = %v, want %v", tc.id, tc.filter, got, tc.want)
		}
	}
}

// GetAwg must honor /panel/hosts: one .conf per endpoint (inbound hosts replace
// the endpoint), a client binding narrows to its bound hosts, and an
// all-excluded set fails closed with an empty body.
func TestGetAwg_HostEndpoints(t *testing.T) {
	serverPriv, serverPub := mustWireguardKeypair(t)
	clientPriv, _ := mustWireguardKeypair(t)
	const email, subID = "hosted@awg", "sub-awg-hosts"
	// The normalized clients row owns the peer key for kernel AWG; settings only
	// carry the server identity.
	settings := fmt.Sprintf(`{"privateKey":%q,"publicKey":%q,"clients":[{"email":%q,"allowedIPs":["10.80.0.2/32"],"enable":true}]}`,
		serverPriv, serverPub, email)
	seedHostedClient := func(t *testing.T) {
		t.Helper()
		if err := database.GetDB().Model(&model.ClientRecord{}).
			Where("email = ?", email).
			Updates(map[string]any{"wg_private_key": clientPriv, "wg_allowed_ips": "10.80.0.2/32"}).Error; err != nil {
			t.Fatalf("seed peer key: %v", err)
		}
	}

	t.Run("inbound hosts replace the endpoint", func(t *testing.T) {
		initSubDB(t)
		ib := seedTunnelSubInbound(t, model.AWG, "awg-h", subID, email, settings, 51845)
		seedHostedClient(t)
		seedHost(t, &model.Host{InboundId: ib.Id, SortOrder: 1, Remark: "A", Address: "a.cdn.com", Port: 443})
		seedHost(t, &model.Host{InboundId: ib.Id, SortOrder: 2, Remark: "B", Address: "b.cdn.com", Port: 8443})
		body, _, err := NewSubAwgService(NewSubService("")).GetAwg(subID, "req.example.com", "", 0)
		if err != nil {
			t.Fatalf("GetAwg: %v", err)
		}
		for _, want := range []string{"Endpoint = a.cdn.com:443", "Endpoint = b.cdn.com:8443", "# awg-h - A", "# awg-h - B"} {
			if !strings.Contains(body, want) {
				t.Errorf("body missing %q, got:\n%s", want, body)
			}
		}
		if strings.Contains(body, "203.0.113.5:51845") {
			t.Errorf("the inbound's own address must not leak past host rules, got:\n%s", body)
		}
	})

	t.Run("client binding narrows to its host", func(t *testing.T) {
		initSubDB(t)
		ib := seedTunnelSubInbound(t, model.AWG, "awg-b", subID, email, settings, 51846)
		seedHostedClient(t)
		hostB := seedHost(t, &model.Host{InboundId: ib.Id, SortOrder: 2, Remark: "B", Address: "b.cdn.com", Port: 8443})
		if err := database.GetDB().Model(&model.ClientRecord{}).
			Where("email = ?", email).
			Update("client_host_rule_ids", model.EncodeClientHostRuleIds([]int{hostB.Id})).Error; err != nil {
			t.Fatalf("bind host: %v", err)
		}
		body, _, err := NewSubAwgService(NewSubService("")).GetAwg(subID, "req.example.com", "", 0)
		if err != nil {
			t.Fatalf("GetAwg: %v", err)
		}
		if !strings.Contains(body, "Endpoint = b.cdn.com:8443") {
			t.Errorf("bound host B must be the endpoint, got:\n%s", body)
		}
		if strings.Contains(body, "a.cdn.com") {
			t.Errorf("unbound host A must not appear, got:\n%s", body)
		}
	})

	t.Run("all excluded from raw fails closed", func(t *testing.T) {
		initSubDB(t)
		ib := seedTunnelSubInbound(t, model.AWG, "awg-x", subID, email, settings, 51847)
		seedHostedClient(t)
		seedHost(t, &model.Host{InboundId: ib.Id, SortOrder: 1, Remark: "X", Address: "x.cdn.com", Port: 443, ExcludeFromSubTypes: []string{"raw"}})
		body, _, err := NewSubAwgService(NewSubService("")).GetAwg(subID, "req.example.com", "", 0)
		if err != nil {
			t.Fatalf("GetAwg: %v", err)
		}
		if body != "" {
			t.Errorf("an all-excluded set must render nothing, got:\n%s", body)
		}
	})

	t.Run("no hosts keeps the inbound endpoint", func(t *testing.T) {
		initSubDB(t)
		seedTunnelSubInbound(t, model.AWG, "awg-n", subID, email, settings, 51848)
		seedHostedClient(t)
		body, _, err := NewSubAwgService(NewSubService("")).GetAwg(subID, "req.example.com", "", 0)
		if err != nil {
			t.Fatalf("GetAwg: %v", err)
		}
		if !strings.Contains(body, "Endpoint = 203.0.113.5:51848") {
			t.Errorf("no-hosts body must keep the inbound endpoint, got:\n%s", body)
		}
	})
}
