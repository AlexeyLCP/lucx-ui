// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"encoding/base64"
	"encoding/json"
)

// FreeTurnShareConfig is the per-client payload encoded into a freeturn:// URI.
// Transport is a client-side choice (tcp or udp); Mode describes the server's
// local backend and must match the server inbound.
type FreeTurnShareConfig struct {
	Provider    string
	Peer        string
	Transport   string
	Mode        string
	ObfProfile  string
	ObfKey      string
	ObfTimingMs int
	ClientID    string
	Listen      string
	Name        string
	VKLink      string
}

type freeTurnURIWire struct {
	Version    int    `json:"v"`
	Provider   string `json:"provider"`
	Peer       string `json:"peer"`
	Transport  string `json:"transport,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Bond       bool   `json:"bond,omitempty"`
	ObfProfile string `json:"obf,omitempty"`
	ObfKey     string `json:"key,omitempty"`
	TimingMs   int    `json:"timing,omitempty"`
	ClientID   string `json:"cid,omitempty"`
	Listen     string `json:"listen,omitempty"`
	Name       string `json:"name,omitempty"`
	VKLink     string `json:"vk,omitempty"`
}

// FreeTurnShareURI encodes the upstream v1 freeturn://<base64url(JSON)> link.
// A separate URI is produced for every client transport.
func FreeTurnShareURI(cfg FreeTurnShareConfig) string {
	if cfg.Provider == "" || cfg.Peer == "" {
		return ""
	}
	if cfg.Transport != "tcp" && cfg.Transport != "udp" {
		return ""
	}
	if cfg.Mode != "tcp" && cfg.Mode != "udp" {
		return ""
	}
	wire := freeTurnURIWire{
		Version: 1,
		Provider: cfg.Provider,
		Peer: cfg.Peer,
		Transport: cfg.Transport,
		Mode: cfg.Mode,
		ClientID: cfg.ClientID,
		Listen: cfg.Listen,
		Name: cfg.Name,
		VKLink: cfg.VKLink,
	}
	if cfg.ObfProfile != "" && cfg.ObfProfile != "none" {
		wire.ObfProfile = cfg.ObfProfile
		wire.ObfKey = cfg.ObfKey
		wire.TimingMs = cfg.ObfTimingMs
	}
	payload, err := json.Marshal(wire)
	if err != nil {
		return ""
	}
	return "freeturn://" + base64.RawURLEncoding.EncodeToString(payload)
}
