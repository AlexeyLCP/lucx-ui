// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

const (
	// mrttDefaultListen is the upstream default UDP endpoint (-listen).
	mrttDefaultListen = "0.0.0.0:56000"
	// mrttIface is the kernel TUN the binary creates in -instance mode
	// (upstream default mrtt1). One mrtt inbound per host (csqtt/aivpn rule),
	// so the fixed name never collides.
	mrttIface = "mrtt1"
	// mrttSubnet is the client subnet for the mrtt1 TUN, passed as the
	// interface host address — upstream rejects the bare .0 network form
	// ("нужен адрес хоста IPv4 в подсети от /16 до /24"). Must differ from
	// csqtt 10.66.67.0/24 and the patched qWDTT 10.68.66.1/16 (Aitamij stand
	// report, issue #278).
	mrttSubnet = "10.66.68.1/24"
	// mrttRouteTable carries mrtt1 → Xray TUN policy rules (1910 is csqtt's).
	mrttRouteTable = 1911
	// mrttCipherSeed is upstream ttrroyy/MRTT's fixed link cipher seed
	// (LegacyMrttLink.kt — including the upstream "chiper" typo).
	mrttCipherSeed = "mrtt-chiper-key"
)

// MrttKey is the manager key of the per-inbound mrtt instance.
func MrttKey(inboundID int) string {
	return fmt.Sprintf("mrtt-%d", inboundID)
}

// MrttTunName is the Xray TUN device name for a routed mrtt inbound.
func MrttTunName(inboundID int) string {
	return "tun" + strconv.Itoa(inboundID)
}

// MrttTunGateway is the /30 gateway on the Xray TUN (csqtt 10.252 / qwdtt
// 10.253 pool; a host routes at most one inbound per id).
func MrttTunGateway(inboundID int) string {
	if inboundID >= 1 && inboundID < 254 {
		return "10.254." + strconv.Itoa((inboundID%253)+200) + ".1/30"
	}
	return "10.251." + strconv.Itoa((inboundID%253)+1) + ".1/30"
}

// MrttConfig is the operator-facing configuration of the MRTT core
// (ttrroyy/MRTT mrtt-server, GPL-3.0 — TCP-over-WebRTC media, TUN datapath).
// The server runs in the panel-managed instance mode (-instance -no-nat
// -no-web -desired): the panel owns NAT/firewall and pushes per-client
// passwords via the polled desired file.
type MrttConfig struct {
	Remark     string `json:"remark"`
	Enabled    bool   `json:"enabled"`
	ListenAddr string `json:"listenAddr"`
	DNS        string `json:"dns"`
	TunAddr    string `json:"tunAddr"`
	ConfigDir  string `json:"configDir"`
	SubHost    string `json:"subHost"`

	RouteThroughXray bool   `json:"routeThroughXray"`
	OutboundTag      string `json:"outboundTag,omitempty"`
}

func DefaultMrttConfig() MrttConfig {
	return MrttConfig{
		ListenAddr: mrttDefaultListen,
		DNS:        "8.8.8.8",
		TunAddr:    mrttSubnet,
	}
}

func (c MrttConfig) Merge() MrttConfig {
	if c.ListenAddr == "" {
		c.ListenAddr = mrttDefaultListen
	}
	if c.DNS == "" {
		c.DNS = "8.8.8.8"
	}
	if c.TunAddr == "" {
		c.TunAddr = mrttSubnet
	}
	return c
}

func (c MrttConfig) Validate() error {
	if _, port, err := net.SplitHostPort(c.ListenAddr); err != nil || port == "" {
		return errors.New("mrtt: listenAddr must be host:port (e.g. 0.0.0.0:56000)")
	}
	if p, err := strconv.Atoi(portOf(c.ListenAddr)); err != nil || p < 1 || p > 65535 {
		return errors.New("mrtt: listen port out of range")
	}
	ip, ipnet, err := net.ParseCIDR(c.TunAddr)
	// Upstream assigns the value to the mrtt1 interface, so the panel must
	// gate on the same contract the binary enforces — otherwise it crash-loops.
	hostErr := errors.New("mrtt: tunAddr must be a host IPv4 address in a /16../24 subnet (e.g. 10.66.68.1/24)")
	if err != nil || ip.To4() == nil {
		return hostErr
	}
	if ones, _ := ipnet.Mask.Size(); ones < 16 || ones > 24 {
		return hostErr
	}
	if ip.Equal(ipnet.IP) {
		return hostErr // bare network address (10.66.68.0/24) — the logged crash loop
	}
	return nil
}

func portOf(addr string) string {
	if _, port, err := net.SplitHostPort(addr); err == nil {
		return port
	}
	return ""
}

func (c MrttConfig) publicPort() int {
	if p, err := strconv.Atoi(portOf(c.ListenAddr)); err == nil && p > 0 {
		return p
	}
	return 56000
}

func (c MrttConfig) ResolveConfigDir() string {
	fallback := DataDir(Mrtt)
	d := strings.TrimSpace(c.ConfigDir)
	if d == "" {
		return fallback
	}
	abs, err := filepath.Abs(d)
	if err != nil {
		return fallback
	}
	root, err := filepath.Abs(workDir())
	if err != nil {
		return fallback
	}
	sep := string(filepath.Separator)
	if abs == root || strings.HasPrefix(abs, root+sep) {
		return abs
	}
	return fallback
}

// DesiredPath is the per-inbound members file the server polls every 3s
// (and reloads on SIGHUP).
func (c MrttConfig) DesiredPath() string {
	return filepath.Join(c.ResolveConfigDir(), "desired.json")
}

func (c MrttConfig) BuildArgs(inboundID int) []string {
	return []string{
		"-listen", c.ListenAddr,
		"-instance", "mrtt-" + strconv.Itoa(inboundID),
		"-no-nat",
		"-no-web",
		"-iface", mrttIface,
		"-tun-addr", c.TunAddr,
		"-dns", c.DNS,
		"-config-dir", c.ResolveConfigDir(),
		"-desired", c.DesiredPath(),
	}
}

func (c MrttConfig) shareHost() string {
	h := strings.TrimSpace(c.SubHost)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

func (c MrttConfig) WithPeerHost(host string) MrttConfig {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != "" {
		c.SubHost = host
	}
	return c
}

func (c MrttConfig) String() string {
	return fmt.Sprintf("mrtt listen=%s tun=%s", c.ListenAddr, c.TunAddr)
}

// MrttConfigFromInbound parses the inbound settings JSON.
func MrttConfigFromInbound(ib *model.Inbound) (MrttConfig, bool) {
	if ib == nil || ib.Protocol != model.Mrtt {
		return MrttConfig{}, false
	}
	cfg := DefaultMrttConfig()
	if raw := strings.TrimSpace(ib.Settings); raw != "" && raw != "{}" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	if r := strings.TrimSpace(ib.Remark); r != "" && strings.TrimSpace(cfg.Remark) == "" {
		cfg.Remark = r
	}
	cfg.Enabled = ib.Enable
	if ib.Port > 0 {
		if _, p, err := net.SplitHostPort(cfg.ListenAddr); err != nil || p == "56000" || p == "0" {
			cfg.ListenAddr = net.JoinHostPort("0.0.0.0", strconv.Itoa(ib.Port))
		}
	}
	return cfg.Merge(), true
}

// MrttInstanceFromInbound is the manager-facing desired state. The desired
// members file is written separately (WriteMrttDesired) so membership changes
// never restart the process — the server polls the file every 3s.
func MrttInstanceFromInbound(ib *model.Inbound) (Instance, bool) {
	cfg, ok := MrttConfigFromInbound(ib)
	if !ok {
		return Instance{}, false
	}
	key := MrttKey(ib.Id)
	if !ib.Enable {
		return Instance{Core: Mrtt, Key: key, Enabled: false}, true
	}
	if err := cfg.Validate(); err != nil {
		return Instance{Core: Mrtt, Key: key, Enabled: false}, true
	}
	inst := Instance{
		Core:      Mrtt,
		Key:       key,
		Enabled:   true,
		Args:      cfg.BuildArgs(ib.Id),
		ProbePort: 0, // UDP-only listener; process-alive status only (olcrtc pattern).
	}
	if cfg.RouteThroughXray {
		inst.RouteThroughXray = true
		inst.TunName = MrttTunName(ib.Id)
		inst.RouteTable = mrttRouteTable
		inst.RouteIfaces = []string{mrttIface}
	}
	return inst, true
}

// MrttPassword derives a member password from the panel secret (naive HMAC
// pattern — nothing stored, no DB table). Hex keeps every upstream
// desired.json constraint: ≤256 bytes, no '|', no control chars, no
// leading/trailing spaces.
func MrttPassword(secret []byte, inboundID int, email string) string {
	mac := hmac.New(sha256.New, secret)
	fmt.Fprintf(mac, "lucx-mrtt-pass:%d:%s", inboundID, strings.ToLower(strings.TrimSpace(email)))
	return hex.EncodeToString(mac.Sum(nil))[:32]
}

// MrttPasswordCounter is one member's cumulative counter from the mrtt-server
// passwords.json database (upstream server/statistics.go increments it on raw
// datapath traffic and persists it periodically).
type MrttPasswordCounter struct {
	Up   int64
	Down int64
}

// MrttMemberDelta is one member's traffic increment since the previous scrape.
type MrttMemberDelta struct {
	Password string
	Up       int64
	Down     int64
}

// ReadMrttPasswordCounters reads the per-member cumulative counters the
// mrtt-server instance persists in <configDir>/passwords.json. A missing file
// (process not started yet) is not an error and returns an empty map.
func ReadMrttPasswordCounters(configDir string) (map[string]MrttPasswordCounter, error) {
	path := filepath.Join(strings.TrimSpace(configDir), "passwords.json")
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]MrttPasswordCounter{}, nil
		}
		return nil, err
	}
	var file struct {
		Passwords map[string]struct {
			UpBytes   int64 `json:"up_bytes"`
			DownBytes int64 `json:"down_bytes"`
		} `json:"passwords"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	out := make(map[string]MrttPasswordCounter, len(file.Passwords))
	for password, count := range file.Passwords {
		if password == "" || count.UpBytes < 0 || count.DownBytes < 0 {
			continue
		}
		out[password] = MrttPasswordCounter{Up: count.UpBytes, Down: count.DownBytes}
	}
	return out, nil
}

// CollectMrttMemberTraffic diffs cumulative passwords.json counters for one
// mrtt instance. The first observation of a password establishes the
// baseline (counters survive panel restarts), and a decrease starts a new
// epoch credited from the fresh value.
func (m *Manager) CollectMrttMemberTraffic(key string, counters map[string]MrttPasswordCounter) []MrttMemberDelta {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.mrttMemberDelta == nil {
		m.mrttMemberDelta = make(map[string]map[string][2]int64)
	}
	prev := m.mrttMemberDelta[key]
	if prev == nil {
		prev = make(map[string][2]int64, len(counters))
		m.mrttMemberDelta[key] = prev
	}
	next := make(map[string][2]int64, len(counters))
	deltas := make([]MrttMemberDelta, 0)
	for password, count := range counters {
		next[password] = [2]int64{count.Up, count.Down}
		old, seen := prev[password]
		if !seen {
			continue
		}
		up, down := count.Up-old[0], count.Down-old[1]
		if up < 0 || down < 0 {
			up, down = count.Up, count.Down
		}
		if up > 0 || down > 0 {
			deltas = append(deltas, MrttMemberDelta{Password: password, Up: up, Down: down})
		}
	}
	m.mrttMemberDelta[key] = next
	return deltas
}

// mrttDesired is one upstream server/desired.go file.
type mrttDesired struct {
	Passwords []MrttDesiredEntry `json:"passwords"`
}

// MrttDesiredEntry is one upstream server/desired.go password row.
type MrttDesiredEntry struct {
	Password      string `json:"password"`
	Name          string `json:"name,omitempty"`
	ExpiresAt     int64  `json:"expires_at"`
	IsDeactivated bool   `json:"is_deactivated"`
}

// MrttDesiredJSON renders the members file bytes: one active entry per
// enabled, unexpired attached client (quota filtering is the service layer's
// job — it needs the traffic counters). Omitted entries revoke — the
// server-side membership is fully derived state.
func MrttDesiredJSON(secret []byte, ib *model.Inbound, clients []model.Client) ([]byte, error) {
	now := time.Now().UnixMilli()
	out := mrttDesired{}
	for _, c := range clients {
		email := strings.TrimSpace(c.Email)
		if email == "" {
			continue
		}
		if !c.Enable {
			continue
		}
		if c.ExpiryTime != 0 && c.ExpiryTime <= now {
			continue
		}
		out.Passwords = append(out.Passwords, MrttDesiredEntry{
			Password: MrttPassword(secret, ib.Id, email),
			Name:     email,
		})
	}
	return json.MarshalIndent(out, "", "  ")
}

// mrttQEscape mirrors the upstream query builder: byte-wise percent-encoding
// keeping -_.~; a space must be %20 because the client decodes a raw + as a
// literal plus (same convention as the CSQTT link builder).
func mrttQEscape(s string) string {
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// mrttEncryptLink seals the share payload like upstream LegacyMrttLink.kt:
// key = SHA256(seed), AES-256-GCM with a random 12-byte nonce,
// output = mrtt:// + base64url(nonce || ciphertext || tag). On crypto failure
// it falls back to the plaintext base64 form the client can decrypt-then-reject.
func mrttEncryptLink(payload string) string {
	b64url := base64.RawURLEncoding
	keyHash := sha256.Sum256([]byte(mrttCipherSeed))
	block, err := aes.NewCipher(keyHash[:])
	if err != nil {
		return "mrtt://" + b64url.EncodeToString([]byte(payload))
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "mrtt://" + b64url.EncodeToString([]byte(payload))
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		mac := hmac.New(sha256.New, keyHash[:])
		mac.Write([]byte(payload))
		nonce = mac.Sum(nil)[:gcm.NonceSize()]
	}
	sealed := gcm.Seal(nil, nonce, []byte(payload), nil)
	out := make([]byte, 0, len(nonce)+len(sealed))
	out = append(out, nonce...)
	out = append(out, sealed...)
	return "mrtt://" + b64url.EncodeToString(out)
}

// MrttClientURI renders the per-client mrtt:// share link
// (connect?v=2&host=&peer=&password=&name=).
func (c MrttConfig) MrttClientURI(inboundID int, secret []byte, email string) string {
	host := c.shareHost()
	if host == "" || email == "" {
		return ""
	}
	payload := "connect?v=2&host=" + mrttQEscape(host) +
		"&peer=" + strconv.Itoa(c.publicPort()) +
		"&password=" + mrttQEscape(MrttPassword(secret, inboundID, email)) +
		"&name=" + mrttQEscape(email)
	return mrttEncryptLink(payload)
}
