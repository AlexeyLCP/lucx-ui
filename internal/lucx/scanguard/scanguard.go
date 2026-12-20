// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

// Package scanguard blocks incoming connections from known RKN/government
// scanner subnets. Lists are fetched from operator-configured HTTPS sources
// and installed as ipset hash:net sets, with owner-marked iptables/ip6tables
// rules in INPUT (conntrack NEW only, so established sessions survive list
// updates). No per-IP rules — one rule + one set per family.
package scanguard

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// DefaultSources is the blocklist bundle shipped as the default: the same
// community lists rkn-guard consumes (government networks, state-affiliated
// scanners, CyberOK skipa, AS-network blacklist). Every list refresh aborts
// on the first broken source and keeps the previous sets, so a dead mirror
// never silently weakens the guard.
var DefaultSources = []string{
	"https://raw.githubusercontent.com/shadow-netlab/traffic-guard-lists/refs/heads/main/public/government_networks.list",
	"https://raw.githubusercontent.com/shadow-netlab/traffic-guard-lists/refs/heads/main/public/antiscanner.list",
	"https://raw.githubusercontent.com/shadow-netlab/traffic-guard-lists/refs/heads/main/public/skipa.list",
	"https://raw.githubusercontent.com/C24Be/AS_Network_List/main/blacklists/blacklist.txt",
	"https://raw.githubusercontent.com/tread-lightly/CyberOK_Skipa_ips/main/lists/skipa_cidr.txt",
	"https://raw.githubusercontent.com/Loorrr293/blocklist/main/blocklist.txt",
}

// DefaultWhitelistSources keeps Russian whitelisted subnets (mobile operators,
// government services, banks) out of the DROP sets: the blocklist bundle above
// includes RU government ranges, so a mobile client connecting from one of
// those subnets used to be dropped as a false positive. Source: the community
// russia-whitelist snapshot, refreshed automatically upstream (#requests).
var DefaultWhitelistSources = []string{
	"https://raw.githubusercontent.com/kort0881/russia-whitelist/main/data/upstream/cidrwhitelist.txt",
}

// fetchLimit and fetchTimeout cap every source download so a broken or
// hostile mirror cannot OOM the panel.
const (
	fetchLimit   = 20 << 20
	fetchTimeout = 30 * time.Second
)

// Shared across both firewall backends: the owner comment tag and the
// ipset/nft set names (the nft table is namespaced on its own, so the same
// names are safe there).
const (
	firewallOwner = "lucx-scanguard"
	// keepOwner marks the tunnel-port ACCEPT rules that sit above the DROPs
	// (see Apply) and are swept by Disable together with the drop rules.
	keepOwner = "lucx-scanguard-keep"
	setName4  = "lucx-sg4"
	setName6  = "lucx-sg6"
)

// Config is the operator-owned state of the feature.
type Config struct {
	Enabled bool     `json:"enabled"`
	Sources []string `json:"sources"`
	// WhitelistSources are fetched like Sources and subtracted from the
	// blocklist before install; Whitelist is the static (hand-typed) part.
	WhitelistSources []string `json:"whitelistSources"`
	Whitelist        []string `json:"whitelist"`
	// MaxPrefixes is the anomalous-growth guard (#272): when > 0 and a
	// refresh collects more than this many prefixes, the whole refresh
	// aborts and the previous sets stay installed. The service sets it
	// from the last successful install count (2×) on the AUTO-refresh path
	// only; operator-initiated applies skip the guard. Not persisted.
	MaxPrefixes int `json:"-"`
}

// DefaultConfig returns a config with the community blocklist bundle and the
// community RU whitelist.
func DefaultConfig() Config {
	return Config{
		Sources:          append([]string(nil), DefaultSources...),
		WhitelistSources: append([]string(nil), DefaultWhitelistSources...),
		Whitelist:        []string{},
	}
}

// ApplyResult reports the last successful apply.
type ApplyResult struct {
	V4      int `json:"v4"`
	V6      int `json:"v6"`
	Skipped int `json:"skipped"`
}

// ProbedStatus is the live OS-level state (no config involved). Backend
// names the firewall plumbing the probes/apply use: "iptables" (binary
// compat layer), "nft" (native nftables — needs neither ipset nor iptables)
// or "" when neither exists. KeepOk reports whether every wanted tunnel-port
// exemption is installed and ordered above the DROP rules.
type ProbedStatus struct {
	Backend        string `json:"backend,omitempty"`
	IpsetAvailable bool   `json:"ipsetAvailable"`
	RulesV4        bool   `json:"rulesV4"`
	RulesV6        bool   `json:"rulesV6"`
	V4Entries      int    `json:"v4Entries"`
	V6Entries      int    `json:"v6Entries"`
	KeepOk         bool   `json:"keepOk"`
	// Drops counts the NEW connections the drop rules have rejected since
	// the last rule (re)install or reboot — a rough "how much scanning is
	// hitting this host" gauge, not an audit log.
	Drops uint64 `json:"drops"`
}

// ErrUnsupported is returned off Linux; apply is a no-op there.
var ErrUnsupported = errors.New("scanner guard is linux-only")

// ErrDisabled is returned when a refresh is requested while the guard is off.
var ErrDisabled = errors.New("scanner guard is disabled")

// Validate checks the config before it reaches the firewall layer.
func Validate(cfg Config) error {
	if !cfg.Enabled {
		return nil
	}
	if len(cfg.Sources) == 0 {
		return errors.New("at least one list source is required")
	}
	for _, src := range cfg.Sources {
		if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
			return fmt.Errorf("source %q is not an http(s) URL", src)
		}
	}
	for _, wl := range cfg.Whitelist {
		if _, err := parseOnePrefix(strings.TrimSpace(wl)); err != nil {
			return fmt.Errorf("whitelist entry %q: %w", wl, err)
		}
	}
	for _, src := range cfg.WhitelistSources {
		if !strings.HasPrefix(src, "https://") && !strings.HasPrefix(src, "http://") {
			return fmt.Errorf("whitelist source %q is not an http(s) URL", src)
		}
	}
	return nil
}

// fetchBody reads a source body and refuses silent truncation: a cut on a
// line boundary would install a truncated list as if it were complete, so the
// cap is enforced by error instead (limit+1 read, audit #272).
func fetchBody(url string, r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, fetchLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > fetchLimit {
		return nil, fmt.Errorf("source %s: list exceeds the %d MiB fetch cap", url, fetchLimit>>20)
	}
	return data, nil
}

// httpFetch is a var so tests can feed canned list bodies.
var httpFetch = func(url string) ([]byte, error) {
	client := &http.Client{Timeout: fetchTimeout, Transport: &http.Transport{DialContext: publicOnlyDialContext}}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("source %s: HTTP %d", url, resp.StatusCode)
	}
	return fetchBody(url, resp.Body)
}

// publicOnlyDialContext refuses to dial anything but a public routable address,
// the same guard the tunnel-sidecar downloader applies: a blocklist source on
// localhost, a private range or link-local can only be a misconfig — or a probe
// of the panel's own ports. Checked at dial time, so redirects cannot slip past.
func publicOnlyDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: fetchTimeout}
	if ip := net.ParseIP(host); ip != nil {
		if !isPublicUnicast(ip) {
			return nil, fmt.Errorf("scanguard: refused non-public address %s", host)
		}
		return dialer.DialContext(ctx, network, addr)
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	var last error
	for _, a := range addrs {
		if !isPublicUnicast(a.IP) {
			last = fmt.Errorf("scanguard: %s resolved to a non-public address", host)
			continue
		}
		c, derr := dialer.DialContext(ctx, network, net.JoinHostPort(a.IP.String(), port))
		if derr == nil {
			return c, nil
		}
		last = derr
	}
	if last == nil {
		last = fmt.Errorf("scanguard: no public address for %s", host)
	}
	return nil, last
}

func isPublicUnicast(ip net.IP) bool {
	if ip == nil || ip.IsUnspecified() || ip.IsLoopback() || ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() {
		return false
	}
	// Carrier-grade NAT (100.64.0.0/10) is not covered by IsPrivate but is
	// just as much "someone else's network" from the panel's point of view.
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
		return false
	}
	return true
}

// Collect fetches every blocklist and whitelist source, parses CIDRs and
// subtracts the whitelist (static entries + fetched sources) from the
// blocklist. Any source failure aborts the whole refresh — for a whitelist
// source that is fail-safe: the previous sets (with the previous whitelist)
// stay installed instead of re-dropping the subnets it covered.
func Collect(cfg Config) (v4, v6 []netip.Prefix, skipped int, err error) {
	if len(cfg.Sources) == 0 {
		return nil, nil, 0, errors.New("no list sources configured")
	}
	whitelist := map[netip.Prefix]struct{}{}
	for _, wl := range cfg.Whitelist {
		p, parseErr := parseOnePrefix(strings.TrimSpace(wl))
		if parseErr != nil {
			return nil, nil, 0, fmt.Errorf("whitelist entry %q: %w", wl, parseErr)
		}
		whitelist[p] = struct{}{}
	}
	for _, src := range cfg.WhitelistSources {
		wl, wlSkipped, wlErr := fetchPrefixList(strings.TrimSpace(src))
		if wlErr != nil {
			return nil, nil, 0, fmt.Errorf("whitelist source: %w", wlErr)
		}
		skipped += wlSkipped
		for p := range wl {
			whitelist[p] = struct{}{}
		}
	}

	blocked := map[netip.Prefix]struct{}{}
	for _, src := range cfg.Sources {
		src = strings.TrimSpace(src)
		if src == "" {
			continue
		}
		pfx, listSkipped, parseErr := fetchPrefixList(src)
		if parseErr != nil {
			return nil, nil, 0, parseErr
		}
		skipped += listSkipped
		for p := range pfx {
			blocked[p] = struct{}{}
		}
	}

	for p := range blocked {
		if coveredBy(p, whitelist) {
			skipped++
			continue
		}
		// A whitelisted prefix strictly inside p carves a hole: the piece
		// list is the remaining coverage around it. nil keeps the whole p.
		pieces := subtractPrefix(p, whitelist)
		if len(pieces) == 0 {
			pieces = append(pieces, p)
		}
		for _, piece := range pieces {
			if piece.Addr().Is4() {
				v4 = append(v4, piece)
			} else {
				v6 = append(v6, piece)
			}
		}
	}
	// The map range above is unordered; sort so callers and tests see one
	// stable order (the ipset restore sorts again on its own).
	slices.SortFunc(v4, netip.Prefix.Compare)
	slices.SortFunc(v6, netip.Prefix.Compare)
	// Anomalous-growth guard (#272): a poisoned or hijacked source that
	// suddenly lists orders of magnitude more subnets must not install —
	// the refresh aborts and the previous sets stay in place.
	if cfg.MaxPrefixes > 0 && len(v4)+len(v6) > cfg.MaxPrefixes {
		return nil, nil, 0, fmt.Errorf(
			"anomalous list growth: %d prefixes collected, over the %d guard — refresh aborted, previous sets kept",
			len(v4)+len(v6), cfg.MaxPrefixes)
	}
	return v4, v6, skipped, nil
}

func fetchPrefixList(src string) (map[netip.Prefix]struct{}, int, error) {
	if src == "" {
		return nil, 0, errors.New("empty list source")
	}
	url, wantSHA := splitSourceChecksum(src)
	body, fetchErr := httpFetch(url)
	if fetchErr != nil {
		return nil, 0, fmt.Errorf("source %s: %w", src, fetchErr)
	}
	if wantSHA != "" {
		sum := sha256.Sum256(body)
		got := hex.EncodeToString(sum[:])
		if subtle.ConstantTimeCompare([]byte(got), []byte(wantSHA)) != 1 {
			return nil, 0, fmt.Errorf(
				"source %s: content checksum mismatch (got %s, pinned %s) — refresh aborted",
				src, got, wantSHA)
		}
	}
	pfx, listSkipped, parseErr := parsePrefixList(string(body))
	if parseErr != nil {
		return nil, listSkipped, fmt.Errorf("source %s is not a CIDR list: %w", src, parseErr)
	}
	return pfx, listSkipped, nil
}

// splitSourceChecksum splits the optional `url@<64-hex-sha256>` pin (#272).
// Only a trailing @ followed by exactly 64 hex characters pins the source —
// anything else (including URLs with userinfo) is a plain URL, so a typo'd
// checksum cannot silently disable verification elsewhere. Empty pin when
// unpinned.
func splitSourceChecksum(src string) (url, wantSHA string) {
	at := strings.LastIndexByte(src, '@')
	if at < 0 {
		return src, ""
	}
	suffix := src[at+1:]
	if len(suffix) != 64 {
		return src, ""
	}
	for _, r := range suffix {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			return src, ""
		}
	}
	return src[:at], strings.ToLower(suffix)
}

// Apply runs Collect, atomically swaps the ipset sets and ensures the INPUT
// rules match cfg.Enabled. keepPorts are the local listening ports (panel-
// owned tunnel sidecars) exempted from the drop — they land ABOVE the drop
// rules as owner-tagged ACCEPTs so a blocklist that covers a tunnel's own
// upstream relay subnets cannot cut the panel's sidecars (lucx.358).
func Apply(cfg Config, keepPorts []int) (ApplyResult, error) {
	var res ApplyResult
	v4, v6, skipped, err := Collect(cfg)
	if err != nil {
		return res, err
	}
	res.Skipped = skipped
	res.V4 = len(v4)
	res.V6 = len(v6)

	if err := applyToFirewall(v4, v6, keepPorts); err != nil {
		return res, err
	}
	if err := ensureRules(keepPorts); err != nil {
		return res, err
	}
	return res, nil
}

// Disable removes the owner-marked rules (drops AND tunnel-port accepts)
// and destroys the ipset sets.
func Disable() error {
	return removeFirewall()
}

// Status probes the live OS state without touching the firewall. want is
// the list of ports the keep rules must currently cover.
func Status(want []int) ProbedStatus {
	return probeStatus(want)
}

// parsePrefixList parses one list body. A single bogus line fails the whole
// list (strict, same as remnanode-antiscan) so a broken mirror never
// silently drops half the block data.
func parsePrefixList(text string) (map[netip.Prefix]struct{}, int, error) {
	pfx := map[netip.Prefix]struct{}{}
	skipped := 0
	for _, line := range strings.Split(text, "\n") {
		token := strings.Fields(line)
		if len(token) == 0 || strings.HasPrefix(token[0], "#") {
			continue
		}
		p, err := parseOnePrefix(token[0])
		if err != nil {
			return nil, skipped, fmt.Errorf("line %q: %w", line, err)
		}
		if unsafePrefix(p) {
			skipped++
			continue
		}
		pfx[p] = struct{}{}
	}
	if len(pfx) == 0 && skipped == 0 {
		return nil, skipped, errors.New("list parsed to zero entries")
	}
	return pfx, skipped, nil
}

// parseOnePrefix accepts CIDR notation (netip) and bare addresses.
func parseOnePrefix(token string) (netip.Prefix, error) {
	if strings.Contains(token, "/") {
		p, err := netip.ParsePrefix(token)
		if err != nil {
			return netip.Prefix{}, err
		}
		return p.Masked(), nil
	}
	a, err := netip.ParseAddr(token)
	if err != nil {
		return netip.Prefix{}, err
	}
	bits := 32
	if a.Is6() {
		bits = 128
	}
	return netip.PrefixFrom(a, bits), nil
}

// unsafePrefix filters entries that would cut the host off from its own
// infrastructure: everything broader than /8 (v4) / /32 (v6) and
// loopback/private/link-local/multicast ranges.
func unsafePrefix(p netip.Prefix) bool {
	a := p.Addr()
	if a.Is4() && p.Bits() < 8 {
		return true
	}
	if a.Is6() && !a.Is4In6() && p.Bits() < 32 {
		return true
	}
	return a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified()
}

// coveredBy reports whether p equals or sits fully inside any prefix of the
// set. Whitelist entries strictly inside p are handled by subtractPrefix —
// a CIDR pair is either disjoint or one contains the other, so "partial
// overlap" means exactly that case.
func coveredBy(p netip.Prefix, set map[netip.Prefix]struct{}) bool {
	for wl := range set {
		if wl.Addr().BitLen() != p.Addr().BitLen() {
			continue
		}
		if wl.Bits() <= p.Bits() && wl.Contains(p.Addr()) {
			return true
		}
	}
	return false
}

// subtractBudget caps how many pieces one blocked prefix may be split into
// while carving whitelist holes. Beyond it the whole prefix stays in the
// DROP set: a /8 with a single /32 hole would otherwise explode into 2^24
// ipset elements. /16-class blocks minus a /24 hole (255 pieces) fit well
// below the cap.
const subtractBudget = 512

// subtractPrefix carves whitelisted prefixes strictly inside p out of it and
// returns the remaining coverage; nil when there is no hole, or when the
// split would exceed subtractBudget pieces — the caller then keeps the whole
// p (the pre-lucx.406 behavior, fail-safe rather than a split storm).
func subtractPrefix(p netip.Prefix, whitelist map[netip.Prefix]struct{}) []netip.Prefix {
	bits := p.Addr().BitLen()
	hole := false
	for w := range whitelist {
		if w.Addr().BitLen() == bits && w.Bits() > p.Bits() && p.Contains(w.Addr()) {
			hole = true
			break
		}
	}
	if !hole {
		return nil
	}
	var out []netip.Prefix
	// Descend only into children that contain a hole; everything else is
	// emitted whole, so the cost is hits × depth, not the address space.
	var walk func(cur netip.Prefix) bool
	walk = func(cur netip.Prefix) bool {
		if _, hit := whitelist[cur]; hit {
			return true // the whole piece is whitelisted: emit nothing
		}
		hasHole := false
		for w := range whitelist {
			if w.Addr().BitLen() == bits && w.Bits() > cur.Bits() && cur.Contains(w.Addr()) {
				hasHole = true
				break
			}
		}
		if !hasHole {
			out = append(out, cur)
			return true
		}
		if len(out)+2 > subtractBudget {
			return false
		}
		if !walk(half(cur, false)) || !walk(half(cur, true)) {
			return false
		}
		return true
	}
	if !walk(p) {
		return nil
	}
	return out
}

// half returns the left (high=false) or right (high=true) child prefix of
// cur at one more bit of precision. cur.Addr() is the network address, so
// its split bit is already clear.
func half(cur netip.Prefix, high bool) netip.Prefix {
	bit := cur.Bits()
	if cur.Addr().Is4() {
		b := cur.Addr().As4()
		if high {
			b[bit/8] |= 1 << (7 - uint(bit)%8)
		}
		return netip.PrefixFrom(netip.AddrFrom4(b), bit+1)
	}
	b := cur.Addr().As16()
	if high {
		b[bit/8] |= 1 << (7 - uint(bit)%8)
	}
	return netip.PrefixFrom(netip.AddrFrom16(b), bit+1)
}
