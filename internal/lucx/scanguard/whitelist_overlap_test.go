// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package scanguard

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"
)

// whitelistFetch swaps httpFetch for a canned block/whitelist pair.
func whitelistFetch(t *testing.T, block, wl string) {
	t.Helper()
	old := httpFetch
	t.Cleanup(func() { httpFetch = old })
	httpFetch = func(url string) ([]byte, error) {
		switch url {
		case "https://example.test/block":
			return []byte(block), nil
		case "https://example.test/wl":
			return []byte(wl), nil
		}
		return nil, fmt.Errorf("unexpected url %s", url)
	}
}

func collectPair(t *testing.T, block, wl string) []netip.Prefix {
	t.Helper()
	whitelistFetch(t, block, wl)
	cfg := Config{
		Enabled:          true,
		Sources:          []string{"https://example.test/block"},
		WhitelistSources: []string{"https://example.test/wl"},
	}
	v4, _, _, err := Collect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return v4
}

// TestWhitelistNarrowerThanBlocklist is the #271 repro: a whitelisted /24
// inside a blocked /16 must carve a hole, not be silently ignored. The carver
// emits maximal merged pieces, so /16 - /24 = 8 prefixes, not 255 /24s.
func TestWhitelistNarrowerThanBlocklist(t *testing.T) {
	v4 := collectPair(t, "5.1.0.0/16\n", "5.1.2.0/24\n")
	hole := netip.MustParsePrefix("5.1.2.0/24")
	want := map[netip.Prefix]bool{
		netip.MustParsePrefix("5.1.0.0/23"):   true,
		netip.MustParsePrefix("5.1.3.0/24"):   true,
		netip.MustParsePrefix("5.1.4.0/22"):   true,
		netip.MustParsePrefix("5.1.8.0/21"):   true,
		netip.MustParsePrefix("5.1.16.0/20"):  true,
		netip.MustParsePrefix("5.1.32.0/19"):  true,
		netip.MustParsePrefix("5.1.64.0/18"):  true,
		netip.MustParsePrefix("5.1.128.0/17"): true,
	}
	if len(v4) != len(want) {
		t.Fatalf("pieces = %d, want %d: %v", len(v4), len(want), v4)
	}
	for _, p := range v4 {
		if !want[p] {
			t.Fatalf("unexpected piece %s", p)
		}
		if p.Overlaps(hole) {
			t.Fatalf("piece %s overlaps the whitelisted %s", p, hole)
		}
	}
	// Every /24 of the block is covered by exactly one piece, except the
	// whitelisted one — nothing is dropped, nothing is double-installed.
	for i := 0; i < 256; i++ {
		unit := netip.MustParsePrefix(fmt.Sprintf("5.1.%d.0/24", i))
		if unit == hole {
			continue
		}
		covers := 0
		for _, p := range v4 {
			if p.Bits() <= unit.Bits() && p.Contains(unit.Addr()) {
				covers++
			}
		}
		if covers != 1 {
			t.Fatalf("%s covered by %d pieces, want 1", unit, covers)
		}
	}
}

// TestWhitelistCarveSmallExact walks a tiny public block where every piece
// has a name: /30 with two holed addresses leaves exactly two /32s.
func TestWhitelistCarveSmallExact(t *testing.T) {
	v4 := collectPair(t, "203.0.113.0/30\n", "203.0.113.1/32\n203.0.113.2/32\n")
	want := []netip.Prefix{
		netip.MustParsePrefix("203.0.113.0/32"),
		netip.MustParsePrefix("203.0.113.3/32"),
	}
	if len(v4) != len(want) {
		t.Fatalf("pieces = %v, want %v", v4, want)
	}
	for i := range want {
		if v4[i] != want[i] {
			t.Fatalf("piece[%d] = %s, want %s", i, v4[i], want[i])
		}
	}
}

// TestWhitelistCarveIPv6: /126 minus one /128 leaves three /128s.
func TestWhitelistCarveIPv6(t *testing.T) {
	whitelistFetch(t, "2001:db8::/126\n", "2001:db8::2/128\n")
	cfg := Config{
		Enabled:          true,
		Sources:          []string{"https://example.test/block"},
		WhitelistSources: []string{"https://example.test/wl"},
	}
	_, v6, _, err := Collect(cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("2001:db8::/127"),
		netip.MustParsePrefix("2001:db8::3/128"),
	}
	if len(v6) != len(want) {
		t.Fatalf("pieces = %v, want %v", v6, want)
	}
	for i := range want {
		if v6[i] != want[i] {
			t.Fatalf("piece[%d] = %s, want %s", i, v6[i], want[i])
		}
	}
}

// TestWhitelistCarveDisjointUnchanged: a whitelist entry that does not sit
// inside the block leaves the block untouched.
func TestWhitelistCarveDisjointUnchanged(t *testing.T) {
	v4 := collectPair(t, "9.9.0.0/16\n", "5.1.2.0/24\n")
	if len(v4) != 1 || v4[0] != netip.MustParsePrefix("9.9.0.0/16") {
		t.Fatalf("pieces = %v, want the full 9.9.0.0/16", v4)
	}
}

// TestWhitelistCarveBudget pins the two sides of subtractBudget: scattered
// holes would explode the split (hundreds of /32s in a /16 ≈ thousands of
// pieces), so over the budget the full prefix is kept — while a single /24
// hole in a /8 stays cheap (16 merged pieces) and carves normally.
func TestWhitelistCarveBudget(t *testing.T) {
	// /8 - /24 is 16 pieces: carve works, nothing explodes.
	v4 := collectPair(t, "5.0.0.0/8\n", "5.1.2.0/24\n")
	if len(v4) != 16 {
		t.Fatalf("/8 - /24: pieces = %d, want 16", len(v4))
	}
	for _, p := range v4 {
		if p.Overlaps(netip.MustParsePrefix("5.1.2.0/24")) {
			t.Fatalf("piece %s overlaps the whitelisted /24", p)
		}
	}

	// 256 scattered /32 holes in a /16: over the budget, the whole /16
	// stays in the DROP set instead of an ipset split storm.
	wl := &strings.Builder{}
	for i := 0; i < 256; i++ {
		fmt.Fprintf(wl, "203.0.%d.7/32\n", i)
	}
	v4 = collectPair(t, "203.0.113.0/16\n", wl.String())
	if len(v4) != 1 || v4[0] != netip.MustParsePrefix("203.0.0.0/16") {
		t.Fatalf("/16 with 256 holes over budget: pieces = %d: %v", len(v4), v4)
	}
}
