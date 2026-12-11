// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/util/wirecodec"
	"github.com/mhsanaei/3x-ui/v3/internal/web/runtime"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

const anytlsNodeSettings = `{"password":"shared-pass","sni":"a.example.com","clients":[{"email":"u1@x","enable":true}]}`

// seedNodePanel serves the node API ReconcileNode needs, advertises a caps
// header, and records the settings of every inbound update it accepts.
type seedNodePanel struct {
	*httptest.Server
	mu       sync.Mutex
	caps     string
	reject   bool
	settings []string
}

func newSeedNodePanel(t *testing.T, caps string) *seedNodePanel {
	t.Helper()
	p := &seedNodePanel{caps: caps}
	writeOK := func(w http.ResponseWriter, obj any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "msg": "", "obj": obj})
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/panel/api/inbounds/list", func(w http.ResponseWriter, _ *http.Request) {
		p.mu.Lock()
		w.Header().Set(wirecodec.CapsHeader, p.caps)
		p.mu.Unlock()
		writeOK(w, []map[string]any{{"id": 31, "tag": "node-anytls"}})
	})
	mux.HandleFunc("/panel/api/inbounds/update/", func(w http.ResponseWriter, r *http.Request) {
		p.mu.Lock()
		reject := p.reject
		p.mu.Unlock()
		_ = r.ParseForm()
		if reject {
			http.Error(w, `{"success":false,"msg":"settings refused"}`, http.StatusBadRequest)
			return
		}
		p.mu.Lock()
		p.settings = append(p.settings, r.PostForm.Get("settings"))
		p.mu.Unlock()
		writeOK(w, nil)
	})
	mux.HandleFunc("/panel/api/inbounds/del/", func(w http.ResponseWriter, _ *http.Request) { writeOK(w, nil) })
	p.Server = httptest.NewServer(mux)
	t.Cleanup(p.Close)
	return p
}

func (p *seedNodePanel) pushed() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.settings...)
}

func (p *seedNodePanel) setReject(v bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reject = v
}

func seededAnytlsNodeInbound(t *testing.T, caps string) (*seedNodePanel, *model.Node, *model.Inbound) {
	t.Helper()
	setupConflictDB(t)
	p := newSeedNodePanel(t, caps)
	node := reconcileTestNode(t, p.Server, "anytls-node", "all", nil)
	seedInboundConflictNode(t, "node-anytls", "", 8443, model.Anytls, ``, anytlsNodeSettings, &node.Id)
	var ib model.Inbound
	if err := database.GetDB().Where("tag = ?", "node-anytls").First(&ib).Error; err != nil {
		t.Fatalf("load inbound: %v", err)
	}
	return p, node, &ib
}

func reloadTag(t *testing.T, tag string) model.Inbound {
	t.Helper()
	var ib model.Inbound
	if err := database.GetDB().Where("tag = ?", tag).First(&ib).Error; err != nil {
		t.Fatalf("reload inbound %q: %v", tag, err)
	}
	return ib
}

// A node that renders per-user AnyTLS passwords gets the inbound's authSeed
// with the reconcile push, and the master keeps it from then on — its
// subscription may hand out seed-derived passwords only once the node serves
// them. The seed is the only change; a second reconcile neither pushes again
// nor rotates it.
func TestReconcileNode_SeedsAnytlsOnCapableNode(t *testing.T) {
	p, node, _ := seededAnytlsNodeInbound(t, tunnel.AnytlsUsersCap)
	svc := InboundService{}
	rt := runtime.NewRemote(node, nil)
	if err := svc.ReconcileNode(context.Background(), rt, node); err != nil {
		t.Fatalf("ReconcileNode: %v", err)
	}

	pushed := p.pushed()
	if len(pushed) != 1 {
		t.Fatalf("node updates = %d, want 1", len(pushed))
	}
	seed := tunnel.AuthSeed(pushed[0])
	if seed == "" {
		t.Fatalf("the push carried no authSeed: %s", pushed[0])
	}
	if row := reloadTag(t, "node-anytls"); row.Settings != pushed[0] {
		t.Fatalf("master row differs from what the node took:\nrow:    %s\npushed: %s", row.Settings, pushed[0])
	}

	if err := svc.ReconcileNode(context.Background(), rt, node); err != nil {
		t.Fatalf("second ReconcileNode: %v", err)
	}
	if got := len(p.pushed()); got != 1 {
		t.Fatalf("second reconcile pushed again: %d updates, want 1", got)
	}
	if got := tunnel.AuthSeed(reloadTag(t, "node-anytls").Settings); got != seed {
		t.Fatalf("seed rotated on the second reconcile: %q, want %q", got, seed)
	}
}

// A node that does not advertise anytls-users (an older build, or a binary
// without -users-file) serves only the shared password, so nothing is minted
// for it and the push carries the settings verbatim.
func TestReconcileNode_NoAnytlsSeedWithoutCap(t *testing.T) {
	for _, caps := range []string{"", wirecodec.NodeCaps} {
		t.Run("caps="+caps, func(t *testing.T) {
			p, node, ib := seededAnytlsNodeInbound(t, caps)
			if err := (&InboundService{}).ReconcileNode(context.Background(), runtime.NewRemote(node, nil), node); err != nil {
				t.Fatalf("ReconcileNode: %v", err)
			}
			for i, settings := range p.pushed() {
				if tunnel.AuthSeed(settings) != "" {
					t.Fatalf("push %d carried a seed to a node without the capability: %s", i, settings)
				}
			}
			if row := reloadTag(t, "node-anytls"); row.Settings != ib.Settings {
				t.Fatalf("master row changed:\ngot:  %s\nwant: %s", row.Settings, ib.Settings)
			}
		})
	}
}

// Settings that are not a JSON object are never seeded: a rewrite would
// replace them with the seed alone.
func TestReconcileNode_NoAnytlsSeedForUnparseableSettings(t *testing.T) {
	setupConflictDB(t)
	p := newSeedNodePanel(t, tunnel.AnytlsUsersCap)
	node := reconcileTestNode(t, p.Server, "anytls-broken", "all", nil)
	seedInboundConflictNode(t, "node-anytls", "", 8443, model.Anytls, ``, `{"clients":[`, &node.Id)

	if err := (&InboundService{}).ReconcileNode(context.Background(), runtime.NewRemote(node, nil), node); err != nil {
		t.Fatalf("ReconcileNode: %v", err)
	}
	if row := reloadTag(t, "node-anytls"); row.Settings != `{"clients":[` {
		t.Fatalf("master row changed:\ngot:  %s\nwant: {\"clients\":[", row.Settings)
	}
	for i, settings := range p.pushed() {
		if tunnel.AuthSeed(settings) != "" {
			t.Fatalf("push %d carried a seed into unparseable settings: %s", i, settings)
		}
	}
}

// The traffic-sync trigger: a capable node holding a seedless AnyTLS inbound
// asks for a seed; once seeded — or without the capability, or without any
// AnyTLS inbound — it does not.
func TestNodeNeedsAnytlsSeed(t *testing.T) {
	t.Run("capable node, seedless inbound", func(t *testing.T) {
		_, node, ib := seededAnytlsNodeInbound(t, tunnel.AnytlsUsersCap)
		svc := &InboundService{}
		rt := runtime.NewRemote(node, nil)
		if !svc.NodeNeedsAnytlsSeed(rt, node.Id) {
			t.Fatal("a seedless inbound on an anytls-users node needs a seed")
		}
		seeded, _ := tunnel.EnsureAuthSeed(ib.Settings)
		if err := database.GetDB().Model(&model.Inbound{}).Where("id = ?", ib.Id).
			Update("settings", seeded).Error; err != nil {
			t.Fatalf("seed the row: %v", err)
		}
		if svc.NodeNeedsAnytlsSeed(rt, node.Id) {
			t.Fatal("a seeded inbound needs no seed")
		}
	})
	t.Run("node without the capability", func(t *testing.T) {
		_, node, _ := seededAnytlsNodeInbound(t, "")
		if (&InboundService{}).NodeNeedsAnytlsSeed(runtime.NewRemote(node, nil), node.Id) {
			t.Fatal("a node without the anytls-users cap needs no seed")
		}
	})
	t.Run("no anytls inbound", func(t *testing.T) {
		setupConflictDB(t)
		if (&InboundService{}).NodeNeedsAnytlsSeed(runtime.NewRemote(&model.Node{Id: 999, Name: "quiet"}, nil), 999) {
			t.Fatal("no inbound, no seed needed")
		}
	})
}

// The master keeps the seed only after the node took it: while the node
// refuses the push the subscription keeps serving the shared password.
func TestReconcileNode_AnytlsSeedKeptOnlyAfterNodeTookIt(t *testing.T) {
	p, node, ib := seededAnytlsNodeInbound(t, tunnel.AnytlsUsersCap)
	p.setReject(true)
	svc := InboundService{}
	rt := runtime.NewRemote(node, nil)
	if err := svc.ReconcileNode(context.Background(), rt, node); err == nil {
		t.Fatal("ReconcileNode: want the node's refusal, got nil")
	}
	if row := reloadTag(t, "node-anytls"); row.Settings != ib.Settings {
		t.Fatalf("a refused push still changed the master row:\ngot:  %s\nwant: %s", row.Settings, ib.Settings)
	}

	p.setReject(false)
	if err := svc.ReconcileNode(context.Background(), rt, node); err != nil {
		t.Fatalf("ReconcileNode after the node recovered: %v", err)
	}
	if got := tunnel.AuthSeed(reloadTag(t, "node-anytls").Settings); got == "" {
		t.Fatal("the accepted push did not leave its seed on the master row")
	}
}

// The seed is swapped in only against the settings it was minted from: a row
// edited meanwhile keeps the edit and is seeded from it on a later tick.
func TestKeepNodeAnytlsSeed_SwapsOnlyTheMintedRow(t *testing.T) {
	_, _, ib := seededAnytlsNodeInbound(t, tunnel.AnytlsUsersCap)
	db := database.GetDB()
	stale := *ib
	edited := `{"password":"rotated-pass","sni":"a.example.com","clients":[{"email":"u1@x","enable":true}]}`
	if err := db.Model(&model.Inbound{}).Where("id = ?", ib.Id).Update("settings", edited).Error; err != nil {
		t.Fatalf("edit the row: %v", err)
	}

	keepNodeAnytlsSeed(&stale, stale.Settings+` `)
	if row := reloadTag(t, "node-anytls"); row.Settings != edited {
		t.Fatalf("a stale swap overwrote the edit:\ngot:  %s\nwant: %s", row.Settings, edited)
	}

	fresh := reloadTag(t, "node-anytls")
	seeded, _ := tunnel.EnsureAuthSeed(fresh.Settings)
	keepNodeAnytlsSeed(&fresh, seeded)
	if row := reloadTag(t, "node-anytls"); tunnel.AuthSeed(row.Settings) == "" || row.Settings != seeded {
		t.Fatalf("the current row was not seeded:\ngot:  %s\nwant: %s", row.Settings, seeded)
	}
}

// The node keeps a pushed seed: its update path restores authSeed when the
// submitted settings lack it (the node's own form does not carry the key), and
// the users file then serves the seed-derived password the master's
// subscription hands out next to the panel's own one.
func TestNormalizeLucxSidecarsOnUpdate_KeepsPushedAnytlsSeed(t *testing.T) {
	setupConflictDB(t)
	seeded, _ := tunnel.EnsureAuthSeed(anytlsNodeSettings)
	var form map[string]any
	if err := json.Unmarshal([]byte(seeded), &form); err != nil {
		t.Fatalf("decode seeded settings: %v", err)
	}
	delete(form, "authSeed")
	submitted, _ := json.Marshal(form)
	old := &model.Inbound{Id: 5, Tag: "node-anytls", Enable: true, Port: 8443, Protocol: model.Anytls, Settings: seeded}
	inbound := &model.Inbound{Id: 5, Tag: "node-anytls", Enable: true, Port: 8443, Protocol: model.Anytls, Settings: string(submitted)}

	if err := (&InboundService{FromNodeSync: true}).normalizeLucxSidecarsOnUpdate(inbound, old); err != nil {
		t.Fatalf("normalizeLucxSidecarsOnUpdate: %v", err)
	}
	if got := tunnel.AuthSeed(inbound.Settings); got != tunnel.AuthSeed(seeded) {
		t.Fatalf("the node dropped the pushed seed: got %q, want %q", got, tunnel.AuthSeed(seeded))
	}
	secret, _ := (&SettingService{}).GetSecret()
	users := tunnel.AnytlsUsers(secret, inbound)
	if len(users) != 1 || users[0].Email != "u1@x" || users[0].SeedlessPassword == "" {
		t.Fatalf("users file lines = %+v, want u1@x with both derivations", users)
	}
	if users[0].Password != tunnel.InboundAuthPair(secret, inbound, "u1@x").Pass {
		t.Fatalf("the master's link password is not the one the node serves: %q vs %q",
			tunnel.InboundAuthPair(secret, inbound, "u1@x").Pass, users[0].Password)
	}
}

// A snapshot fetched before the seed push landed reports the inbound without
// the authSeed. Adopting it verbatim would drop the seed the master keeps and
// rotate every per-user password on the next reconcile.
func TestSetRemoteTraffic_KeepsAuthSeedOverStaleSnapshot(t *testing.T) {
	db := initTrafficTestDB(t)
	svc := &InboundService{}
	seedNodeRow(t, db, &model.Node{Id: 1, Name: "n1", Address: "127.0.0.1", Port: 2096, ApiToken: "tok", Enable: true})
	createNodeInboundWithClient(t, db, 1, "n1-in", 41001, "svc@x")
	seeded, _ := tunnel.EnsureAuthSeed(`{"password":"shared-pass","clients":[{"email":"svc@x","enable":true}]}`)
	if err := db.Model(&model.Inbound{}).Where("tag = ?", "n1-in").Update("settings", seeded).Error; err != nil {
		t.Fatalf("seed the row: %v", err)
	}

	syncNodeWithSettings(t, svc, 1, "n1-in", `{"password":"shared-pass","clients":[{"email":"svc@x","enable":true}]}`,
		xray.ClientTraffic{Email: "svc@x", Enable: true})

	if got := tunnel.AuthSeed(reloadTag(t, "n1-in").Settings); got != tunnel.AuthSeed(seeded) {
		t.Fatalf("a stale snapshot dropped the seed: got %q, want %q", got, tunnel.AuthSeed(seeded))
	}
}

// A row that never had a seed adopts the node's settings unchanged — no seed
// is invented on the adoption path.
func TestSetRemoteTraffic_AdoptsSettingsWithoutInventingASeed(t *testing.T) {
	db := initTrafficTestDB(t)
	svc := &InboundService{}
	seedNodeRow(t, db, &model.Node{Id: 1, Name: "n1", Address: "127.0.0.1", Port: 2096, ApiToken: "tok", Enable: true})
	createNodeInboundWithClient(t, db, 1, "n1-in", 41001, "svc@x")

	snapshot := `{"password":"shared-pass","clients":[{"email":"svc@x","enable":true}]}`
	syncNodeWithSettings(t, svc, 1, "n1-in", snapshot, xray.ClientTraffic{Email: "svc@x", Enable: true})

	if row := reloadTag(t, "n1-in"); row.Settings != snapshot {
		t.Fatalf("adopted settings:\ngot:  %s\nwant: %s", row.Settings, snapshot)
	}
}
