// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
)

// TriggerMrttDesiredSync rewrites every mrtt inbound's desired.json after a
// committed panel mutation. The periodic reconcile remains the recovery path
// (and the expirations' enforcer — disabled/expired clients must disappear
// from the file even with no new mutations).
func TriggerMrttDesiredSync() {
	// Fast path in the caller's goroutine: without an mrtt inbound there is
	// nothing to rewrite, and spawning a background query would race the gorm
	// callback registry with tests that register callbacks around mutations.
	var probe []int
	if err := database.GetDB().Model(&model.Inbound{}).Select("id").Where("protocol = ?", model.Mrtt).Limit(1).Find(&probe).Error; err != nil || len(probe) == 0 {
		return
	}
	done := database.BeginBackgroundDB()
	common.GoRecover("mrtt-desired-sync", func() {
		defer done()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := SyncMrttDesired(ctx); err != nil {
			logger.Warning("mrtt desired immediate sync:", err)
		}
	})
}

// SyncMrttDesired regenerates desired.json per enabled mrtt inbound from the
// attached clients. The server polls the file every 3s, so membership
// changes converge without a process restart.
func SyncMrttDesired(ctx context.Context) error {
	secret, err := (&SettingService{}).GetSecret()
	if err != nil || len(secret) == 0 {
		return err
	}
	// LUCX-HOOK: cheap existence probe first — a panel without mrtt inbounds
	// must not pay a whole-row scan on every client mutation.
	var probe []int
	if err := database.GetDB().WithContext(ctx).Model(&model.Inbound{}).Select("id").Where("protocol = ?", model.Mrtt).Limit(1).Find(&probe).Error; err != nil {
		return err
	}
	if len(probe) == 0 {
		return nil
	}
	var inbounds []*model.Inbound
	if err := database.GetDB().WithContext(ctx).Where("protocol = ?", model.Mrtt).Find(&inbounds).Error; err != nil {
		return err
	}
	var firstErr error
	for _, ib := range inbounds {
		if ib == nil || ib.NodeID != nil {
			continue
		}
		if err := writeMrttDesired(secret, ib); err != nil {
			logger.Warning("mrtt desired: inbound", ib.Id, "sync failed:", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// writeMrttDesired renders the members file atomically. Disabled inbound →
// an empty file (every member revoked; the instance is stopped anyway).
func writeMrttDesired(secret []byte, ib *model.Inbound) error {
	cfg, ok := tunnel.MrttConfigFromInbound(ib)
	if !ok {
		return nil
	}
	var clients []model.Client
	if ib.Enable {
		var err error
		clients, err = (&ClientService{}).ListForInbound(nil, ib.Id)
		if err != nil {
			return err
		}
		// Quota-exhausted members are deactivated (csqtt wantActive rule).
		kept := clients[:0]
		for _, c := range clients {
			if !c.Enable || c.TotalGB <= 0 {
				kept = append(kept, c)
				continue
			}
			traffic, trafficErr := (&InboundService{}).GetClientTrafficByEmail(c.Email)
			if trafficErr == nil && traffic != nil && traffic.Up+traffic.Down >= c.TotalGB {
				continue
			}
			kept = append(kept, c)
		}
		clients = kept
	}
	desired, err := tunnel.MrttDesiredJSON(secret, ib, clients)
	if err != nil {
		return err
	}
	dir := cfg.ResolveConfigDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := cfg.DesiredPath()
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, desired, 0o600); err != nil {
		return err
	}
	// The poller reads every 3s; a same-dir rename keeps it from seeing a
	// half-written file.
	return os.Rename(tmp, filepath.Clean(path))
}
