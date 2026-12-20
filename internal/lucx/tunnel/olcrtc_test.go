// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"strings"
	"testing"
)

func TestDefaultOlcrtcConfig(t *testing.T) {
	cfg := DefaultOlcrtcConfig()
	if cfg.Provider != "jitsi" || cfg.Transport != "datachannel" {
		t.Fatalf("defaults = %+v", cfg)
	}
	if cfg.DNS != "8.8.8.8:53" || cfg.VP8Fps != 60 || cfg.VP8Batch != 64 {
		t.Fatalf("defaults = %+v", cfg)
	}
}

func TestOlcrtcValidate(t *testing.T) {
	base := func() OlcrtcConfig {
		c := DefaultOlcrtcConfig()
		c.RoomID = "https://meet.example.org/room"
		c.CryptoKey = strings.Repeat("ab", 32)
		return c
	}
	if err := base().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}
	cases := []struct {
		name   string
		mutate func(*OlcrtcConfig)
	}{
		{"no room", func(c *OlcrtcConfig) { c.RoomID = " " }},
		{"bad provider", func(c *OlcrtcConfig) { c.Provider = "zoom" }},
		{"bad transport", func(c *OlcrtcConfig) { c.Transport = "udp" }},
		{"telemost+datachannel", func(c *OlcrtcConfig) { c.Provider = "telemost"; c.Transport = "datachannel" }},
		{"telemost+seichannel", func(c *OlcrtcConfig) { c.Provider = "telemost"; c.Transport = "seichannel" }},
		{"wbstream+datachannel", func(c *OlcrtcConfig) { c.Provider = "wbstream"; c.Transport = "datachannel" }},
		{"salutejazz+vp8channel", func(c *OlcrtcConfig) { c.Provider = "salutejazz"; c.Transport = "vp8channel" }},
		{"salutejazz+videochannel", func(c *OlcrtcConfig) { c.Provider = "salutejazz"; c.Transport = "videochannel" }},
		{"dion+datachannel", func(c *OlcrtcConfig) { c.Provider = "dion"; c.Transport = "datachannel" }},
		{"dion+videochannel", func(c *OlcrtcConfig) { c.Provider = "dion"; c.Transport = "videochannel" }},
		{"dion+seichannel", func(c *OlcrtcConfig) { c.Provider = "dion"; c.Transport = "seichannel" }},
		{"ktalk+vp8channel", func(c *OlcrtcConfig) { c.Provider = "ktalk"; c.Transport = "vp8channel" }},
		{"ktalk+videochannel", func(c *OlcrtcConfig) { c.Provider = "ktalk"; c.Transport = "videochannel" }},
		{"ktalk+seichannel", func(c *OlcrtcConfig) { c.Provider = "ktalk"; c.Transport = "seichannel" }},
		{"vkteams+datachannel", func(c *OlcrtcConfig) { c.Provider = "vkteams"; c.Transport = "datachannel" }},
		{"vkteams+seichannel", func(c *OlcrtcConfig) { c.Provider = "vkteams"; c.Transport = "seichannel" }},
		{"dns bare ip", func(c *OlcrtcConfig) { c.DNS = "8.8.8.8" }},
		{"bad key", func(c *OlcrtcConfig) { c.CryptoKey = "short" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
	// Empty key is OK at Validate — EnsureCryptoKey fills it on save.
	emptyKey := base()
	emptyKey.CryptoKey = ""
	if err := emptyKey.Validate(); err != nil {
		t.Fatalf("empty key must pass Validate: %v", err)
	}
}

func TestOlcrtcRenderYAML(t *testing.T) {
	cfg := DefaultOlcrtcConfig()
	cfg.RoomID = "https://meet.example.org/r"
	cfg.CryptoKey = strings.Repeat("cd", 32)
	cfg.Debug = true
	got := cfg.RenderYAML("/tmp/olcrtc-data")
	for _, want := range []string{
		"mode: srv",
		`provider: "jitsi"`,
		`id: "https://meet.example.org/r"`,
		`key: "` + cfg.CryptoKey + `"`,
		`transport: "datachannel"`,
		`dns: "8.8.8.8:53"`,
		"debug: true",
		"interval: 10s",
		"timeout: 15s",
		"failures: 4",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("YAML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "data:") {
		t.Errorf("OLC2 treats data: as a names-file override; omit it:\n%s", got)
	}
	if strings.Contains(got, "vp8:") {
		t.Errorf("datachannel must not render vp8 block:\n%s", got)
	}

	cfg.Transport = "vp8channel"
	cfg.VP8Fps = 30
	cfg.VP8Batch = 16
	got = cfg.RenderYAML("")
	for _, want := range []string{
		`transport: "vp8channel"`,
		"vp8:",
		"fps: 30",
		"batch_size: 16",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("vp8 YAML missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "data:") {
		t.Errorf("empty dataDir must omit data key:\n%s", got)
	}

	cfg.Transport = "seichannel"
	cfg.SeiFps, cfg.SeiBatch, cfg.SeiFrag, cfg.SeiAck = 30, 64, 900, 2000
	got = cfg.RenderYAML("")
	for _, want := range []string{
		`transport: "seichannel"`,
		"sei:",
		"fragment_size: 900",
		"ack_timeout_ms: 2000",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("sei YAML missing %q:\n%s", want, got)
		}
	}

	cfg.Transport = "videochannel"
	cfg.VideoW, cfg.VideoH, cfg.VideoFps, cfg.VideoCodec = 1080, 1080, 30, "qrcode"
	got = cfg.RenderYAML("")
	for _, want := range []string{
		`transport: "videochannel"`,
		"video:",
		"width: 1080",
		`codec: "qrcode"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("video YAML missing %q:\n%s", want, got)
		}
	}
}

// The ghostlane-fork extras must render the exact schema of core v0.15.1 and
// default to the stock handshake/gathering/relay-off behavior.
func TestOlcrtcGhostlaneExtras(t *testing.T) {
	cfg := DefaultOlcrtcConfig()
	cfg.RoomID = "https://meet.example.org/r"
	got := cfg.RenderYAML("")
	for _, banned := range []string{"ice_local_ip", "dtls:", "udp:"} {
		if strings.Contains(got, banned) {
			t.Errorf("default config must not render %s:\n%s", banned, got)
		}
	}

	cfg.ICELocalIP = "10.20.30.40"
	cfg.DTLSProfile = "chrome-linux-138-compat-v1"
	cfg.UDPEnabled = true
	cfg.UDPMaxFlows = 512
	got = cfg.RenderYAML("")
	for _, want := range []string{
		`ice_local_ip: "10.20.30.40"`,
		`profile: "chrome-linux-138-compat-v1"`,
		"udp:",
		"enabled: true",
		"max_flows: 512",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("extras YAML missing %q:\n%s", want, got)
		}
	}

	if err := (OlcrtcConfig{Provider: "jitsi", Transport: "datachannel", DNS: "8.8.8.8:53", DTLSProfile: "bogus"}).Validate(); err == nil {
		t.Error("bogus dtls profile must fail validation")
	}
	if err := (OlcrtcConfig{Provider: "jitsi", Transport: "datachannel", DNS: "8.8.8.8:53", ICELocalIP: "not-an-ip"}).Validate(); err == nil {
		t.Error("non-IPv4 ice local ip must fail validation")
	}
	if err := (OlcrtcConfig{Provider: "jitsi", Transport: "datachannel", DNS: "8.8.8.8:53", UDPMaxFlows: -1}).Validate(); err == nil {
		t.Error("negative udp max flows must fail validation")
	}
	off := DefaultOlcrtcConfig()
	off.RoomID = "https://meet.example.org/r"
	off.DTLSProfile = "off"
	if err := off.Validate(); err != nil {
		t.Errorf("dtls off must validate: %v", err)
	}
}

func TestOlcrtcTransportMatrix(t *testing.T) {
	ok := func(provider, transport string) {
		t.Helper()
		c := DefaultOlcrtcConfig()
		c.RoomID = "r"
		c.Provider, c.Transport = provider, transport
		if err := c.Validate(); err != nil {
			t.Fatalf("%s+%s: %v", provider, transport, err)
		}
	}
	ok("jitsi", "seichannel")
	ok("jitsi", "videochannel")
	ok("telemost", "videochannel")
	ok("vkcalls", "vp8channel")
	ok("mtslink", "vp8channel")
	ok("wbstream", "seichannel")
	ok("wbstream", "videochannel")
	ok("wbstream", "vp8channel")
	ok("salutejazz", "datachannel")
	ok("dion", "vp8channel")
	ok("ktalk", "datachannel")
	ok("vkteams", "vp8channel")
	ok("vkteams", "videochannel")

	if got := CoerceOlcrtcTransport(OlcrtcConfig{Provider: "vkteams", Transport: "datachannel"}).Transport; got != "vp8channel" {
		t.Fatalf("coerce vkteams = %q, want vp8channel", got)
	}

	if got := CoerceOlcrtcTransport(OlcrtcConfig{Provider: "dion", Transport: "datachannel"}).Transport; got != "vp8channel" {
		t.Fatalf("coerce dion = %q, want vp8channel", got)
	}
	if got := CoerceOlcrtcTransport(OlcrtcConfig{Provider: "ktalk", Transport: "vp8channel"}).Transport; got != "datachannel" {
		t.Fatalf("coerce ktalk = %q, want datachannel", got)
	}
	if got := CoerceOlcrtcTransport(OlcrtcConfig{Provider: "salutejazz", Transport: "vp8channel"}).Transport; got != "datachannel" {
		t.Fatalf("coerce salutejazz = %q, want datachannel", got)
	}
}

func TestOlcrtcClientURI(t *testing.T) {
	cfg := DefaultOlcrtcConfig()
	cfg.RoomID = "https://meet.example.org/r"
	cfg.CryptoKey = strings.Repeat("ef", 32)
	got := cfg.ClientURI()
	want := "olcrtc://jitsi?datachannel@https://meet.example.org/r#" + cfg.CryptoKey
	if got != want {
		t.Fatalf("URI = %q, want %q", got, want)
	}
	sj := cfg
	sj.Provider, sj.Transport = "salutejazz", "datachannel"
	if sjg := sj.ClientURI(); sjg != "olcrtc://salutejazz?datachannel@https://meet.example.org/r#"+cfg.CryptoKey {
		t.Fatalf("salutejazz URI = %q", sjg)
	}
	kt := cfg
	kt.Provider, kt.Transport = "ktalk", "datachannel"
	kt.RoomID = "https://acme.ktalk.ru/room"
	if ktg := kt.ClientURI(); ktg != "olcrtc://ktalk?datachannel@https://acme.ktalk.ru/room#"+cfg.CryptoKey {
		t.Fatalf("ktalk URI = %q", ktg)
	}
	dn := cfg
	dn.Provider, dn.Transport = "dion", "vp8channel"
	dn.RoomID = "https://dion.vc/event/abc-def-ghi"
	dn.VP8Fps, dn.VP8Batch = 60, 64
	if dng := dn.ClientURI(); dng != "olcrtc://dion?vp8channel<vp8-fps=60&vp8-batch=64>@https://dion.vc/event/abc-def-ghi#"+cfg.CryptoKey {
		t.Fatalf("dion URI = %q", dng)
	}
	vt := cfg
	vt.Provider, vt.Transport = "vkteams", "vp8channel"
	vt.RoomID = "https://calls.myteam.mail.ru/join/abc123"
	vt.VP8Fps, vt.VP8Batch = 30, 64
	if vtg := vt.ClientURI(); vtg != "olcrtc://vkteams?vp8channel<vp8-fps=30&vp8-batch=64>@https://calls.myteam.mail.ru/join/abc123#"+cfg.CryptoKey {
		t.Fatalf("vkteams URI = %q", vtg)
	}

	cfg.Transport = "vp8channel"
	cfg.VP8Fps = 60
	cfg.VP8Batch = 64
	got = cfg.ClientURI()
	if !strings.Contains(got, "vp8channel<vp8-fps=60&vp8-batch=64>") {
		t.Fatalf("vp8 URI = %q", got)
	}

	cfg.Transport = "seichannel"
	cfg.SeiFps, cfg.SeiBatch, cfg.SeiFrag, cfg.SeiAck = 30, 64, 900, 2000
	got = cfg.ClientURI()
	if !strings.Contains(got, "seichannel<fps=30&batch=64&frag=900&ack-ms=2000>") {
		t.Fatalf("sei URI = %q", got)
	}

	cfg.Transport = "videochannel"
	cfg.VideoW, cfg.VideoH, cfg.VideoFps, cfg.VideoCodec = 1080, 1080, 30, "qrcode"
	got = cfg.ClientURI()
	if !strings.Contains(got, "videochannel<video-w=1080&video-h=1080&video-fps=30&video-codec=qrcode>") {
		t.Fatalf("video URI = %q", got)
	}

	cfg.RoomID = ""
	if cfg.ClientURI() != "" {
		t.Fatal("empty room must yield empty URI")
	}
}

func TestOlcrtcEnsureCryptoKey(t *testing.T) {
	cfg := DefaultOlcrtcConfig()
	cfg.RoomID = "room"
	got, err := cfg.EnsureCryptoKey()
	if err != nil {
		t.Fatal(err)
	}
	if !validCryptoKey(got.CryptoKey) {
		t.Fatalf("generated key invalid: %q", got.CryptoKey)
	}
	// Second call keeps the existing key.
	keep := got.CryptoKey
	got2, err := got.EnsureCryptoKey()
	if err != nil || got2.CryptoKey != keep {
		t.Fatalf("EnsureCryptoKey must keep existing key, got %q", got2.CryptoKey)
	}
}

func TestOlcrtcYAMLEscapes(t *testing.T) {
	cfg := DefaultOlcrtcConfig()
	cfg.RoomID = `room"quote`
	cfg.CryptoKey = strings.Repeat("11", 32)
	got := cfg.RenderYAML("")
	if !strings.Contains(got, `id: "room\"quote"`) {
		t.Fatalf("room quote not escaped:\n%s", got)
	}
}
