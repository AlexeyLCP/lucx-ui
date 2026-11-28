// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"path/filepath"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/dbtest"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// The anytls users file is rendered from the inbound's settings JSON by
// AnytlsUsers on every TunnelJob reconcile tick: a toggle-disabled client must
// drop out of those settings, or the sidecar keeps serving him for as long as
// the operator never re-saves the inbound (tester report 28.11: "expired
// sessions seem to stick"). This pins the panel link of that chain: the
// disable-by-email toggle really lands in the JSON AnytlsUsers parses, and the
// second client survives untouched.
func TestSetClientEnableByEmail_DropsAnytlsUser(t *testing.T) {
	dbDir := t.TempDir()
	t.Setenv("XUI_DB_FOLDER", dbDir)
	dbtest.InitDB(t, filepath.Join(dbDir, "x-ui.db"))

	db := database.GetDB()
	ib := &model.Inbound{
		Tag: "anytls-ut", Enable: true, Port: 50891, Protocol: model.Anytls,
		StreamSettings: `{"security":"tls"}`,
		Settings: `{"clients":[
			{"email":"user-on@example.com","enable":true,"subId":"sub-a"},
			{"email":"user-off@example.com","enable":true,"subId":"sub-b"}
		]}`,
	}
	if err := db.Create(ib).Error; err != nil {
		t.Fatalf("create inbound: %v", err)
	}

	clientSvc := ClientService{}
	inboundSvc := InboundService{}
	clients, err := inboundSvc.GetClients(ib)
	if err != nil {
		t.Fatalf("GetClients: %v", err)
	}
	if err := clientSvc.SyncInbound(nil, ib.Id, clients); err != nil {
		t.Fatalf("SyncInbound: %v", err)
	}

	var links int64
	if err := db.Raw(`SELECT COUNT(*) FROM client_inbounds ci
		JOIN clients c ON c.id = ci.client_id
		WHERE ci.inbound_id = ? AND c.email IN ('user-on@example.com','user-off@example.com')`, ib.Id).Scan(&links).Error; err != nil {
		t.Fatalf("count links: %v", err)
	}
	t.Logf("client_inbounds links after sync: %d", links)

	// CheckIsEnabledByEmail resolves the email through client_traffics —
	// seed the stats row like client creation does.
	if err := db.Create(&xray.ClientTraffic{InboundId: ib.Id, Email: "user-on@example.com", Enable: true}).Error; err != nil {
		t.Fatalf("seed traffic: %v", err)
	}

	if _, _, err := clientSvc.SetClientEnableByEmail(&inboundSvc, "user-on@example.com", false); err != nil {
		t.Fatalf("SetClientEnableByEmail: %v", err)
	}

	fresh, err := inboundSvc.GetInbound(ib.Id)
	if err != nil {
		t.Fatalf("GetInbound: %v", err)
	}
	secret, _ := (&SettingService{}).GetSecret()
	users := tunnel.AnytlsUsers(secret, fresh)
	if len(users) != 1 || users[0].Email != "user-off@example.com" {
		names := make([]string, 0, len(users))
		for _, u := range users {
			names = append(names, u.Email)
		}
		t.Fatalf("users after disable = %v, want only user-off@example.com", names)
	}
}
