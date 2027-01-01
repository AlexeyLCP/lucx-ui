// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"sync"

	"github.com/mhsanaei/3x-ui/v3/internal/database"
	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel" // LUCX-HOOK: Naive service-credential share link
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
)

type SubLinkProvider interface {
	SubLinksForSubId(host, subId string) ([]string, error)
	HandImportSubLinksForSubId(host, subId string) ([]string, error)
	LinksForClient(host string, inbound *model.Inbound, email string) []string
	LinksForInbounds(host string, inbounds []*model.Inbound) []string
}

// ClientBatchLinkProvider lets LinkProvider render all links for one client
// across multiple inbounds with one host preload and primed client metadata.
type ClientBatchLinkProvider interface {
	LinksForClientInbounds(host string, inbounds []*model.Inbound, rec *model.ClientRecord, memberships map[int]model.ClientInbound) []string
}

var (
	subLinkProviderMu         sync.RWMutex
	registeredSubLinkProvider SubLinkProvider
)

func RegisterSubLinkProvider(p SubLinkProvider) {
	subLinkProviderMu.Lock()
	defer subLinkProviderMu.Unlock()
	registeredSubLinkProvider = p
}

// subLinkProvider guards the registry: startup writes it while link requests read it.
func subLinkProvider() SubLinkProvider {
	subLinkProviderMu.RLock()
	defer subLinkProviderMu.RUnlock()
	return registeredSubLinkProvider
}

func (s *InboundService) GetSubLinks(host, subId string) ([]string, error) {
	provider := subLinkProvider()
	if provider == nil {
		return nil, common.NewError("sub link provider not registered")
	}
	return provider.SubLinksForSubId(host, subId)
}

// GetHandImportSubLinks lists the MTProto, WireGuard and AmneziaWG configs of a subscription.
func (s *InboundService) GetHandImportSubLinks(host, subId string) ([]string, error) {
	provider := subLinkProvider()
	if provider == nil {
		return nil, common.NewError("sub link provider not registered")
	}
	return provider.HandImportSubLinksForSubId(host, subId)
}

func (s *InboundService) GetAllInboundLinks(host string, userId int) ([]string, error) {
	provider := subLinkProvider()
	if provider == nil {
		return nil, common.NewError("sub link provider not registered")
	}
	inbounds, err := s.GetInbounds(userId)
	if err != nil {
		return nil, err
	}
	return provider.LinksForInbounds(host, inbounds), nil
}

// GetInboundLinks renders one of the user's inbounds the way GetAllInboundLinks renders them all.
func (s *InboundService) GetInboundLinks(host string, userId, inboundId int, email ...string) ([]string, error) {
	provider := subLinkProvider()
	if provider == nil {
		return nil, common.NewError("sub link provider not registered")
	}
	db := database.GetDB()
	inbound := &model.Inbound{}
	if err := db.Where("user_id = ?", userId).First(inbound, inboundId).Error; err != nil {
		return nil, err
	}
	if len(email) > 0 && email[0] != "" { // LUCX-HOOK: server-rendered per-client links.
		return provider.LinksForClient(host, inbound, email[0]), nil
	}
	inbounds := []*model.Inbound{inbound}
	if err := attachClientStats(db, inbounds); err != nil {
		return nil, err
	}
	// LUCX-HOOK: Naive — per-inbound share link for the panel export button.
	// Naive credentials are HMAC-derived from the panel secret, so the frontend
	// cannot render them; the service-level link (authUser/authPass) mirrors the
	// legacy Tunnels-page clientUrl, per-client links come from the sub engine.
	if inbound.Protocol == model.Naive {
		if u := naiveShareURL(inbound); u != "" {
			return append([]string{u}, provider.LinksForInbounds(host, inbounds)...), nil
		}
	}
	// END LUCX-HOOK
	return provider.LinksForInbounds(host, inbounds), nil
}

// naiveShareURL is the service-credential link. After Masking Apply the client
// port is the gateway Host (:443), not the loopback listen port.
func naiveShareURL(ib *model.Inbound) string {
	cfg, ok := tunnel.ConfigFromInbound(ib)
	if !ok || cfg.UseRawConfig {
		return ""
	}
	if cfg.HideOn443 || cfg.BehindCover {
		cfg.Port = 443
	} else if p := gatewayHostPort(ib.Id); p > 0 {
		cfg.Port = p
	}
	return cfg.ClientURL()
}

func gatewayHostPort(inboundID int) int {
	db := database.GetDB()
	if db == nil || inboundID <= 0 {
		return 0
	}
	var h model.Host
	err := db.Where("inbound_id = ? AND remark = ? AND is_disabled = ?", inboundID, gatewayHostRemark, false).
		Order("id desc").First(&h).Error
	if err != nil || h.Port <= 0 {
		return 0
	}
	return h.Port
}

func (s *InboundService) GetAllClientLinks(host string, email string) ([]string, error) {
	if email == "" {
		return nil, common.NewError("client email is required")
	}
	provider := subLinkProvider()
	if provider == nil {
		return nil, common.NewError("sub link provider not registered")
	}
	rec, err := s.clientService.GetRecordByEmail(nil, email)
	if err != nil {
		return nil, err
	}
	var linkRows []model.ClientInbound
	if err := database.GetDB().
		Select("inbound_id", "flow_override", "password").
		Where("client_id = ?", rec.Id).
		Order("inbound_id ASC").
		Find(&linkRows).Error; err != nil {
		return nil, err
	}
	if len(linkRows) == 0 {
		return nil, nil
	}
	inboundIds := make([]int, len(linkRows))
	memberships := make(map[int]model.ClientInbound, len(linkRows))
	for i, row := range linkRows {
		inboundIds[i] = row.InboundId
		memberships[row.InboundId] = row
	}

	batchProvider, canBatch := provider.(ClientBatchLinkProvider)
	if !canBatch {
		fullByID, getErr := s.GetInboundsByIDs(inboundIds)
		if getErr != nil {
			return nil, getErr
		}
		var links []string
		for _, ibId := range inboundIds {
			inbound := fullByID[ibId]
			if inbound == nil {
				return nil, common.NewErrorf("inbound %d not found", ibId)
			}
			links = append(links, provider.LinksForClient(host, inbound, email)...)
		}
		return links, nil
	}

	metas, metaErrs := s.GetInboundMetaBatch(inboundIds)
	for _, ibId := range inboundIds {
		if mErr := metaErrs[ibId]; mErr != nil {
			return nil, mErr
		}
	}

	// WireGuard/AmneziaWG need peer keys and TUIC reads embedded client eligibility/credentials.
	var fullSettingsIDs []int
	for _, ibId := range inboundIds {
		m := metas[ibId]
		if m != nil && (m.Protocol == model.WireGuard || m.Protocol == model.AmneziaWG || m.Protocol == model.AWG || m.Protocol == model.Wgosocks || m.Protocol == model.TUIC) {
			fullSettingsIDs = append(fullSettingsIDs, ibId)
		}
	}
	var fullInbounds map[int]*model.Inbound
	if len(fullSettingsIDs) > 0 {
		var fErr error
		fullInbounds, fErr = s.GetInboundsByIDs(fullSettingsIDs)
		if fErr != nil {
			return nil, fErr
		}
	}

	inbounds := make([]*model.Inbound, 0, len(inboundIds))
	for _, ibId := range inboundIds {
		if fullIb := fullInbounds[ibId]; fullIb != nil {
			inbounds = append(inbounds, fullIb)
			continue
		}
		inbounds = append(inbounds, metas[ibId].ToInboundShell())
	}

	return batchProvider.LinksForClientInbounds(host, inbounds, rec, memberships), nil
}
