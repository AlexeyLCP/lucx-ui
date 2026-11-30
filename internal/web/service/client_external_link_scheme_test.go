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
		{Kind: "link", Value: "vless://uuid@example.com:443", Enable: &enable},
		{Kind: "", Value: "trojan://pw@h:443", Enable: &enable},
		{Kind: "subscription", Value: "https://sub.example.com/s", Enable: &enable},
	})
	if err != nil {
		t.Fatalf("LucX sidecar and core schemes must be accepted: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("want 4 rows, got %d", len(rows))
	}
}

func TestNormalizeExternalLinksStillRejectsGarbage(t *testing.T) {
	enable := true
	for _, bad := range []string{"not a link at all", "//no-scheme.example.com/x", "1nvalid://x", "vmess:///", "https://wrong.example"} {
		if _, err := normalizeExternalLinks([]ExternalLinkInput{{Kind: "link", Value: bad, Enable: &enable}}); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
	if _, err := normalizeExternalLinks([]ExternalLinkInput{{Kind: "subscription", Value: "ftp://example.com/s", Enable: &enable}}); err == nil {
		t.Error("non-http(s) subscription must be rejected")
	}
}
