// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// GatewayUFWAllow: SSH, 80, 443, panel/sub (unless hidden), and inbounds that
// stay public. moved marks inbounds whose port is withdrawn behind the mask —
// selected maskables, protocols hidden inside the site, and hidden naive.
// Those ports must never re-appear here: Apply re-adds everything in this
// list, so a leak here survives re-applying (lucx.297).
func GatewayUFWAllow(webPort, subPort, sshPort int, rows []PreviewRow, moved map[int]bool, hidePanel bool) []string {
	seen := map[string]bool{}
	var out []string
	add := func(spec string) {
		if spec == "" || seen[spec] {
			return
		}
		seen[spec] = true
		out = append(out, spec)
	}
	add("22/tcp")
	if sshPort > 0 && sshPort != 22 {
		add(fmt.Sprintf("%d/tcp", sshPort))
	}
	add("80/tcp")
	add("443/tcp")
	if !hidePanel {
		if webPort > 0 && webPort != 80 && webPort != 443 {
			add(fmt.Sprintf("%d/tcp", webPort))
		}
		if subPort > 0 && subPort != webPort && subPort != 80 && subPort != 443 {
			add(fmt.Sprintf("%d/tcp", subPort))
		}
	}
	for _, r := range rows {
		if moved[r.InboundID] {
			continue
		}
		port := r.OldPort
		if r.NewPort > 0 {
			port = r.NewPort
		}
		if port <= 0 || port == 22 || port == sshPort {
			continue
		}
		add(fmt.Sprintf("%d/tcp", port))
		add(fmt.Sprintf("%d/udp", port))
	}
	return out
}

// ufwSpecPort parses "22/tcp". SSH stays tcp-only; a delete of 22/udp can
// take the tcp half with it on some ufw versions.
func ufwSpecPort(spec string) (int, bool) {
	proto := strings.LastIndexByte(spec, '/')
	if proto <= 0 {
		return 0, false
	}
	n, err := strconv.Atoi(spec[:proto])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func ufwSSHSpec(spec string, sshPort int) bool {
	n, ok := ufwSpecPort(spec)
	return ok && (n == 22 || (sshPort > 0 && n == sshPort))
}

// GatewayUFWClose is the allow rules Apply must delete: the panel/sub ports
// when they are hidden, and the ports of every moved inbound. Everything the
// allow list keeps stays open.
func GatewayUFWClose(webPort, subPort, sshPort int, rows []PreviewRow, moved map[int]bool, hidePanel bool) []string {
	keep := map[string]bool{}
	for _, spec := range GatewayUFWAllow(webPort, subPort, sshPort, rows, moved, hidePanel) {
		keep[spec] = true
	}
	seen := map[string]bool{}
	var out []string
	add := func(spec string) {
		if spec == "" || seen[spec] || keep[spec] || ufwSSHSpec(spec, sshPort) {
			return
		}
		seen[spec] = true
		out = append(out, spec)
	}
	if hidePanel {
		if webPort > 0 {
			add(fmt.Sprintf("%d/tcp", webPort))
			add(fmt.Sprintf("%d/udp", webPort))
		}
		if subPort > 0 {
			add(fmt.Sprintf("%d/tcp", subPort))
			add(fmt.Sprintf("%d/udp", subPort))
		}
	}
	for _, r := range rows {
		if !moved[r.InboundID] {
			continue
		}
		for _, port := range []int{r.OldPort, r.NewPort} {
			if port <= 0 {
				continue
			}
			add(fmt.Sprintf("%d/tcp", port))
			add(fmt.Sprintf("%d/udp", port))
		}
	}
	return out
}

// GatewayUFWRestore is what Revert re-allows when UFW was already active:
// the panel/sub ports if they were hidden, and each moved inbound's old port.
func GatewayUFWRestore(webPort, subPort int, snap []GatewaySnapshotRow, hidePanel bool) []string {
	seen := map[string]bool{}
	var out []string
	add := func(spec string) {
		if spec == "" || seen[spec] {
			return
		}
		seen[spec] = true
		out = append(out, spec)
	}
	if hidePanel {
		if webPort > 0 {
			add(fmt.Sprintf("%d/tcp", webPort))
		}
		if subPort > 0 && subPort != webPort {
			add(fmt.Sprintf("%d/tcp", subPort))
		}
	}
	for _, sr := range snap {
		if sr.Port <= 0 || sr.Port == 22 {
			continue
		}
		add(fmt.Sprintf("%d/tcp", sr.Port))
		add(fmt.Sprintf("%d/udp", sr.Port))
	}
	return out
}

func parseSSHDPort(cfg string) int {
	port := 22
	for _, line := range strings.Split(cfg, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		if len(f) >= 2 && strings.EqualFold(f[0], "Port") {
			if n, err := strconv.Atoi(f[1]); err == nil && n > 0 && n <= 65535 {
				port = n
			}
		}
	}
	return port
}

func SSHDPort() int {
	b, err := os.ReadFile("/etc/ssh/sshd_config")
	if err != nil {
		return 22
	}
	return parseSSHDPort(string(b))
}

var (
	ufwOSLinux  = runtime.GOOS == "linux"
	ufwLookPath = exec.LookPath
	ufwRun      = func(args ...string) error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "ufw", args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			msg := strings.TrimSpace(string(out))
			if msg == "" {
				return err
			}
			return fmt.Errorf("%s: %w", msg, err)
		}
		return nil
	}
	ufwShowAdded = func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ufw", "show", "added").Output()
		// A missing or broken ufw simply skips the sweep (see ufwSweepClose).
		return string(out), err
	}
)

func UFWAvailable() bool {
	if !ufwOSLinux {
		return false
	}
	_, err := ufwLookPath("ufw")
	return err == nil
}

func UFWActive() bool {
	if !UFWAvailable() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ufw", "status").Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "Status: active")
}

func ApplyUFW(allows, close []string) error {
	if !UFWAvailable() {
		// The panel must not apt-get install system packages on its own: a
		// host with a broken dpkg / read-only /etc turned the mask-apply into
		// a 5-minute hang plus a dpkg error dump (Telegram 26.11). Masking is
		// already applied at this point — tell the operator precisely what to
		// do on the host instead.
		return fmt.Errorf("ufw is not installed — extra ports were NOT closed; install it manually (apt-get install -y ufw), then re-apply the mask (or revert if unwanted)")
	}
	closed := map[int]bool{}
	for _, spec := range close {
		if ufwSSHSpec(spec, 22) {
			continue
		}
		// Missing rule is not a failure: the port was never allowed.
		_ = ufwRun("--force", "delete", "allow", spec)
		if p, ok := ufwSpecPort(spec); ok {
			closed[p] = true
		}
	}
	ufwSweepClose(closed)
	for _, a := range allows {
		if err := ufwAllowSpec(a); err != nil {
			return err
		}
	}
	if err := ufwRun("default", "deny", "incoming"); err != nil {
		return err
	}
	return ufwRun("--force", "enable")
}

// ufwPortToken parses a bare show-added token: "35347", "35347/tcp". A range
// (p1:p2) counts as no single port — a close must not eat ports it does not
// own.
func ufwPortToken(tok string) (int, bool) {
	if i := strings.IndexByte(tok, '/'); i >= 0 {
		tok = tok[:i]
	}
	if strings.ContainsRune(tok, ':') {
		return 0, false
	}
	n, err := strconv.Atoi(tok)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// ufwLineOpensPort parses a `ufw show added` line and reports whether it is an
// incoming allow rule opening one of closed. The target port is the bare
// first token (`allow [in] <port>[/proto]`) or the token after the last
// `port` (`allow … to any port <p> proto tcp`); a `from port` source port and
// application profiles never match. Verified against ufw 0.36.2.
func ufwLineOpensPort(line string, closed map[int]bool) bool {
	line = strings.TrimSpace(line)
	rest, ok := strings.CutPrefix(line, "ufw allow")
	if !ok {
		return false
	}
	f := strings.Fields(rest)
	if len(f) == 0 {
		return false
	}
	i := 0
	switch f[0] {
	case "out":
		return false
	case "in", "log", "log-all":
		i = 1
	}
	if len(f) > i {
		if p, ok := ufwPortToken(f[i]); ok {
			return closed[p]
		}
	}
	// Full syntax: the to-section port is the token after the last "port".
	for j := len(f) - 2; j >= i; j-- {
		if f[j] == "port" {
			if p, ok := ufwPortToken(f[j+1]); ok {
				return closed[p]
			}
			break
		}
	}
	return false
}

// ufwSweepClose deletes every remaining incoming-allow rule that opens one of
// the closed ports in a form the per-spec deletes do not match: a manual bare
// `ufw allow <port>` is stored as one proto-less rule — `delete allow
// <port>/tcp` reports it non-existent — and full-syntax rules (sources,
// `proto tcp to any port X`) never match either. `ufw show added` lines minus
// the `ufw ` prefix are the exact `ufw delete` arguments. A missing read or an
// undeletable rule is not an error, matching the per-spec loop.
// splitUFWRuleArgs splits a `ufw show added` rule body (after stripping the
// leading "ufw ") into individual argv tokens while preserving single-quoted
// comment/app values emitted by ufw.
func splitUFWRuleArgs(s string) []string {
	var args []string
	var cur strings.Builder
	inSingle := false
	inToken := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\'' && !inSingle:
			inSingle = true
			inToken = true
		case c == '\'' && inSingle:
			inSingle = false
		case !inSingle && (c == ' ' || c == '\t' || c == '\r' || c == '\n'):
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteByte(c)
			inToken = true
		}
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args
}

func ufwSweepClose(closed map[int]bool) {
	if len(closed) == 0 {
		return
	}
	out, err := ufwShowAdded()
	if err != nil {
		return
	}
	for _, line := range strings.Split(out, "\n") {
		if !ufwLineOpensPort(line, closed) {
			continue
		}
		ruleArgs := splitUFWRuleArgs(strings.TrimPrefix(strings.TrimSpace(line), "ufw "))
		if len(ruleArgs) == 0 {
			continue
		}
		args := append([]string{"--force", "delete"}, ruleArgs...)
		_ = ufwRun(args...)
	}
}

// ufwAllowSpec keeps SSH as one 22/tcp rule. 22/udp is dropped: on some ufw
// versions deleting that half takes the tcp rule with it.
func ufwAllowSpec(spec string) error {
	if spec != "22/tcp" && ufwSSHSpec(spec, 22) {
		return nil
	}
	return ufwRun("allow", spec)
}

// AllowUFW opens one public port for a naive inbound that stays off the mux.
func AllowUFW(port int) error {
	if port <= 0 || !UFWAvailable() {
		return nil
	}
	if err := ufwAllowSpec(fmt.Sprintf("%d/tcp", port)); err != nil {
		return err
	}
	return ufwAllowSpec(fmt.Sprintf("%d/udp", port))
}

func RevertUFW(wasActive bool, restore []string) error {
	if !UFWAvailable() {
		return nil
	}
	if !wasActive {
		return ufwRun("disable")
	}
	for _, spec := range restore {
		if err := ufwAllowSpec(spec); err != nil {
			return err
		}
	}
	return nil
}
