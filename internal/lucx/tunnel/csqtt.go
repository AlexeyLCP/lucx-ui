// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
)

const (
	csqttDefaultListen = "0.0.0.0:46000"
	csqttDefaultDNS    = "77.88.8.8,77.88.8.1"
	csqttWebPort       = 46002
	csqttWebUser       = "lucx"
)

// CsqttConfig is the operator-facing configuration of the CSQTT core
// (amurcanov/csqtt rust-server — TURN/RTP, not qWDTT). CLI flags only.
// Binary is operator-supplied (Cores) until release.yml ships a musl build.
type CsqttConfig struct {
	Remark     string `json:"remark"`
	Enabled    bool   `json:"enabled"`
	ListenAddr string `json:"listenAddr"`
	Password   string `json:"password"`
	DeviceID   string `json:"deviceId,omitempty"`
	WebPass    string `json:"webPass,omitempty"`
	WebUser    string `json:"webUser,omitempty"`
	WebPath    string `json:"webPath,omitempty"`
	SubHost    string `json:"subHost"`
	VkHashes   string `json:"vkHashes"`
	ConfigDir  string `json:"configDir"`

	// CloseWebPort firewall-rejects external TCP :46002 (loopback stays open
	// for the site route), for when the panel is only reached via WebPath.
	CloseWebPort bool `json:"closeWebPort,omitempty"`

	// VkTokenInLink makes every panel-managed member link carry the VK access
	// token stored in the CSQTT server, so the client app creates its own VK
	// calls. VkHashes take precedence (CSQTT accepts only one of the two per
	// member), see MemberVkToken.
	VkTokenInLink bool `json:"vkTokenInLink"`
	// MemberGroup is the name (or id) of a CSQTT client group that every
	// panel-managed member is placed in; the group's routing rule, worker count
	// and VK token override then apply to those members. Empty leaves the
	// members' group untouched.
	MemberGroup string `json:"memberGroup"`

	RouteThroughXray bool   `json:"routeThroughXray"`
	OutboundTag      string `json:"outboundTag"`
}

// MemberVkHashes is VkHashes normalised to the comma-separated form the CSQTT
// web API accepts for a member (no whitespace, at most six hashes).
func (c CsqttConfig) MemberVkHashes() string {
	return strings.Join(csqttHashList(c.VkHashes), ",")
}

// MemberVkToken reports whether member links carry the VK token: requested
// and not overridden by explicit VK call hashes.
func (c CsqttConfig) MemberVkToken() bool {
	return c.VkTokenInLink && c.MemberVkHashes() == ""
}

func DefaultCsqttConfig() CsqttConfig {
	return CsqttConfig{ListenAddr: csqttDefaultListen}
}

func (c CsqttConfig) Merge() CsqttConfig {
	if c.ListenAddr == "" {
		c.ListenAddr = csqttDefaultListen
	}
	return c
}

func validCsqttWebPath(p string) error {
	if !strings.HasPrefix(p, "/") {
		return errors.New("csqtt: webPath must start with / (e.g. /my-csqtt)")
	}
	if p == "/" {
		return errors.New("csqtt: webPath / would expose the panel as the whole site")
	}
	for _, r := range p {
		if unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune(`{}"#`, r) {
			return errors.New("csqtt: webPath must not contain whitespace, control, or Caddyfile syntax characters")
		}
	}
	return nil
}

func (c CsqttConfig) Validate() error {
	if _, port, err := net.SplitHostPort(c.ListenAddr); err != nil || port == "" {
		return errors.New("csqtt: listenAddr must be host:port (e.g. 0.0.0.0:46000)")
	}
	if p := c.normalizedWebPath(); p != "" {
		if err := validCsqttWebPath(p); err != nil {
			return err
		}
	}
	return nil
}

// WebUserName is the CSQTT panel login; empty keeps the built-in default.
func (c CsqttConfig) WebUserName() string {
	if u := strings.TrimSpace(c.WebUser); u != "" {
		return u
	}
	return csqttWebUser
}

// normalizedWebPath trims the operator path into the canonical Caddy form:
// leading /, no trailing / (a wildcard is appended at render time).
func (c CsqttConfig) normalizedWebPath() string {
	p := strings.TrimSpace(c.WebPath)
	if p == "" {
		return ""
	}
	// Collapse outer slashes so "///" normalizes to "/" and is rejected by Validate.
	trimmed := strings.Trim(p, "/")
	if trimmed == "" {
		return "/"
	}
	return "/" + trimmed
}

// WebPanelRoute is the site path route fronting the loopback panel over its
// own self-signed TLS. Valid only for a real, Caddyfile-safe sub-path.
func (c CsqttConfig) WebPanelRoute() (CoverRoute, bool) {
	p := c.normalizedWebPath()
	if p == "" || validCsqttWebPath(p) != nil {
		return CoverRoute{}, false
	}
	return CoverRoute{Path: p, Dest: "https://127.0.0.1:" + strconv.Itoa(csqttWebPort)}, true
}

func (c CsqttConfig) EnsurePassword() (CsqttConfig, error) {
	if strings.TrimSpace(c.Password) != "" {
		return c, nil
	}
	pass, err := generateQwdttPassword(16)
	if err != nil {
		return c, err
	}
	c.Password = pass
	return c, nil
}

func (c CsqttConfig) EnsureWebPass() (CsqttConfig, error) {
	if strings.TrimSpace(c.WebPass) != "" {
		return c, nil
	}
	pass, err := generateQwdttPassword(24)
	if err != nil {
		return c, err
	}
	c.WebPass = pass
	return c, nil
}

func (c CsqttConfig) publicPort() int {
	if _, port, err := net.SplitHostPort(c.ListenAddr); err == nil {
		if p, err := strconv.Atoi(port); err == nil && p > 0 {
			return p
		}
	}
	return 46000
}

func (c CsqttConfig) EnsureSubHost() CsqttConfig {
	if strings.TrimSpace(c.SubHost) != "" {
		return c
	}
	ip := detectOutboundIPv4()
	if ip == "" {
		return c
	}
	c.SubHost = ip
	return c
}

func (c CsqttConfig) WithPeerHost(host string) CsqttConfig {
	host = strings.TrimSpace(host)
	if host == "" {
		return c
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	c.SubHost = host
	return c
}

func (c CsqttConfig) ResolveConfigDir() string {
	fallback := DataDir(Csqtt)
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

func (c CsqttConfig) BuildArgs() []string {
	args := []string{
		"--listen", c.ListenAddr,
		"--web-port", strconv.Itoa(csqttWebPort),
		"--config-dir", c.ResolveConfigDir(),
		"--web-user", c.WebUserName(),
		"--dns", csqttDefaultDNS,
	}
	if p := strings.TrimSpace(c.Password); p != "" {
		args = append(args, "--password", p)
	}
	// upstream v2.5.0 removed the --device-id flag; device binding is server-side now.
	if w := strings.TrimSpace(c.WebPass); w != "" {
		args = append(args, "--web-pass", w)
	}
	// The panel nests every route under this prefix itself; the gateway site
	// proxies the path through without stripping, so the two must match.
	if p := c.normalizedWebPath(); p != "" && p != "/" {
		args = append(args, "--web-secret-path", strings.Trim(p, "/"))
	}
	return args
}

func syncCsqttPasswordStamp(dir, password string) {
	password = strings.TrimSpace(password)
	if dir == "" || password == "" {
		return
	}
	if err := mkdirPrivate(dir); err != nil {
		return
	}
	stamp := filepath.Join(dir, "lucx-password")
	prev, err := os.ReadFile(stamp)
	if err != nil {
		_ = os.WriteFile(stamp, []byte(password), 0o600)
		return
	}
	if strings.TrimSpace(string(prev)) == password {
		return
	}
	for _, n := range []string{"csqtt.db", "csqtt.db-wal", "csqtt.db-shm"} {
		_ = os.Remove(filepath.Join(dir, n))
	}
	_ = os.WriteFile(stamp, []byte(password), 0o600)
}

func (c CsqttConfig) shareHost() string {
	h := strings.TrimSpace(c.SubHost)
	if h == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(h); err == nil {
		return host
	}
	return h
}

func csqttHashSep(r rune) bool {
	return r == ',' || r == '+' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
}

func csqttHashList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var out []string
	for _, p := range strings.FieldsFunc(raw, csqttHashSep) {
		if p == "" {
			continue
		}
		out = append(out, p)
		if len(out) == 6 {
			break
		}
	}
	return out
}

// csqttCipherSeed is upstream amurcanov/csqtt v2.5.0's fixed link cipher seed.
const csqttCipherSeed = "csqtt-chiper-key"

func csqttQEscape(s string) string {
	// Upstream URL-encodes each value byte-wise keeping -_.~; a space must be
	// %20 because the client decodes a raw + as a literal plus.
	return strings.ReplaceAll(url.QueryEscape(s), "+", "%20")
}

// csqttEncryptLink seals the share payload like upstream v2.5.0
// (web_panel.rs encrypt_csqtt_link): key = SHA256(seed),
// IV = HMAC-SHA256(key, payload)[:12] — deterministic, AES-256-GCM,
// output = csqtt:// + base64url(IV || ciphertext || tag). On crypto failure it
// falls back to the plaintext base64 form the client can still decrypt-then-reject.
func csqttEncryptLink(payload string) string {
	b64url := base64.RawURLEncoding
	keyHash := sha256.Sum256([]byte(csqttCipherSeed))
	block, err := aes.NewCipher(keyHash[:])
	if err != nil {
		return "csqtt://" + b64url.EncodeToString([]byte(payload))
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "csqtt://" + b64url.EncodeToString([]byte(payload))
	}
	mac := hmac.New(sha256.New, keyHash[:])
	mac.Write([]byte(payload))
	iv := mac.Sum(nil)[:gcm.NonceSize()]
	sealed := gcm.Seal(nil, iv, []byte(payload), nil)
	out := make([]byte, 0, len(iv)+len(sealed))
	out = append(out, iv...)
	out = append(out, sealed...)
	return "csqtt://" + b64url.EncodeToString(out)
}

func csqttHashesParam(hashes []string) string {
	parts := make([]string, len(hashes))
	for i, h := range hashes {
		parts[i] = csqttQEscape(h)
	}
	return strings.Join(parts, "+")
}

func (c CsqttConfig) ClientURI() string {
	host := c.shareHost()
	pass := strings.TrimSpace(c.Password)
	if host == "" || pass == "" {
		return ""
	}
	payload := "connect?v=2&host=" + csqttQEscape(host) +
		"&peer=" + strconv.Itoa(c.publicPort()) +
		"&password=" + csqttQEscape(pass)
	if hashes := csqttHashList(c.VkHashes); len(hashes) > 0 {
		payload += "&hashes=" + csqttHashesParam(hashes)
	}
	return csqttEncryptLink(payload)
}

func CsqttListenPort(cfg CsqttConfig) int {
	return cfg.publicPort()
}

func (c CsqttConfig) String() string {
	return fmt.Sprintf("csqtt listen=%s", c.ListenAddr)
}
