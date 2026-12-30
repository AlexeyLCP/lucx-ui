package service

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/util/common"
	wgutil "github.com/mhsanaei/3x-ui/v3/internal/util/wireguard"
)

const defaultWireguardBase = "10.0.0.0/24"

// wireguardSubnetSettings is the subset of a WireGuard inbound's top-level
// settings JSON this package cares about for subnet resolution. Unlike
// AmneziaWG (whose whole settings shape is a typed struct in
// internal/amneziawg), plain WireGuard has no dedicated Go struct on this
// fork's side at all -- everything else is handled as untyped
// map[string]any -- so this stays a narrow, local decode rather than
// introducing a full struct just for two fields.
type wireguardSubnetSettings struct {
	SubnetIP   string `json:"subnetIp"`
	SubnetCIDR int    `json:"subnetCidr"`
}

// explicitWireguardSubnetBase resolves an admin-configured subnet base out
// of settingsJSON's own subnetIp/subnetCidr fields, mirroring AmneziaWG's
// defaultAmneziaWGSubnetBases. Returns "" when either field is unset/empty
// or doesn't parse as a valid prefix -- callers fall back to
// wireguardAllocationBase's existing infer-from-clients behavior in that
// case, so an inbound saved before this field existed (or one that simply
// never set it) keeps behaving exactly as it always has.
func explicitWireguardSubnetBase(settingsJSON string) string {
	// LUCX-HOOK: kernel peers must stay in the configured interface subnet.
	var kernel struct {
		Kernel  bool   `json:"kernel"`
		Address string `json:"address"`
	}
	if json.Unmarshal([]byte(settingsJSON), &kernel) == nil && kernel.Kernel {
		if prefix, err := netip.ParsePrefix(kernel.Address); err == nil && prefix.Addr().Is4() {
			return prefix.Masked().String()
		}
	}
	// END LUCX-HOOK
	var parsed wireguardSubnetSettings
	if err := json.Unmarshal([]byte(settingsJSON), &parsed); err != nil {
		return ""
	}
	ip := strings.TrimSpace(parsed.SubnetIP)
	if ip == "" || parsed.SubnetCIDR <= 0 {
		return ""
	}
	base := fmt.Sprintf("%s/%d", ip, parsed.SubnetCIDR)
	if _, err := netip.ParsePrefix(base); err != nil {
		return ""
	}
	return base
}

// keepAliveOf dereferences an optional keepalive ("" when nil).
func keepAliveOf(v *model.KeepAliveValue) model.KeepAliveValue {
	if v == nil {
		return ""
	}
	return *v
}

// keepAliveOfPtr wraps a plain keepalive value into the optional pointer.
func keepAliveOfPtr(v model.KeepAliveValue) *model.KeepAliveValue {
	p := v
	return &p
}

// keepAlivePtrOf is keepAliveOfPtr spelled for the xray call sites.
func keepAlivePtrOf(v model.KeepAliveValue) *model.KeepAliveValue {
	return keepAliveOfPtr(v)
}

// keepAliveStr renders the shared keepalive for the core's account builder:
// plain numeric seconds; <=0 (unset, or an AmneziaWG range the core cannot use)
// renders "".
func keepAliveStr(seconds int) string {
	if seconds <= 0 {
		return ""
	}
	return strconv.Itoa(seconds)
}

func wireguardHostAddr(s string) netip.Addr {
	s = strings.TrimSpace(s)
	if s == "" {
		return netip.Addr{}
	}
	if p, err := netip.ParsePrefix(s); err == nil {
		return p.Addr()
	}
	if a, err := netip.ParseAddr(s); err == nil {
		return a
	}
	return netip.Addr{}
}

func wireguardAllocationBase(used []string, fallback string) string {
	for _, u := range used {
		a := wireguardHostAddr(u)
		if !a.IsValid() || !a.Is4() || a.IsUnspecified() {
			continue
		}
		if p, err := a.Prefix(24); err == nil {
			return p.String()
		}
	}
	return fallback
}

const wireguardPoolFloorBits = 16

// allocateWireguardAddress picks the first free single-host address for a new
// peer. used is the exclusion set (already-claimed addresses); base is the
// subnet to allocate from. When allowWidening is true (plain WireGuard) an
// exhausted /24 falls back to its enclosing /16 so large pools keep working;
// when false (AWG / AmneziaWG) allocation is strictly confined to base —
// handing out an address outside the inbound's routed subnet installs a /32
// route that collides with whichever inbound actually owns that subnet.
func allocateWireguardAddress(used []string, base string, allowWidening bool) (string, error) {
	if base == "" {
		base = defaultWireguardBase
	}
	prefix, err := netip.ParsePrefix(base)
	if err != nil {
		return "", err
	}
	hostBits := "32"
	if prefix.Addr().Is6() {
		hostBits = "128"
	}
	taken := make(map[netip.Addr]struct{}, len(used))
	var wide []netip.Prefix
	for _, u := range used {
		p, ok := wireguardClaimedPrefix(u)
		if !ok {
			continue
		}
		if p.IsSingleIP() {
			taken[p.Addr()] = struct{}{}
		} else {
			wide = append(wide, p)
		}
	}
	// wideClaimOf returns a wide claim holding a, so the scan can step over the whole claim:
	// a node may report one spanning the scope, and walking it is 2^64 steps in IPv6.
	wideClaimOf := func(a netip.Addr) (netip.Prefix, bool) {
		for _, p := range wide {
			if p.Contains(a) {
				return p, true
			}
		}
		return netip.Prefix{}, false
	}
	scopes := []netip.Prefix{prefix}
	if allowWidening && prefix.Addr().Is4() && prefix.Bits() > wireguardPoolFloorBits {
		if wider, wErr := prefix.Addr().Prefix(wireguardPoolFloorBits); wErr == nil {
			scopes = append(scopes, wider)
		}
	}
	for _, scope := range scopes {
		addr := scope.Masked().Addr().Next().Next()
		for addr.IsValid() && scope.Contains(addr) {
			if _, ok := taken[addr]; ok {
				addr = addr.Next()
				continue
			}
			if claim, ok := wideClaimOf(addr); ok {
				addr = lastPrefixAddr(claim).Next()
				continue
			}
			return addr.String() + "/" + hostBits, nil
		}
	}
	return "", common.NewError("wireguard: no free address available in", scopes[len(scopes)-1].String())
}

// lastPrefixAddr is the highest address of p.
func lastPrefixAddr(p netip.Prefix) netip.Addr {
	bytes := p.Masked().Addr().AsSlice()
	for bit := p.Bits(); bit < len(bytes)*8; bit++ {
		bytes[bit/8] |= 0x80 >> (bit % 8)
	}
	addr, _ := netip.AddrFromSlice(bytes)
	return addr
}

// normalizeWireguardAllowedIPs validates user-supplied allowedIPs entries and
// canonicalizes them: bare addresses become single-host prefixes, duplicates drop.
func normalizeWireguardAllowedIPs(values []string) ([]string, error) {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		p, err := netip.ParsePrefix(v)
		if err != nil {
			a, aErr := netip.ParseAddr(v)
			if aErr != nil {
				return nil, common.NewError("wireguard: invalid allowedIPs entry:", v)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		norm := p.String()
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

// parseWireguardAllowedIP reads an allowedIPs entry unmasked, a bare address as
// a single host.
func parseWireguardAllowedIP(s string) (netip.Prefix, bool) {
	s = strings.TrimSpace(s)
	p, err := netip.ParsePrefix(s)
	if err != nil {
		a, aErr := netip.ParseAddr(s)
		if aErr != nil || a.Zone() != "" {
			return netip.Prefix{}, false
		}
		p = netip.PrefixFrom(a, a.BitLen())
	}
	return p, true
}

// isWireguardDefaultRoute reports whether an allowedIPs entry carries a /0 mask.
func isWireguardDefaultRoute(s string) bool {
	p, ok := parseWireguardAllowedIP(s)
	return ok && p.Bits() == 0
}

// wireguardClaimedPrefix is the range a stored allowedIPs entry keeps other clients
// out of. Only a 0.0.0.0/0 or ::/0 default route claims nothing (legacy peers carry it).
func wireguardClaimedPrefix(s string) (netip.Prefix, bool) {
	p, ok := parseWireguardAllowedIP(s)
	if !ok {
		return netip.Prefix{}, false
	}
	if p.Bits() == 0 {
		if p.Addr().IsUnspecified() {
			return netip.Prefix{}, false
		}
		// The host bits are stored with it and read back as the peer's tunnel
		// address (amneziawg.FirstIPv4 / FirstIPv6), so they are what it claims.
		return netip.PrefixFrom(p.Addr(), p.Addr().BitLen()), true
	}
	return p.Masked(), true
}

// wireguardAllowedIPsOverlap returns the first entry whose whole range (a /0 holds its entire
// family) overlaps a used one, and that entry; xray routes by containment, not equality.
func wireguardAllowedIPsOverlap(entries, used []string) (entry, taken string) {
	usedPrefixes := make([]netip.Prefix, len(used))
	usedOK := make([]bool, len(used))
	for i, u := range used {
		usedPrefixes[i], usedOK[i] = wireguardClaimedPrefix(u)
	}
	for _, e := range entries {
		ep, ok := parseWireguardAllowedIP(e)
		if !ok {
			continue
		}
		ep = ep.Masked()
		for i, up := range usedPrefixes {
			if usedOK[i] && ep.Overlaps(up) {
				return e, used[i]
			}
		}
	}
	return "", ""
}

// withoutKeptDefaultRoutes drops the /0 entries stored already holds: an edit that
// echoes a legacy peer's default route claims nothing new and must stay possible.
func withoutKeptDefaultRoutes(entries, stored []string) []string {
	return slices.DeleteFunc(slices.Clone(entries), func(e string) bool {
		return isWireguardDefaultRoute(e) && slices.Contains(stored, e)
	})
}

// LUCX-HOOK: refuseWideWireguardAttach rejects a default-route allowedIPs entry
// that overlaps an address a peer of the TARGET inbound already holds (upstream
// 3.12): a /0 with host bits reads back as that host's tunnel address. The
// fork's per-tunnel reallocation then applies to finite entries only.
func refuseWideWireguardAttach(entries []string, existing []model.Client) error {
	used := make([]string, 0, len(existing))
	for _, c := range existing {
		used = append(used, model.WireguardAllowedIPs(c)...)
	}
	if entry, taken := wireguardAllowedIPsOverlap(entries, used); entry != "" {
		return common.NewError("wireguard: allowedIPs entry", entry, "overlaps", taken, "used by another client")
	}
	return nil
}

func defaultTunnelPeerKeypair(c *model.Client) error {
	if c.PrivateKey == "" && c.PublicKey == "" {
		privateKey, publicKey, err := wgutil.GenerateWireguardKeypair()
		if err != nil {
			return err
		}
		c.PrivateKey, c.PublicKey = privateKey, publicKey
	} else if c.PublicKey == "" {
		publicKey, err := wgutil.PublicKeyFromPrivate(c.PrivateKey)
		if err != nil {
			return err
		}
		c.PublicKey = publicKey
	}
	return nil
}

// defaultWireguardClients fills in blank WireGuard credentials for newly added
// clients: a generated keypair when none was provided, a derived public key when
// only a private key was given, and a unique tunnel address allocated from the
// inbound's subnet. It mutates both the typed clients and the parallel raw client
// maps that get persisted into the inbound settings. Existing values are never
// overwritten, so editing a client never rotates its keys.
//
// crossInboundUsed maps AllowedIPs already claimed by clients on every OTHER
// WireGuard/AmneziaWG inbound on this panel to a human-readable description
// of which inbound holds it (see otherTunnelAllowedIPs). It is folded into
// used only AFTER the base subnet is resolved, so an unrelated inbound's
// subnet can never skew this inbound's own base-subnet resolution — it only
// ever narrows which addresses are free to hand out or accept, and lets a
// manual-entry collision name the other inbound instead of just the address.
//
// settingsJSON is checked first for an admin-configured subnetIp/subnetCidr
// (see explicitWireguardSubnetBase) — set explicitly, that always wins.
// Only when it's unset does base fall back to inferring from existing
// clients' own addresses, and finally to defaultWireguardBase, exactly as
// before this field existed.
func defaultWireguardClients(settingsJSON string, existing, clients []model.Client, interfaceClients []any, crossInboundUsed map[string]string) error {
	used := make([]string, 0)
	// LUCX-HOOK: reserve the kernel server address and prevent pool widening.
	var kernel struct {
		Kernel  bool   `json:"kernel"`
		Address string `json:"address"`
	}
	_ = json.Unmarshal([]byte(settingsJSON), &kernel)
	if kernel.Kernel && kernel.Address != "" {
		if prefix, err := netip.ParsePrefix(kernel.Address); err == nil {
			used = append(used, prefix.Addr().String()+"/32")
		}
	}
	// END LUCX-HOOK
	for i := range existing {
		used = append(used, model.WireguardAllowedIPs(existing[i])...)
	}
	base := explicitWireguardSubnetBase(settingsJSON)
	if base == "" {
		base = wireguardAllocationBase(used, defaultWireguardBase)
	}
	for addr := range crossInboundUsed {
		used = append(used, addr)
	}
	for i := range clients {
		c := &clients[i]
		if err := defaultTunnelPeerKeypair(c); err != nil {
			return err
		}
		if len(c.AllowedIPs) == 0 {
			// LUCX-HOOK: kernel interfaces have an explicit finite subnet.
			addr, err := allocateWireguardAddress(used, base, !kernel.Kernel)
			// END LUCX-HOOK
			if err != nil {
				return err
			}
			c.AllowedIPs = []string{addr}
		} else {
			normalized, err := normalizeWireguardAllowedIPs(c.AllowedIPs)
			if err != nil {
				return err
			}
			if len(normalized) == 0 {
				return common.NewError("wireguard: allowedIPs has no usable entry")
			}
			if entry, taken := wireguardAllowedIPsOverlap(normalized, used); taken != "" {
				if where := crossInboundUsed[taken]; where != "" {
					return common.NewError("wireguard: allowedIPs entry", entry, "overlaps", taken, "used by a client on", where)
				}
				return common.NewError("wireguard: allowedIPs entry", entry, "overlaps", taken, "used by another client")
			}
			c.AllowedIPs = normalized
		}
		// LUCX-HOOK: fork keeps a default keepalive on WG clients (25s) when omitted.
		others := append(append([]model.Client(nil), existing...), clients[:i]...)
		if err := validateWireguardDevices(settingsJSON, others, c, crossInboundUsed); err != nil {
			return err
		}
		used = append(used, model.WireguardAllowedIPs(*c)...)
		if keepAliveOf(c.KeepAlive) == "" {
			c.KeepAlive = keepAliveOfPtr("25")
		}

		if i < len(interfaceClients) {
			if m, ok := interfaceClients[i].(map[string]any); ok {
				m["privateKey"] = c.PrivateKey
				m["publicKey"] = c.PublicKey
				m["allowedIPs"] = c.AllowedIPs
				m["wireguardDevices"] = c.WireguardDevices
				m["wgDeviceLimit"] = c.WgDeviceLimit
				if c.PreSharedKey != "" {
					m["preSharedKey"] = c.PreSharedKey
				}
				m["keepAlive"] = c.KeepAlive.String()
				interfaceClients[i] = m
			}
		}
	}
	return nil
}
