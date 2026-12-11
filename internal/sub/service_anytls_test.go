// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package sub

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

// Each subscriber gets an AnyTLS link with their own password — the one the
// server's users file holds — once the binary supports it; before that the
// shared password. A client the server doesn't list gets no link at all
// (TestGetSubs_Anytls_DisabledClientGetsNoLink).
func TestGetSubs_Anytls_PerUserPassword(t *testing.T) {
	initSubDB(t)
	db := database.GetDB()
	ib := &model.Inbound{
		UserId: 1, Tag: "anytls-in", Enable: true, Port: 443, Remark: "Anytls", Protocol: model.Anytls,
		Settings: `{"password":"shared-pass","sni":"a.example.com",` +
			`"clients":[{"email":"u1@x","enable":true},{"email":"u2@x","enable":true}]}`,
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ email, sub string }{{"u1@x", "s1"}, {"u2@x", "s2"}} {
		rec := &model.ClientRecord{Email: c.email, SubID: c.sub, Enable: true}
		if err := db.Create(rec).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Create(&model.ClientInbound{ClientId: rec.Id, InboundId: ib.Id}).Error; err != nil {
			t.Fatal(err)
		}
	}
	link := func(subID string) string {
		links, _, _, _, err := NewSubService("").GetSubs(subID, "sub.example.com")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(links, "\n")
	}

	restore := tunnel.SetAnytlsCapsForTest(false, false)
	if got := link("s1"); !strings.HasPrefix(got, "anytls://shared-pass@") {
		t.Fatalf("old binary: want the shared password, got %q", got)
	}
	restore()

	defer tunnel.SetAnytlsCapsForTest(true, true)()
	secret, err := (&service.SettingService{}).GetSecret()
	if err != nil || len(secret) == 0 {
		t.Fatalf("secret: %v", err)
	}
	users := tunnel.AnytlsUsers(secret, ib)
	if len(users) != 2 {
		t.Fatalf("server users = %+v", users)
	}
	l1, l2 := link("s1"), link("s2")
	if !strings.HasPrefix(l1, "anytls://"+users[0].Password+"@") || !strings.HasPrefix(l2, "anytls://"+users[1].Password+"@") {
		t.Fatalf("links don't carry the server's per-user passwords:\n%s\n%s", l1, l2)
	}
	if strings.Contains(l1+l2, "shared-pass") || l1 == l2 {
		t.Fatalf("per-user links leak or share the password:\n%s\n%s", l1, l2)
	}
	if !strings.Contains(l1, "sni=a.example.com") {
		t.Fatalf("link lost its sni: %s", l1)
	}
}

// A client the server no longer lists — switched off by the expiry job or by
// hand — gets NO AnyTLS link. The per-user password is gone, and the old
// fallback served the shared inbound password instead, which the server never
// revokes: an expired subscriber re-fetching his subscription (Андрей,
// lucx.399) was re-armed with a working credential on every refresh.
func TestGetSubs_Anytls_DisabledClientGetsNoLink(t *testing.T) {
	for _, usersFile := range []bool{true, false} {
		t.Run(fmt.Sprintf("usersFile=%v", usersFile), func(t *testing.T) {
			initSubDB(t)
			db := database.GetDB()
			ib := &model.Inbound{
				UserId: 1, Tag: "anytls-in", Enable: true, Port: 443, Remark: "Anytls", Protocol: model.Anytls,
				Settings: `{"password":"shared-pass","sni":"a.example.com",` +
					`"clients":[{"email":"u1@x","enable":true},{"email":"u2@x","enable":true}]}`,
			}
			if err := db.Create(ib).Error; err != nil {
				t.Fatal(err)
			}
			for _, c := range []struct{ email, sub string }{{"u1@x", "s1"}, {"u2@x", "s2"}} {
				rec := &model.ClientRecord{Email: c.email, SubID: c.sub, Enable: true}
				if err := db.Create(rec).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Create(&model.ClientInbound{ClientId: rec.Id, InboundId: ib.Id}).Error; err != nil {
					t.Fatal(err)
				}
			}
			link := func(subID string) string {
				links, _, _, _, err := NewSubService("").GetSubs(subID, "sub.example.com")
				if err != nil {
					t.Fatal(err)
				}
				return strings.Join(links, "\n")
			}
			defer tunnel.SetAnytlsCapsForTest(usersFile, usersFile)()

			if !strings.HasPrefix(link("s2"), "anytls://") {
				t.Fatalf("an enabled client must get his link, got %q", link("s2"))
			}

			// What disableInvalidClients does to an expired client: the stats
			// row and the stored settings entry both flip to enable=false.
			if err := db.Model(&model.ClientRecord{}).Where("email = ?", "u2@x").Update("enable", false).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&model.Inbound{}).Where("id = ?", ib.Id).
				Update("settings", `{"password":"shared-pass","sni":"a.example.com",`+
					`"clients":[{"email":"u1@x","enable":true},{"email":"u2@x","enable":false}]}`).Error; err != nil {
				t.Fatal(err)
			}

			if got := link("s2"); strings.Contains(got, "anytls://") {
				t.Fatalf("a disabled client got a working link (the shared password is never revoked): %q", got)
			}
			if got := link("s1"); !strings.HasPrefix(got, "anytls://") {
				t.Fatalf("the other client lost his link: %q", got)
			}
		})
	}
}

// A node-hosted AnyTLS inbound gets per-user links too — but only when the
// node's learned panelVersion proves its sidecar takes a users file (lucx.342
// and later). Older or unknown node versions stay on the shared password,
// which such an older binary accepts and nothing else.
func TestGetSubs_Anytls_NodePanelVersionGate(t *testing.T) {
	initSubDB(t)
	db := database.GetDB()
	node := &model.Node{Name: "de-fra-1", Address: "node1.example.com", Port: 2053, PanelVersion: "v3.11.0-lucx.368"}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	seed := "0123456789abcdef0123456789abcdef"
	ib := &model.Inbound{
		UserId: 1, Tag: "anytls-node-in", Enable: true, Port: 9443, Remark: "Anytls node", Protocol: model.Anytls,
		NodeID: &node.Id,
		Settings: `{"password":"shared-pass","sni":"a.example.com","authSeed":"` + seed + `",` +
			`"clients":[{"email":"nu1@x","enable":true}]}`,
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatal(err)
	}
	rec := &model.ClientRecord{Email: "nu1@x", SubID: "sn1", Enable: true}
	if err := db.Create(rec).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: rec.Id, InboundId: ib.Id}).Error; err != nil {
		t.Fatal(err)
	}
	link := func() string {
		links, _, _, _, err := NewSubService("").GetSubs("sn1", "sub.example.com")
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(links, "\n")
	}

	defer tunnel.SetAnytlsCapsForTest(true, true)()
	secret, err := (&service.SettingService{}).GetSecret()
	if err != nil || len(secret) == 0 {
		t.Fatalf("secret: %v", err)
	}
	users := tunnel.AnytlsUsers(secret, ib)
	if len(users) != 1 {
		t.Fatalf("server users = %+v", users)
	}

	if got := link(); !strings.HasPrefix(got, "anytls://"+users[0].Password+"@") {
		t.Fatalf("node %q: want the derived password, got %q", node.PanelVersion, got)
	}

	for _, stale := range []string{"v3.10.2-lucx.341", "v3.x.x", ""} {
		if err := db.Model(&model.Node{}).Where("id = ?", node.Id).Update("panel_version", stale).Error; err != nil {
			t.Fatal(err)
		}
		if got := link(); !strings.HasPrefix(got, "anytls://shared-pass@") {
			t.Fatalf("node panelVersion %q: want the shared password, got %q", stale, got)
		}
	}
}

// 369 regression (Андрей): a fresh node inbound is ADOPTED SEEDLESS — AnyTLS
// never gets an authSeed written, and per-user derivation on the master uses
// master-side HMAC inputs the node's users file cannot contain. A modern
// node version alone must NOT switch the link to per-user passwords: the
// shared password (always present in the node's -password-file) is served.
func TestGetSubs_Anytls_NodePanelVersionGateRequiresSeed(t *testing.T) {
	initSubDB(t)
	db := database.GetDB()
	node := &model.Node{Name: "de-fra-2", Address: "node2.example.com", Port: 2053, PanelVersion: "v3.11.0-lucx.369"}
	if err := db.Create(node).Error; err != nil {
		t.Fatal(err)
	}
	ib := &model.Inbound{
		UserId: 1, Tag: "anytls-node-seedless", Enable: true, Port: 9444, Remark: "Anytls node seedless", Protocol: model.Anytls,
		NodeID: &node.Id,
		Settings: `{"password":"node-shared-pass","sni":"a.example.com",` +
			`"clients":[{"email":"su1@x","enable":true}]}`,
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatal(err)
	}
	rec := &model.ClientRecord{Email: "su1@x", SubID: "ssn1", Enable: true}
	if err := db.Create(rec).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: rec.Id, InboundId: ib.Id}).Error; err != nil {
		t.Fatal(err)
	}
	defer tunnel.SetAnytlsCapsForTest(true, true)()

	links, _, _, _, err := NewSubService("").GetSubs("ssn1", "sub.example.com")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(links, "\n")
	if !strings.HasPrefix(got, "anytls://node-shared-pass@") {
		t.Fatalf("seedless node anytls must keep the shared password, got %q", got)
	}
	// And it must not be a derived value: anything else than the shared
	// password would be unusable on the node.
	if strings.Contains(got, "anytls://shared-pass@") {
		t.Fatalf("link leaked another inbound's shared password: %s", got)
	}
}

func TestParseLucxRelease(t *testing.T) {
	cases := map[string]int{
		"v3.11.0-lucx.368":             368,
		"3.11.0-lucx.368+dev+1d1128cf": 368,
		"V3.11.0-Lucx.342":             342,
		"v3.10.2-lucx.341":             341,
		"lucx.1":                       1,
		"v3.8.5":                       0,
		"lucx.x":                       0,
		"lucx.":                        0,
		"":                             0,
	}
	for version, want := range cases {
		if got := parseLucxRelease(version); got != want {
			t.Fatalf("parseLucxRelease(%q) = %d, want %d", version, got, want)
		}
	}
}
