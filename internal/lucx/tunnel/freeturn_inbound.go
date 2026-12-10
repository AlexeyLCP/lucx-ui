// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/logger"
)

const FreeTurnDefaultProvider = "vk"

// FreeTurnConfig contains the server-side settings stored in inbound.settings.
// Mode selects the local backend protocol; it is deliberately independent of
// the client's TURN transport (TCP/TLS or UDP).
type FreeTurnConfig struct {
	Mode        string
	Connect     string
	Provider    string
	ObfProfile  string
	ObfKey      string
	ObfTimingMs int
	ClientListen string
	CallLinks   string
}

type freeTurnInboundSettings struct {
	Mode         string `json:"mode"`
	Connect      string `json:"connect"`
	Provider     string `json:"provider"`
	ObfProfile   string `json:"obfProfile"`
	ObfKey       string `json:"obfKey"`
	ObfTimingMs  int    `json:"obfTimingMs"`
	ClientListen string `json:"clientListen"`
	CallLinks    string `json:"callLinks"`
}

// FreeTurnKey returns the Manager key for one FreeTurn inbound.
func FreeTurnKey(inboundID int) string {
	return fmt.Sprintf("freeturn-%d", inboundID)
}

// FreeTurnConfigFromInbound parses and defaults the FreeTurn portion of
// inbound.settings. It does not mutate the stored inbound or issued links.
func FreeTurnConfigFromInbound(ib *model.Inbound) (FreeTurnConfig, bool) {
	if ib == nil || ib.Protocol != model.FreeTurn {
		return FreeTurnConfig{}, false
	}
	var raw freeTurnInboundSettings
	if settings := strings.TrimSpace(ib.Settings); settings != "" && settings != "{}" {
		if err := json.Unmarshal([]byte(settings), &raw); err != nil {
			return FreeTurnConfig{}, false
		}
	}
	mode := strings.TrimSpace(raw.Mode)
	if mode == "" {
		mode = "tcp"
	}
	provider := strings.TrimSpace(raw.Provider)
	if provider == "" {
		provider = FreeTurnDefaultProvider
	}
	profile := strings.TrimSpace(raw.ObfProfile)
	if profile == "" {
		profile = "none"
	}
	listen := strings.TrimSpace(raw.ClientListen)
	if listen == "" {
		listen = "127.0.0.1:9000"
	}
	return FreeTurnConfig{
		Mode: mode,
		Connect: strings.TrimSpace(raw.Connect),
		Provider: provider,
		ObfProfile: profile,
		ObfKey: strings.TrimSpace(raw.ObfKey),
		ObfTimingMs: raw.ObfTimingMs,
		ClientListen: listen,
		CallLinks: raw.CallLinks,
	}, true
}

// Validate checks the values passed to FreeTurn's server CLI.
func (c FreeTurnConfig) Validate() error {
	switch c.Mode {
	case "tcp", "udp":
	default:
		return fmt.Errorf("backend mode must be tcp or udp")
	}
	if err := validateFreeTurnHostPort(c.Connect); err != nil {
		return fmt.Errorf("backend address: %w", err)
	}
	switch c.Provider {
	case "vk", "direct":
	default:
		return fmt.Errorf("provider must be vk or direct")
	}
	switch c.ObfProfile {
	case "none":
		if strings.TrimSpace(c.ObfKey) != "" || c.ObfTimingMs != 0 {
			return fmt.Errorf("obfuscation key/timing requires an obfuscation profile")
		}
	case "rtpopus", "rtpopus2", "rtpopus3":
		if len(c.ObfKey) != 64 {
			return fmt.Errorf("obfuscation key must contain 64 hexadecimal characters")
		}
		if _, err := hex.DecodeString(c.ObfKey); err != nil {
			return fmt.Errorf("obfuscation key must be hexadecimal")
		}
	default:
		return fmt.Errorf("unsupported obfuscation profile %q", c.ObfProfile)
	}
	if c.ObfTimingMs < 0 || c.ObfTimingMs > 60000 {
		return fmt.Errorf("obfuscation timing must be between 0 and 60000 ms")
	}
	if err := validateFreeTurnHostPort(c.ClientListen); err != nil {
		return fmt.Errorf("client listen address: %w", err)
	}
	if c.Provider == "vk" && strings.TrimSpace(c.CallLinks) == "" {
		return fmt.Errorf("VK provider requires at least one per-client call invitation")
	}
	if strings.TrimSpace(c.CallLinks) != "" {
		return validateFreeTurnCallLinks(c.CallLinks)
	}
	return nil
}

func validateFreeTurnHostPort(value string) error {
	host, portText, err := net.SplitHostPort(strings.TrimSpace(value))
	if err != nil || strings.TrimSpace(host) == "" {
		return fmt.Errorf("expected host:port")
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("port must be between 1 and 65535")
	}
	return nil
}

// validateFreeTurnCallLinks checks the "email=https://vk.ru/call/join/..." lines.
func validateFreeTurnCallLinks(raw string) error {
	entries := 0
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		email, link, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(email) == "" || !IsFreeTurnVKCallLink(link) {
			return fmt.Errorf("call links must be one email=https://vk.ru/call/join/... entry per line")
		}
		entries++
	}
	if entries == 0 {
		return fmt.Errorf("at least one VK Calls invitation is required")
	}
	return nil
}

// FreeTurnVKCallLink returns the per-client VK Calls invitation from settings.
// One line is "email=https://vk.ru/call/join/...".
func (c FreeTurnConfig) FreeTurnVKCallLink(email string) string {
	want := strings.TrimSpace(email)
	if want == "" {
		return ""
	}
	for _, line := range strings.Split(c.CallLinks, "\n") {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if ok && strings.EqualFold(strings.TrimSpace(key), want) && IsFreeTurnVKCallLink(value) {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

// IsFreeTurnVKCallLink accepts only HTTPS VK Calls invitation URLs.
func IsFreeTurnVKCallLink(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host != "vk.ru" && host != "vk.com" {
		return false
	}
	path := strings.Trim(u.Path, "/")
	return strings.HasPrefix(path, "call/join/") && len(strings.TrimPrefix(path, "call/join/")) > 0
}

// FreeTurnClientID derives a stable 128-bit ID. A persisted per-inbound authSeed
// wins; otherwise the panel secret + inbound ID scope the key. IDs never enter logs.
func FreeTurnClientID(secret []byte, ib *model.Inbound, email string) string {
	if ib == nil || len(secret) == 0 || strings.TrimSpace(email) == "" {
		return ""
	}
	key := secret
	inboundID := ib.Id
	if seed := AuthSeed(ib.Settings); seed != "" {
		key = []byte(seed)
		inboundID = 0
	}
	mac := hmac.New(sha256.New, key)
	_, _ = fmt.Fprintf(mac, "lucx-freeturn-client:%d:%s", inboundID, strings.ToLower(strings.TrimSpace(email)))
	return hex.EncodeToString(mac.Sum(nil)[:16])
}

// FreeTurnInstanceFromInbound builds the supervised CLI-only sidecar instance.
// The allowlist file is intentionally not put in Instance.ExtraFiles or the
// fingerprint: FreeTurn hot-reloads it and client changes must not restart it.
func FreeTurnInstanceFromInbound(ib *model.Inbound, clients []model.Client, secret []byte) (Instance, bool) {
	if ib == nil || ib.Protocol != model.FreeTurn || ib.Id <= 0 {
		return Instance{}, false
	}
	key := FreeTurnKey(ib.Id)
	disabled := func() (Instance, bool) {
		return Instance{Core: FreeTurn, Key: key, Enabled: false}, true
	}
	if !ib.Enable {
		return disabled()
	}
	if ib.Port < 1 || ib.Port > 65535 {
		logger.Warningf("tunnel: %s disabled: inbound port must be between 1 and 65535", key)
		return disabled()
	}
	cfg, ok := FreeTurnConfigFromInbound(ib)
	if !ok {
		logger.Warningf("tunnel: %s disabled: invalid settings JSON", key)
		return disabled()
	}
	if err := cfg.Validate(); err != nil {
		logger.Warningf("tunnel: %s disabled: %v", key, err)
		return disabled()
	}
	if len(secret) == 0 {
		logger.Warningf("tunnel: %s disabled: panel secret is unavailable", key)
		return disabled()
	}

	listenHost := strings.TrimSpace(ib.Listen)
	if listenHost == "" {
		listenHost = "0.0.0.0"
	}
	if host, _, err := net.SplitHostPort(listenHost); err == nil {
		listenHost = host
	}
	listenHost = strings.Trim(listenHost, "[]")
	listenAddr := net.JoinHostPort(listenHost, strconv.Itoa(ib.Port))

	clientsPath := filepath.Join(dataDirFor(key, FreeTurn), "clients.json")
	count, err := writeFreeTurnClients(clientsPath, ib, clients, secret, cfg)
	if err != nil {
		logger.Warningf("tunnel: %s disabled: write clients allowlist: %v", key, err)
		return disabled()
	}
	if count == 0 {
		logger.Warningf("tunnel: %s disabled: no enabled panel clients are attached", key)
		return disabled()
	}
	clientsPath = absPath(clientsPath)

	args := []string{
		"-listen", listenAddr,
		"-connect", cfg.Connect,
		"-mode", cfg.Mode,
		"-clients-file", clientsPath,
		"-obf-profile", cfg.ObfProfile,
	}
	if cfg.ObfProfile != "none" {
		args = append(args, "-obf-key", cfg.ObfKey)
	}
	if cfg.ObfTimingMs > 0 {
		args = append(args, "-obf-timing", fmt.Sprintf("%dms", cfg.ObfTimingMs))
	}
	return Instance{
		Core: FreeTurn,
		Key: key,
		Enabled: true,
		Args: args,
		ProbePort: 0, // FreeTurn always listens on UDP; the Manager's TCP/TLS probe does not apply.
	}, true
}

type freeTurnClientInfo struct {
	Comment string `json:"comment,omitempty"`
}

type freeTurnClientsFile struct {
	Clients map[string]freeTurnClientInfo `json:"clients"`
}

func writeFreeTurnClients(path string, ib *model.Inbound, clients []model.Client, secret []byte, cfg FreeTurnConfig) (int, error) {
	doc := freeTurnClientsFile{Clients: make(map[string]freeTurnClientInfo)}
	for _, client := range clients {
		if !client.Enable || strings.TrimSpace(client.Email) == "" {
			continue
		}
		if cfg.Provider == "vk" && cfg.FreeTurnVKCallLink(client.Email) == "" {
			continue
		}
		id := FreeTurnClientID(secret, ib, client.Email)
		if id == "" {
			continue
		}
		doc.Clients[id] = freeTurnClientInfo{Comment: strings.TrimSpace(client.Comment)}
	}
	payload, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return 0, err
	}
	payload = append(payload, '\n')
	if err := writeFreeTurnFileAtomic(path, payload); err != nil {
		return 0, err
	}
	return len(doc.Clients), nil
}

func writeFreeTurnFileAtomic(path string, payload []byte) error {
	dir := filepath.Dir(path)
	if err := mkdirPrivate(dir); err != nil {
		return err
	}
	if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, payload) {
		return os.Chmod(path, 0o600)
	}
	tmp, err := os.CreateTemp(dir, ".clients-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	if dirFile, err := os.Open(dir); err == nil {
		_ = dirFile.Sync()
		_ = dirFile.Close()
	}
	return nil
}
