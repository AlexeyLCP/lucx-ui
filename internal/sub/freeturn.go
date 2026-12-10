// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package sub

import (
	"net"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
)

// genFreeTurnLink creates independent client links for TCP/TLS and UDP TURN
// transports. The URI's mode field remains the server's TCP/UDP backend mode.
func (s *SubService) genFreeTurnLink(inbound *model.Inbound, email string) string {
	if inbound == nil || inbound.Protocol != model.FreeTurn || !inbound.Enable || inbound.Port < 1 {
		return ""
	}
	cfg, ok := tunnel.FreeTurnConfigFromInbound(inbound)
	if !ok || cfg.Validate() != nil {
		return ""
	}
	client, ok := s.clientForLink(inbound, email)
	if !ok || !client.Enable {
		return ""
	}
	secret, err := s.settingService.GetSecret()
	if err != nil || len(secret) == 0 {
		return ""
	}
	clientID := tunnel.FreeTurnClientID(secret, inbound, email)
	if clientID == "" {
		return ""
	}
	vkLink := ""
	if cfg.Provider == "vk" {
		vkLink = cfg.FreeTurnVKCallLink(email)
		if vkLink == "" {
			return ""
		}
	}

	render := func(host string, port int, remark string) string {
		host = strings.TrimSpace(host)
		if host == "" || port < 1 || port > 65535 {
			return ""
		}
		peer := net.JoinHostPort(host, strconv.Itoa(port))
		var links []string
		for _, transport := range []string{"tcp", "udp"} {
			link := tunnel.FreeTurnShareURI(tunnel.FreeTurnShareConfig{
				Provider: cfg.Provider,
				Peer: peer,
				Transport: transport,
				Mode: cfg.Mode,
				ObfProfile: cfg.ObfProfile,
				ObfKey: cfg.ObfKey,
				ObfTimingMs: cfg.ObfTimingMs,
				ClientID: clientID,
				Listen: cfg.ClientListen,
				Name: remark,
				VKLink: vkLink,
			})
			if link != "" {
				links = append(links, link)
			}
		}
		return strings.Join(links, "\n")
	}
	if joined := s.sidecarHostLinks(inbound, email, render); joined != "" {
		return joined
	}
	host := s.resolveInboundAddress(inbound)
	if host == "" {
		return ""
	}
	return render(host, inbound.Port, s.genRemark(inbound, email, "", ""))
}
