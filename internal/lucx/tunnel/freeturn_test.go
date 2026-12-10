// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func testFreeTurnInbound(id int, settings string) *model.Inbound {
	return &model.Inbound{
		Id:       id,
		Protocol: model.FreeTurn,
		Enable:   true,
		Listen:   "0.0.0.0",
		Port:     3478,
		Settings: settings,
	}
}

func testFreeTurnSettings(provider, callLinks string) string {
	value := map[string]any{
		"mode":        "tcp",
		"connect":     "127.0.0.1:10000",
		"provider":    provider,
		"obfProfile":  "none",
		"obfKey":      "",
		"obfTimingMs": 0,
		"clientListen": "127.0.0.1:9000",
		"callLinks":   callLinks,
	}
	payload, _ := json.Marshal(value)
	return string(payload)
}

func withFreeTurnTempDir(t *testing.T) string {
	t.Helper()
	old := tunnelDir
	root := t.TempDir()
	tunnelDir = func() string { return root }
	t.Cleanup(func() { tunnelDir = old })
	return root
}

func TestFreeTurnConfigValidate(t *testing.T) {
	cfg := FreeTurnConfig{
		Mode: "tcp", Connect: "127.0.0.1:10000", Provider: "direct",
		ObfProfile: "none", ClientListen: "127.0.0.1:9000",
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid direct config rejected: %v", err)
	}

	cfg.Mode = "both"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected invalid backend mode to be rejected")
	}

	cfg.Mode = "tcp"
	cfg.Provider = "vk"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected VK provider without invitations to be rejected")
	}
	cfg.CallLinks = "alice@example.com=https://vk.ru/call/join/test-invite"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid VK invitation rejected: %v", err)
	}

	cfg.ObfProfile = "rtpopus3"
	cfg.ObfKey = strings.Repeat("a", 64)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid obfuscation config rejected: %v", err)
	}
	cfg.ObfKey = "not-a-key"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected malformed obfuscation key to be rejected")
	}
}

func TestFreeTurnClientIDStableAndScoped(t *testing.T) {
	secret := []byte("panel-secret")
	ib := testFreeTurnInbound(41, testFreeTurnSettings("direct", ""))
	first := FreeTurnClientID(secret, ib, "alice@example.com")
	second := FreeTurnClientID(secret, ib, "ALICE@example.com")
	if first == "" || first != second {
		t.Fatalf("client ID is not stable across email case: %q / %q", first, second)
	}
	otherInbound := testFreeTurnInbound(42, testFreeTurnSettings("direct", ""))
	if got := FreeTurnClientID(secret, otherInbound, "alice@example.com"); got == first {
		t.Fatal("client ID must be scoped to its inbound")
	}
	if len(first) != 32 {
		t.Fatalf("expected 128-bit hex client ID, got %q", first)
	}
}

func TestFreeTurnShareURIUsesIndependentTransportAndMode(t *testing.T) {
	link := FreeTurnShareURI(FreeTurnShareConfig{
		Provider: "direct", Peer: "turn.example.com:3478",
		Transport: "udp", Mode: "tcp", ClientID: "0123456789abcdef0123456789abcdef",
		Listen: "127.0.0.1:9000", Name: "demo",
	})
	if !strings.HasPrefix(link, "freeturn://") {
		t.Fatalf("unexpected URI: %q", link)
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(link, "freeturn://"))
	if err != nil {
		t.Fatalf("decode share URI: %v", err)
	}
	var wire freeTurnURIWire
	if err := json.Unmarshal(payload, &wire); err != nil {
		t.Fatalf("decode URI JSON: %v", err)
	}
	if wire.Version != 1 || wire.Transport != "udp" || wire.Mode != "tcp" {
		t.Fatalf("transport/backend mode were conflated: %#v", wire)
	}
	if wire.ClientID == "" || wire.Peer != "turn.example.com:3478" {
		t.Fatalf("missing client or peer information: %#v", wire)
	}
}

func TestWriteFreeTurnClientsAtomicPrivateAllowlist(t *testing.T) {
	root := withFreeTurnTempDir(t)
	ib := testFreeTurnInbound(77, testFreeTurnSettings(
		"vk",
		"alice@example.com=https://vk.ru/call/join/alice\nbob@example.com=https://vk.ru/call/join/bob",
	))
	clients := []model.Client{
		{Email: "alice@example.com", Enable: true, Comment: "Alice"},
		{Email: "bob@example.com", Enable: true, Comment: "Bob"},
		{Email: "disabled@example.com", Enable: false, Comment: "Disabled"},
		{Email: "missing@example.com", Enable: true, Comment: "No invite"},
	}
	secret := []byte("panel-secret")
	path := filepath.Join(root, FreeTurnKey(ib.Id)+"-data", "clients.json")
	cfg, ok := FreeTurnConfigFromInbound(ib)
	if !ok {
		t.Fatal("could not parse test settings")
	}
	count, err := writeFreeTurnClients(path, ib, clients, secret, cfg)
	if err != nil {
		t.Fatalf("write allowlist: %v", err)
	}
	if count != 2 {
		t.Fatalf("expected only two invited enabled clients, got %d", count)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat allowlist: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("allowlist mode = %04o, want 0600", got)
	}
	payload, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read allowlist: %v", err)
	}
	var file freeTurnClientsFile
	if err := json.Unmarshal(payload, &file); err != nil {
		t.Fatalf("decode allowlist JSON: %v", err)
	}
	if len(file.Clients) != 2 {
		t.Fatalf("allowlist contains %d clients, want 2", len(file.Clients))
	}
	if _, ok := file.Clients[FreeTurnClientID(secret, ib, "alice@example.com")]; !ok {
		t.Fatal("Alice's client ID is missing from allowlist")
	}
	if _, ok := file.Clients[FreeTurnClientID(secret, ib, "missing@example.com")]; ok {
		t.Fatal("client without VK invitation must not be admitted")
	}
}

func TestFreeTurnInstanceFromInboundBuildsServerArgs(t *testing.T) {
	root := withFreeTurnTempDir(t)
	ib := testFreeTurnInbound(88, testFreeTurnSettings("direct", ""))
	clients := []model.Client{{Email: "alice@example.com", Enable: true}}
	inst, ok := FreeTurnInstanceFromInbound(ib, clients, []byte("panel-secret"))
	if !ok {
		t.Fatal("valid FreeTurn inbound was not recognized")
	}
	if inst.Core != FreeTurn || inst.Key != FreeTurnKey(ib.Id) || !inst.Enabled {
		t.Fatalf("unexpected instance identity: %#v", inst)
	}
	if inst.ProbePort != 0 {
		t.Fatalf("UDP sidecar must not use a TCP probe, got %d", inst.ProbePort)
	}
	args := strings.Join(inst.Args, " ")
	for _, want := range []string{"-listen 0.0.0.0:3478", "-connect 127.0.0.1:10000", "-mode tcp", "-clients-file"} {
		if !strings.Contains(args, want) {
			t.Fatalf("server args %q do not contain %q", args, want)
		}
	}
	if !strings.Contains(args, filepath.Join(root, FreeTurnKey(ib.Id)+"-data", "clients.json")) {
		t.Fatalf("clients-file path is not private per-inbound storage: %q", args)
	}
}
