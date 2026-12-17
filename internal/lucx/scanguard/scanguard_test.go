// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package scanguard

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
)

func TestParsePrefixList(t *testing.T) {
	tests := []struct {
		name        string
		text        string
		want        map[string]struct{}
		wantSkipped int
		wantErr     bool
	}{
		{
			name: "cidr bare ip comments dedupe",
			text: "# header comment\n1.2.3.0/24\n\n1.2.3.4\n  5.6.7.8  \n1.2.3.0/24   # trailing comment\n2001:db8::/32\n2001:db8::1\n",
			want: map[string]struct{}{
				"1.2.3.0/24":      {},
				"1.2.3.4/32":      {},
				"5.6.7.8/32":      {},
				"2001:db8::/32":   {},
				"2001:db8::1/128": {},
			},
		},
		{name: "junk line fails the list", text: "1.2.3.0/24\nnot-a-cidr\n", wantErr: true},
		{name: "empty list fails", text: "# nothing here\n\n", wantErr: true},
		{
			name:        "broad and private prefixes skipped",
			text:        "0.0.0.0/1\n10.0.0.0/8\n192.168.1.0/24\n8.8.8.8\n::/0\nfd00::/8\n",
			want:        map[string]struct{}{"8.8.8.8/32": {}},
			wantSkipped: 5,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, skipped, err := parsePrefixList(tc.text)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if skipped != tc.wantSkipped {
				t.Fatalf("skipped = %d, want %d", skipped, tc.wantSkipped)
			}
			if len(got) != len(tc.want) {
				t.Fatalf("parsed %v, want %v", got, tc.want)
			}
			for k := range tc.want {
				if _, ok := got[netip.MustParsePrefix(k)]; !ok {
					t.Fatalf("missing prefix %s in %v", k, got)
				}
			}
		})
	}
}

func TestCoveredBy(t *testing.T) {
	wl := map[netip.Prefix]struct{}{
		netip.MustParsePrefix("203.0.113.0/24"): {},
		netip.MustParsePrefix("2001:db8::/64"):  {},
	}
	tests := []struct {
		name string
		p    string
		want bool
	}{
		{"exact match", "203.0.113.0/24", true},
		{"contained", "203.0.113.5/32", true},
		{"partial overlap kept", "203.0.113.0/23", false},
		{"other family", "203.0.114.0/24", false},
		{"v6 contained", "2001:db8::1/128", true},
		{"v6 partial kept", "2001:db8::/56", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := coveredBy(netip.MustParsePrefix(tc.p), wl); got != tc.want {
				t.Fatalf("coveredBy(%s) = %v, want %v", tc.p, got, tc.want)
			}
		})
	}
}

func TestCollect(t *testing.T) {
	origFetch := httpFetch
	t.Cleanup(func() { httpFetch = origFetch })

	bodies := map[string]string{
		"https://x/one": "# scanners\n1.2.3.0/24\n203.0.113.5/32\n1.2.3.0/24\n",
		"https://x/two": "4.4.4.4\n2001:db8::/32\n",
		// russia-whitelist style: comment header + CIDR lines.
		"https://x/wl":     "# Источник: community\n# Снимок: 2026\n1.2.3.0/16\n",
		"https://x/wldead": "",
		"https://x/broken": "",
	}
	httpFetch = func(url string) ([]byte, error) {
		body, ok := bodies[url]
		if !ok {
			t.Fatalf("unexpected source %s", url)
		}
		if url == "https://x/broken" || url == "https://x/wldead" {
			return nil, errors.New("HTTP 503")
		}
		return []byte(body), nil
	}

	t.Run("dedupe skip whitelist count families", func(t *testing.T) {
		cfg := Config{
			Sources:   []string{"https://x/one", "https://x/two", "   "},
			Whitelist: []string{"203.0.113.0/24"},
		}
		v4, v6, skipped, err := Collect(cfg)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(v4) != 2 || len(v6) != 1 {
			t.Fatalf("v4 = %v, v6 = %v", v4, v6)
		}
		if skipped != 1 {
			t.Fatalf("skipped = %d, want 1 (whitelisted 203.0.113.5/32)", skipped)
		}
	})

	t.Run("broken source aborts", func(t *testing.T) {
		if _, _, _, err := Collect(Config{Sources: []string{"https://x/broken"}}); err == nil || !strings.Contains(err.Error(), "source https://x/broken") {
			t.Fatalf("broken source must abort with a fetch error, got %v", err)
		}
	})

	t.Run("no sources fails", func(t *testing.T) {
		if _, _, _, err := Collect(Config{}); err == nil {
			t.Fatal("empty sources must fail")
		}
	})

	// The russia-whitelist URL source must exempt covered subnets from the
	// blocklist the same way the static whitelist does.
	t.Run("whitelist source subtracts from blocklist", func(t *testing.T) {
		v4, v6, skipped, err := Collect(Config{
			Sources:          []string{"https://x/one", "https://x/two"},
			WhitelistSources: []string{"https://x/wl"},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// 1.2.3.0/24 is covered by the fetched whitelist 1.2.3.0/16 and must
		// not reach the DROP sets; the other blocked prefixes stay, ascending
		// (Collect sorts its output deterministically).
		want4 := []netip.Prefix{netip.MustParsePrefix("4.4.4.4/32"), netip.MustParsePrefix("203.0.113.5/32")}
		if len(v4) != len(want4) {
			t.Fatalf("v4 = %v, want %v", v4, want4)
		}
		for i, p := range want4 {
			if v4[i] != p {
				t.Fatalf("v4[%d] = %v, want %v", i, v4[i], p)
			}
		}
		if len(v6) != 1 {
			t.Fatalf("v6 = %v", v6)
		}
		if skipped != 1 {
			t.Fatalf("skipped = %d, want 1 (1.2.3.0/24 covered by the URL whitelist)", skipped)
		}
	})

	// A dead whitelist source must abort the refresh — fail-safe keeps the
	// previous sets instead of re-dropping the subnets the whitelist covered.
	t.Run("broken whitelist source aborts", func(t *testing.T) {
		_, _, _, err := Collect(Config{
			Sources:          []string{"https://x/one"},
			WhitelistSources: []string{"https://x/wldead"},
		})
		if err == nil || !strings.Contains(err.Error(), "whitelist source") {
			t.Fatalf("broken whitelist source must abort with its own wording, got %v", err)
		}
	})
}

func TestPublicOnlyDialContextRefuses(t *testing.T) {
	refused := []string{
		"127.0.0.1:8080",     // loopback
		"10.0.0.1:80",        // private v4
		"192.168.1.1:80",     // private v4
		"169.254.169.254:80", // link-local metadata service
		"100.100.100.100:80", // carrier-grade NAT
		"[fc00::1]:80",       // unique-local v6
		"[fe80::1]:80",       // link-local v6
	}
	for _, addr := range refused {
		c, err := publicOnlyDialContext(context.Background(), "tcp", addr)
		if err == nil {
			c.Close()
			t.Fatalf("%s must be refused, got a connection", addr)
		}
	}
	// "localhost" resolves to loopback — refused without dialing.
	if c, err := publicOnlyDialContext(context.Background(), "tcp", "localhost:80"); err == nil {
		c.Close()
		t.Fatal("localhost must be refused")
	}
	if !isPublicUnicast(net.ParseIP("8.8.8.8")) || !isPublicUnicast(net.ParseIP("2606:4700::1111")) {
		t.Fatal("public unicast addresses must pass the guard")
	}
}

func TestDefaultConfigHasCommunityBundle(t *testing.T) {
	cfg := DefaultConfig()
	if len(cfg.Sources) != len(DefaultSources) {
		t.Fatalf("DefaultConfig has %d sources, want %d", len(cfg.Sources), len(DefaultSources))
	}
	if len(cfg.WhitelistSources) != len(DefaultWhitelistSources) {
		t.Fatalf("DefaultConfig has %d whitelist sources, want %d", len(cfg.WhitelistSources), len(DefaultWhitelistSources))
	}
	for _, src := range cfg.WhitelistSources {
		if !strings.HasPrefix(src, "https://") {
			t.Errorf("default whitelist source %q is not https", src)
		}
		if !strings.Contains(src, "russia-whitelist") {
			t.Errorf("default whitelist source %q must point at the russia-whitelist snapshot", src)
		}
	}
	for _, src := range cfg.Sources {
		if !strings.HasPrefix(src, "https://") {
			t.Errorf("default source %q is not https", src)
		}
	}
}

func TestParseNftDropPackets(t *testing.T) {
	text := "ct state new udp dport 46000 counter packets 0 bytes 0 accept\n" +
		"ct state new ip saddr @lucx-sg4 counter packets 41 bytes 2460 drop\n" +
		"ct state new ip6 saddr @lucx-sg6 counter packets 0 bytes 0 drop\n" +
		"ct state new ip saddr @foreign counter packets 7 bytes 420 drop\n"
	if got := parseNftDropPackets(text); got != 41 {
		t.Fatalf("parseNftDropPackets = %d, want 41 (only owned set rules count)", got)
	}
}

func TestParseSaveDropPackets(t *testing.T) {
	text := "-A INPUT -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT [100:8000]\n" +
		"-A INPUT -p udp -m udp --dport 46000 [5:400] -j ACCEPT\n" +
		"-A INPUT -m conntrack --ctstate NEW -m set --match-set lucx-sg4 src -m comment --comment lucx-scanguard -j DROP [41:2460]\n" +
		`-A INPUT -m conntrack --ctstate NEW -m set --match-set lucx-sg6 src -m comment --comment "lucx-scanguard" -j DROP [7:420]` + "\n" +
		"-A INPUT -m conntrack --ctstate NEW -m comment --comment lucx-scanguard-keep -j ACCEPT [1:60]\n"
	if got := parseSaveDropPackets(text); got != 48 {
		t.Fatalf("parseSaveDropPackets = %d, want 48 (drops only, both families)", got)
	}
}

func TestFetchBodyRejectsOversizedSource(t *testing.T) {
	atLimit := strings.Repeat("1.2.3.4/32"+"\n", 100)
	got, err := fetchBody("https://lists.example.com/ok", strings.NewReader(atLimit))
	if err != nil {
		t.Fatalf("fetchBody at the cap: %v", err)
	}
	if len(got) != len(atLimit) {
		t.Fatalf("fetchBody = %d bytes, want %d", len(got), len(atLimit))
	}

	oversized := strings.Repeat("1.2.3.4/32"+"\n", fetchLimit/11+2)
	if _, err := fetchBody("https://lists.example.com/big", strings.NewReader(oversized)); err == nil {
		t.Fatal("fetchBody over the cap must fail, not truncate silently")
	}
}
