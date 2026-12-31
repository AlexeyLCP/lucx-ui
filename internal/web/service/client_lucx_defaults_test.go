// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestFillProtocolDefaultsMintsTelemtAndWgosocksCreds(t *testing.T) {
	cs := &ClientService{}

	telemt := &model.Client{Email: "tg@x"}
	if err := cs.fillProtocolDefaults(telemt, &model.Inbound{
		Protocol: model.Telemt, Settings: `{"tlsDomain":"telegram.example"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(telemt.Secret, "ee") || !strings.HasSuffix(telemt.Secret, hex.EncodeToString([]byte("telegram.example"))) {
		t.Fatalf("telemt client secret = %q, want FakeTLS secret for telegram.example", telemt.Secret)
	}

	kept := &model.Client{Email: "tg2@x", Secret: "eekept"}
	if err := cs.fillProtocolDefaults(kept, &model.Inbound{Protocol: model.Telemt, Settings: `{"tlsDomain":"telegram.example"}`}); err != nil {
		t.Fatal(err)
	}
	if kept.Secret != "eekept" {
		t.Fatalf("existing telemt secret rotated to %q", kept.Secret)
	}

	wgo := &model.Client{Email: "socks@x"}
	if err := cs.fillProtocolDefaults(wgo, &model.Inbound{Protocol: model.Wgosocks, Settings: `{}`}); err != nil {
		t.Fatal(err)
	}
	if wgo.Login == "" || wgo.Password == "" {
		t.Fatalf("wgosocks client creds login=%q password=%q, want both minted", wgo.Login, wgo.Password)
	}

	prevLogin, prevPassword := wgo.Login, wgo.Password
	if err := cs.fillProtocolDefaults(wgo, &model.Inbound{Protocol: model.Wgosocks, Settings: `{}`}); err != nil {
		t.Fatal(err)
	}
	if wgo.Login != prevLogin || wgo.Password != prevPassword {
		t.Fatal("existing wgosocks login/password must not rotate")
	}

	// Renaming/editing a wgosocks client whose payload omits login must reuse the stored login.
	renamed := &model.Client{Email: "new@x", Password: "pw1"}
	wgoInbound := &model.Inbound{
		Protocol: model.Wgosocks,
		Settings: `{"clients":[{"email":"old@x","login":"phobos-login","password":"pw1"}]}`,
	}
	if err := cs.fillProtocolDefaultsAgainstExisting(renamed, wgoInbound, nil, "old@x"); err != nil {
		t.Fatal(err)
	}
	if renamed.Login != "phobos-login" {
		t.Fatalf("wgosocks login after rename/edit = %q, want %q", renamed.Login, "phobos-login")
	}
}

func TestUpdatePreservesWgosocksLoginPerInboundWithoutLeaking(t *testing.T) {
	setupBulkDB(t)
	startSerializedWriter(t)

	db := database.GetDB()
	wgo1 := &model.Inbound{
		UserId:   1,
		Remark:   "wgo-1",
		Enable:   true,
		Port:     45501,
		Protocol: model.Wgosocks,
		Tag:      "inbound-wgo-1",
		Settings: `{"key":"secret1","masking":"none","idleTimeout":60,"maxClients":16,"clients":[{"email":"multi@x","login":"login-one","password":"pw1","enable":true}]}`,
	}
	wgo2 := &model.Inbound{
		UserId:   1,
		Remark:   "wgo-2",
		Enable:   true,
		Port:     45502,
		Protocol: model.Wgosocks,
		Tag:      "inbound-wgo-2",
		Settings: `{"key":"secret2","masking":"none","idleTimeout":60,"maxClients":16,"clients":[{"email":"multi@x","login":"login-two","password":"pw1","enable":true}]}`,
	}
	vlessIb := &model.Inbound{
		UserId:   1,
		Remark:   "vless-1",
		Enable:   true,
		Port:     45503,
		Protocol: model.VLESS,
		Tag:      "inbound-vless-1",
		Settings: `{"clients":[{"email":"multi@x","id":"11111111-2222-4333-8444-555555555555","enable":true}]}`,
	}
	for _, ib := range []*model.Inbound{wgo1, wgo2, vlessIb} {
		if err := db.Create(ib).Error; err != nil {
			t.Fatalf("create inbound %s: %v", ib.Tag, err)
		}
	}
	rec := &model.ClientRecord{
		Email:    "multi@x",
		UUID:     "11111111-2222-4333-8444-555555555555",
		Password: "pw1",
		SubID:    "sub-multi-wgo",
		Enable:   true,
	}
	if err := db.Create(rec).Error; err != nil {
		t.Fatalf("create client record: %v", err)
	}
	for _, ib := range []*model.Inbound{wgo1, wgo2, vlessIb} {
		if err := db.Create(&model.ClientInbound{ClientId: rec.Id, InboundId: ib.Id}).Error; err != nil {
			t.Fatalf("link %s: %v", ib.Tag, err)
		}
	}

	if _, err := (&ClientService{}).UpdateByEmailJSON(&InboundService{}, "multi@x", []byte(`{"comment":"vip"}`)); err != nil {
		t.Fatalf("UpdateByEmailJSON: %v", err)
	}

	readLogin := func(ibID int) (string, bool) {
		var ib model.Inbound
		if err := db.First(&ib, ibID).Error; err != nil {
			t.Fatalf("reload inbound %d: %v", ibID, err)
		}
		var parsed struct {
			Clients []map[string]any `json:"clients"`
		}
		if err := json.Unmarshal([]byte(ib.Settings), &parsed); err != nil {
			t.Fatalf("unmarshal inbound %d settings: %v", ibID, err)
		}
		if len(parsed.Clients) != 1 {
			t.Fatalf("inbound %d clients count = %d, want 1", ibID, len(parsed.Clients))
		}
		v, ok := parsed.Clients[0]["login"]
		s, _ := v.(string)
		return s, ok
	}

	if got, _ := readLogin(wgo1.Id); got != "login-one" {
		t.Fatalf("wgo-1 login after update = %q, want %q", got, "login-one")
	}
	if got, _ := readLogin(wgo2.Id); got != "login-two" {
		t.Fatalf("wgo-2 login after update = %q, want %q", got, "login-two")
	}
	if got, has := readLogin(vlessIb.Id); has {
		t.Fatalf("vless inbound unexpectedly received leaked login %q", got)
	}

	// Single wgosocks-only client without a UUID must also update cleanly and keep its login.
	soloIb := &model.Inbound{
		UserId:   1,
		Remark:   "wgo-solo",
		Enable:   true,
		Port:     45504,
		Protocol: model.Wgosocks,
		Tag:      "inbound-wgo-solo",
		Settings: `{"key":"secret3","masking":"none","idleTimeout":60,"maxClients":16,"clients":[{"email":"solo-wgo@x","login":"solo-login","password":"pw2","enable":true}]}`,
	}
	if err := db.Create(soloIb).Error; err != nil {
		t.Fatalf("create solo wgosocks inbound: %v", err)
	}
	soloRec := &model.ClientRecord{Email: "solo-wgo@x", Password: "pw2", SubID: "sub-solo-wgo", Enable: true}
	if err := db.Create(soloRec).Error; err != nil {
		t.Fatalf("create solo wgosocks client: %v", err)
	}
	if err := db.Create(&model.ClientInbound{ClientId: soloRec.Id, InboundId: soloIb.Id}).Error; err != nil {
		t.Fatalf("link solo wgosocks client: %v", err)
	}
	if _, err := (&ClientService{}).UpdateByEmailJSON(&InboundService{}, "solo-wgo@x", []byte(`{"comment":"ok"}`)); err != nil {
		t.Fatalf("UpdateByEmailJSON solo wgosocks without UUID: %v", err)
	}
	if got, _ := readLogin(soloIb.Id); got != "solo-login" {
		t.Fatalf("solo wgosocks login after update = %q, want %q", got, "solo-login")
	}
}
