// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import "testing"

// Legacy issue #145 (any scheme://value) was superseded by the upstream 3.12
// hardening: links must parse the way the core handlers parse them, so one bad
// value can no longer wreck the stored config. LucX sidecar schemes (openflux,
// qwdtt, csqtt, …) all live in util/link ParseLink and keep working.
func TestNormalizeExternalLinksAcceptsKnownSchemes(t *testing.T) {
	enable := true
	rows, err := normalizeExternalLinks([]ExternalLinkInput{
		{Kind: "link", Value: "openflux://v1/AZY....fV19", Enable: &enable},
		{Kind: "link", Value: "mierus://u:p@example.com:8443?port=8443&protocol=TCP#m", Enable: &enable},
		{Kind: "link", Value: "olcrtc://peer?cred@https://meet.jit.si/room#KEY", Enable: &enable},
		{Kind: "link", Value: "snolc://peer?cred@https://meet.jit.si/room#KEY", Enable: &enable},
		{Kind: "link", Value: "mrtt://AAABAAEAAQ", Enable: &enable},
		{Kind: "link", Value: "freeturn://AAABAAEAAQ", Enable: &enable},
		{Kind: "link", Value: "tt://?AAECAwQ", Enable: &enable},
		{Kind: "link", Value: "dnst://t.example.com/vaydns/socks?pk=abc#v", Enable: &enable},
		{Kind: "link", Value: "naive+https://u:p@example.com:443#n", Enable: &enable},
		{Kind: "link", Value: "anytls://pw@example.com:443/?sni=example.com#a", Enable: &enable},
		{Kind: "link", Value: "tuic://uuid:pw@example.com:443#t", Enable: &enable},
		{Kind: "link", Value: "awg://key@example.com:51820#awg", Enable: &enable},
		{Kind: "link", Value: "amneziawg://Y29uZg#awg", Enable: &enable},
		{Kind: "link", Value: "masterdns://v1/dG9tbA", Enable: &enable},
		{Kind: "link", Value: "phobos://Y29uZg#p", Enable: &enable},
		{Kind: "link", Value: "aivpn://opaque-key", Enable: &enable},
		{Kind: "link", Value: "wireturn://eyJwcm9maWxlcyI6W119", Enable: &enable},
		{Kind: "link", Value: "yptun://opaque", Enable: &enable},
		{Kind: "link", Value: "rawline://opaque", Enable: &enable},
		{Kind: "link", Value: "throne://add/eyJ0eXBlIjoidmxlc3MifQ", Enable: &enable},
		{Kind: "link", Value: "throne://route/eyJydWxlcyI6W119", Enable: &enable},
		{Kind: "link", Value: "happ://routing/onadd/eyJydWxlcyI6W119", Enable: &enable},
		{Kind: "link", Value: "incy://autorouting/onadd/https://p.example/r.json", Enable: &enable},
		{Kind: "link", Value: "v2rayng://install-sub?url=https://p.example/sub", Enable: &enable},
		{Kind: "link", Value: "vless://uuid@example.com:443", Enable: &enable},
		{Kind: "", Value: "trojan://pw@h:443", Enable: &enable},
		{Kind: "subscription", Value: "https://sub.example.com/s", Enable: &enable},
	})
	if err != nil {
		t.Fatalf("LucX sidecar and core schemes must be accepted: %v", err)
	}
	if len(rows) != 27 {
		t.Fatalf("want 27 rows, got %d", len(rows))
	}
}

func TestNormalizeExternalLinksStillRejectsGarbage(t *testing.T) {
	enable := true
	for _, bad := range []string{"not a link at all", "//no-scheme.example.com/x", "1nvalid://x", "vmess:///", "mierus://", "happ://", "throne://", "https://wrong.example"} {
		if _, err := normalizeExternalLinks([]ExternalLinkInput{{Kind: "link", Value: bad, Enable: &enable}}); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
	if _, err := normalizeExternalLinks([]ExternalLinkInput{{Kind: "subscription", Value: "ftp://example.com/s", Enable: &enable}}); err == nil {
		t.Error("non-http(s) subscription must be rejected")
	}
}
