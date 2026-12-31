// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package link

import (
	"fmt"
	"strings"
)

// ParseExternalLink accepts Xray/MASQUE/Amnezia share links plus LucX sidecar,
// DNS-tunnel and client-config schemes. ParseLink stays Xray-only so the
// outbound importer cannot turn an opaque sidecar URI into a fake template row.
func ParseExternalLink(raw string) (*ParseResult, error) {
	trimmed := strings.TrimSpace(raw)
	if scheme, body, ok := strings.Cut(trimmed, "://"); ok {
		trimmed = strings.ToLower(scheme) + "://" + body
	}
	// External AWG links may also be opaque keys consumed by another app.
	if strings.HasPrefix(trimmed, "awg://") || strings.HasPrefix(trimmed, "amneziawg://") {
		return parseLucxOpaqueShareLink(trimmed)
	}
	res, err := ParseLink(trimmed)
	if err == nil || err.Error() != "unsupported link scheme" {
		return res, err
	}
	return parseLucxOpaqueShareLink(trimmed)
}

func parseLucxOpaqueShareLink(link string) (*ParseResult, error) {
	switch {
	case strings.HasPrefix(link, "qwdtt://"), strings.HasPrefix(link, "wdtt://"):
		return opaqueShareLink(link, "qwdtt")
	case strings.HasPrefix(link, "csqtt://"):
		return opaqueShareLink(link, "csqtt")
	case strings.HasPrefix(link, "olcrtc://"):
		return opaqueShareLink(link, "olcrtc")
	case strings.HasPrefix(link, "openflux://"):
		return opaqueShareLink(link, "openflux")
	case strings.HasPrefix(link, "mierus://"), strings.HasPrefix(link, "mieru://"):
		return opaqueShareLink(link, "mieru")
	case strings.HasPrefix(link, "tt://"), strings.HasPrefix(link, "trusttunnel://"):
		return opaqueShareLink(link, "trusttunnel")
	case strings.HasPrefix(link, "naive://"), strings.HasPrefix(link, "naive+https://"), strings.HasPrefix(link, "naive+quic://"):
		return opaqueShareLink(link, "naive")
	case strings.HasPrefix(link, "anytls://"):
		return opaqueShareLink(link, "anytls")
	case strings.HasPrefix(link, "tuic://"):
		return opaqueShareLink(link, "tuic")
	case strings.HasPrefix(link, "awg://"), strings.HasPrefix(link, "amneziawg://"):
		return opaqueShareLink(link, "amneziawg")
	case strings.HasPrefix(link, "snolc://"):
		return opaqueShareLink(link, "olcrtc")
	case strings.HasPrefix(link, "mrtt://"):
		return opaqueShareLink(link, "mrtt")
	case strings.HasPrefix(link, "freeturn://"):
		return opaqueShareLink(link, "freeturn")
	case strings.HasPrefix(link, "turnable://"):
		return opaqueShareLink(link, "turnable")
	case strings.HasPrefix(link, "dnst://"):
		return opaqueShareLink(link, "dnst")
	case strings.HasPrefix(link, "vaydns://"):
		return opaqueShareLink(link, "vaydns")
	case strings.HasPrefix(link, "dnstt://"):
		return opaqueShareLink(link, "dnstt")
	case strings.HasPrefix(link, "slipnet://"), strings.HasPrefix(link, "slipstream://"):
		return opaqueShareLink(link, "slipstream")
	case strings.HasPrefix(link, "masterdns://"):
		return opaqueShareLink(link, "masterdns")
	case strings.HasPrefix(link, "stormdns://"):
		return opaqueShareLink(link, "stormdns")
	case strings.HasPrefix(link, "cottendns://"):
		return opaqueShareLink(link, "cottendns")
	case strings.HasPrefix(link, "soar://"):
		return opaqueShareLink(link, "soar")
	case strings.HasPrefix(link, "phobos://"):
		return opaqueShareLink(link, "phobos")
	case strings.HasPrefix(link, "aivpn://"):
		return opaqueShareLink(link, "aivpn")
	case strings.HasPrefix(link, "tg://"), strings.HasPrefix(link, "mtproto://"):
		return opaqueShareLink(link, "mtproto")
	case strings.HasPrefix(link, "tproxy://"):
		return opaqueShareLink(link, "tproxy")
	case strings.HasPrefix(link, "hysteria://"):
		return opaqueShareLink(link, "hysteria")
	case strings.HasPrefix(link, "ssr://"):
		return opaqueShareLink(link, "ssr")
	case strings.HasPrefix(link, "juicity://"):
		return opaqueShareLink(link, "juicity")
	case strings.HasPrefix(link, "shadowtls://"):
		return opaqueShareLink(link, "shadowtls")
	case strings.HasPrefix(link, "snell://"):
		return opaqueShareLink(link, "snell")
	case strings.HasPrefix(link, "ssh://"):
		return opaqueShareLink(link, "ssh")
	case strings.HasPrefix(link, "sstp://"):
		return opaqueShareLink(link, "sstp")
	case strings.HasPrefix(link, "brook://"):
		return opaqueShareLink(link, "brook")
	case strings.HasPrefix(link, "gost://"):
		return opaqueShareLink(link, "gost")
	case strings.HasPrefix(link, "socks://"), strings.HasPrefix(link, "socks4://"),
		strings.HasPrefix(link, "socks4a://"), strings.HasPrefix(link, "socks5://"),
		strings.HasPrefix(link, "socks5h://"):
		return opaqueShareLink(link, "socks")
	case strings.HasPrefix(link, "wireturn://"), strings.HasPrefix(link, "wt://"):
		return opaqueShareLink(link, "wireturn")
	case strings.HasPrefix(link, "yptun://"):
		return opaqueShareLink(link, "yptun")
	case strings.HasPrefix(link, "rawline://"):
		return opaqueShareLink(link, "rawline")
	case strings.HasPrefix(link, "json://"):
		return opaqueShareLink(link, "json")
	case strings.HasPrefix(link, "throne://add/"):
		if strings.TrimSpace(strings.TrimPrefix(link, "throne://add/")) == "" {
			return nil, fmt.Errorf("empty throne link")
		}
		return opaqueShareLink(link, "throne")
	default:
		return nil, fmt.Errorf("unsupported link scheme")
	}
}
