// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"strconv"
	"strings"
	"time"
)

// SidecarOnlineGrace is how long olcRTC/qWDTT stay "online" after the last
// byte delta. Same window as NaiveOnlineGrace: idle tunnels produce sparse IO.
const SidecarOnlineGrace = 120 * time.Second

type SidecarTraffic struct {
	Tag      string
	Up       int64
	Down     int64
	Sessions int
}

type deltaCursor struct {
	up, down    int64
	initialized bool
	lastIO      time.Time
}

func sidecarOnline(lastIO, now time.Time) bool {
	return !lastIO.IsZero() && now.Sub(lastIO) <= SidecarOnlineGrace
}

func (m *Manager) foldDelta(key string, up, down int64, ok bool, now time.Time) (dUp, dDown int64, lastIO time.Time) {
	if !ok {
		return 0, 0, time.Time{}
	}
	if now.IsZero() {
		now = time.Now()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.sidecarDelta == nil {
		m.sidecarDelta = make(map[string]*deltaCursor)
	}
	cur, hit := m.sidecarDelta[key]
	if !hit {
		cur = &deltaCursor{}
		m.sidecarDelta[key] = cur
	}
	if cur.initialized {
		if up > cur.up {
			dUp = up - cur.up
		}
		if down > cur.down {
			dDown = down - cur.down
		}
	}
	if dUp > 0 || dDown > 0 {
		cur.lastIO = now
	}
	cur.up, cur.down, cur.initialized = up, down, true
	return dUp, dDown, cur.lastIO
}

// LiveTags returns inbound tags that currently have an online email or that
// appear in extraTags (byte/session activity without a per-user label).
func LiveTags(emailsByTag map[string][]string, onlineEmails []string, extraTags []string) []string {
	on := make(map[string]struct{}, len(onlineEmails))
	for _, e := range onlineEmails {
		e = strings.TrimSpace(e)
		if e != "" {
			on[e] = struct{}{}
		}
	}
	seen := make(map[string]struct{})
	out := make([]string, 0)
	add := func(tag string) {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			return
		}
		if _, ok := seen[tag]; ok {
			return
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	for tag, emails := range emailsByTag {
		for _, e := range emails {
			if _, ok := on[strings.TrimSpace(e)]; ok {
				add(tag)
				break
			}
		}
	}
	for _, tag := range extraTags {
		add(tag)
	}
	return out
}

func parseProcIO(dump string) (rchar, wchar int64) {
	for _, line := range strings.Split(dump, "\n") {
		k, v, found := strings.Cut(line, ":")
		if !found {
			continue
		}
		n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if err != nil || n < 0 {
			continue
		}
		switch strings.TrimSpace(k) {
		case "rchar":
			rchar = n
		case "wchar":
			wchar = n
		}
	}
	return rchar, wchar
}

func parseIpLinkStats(dump string) (rx, tx int64) {
	lines := strings.Split(dump, "\n")
	for i, line := range lines {
		u := strings.ToUpper(strings.TrimSpace(line))
		next := int64(0)
		if i+1 < len(lines) {
			next = firstFieldInt(lines[i+1])
		}
		switch {
		case strings.HasPrefix(u, "RX:"):
			if n := firstFieldInt(line); n > 0 && !strings.Contains(u, "PACKETS") {
				rx = n
			} else {
				rx = next
			}
		case strings.HasPrefix(u, "TX:"):
			if n := firstFieldInt(line); n > 0 && !strings.Contains(u, "PACKETS") {
				tx = n
			} else {
				tx = next
			}
		}
	}
	return rx, tx
}

func firstFieldInt(line string) int64 {
	for _, f := range strings.Fields(line) {
		n, err := strconv.ParseInt(f, 10, 64)
		if err == nil && n >= 0 {
			return n
		}
	}
	return 0
}

// shortcut: /proc/<pid>/io rchar/wchar counts every read+write syscall, so a
// non-routed relay meters roughly its 2x network bytes plus process I/O (logs);
// routed inbounds do not use these deltas for accounting (routedTags guard).
func (m *Manager) collectProcIO(key, tag string) SidecarTraffic {
	d := SidecarTraffic{Tag: tag}
	if !m.IsRunningKey(key) {
		return d
	}
	rchar, wchar, ok := olcrtcProcIO(m.PidOf(key))
	if !ok {
		return d
	}
	now := time.Now()
	var lastIO time.Time
	d.Up, d.Down, lastIO = m.foldDelta(key, wchar, rchar, true, now)
	if sidecarOnline(lastIO, now) {
		d.Sessions = 1
	}
	return d
}

func (m *Manager) CollectOlcrtcTraffic(key, tag string) SidecarTraffic {
	return m.collectProcIO(key, tag)
}

func (m *Manager) CollectTproxyTraffic(key, tag string) SidecarTraffic {
	return m.collectProcIO(key, tag)
}

func (m *Manager) CollectQwdttTraffic(tag string) SidecarTraffic {
	d := SidecarTraffic{Tag: tag}
	if !m.IsRunningKey(QwdttKey) {
		return d
	}
	rx, tx, ok := qwdttIfaceStats()
	if !ok {
		return d
	}
	now := time.Now()
	var lastIO time.Time
	d.Up, d.Down, lastIO = m.foldDelta(QwdttKey, rx, tx, true, now)
	if sidecarOnline(lastIO, now) {
		d.Sessions = 1
	}
	return d
}

// CollectWgosocksTraffic meters one wgosocks inbound via /proc/<pid>/io
// deltas (same relay shortcut as olcRTC/tproxy).
func (m *Manager) CollectWgosocksTraffic(key, tag string) SidecarTraffic {
	return m.collectProcIO(key, tag)
}

// CollectCsqttTraffic meters the singleton csqtt core via /proc/<pid>/io
// deltas (same relay shortcut as olcRTC/tproxy).
func (m *Manager) CollectCsqttTraffic(tag string) SidecarTraffic {
	return m.collectProcIO(CsqttKey, tag)
}

// CollectMasterdnsTraffic meters the singleton masterdns core (same shortcut).
func (m *Manager) CollectMasterdnsTraffic(tag string) SidecarTraffic {
	return m.collectProcIO(MasterdnsKey, tag)
}

// CollectMrttTraffic meters one mrtt inbound via /proc/<pid>/io deltas
// (same relay shortcut as olcRTC/tproxy).
func (m *Manager) CollectMrttTraffic(key, tag string) SidecarTraffic {
	return m.collectProcIO(key, tag)
}

// CollectAivpnTraffic meters the singleton aivpn core (same shortcut).
func (m *Manager) CollectAivpnTraffic(tag string) SidecarTraffic {
	return m.collectProcIO(AivpnKey, tag)
}

// CollectOpenfluxTraffic meters one openflux inbound (per-inbound key).
func (m *Manager) CollectOpenfluxTraffic(key, tag string) SidecarTraffic {
	return m.collectProcIO(key, tag)
}
