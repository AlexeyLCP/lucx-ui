// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)

// Rotation must persist a fresh per-client salt and change only that client's
// pair (#272): the other client's link survives, the rotated one differs from
// the legacy derivation. The naive core itself does not have to come up in
// the test host — the pair is derived from the persisted settings.
func TestRotateNaiveInboundClientRotatesOnlyTheTarget(t *testing.T) {
	dbtest.InitDB(t, filepath.Join(t.TempDir(), "x-ui.db"))

	settings := `{"domain":"n.example.test","port":8443,"clients":[` +
		`{"email":"a@x","enable":true},{"email":"b@x","enable":true}]}`
	ib := &model.Inbound{UserId: 1, Remark: "nv", Port: 8443, Protocol: model.Naive, Settings: settings, Enable: true}
	if err := database.GetDB().Create(ib).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}

	// The service derives through the panel secret from settings (self-seeded
	// default) — capture the same one for comparisons.
	svc := &TunnelService{}
	panelSecret, err := svc.settingService.GetSecret()
	if err != nil {
		t.Fatal(err)
	}
	legacyA := tunnel.InboundAuthPair(panelSecret, ib, "a@x")
	legacyB := tunnel.InboundAuthPair(panelSecret, ib, "b@x")
	if legacyA.User == "" || legacyB.User == "" {
		t.Fatalf("legacy pairs must derive: %+v %+v", legacyA, legacyB)
	}

	pair, err := svc.RotateNaiveInboundClient(ib.Id, "a@x")
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}
	if pair == legacyA {
		t.Fatal("rotation must change the rotated client's pair")
	}

	var stored model.Inbound
	if err := database.GetDB().First(&stored, ib.Id).Error; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stored.Settings, `"credSalt"`) {
		t.Fatalf("rotation salt was not persisted: %s", stored.Settings)
	}
	if got := tunnel.InboundAuthPair(panelSecret, &stored, "a@x"); got != pair {
		t.Fatalf("re-derived pair after persist = %+v, want %+v", got, pair)
	}
	if got := tunnel.InboundAuthPair(panelSecret, &stored, "b@x"); got != legacyB {
		t.Fatalf("rotation must not touch the other client: got %+v, want %+v", got, legacyB)
	}

	if _, err := svc.RotateNaiveInboundClient(ib.Id, "missing@x"); err == nil {
		t.Fatal("rotating an absent client must fail")
	}
	if _, err := svc.RotateNaiveInboundClient(ib.Id, ""); err == nil {
		t.Fatal("rotating an empty email must fail")
	}
}
