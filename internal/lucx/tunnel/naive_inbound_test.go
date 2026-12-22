// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"net/url"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestNaiveKey(t *testing.T) {
	if got, want := NaiveKey(12), "naive-12"; got != want {
		t.Fatalf("NaiveKey = %q, want %q", got, want)
	}
}

func TestConfigFromInbound_LoopbackListenWins(t *testing.T) {
	ib := &model.Inbound{
		Protocol: model.Naive, Listen: "127.0.0.1", Port: 8443,
		Settings: `{"listen":"0.0.0.0","domain":"n.example.com"}`,
	}
	cfg, ok := ConfigFromInbound(ib)
	if !ok || cfg.Listen != "127.0.0.1" {
		t.Fatalf("loopback envelope must win: ok=%v listen=%q", ok, cfg.Listen)
	}
}

func TestClientAuthForInbound_Scoped(t *testing.T) {
	secret := []byte("panel-secret")
	a := ClientAuthForInbound(secret, 1, "alice@example.com")
	b := ClientAuthForInbound(secret, 2, "alice@example.com")
	if a.User == b.User || a.Pass == b.Pass {
		t.Fatal("same email on different inbounds must get different credentials")
	}
	a2 := ClientAuthForInbound(secret, 1, "alice@example.com")
	if a != a2 {
		t.Fatal("ClientAuthForInbound must be deterministic")
	}
}

// Per-client rotation salt (#272): InboundAuthPair must honor credSalt from
// the inbound settings — the sub link builder, cover/gateway attach and the
// naive Caddyfile all derive through it, so one salt field rotates the pair
// everywhere at once. Without a salt the legacy pair is byte-identical.
func TestInboundAuthPair_CredSaltRotatesPair(t *testing.T) {
	secret := []byte("panel-secret")
	base := &model.Inbound{Id: 7, Protocol: model.Naive, Settings: `{"clients":[{"email":"a@x","enable":true}]}`}
	legacy := InboundAuthPair(secret, base, "a@x")
	if legacy != ClientAuthForInbound(secret, 7, "a@x") {
		t.Fatal("settings without credSalt must keep the legacy pair")
	}

	rotated := &model.Inbound{Id: 7, Protocol: model.Naive, Settings: `{"clients":[{"email":"a@x","enable":true},{"email":"b@x","enable":true,"credSalt":"rot-1"}]}`}
	if InboundAuthPair(secret, rotated, "a@x") != legacy {
		t.Fatal("rotating b@x must not touch a@x")
	}
	bOld := ClientAuthForInbound(secret, 7, "b@x")
	bNew := InboundAuthPair(secret, rotated, "b@x")
	if bNew == bOld {
		t.Fatal("credSalt must rotate b@x's pair")
	}
	if bNew.User == "" || bNew.Pass == "" {
		t.Fatal("salted pair must be complete")
	}
}

func TestInstanceFromInbound_RendersClients(t *testing.T) {
	ib := &model.Inbound{
		Id:       7,
		Enable:   true,
		Port:     8443,
		Protocol: model.Naive,
		Settings: `{
			"domain":"n.example.com",
			"useAcme":false,
			"certFile":"/c.pem",
			"keyFile":"/k.pem",
			"authUser":"svc",
			"authPass":"svcpass",
			"clients":[
				{"email":"a@x","enable":true},
				{"email":"b@x","enable":false}
			]
		}`,
	}
	secret := []byte("secret")
	inst, ok := InstanceFromInbound(ib, secret)
	if !ok {
		t.Fatal("expected ok")
	}
	if inst.ManageKey() != "naive-7" {
		t.Fatalf("key = %q", inst.ManageKey())
	}
	if !inst.Enabled {
		t.Fatal("expected enabled")
	}
	if !strings.Contains(inst.ConfigText, `basic_auth "svc"`) {
		t.Fatalf("missing service auth:\n%s", inst.ConfigText)
	}
	pair := ClientAuthForInbound(secret, 7, "a@x")
	if !strings.Contains(inst.ConfigText, pair.User) {
		t.Fatalf("missing enabled client auth %q:\n%s", pair.User, inst.ConfigText)
	}
	off := ClientAuthForInbound(secret, 7, "b@x")
	if strings.Contains(inst.ConfigText, off.User) {
		t.Fatal("disabled client must not appear in Caddyfile")
	}
	if !strings.Contains(inst.ConfigText, "access.json") || !strings.Contains(inst.ConfigText, "format json") {
		t.Fatalf("enabled inbound must render JSON access_log for traffic/online:\n%s", inst.ConfigText)
	}
}

func TestValidateInbound_RejectsCaddyInject(t *testing.T) {
	c := NaiveConfig{Port: 443, CertFile: "/c.pem", KeyFile: "/k.pem", Domain: "x.com, :80"}
	if err := c.ValidateInbound(true); err == nil {
		t.Fatal("comma in domain must be rejected")
	}
}

func TestInstanceFromInbound_InjectDomainDisabled(t *testing.T) {
	ib := &model.Inbound{
		Id: 1, Enable: true, Port: 8443, Protocol: model.Naive,
		Settings: `{"domain":"x.com {\n reverse_proxy 127.0.0.1","certFile":"/c.pem","keyFile":"/k.pem","clients":[{"email":"a@x","enable":true}]}`,
	}
	inst, ok := InstanceFromInbound(ib, []byte("s"))
	if !ok || inst.Enabled {
		t.Fatalf("inject domain must not start: ok=%v enabled=%v", ok, inst.Enabled)
	}
}

func TestInstanceFromInbound_Disabled(t *testing.T) {
	ib := &model.Inbound{Id: 1, Enable: false, Protocol: model.Naive, Port: 443, Settings: `{}`}
	inst, ok := InstanceFromInbound(ib, nil)
	if !ok || inst.Enabled {
		t.Fatalf("disabled inbound: ok=%v enabled=%v", ok, inst.Enabled)
	}
}

func TestInstanceFromInbound_RouteThroughXrayUpstream(t *testing.T) {
	ib := &model.Inbound{
		Id:       3,
		Enable:   true,
		Port:     8443,
		Protocol: model.Naive,
		Settings: `{
			"domain":"n.example.com",
			"certFile":"/c.pem",
			"keyFile":"/k.pem",
			"authUser":"svc",
			"authPass":"svcpass",
			"routeThroughXray":true,
			"routeXrayPort":39123,
			"clients":[{"email":"u@x","enable":true}]
		}`,
	}
	inst, ok := InstanceFromInbound(ib, []byte("sec"))
	if !ok || !inst.Enabled {
		t.Fatal("expected enabled instance")
	}
	user, pass := SocksBridgeAuth()
	wantUpstream := "upstream socks5://" + url.UserPassword(user, pass).String() + "@127.0.0.1:39123"
	if user == "" || pass == "" || !strings.Contains(inst.ConfigText, wantUpstream) {
		t.Fatalf("routed inbound must render authenticated SOCKS upstream %q:\n%s", wantUpstream, inst.ConfigText)
	}
	if inst.ProbePort != 8443 {
		t.Fatalf("ProbePort = %d", inst.ProbePort)
	}
}

func TestInstanceFromInbound_AuthSeed(t *testing.T) {
	settings := SetAuthSeed(`{
		"domain":"n.example.com",
		"certFile":"/c.pem",
		"keyFile":"/k.pem",
		"authUser":"svc",
		"authPass":"svcpass",
		"clients":[{"email":"a@x","enable":true}]
	}`, "shared-seed")
	master := &model.Inbound{Id: 15, Enable: true, Port: 8443, Protocol: model.Naive, Settings: settings}
	node := &model.Inbound{Id: 3, Enable: true, Port: 8443, Protocol: model.Naive, Settings: settings}
	a, ok := InstanceFromInbound(master, []byte("master-secret"))
	if !ok || !a.Enabled {
		t.Fatal("master instance")
	}
	b, ok := InstanceFromInbound(node, []byte("node-secret"))
	if !ok || !b.Enabled {
		t.Fatal("node instance")
	}
	pair := InboundAuthPair([]byte("master-secret"), master, "a@x")
	if !strings.Contains(a.ConfigText, pair.User) || !strings.Contains(b.ConfigText, pair.User) {
		t.Fatalf("seeded user %q missing from Caddyfile", pair.User)
	}
}
