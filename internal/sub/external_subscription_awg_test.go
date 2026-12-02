package sub

import (
	"strings"
	"testing"
)

// v3.12 upstream replaced "any line with ://" by a scheme whitelist for
// external subscription bodies — and dropped the AmneziaWG schemes. Tester
// report (01.12.2026): after the v3.12 merge external subscriptions stopped
// carrying awg configs for INCY and other clients; reverting the panel to
// lucx.384 brought them back. amneziawg:// is the scheme the panel's own
// INCY export writes (docs.incy.cc/subscription-format), so it belongs in the
// whitelist next to wireguard/wg/vpn.
func TestDecodeSubscriptionBody_CarriesAwgSchemes(t *testing.T) {
	body := strings.Join([]string{
		"amneziawg://cPriv_cPr1v_sPub_base64#node-awg",
		"awg://cPriv@node.example:51820/?sni=x",
		"vpn://amneziavpn-qt-payload",
		"vless://uuid@node.example:443?type=tcp#node-vless",
		// mieru v3.40 client export and our own share scheme (02.12 report).
		"dnst://eyJiYWNrZW5kIjp7InR5cGUiOiJ0Y3AifX0=",
		"mierus://baozi:manlianpenfen@1.2.3.4?mtu=1400",
		"tt://trusttunnel-payload",
		// App deeplinks and plain URLs stay dropped (upstream intent).
		"mailto:admin@example.com",
		"https://example.com/not-a-server-link",
	}, "\n")

	got := decodeSubscriptionBody([]byte(body))
	joined := strings.Join(got, "\n")
	for _, want := range []string{
		"amneziawg://cPriv_cPr1v_sPub_base64",
		"awg://cPriv@node.example:51820",
		"vpn://amneziavpn-qt-payload",
		"vless://uuid@node.example:443",
		"dnst://eyJiYWNrZW5kIjp7InR5cGUiOiJ0Y3AifX0=",
		"mierus://baozi:manlianpenfen@1.2.3.4",
		"tt://trusttunnel-payload",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("decodeSubscriptionBody dropped %q (got %d lines: %q)", want, len(got), joined)
		}
	}
	if strings.Contains(joined, "mailto:") || strings.Contains(joined, "https://example.com") {
		t.Fatalf("non-server links must stay dropped: %q", joined)
	}
}
