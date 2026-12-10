// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"github.com/mhsanaei/3x-ui/v3/internal/common"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)


func validateFreeTurnInbound(inbound *model.Inbound) error {
	if inbound == nil || inbound.Protocol != model.FreeTurn {
		return nil
	}
	cfg, ok := tunnel.FreeTurnConfigFromInbound(inbound)
	if !ok {
		return common.NewError("FreeTurn: invalid settings JSON")
	}
	if err := cfg.Validate(); err != nil {
		return common.NewError("FreeTurn: ", err)
	}
	return nil
}

// reconcileFreeTurnInbounds keeps the sidecar allowlist in sync with the
// panel's shared client registry. FreeTurn hot-reloads clients.json, so client
// enable/disable operations do not restart the relay process.
func (s *TunnelService) reconcileFreeTurnInbounds() {
	secret, err := s.settingService.GetSecret()
	if err != nil || len(secret) == 0 {
		logger.Warning("tunnel: freeturn reconcile skipped: panel secret unavailable")
		return
	}
	inbounds, err := s.inboundService.GetAllInbounds()
	if err != nil {
		logger.Warning("tunnel: freeturn inbound list failed:", err)
		return
	}
	var want []tunnel.Instance
	for _, ib := range inbounds {
		if ib == nil || ib.Protocol != model.FreeTurn || ib.NodeID != nil {
			continue
		}
		clients, err := s.inboundService.ListClientsForInbound(ib.Id)
		if err != nil {
			logger.Warning("tunnel: freeturn clients list failed for inbound", ib.Id, ":", err)
			return
		}
		inst, ok := tunnel.FreeTurnInstanceFromInbound(ib, clients, secret)
		if ok {
			want = append(want, inst)
		}
	}
	tunnel.GetManager().ReconcileFreeTurn(want)
}
