package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestPackSidecarsSupplyChainHardening checks that bin/pack-sidecars.sh:
//   - isolates temporary downloads/builds in a per-run mktemp directory (no hardcoded /tmp/* collisions),
//   - verifies SHA-256 checksums on downloaded prebuilt binaries/archives,
//   - pins mtproto.zig, mieru, and anytls-go to full 40-char commit SHAs instead of mutable tags,
//   - does not unconditionally delete cached qwdtt binaries before checking idempotency.
func TestPackSidecarsSupplyChainHardening(t *testing.T) {
	raw, err := os.ReadFile("bin/pack-sidecars.sh")
	if err != nil {
		t.Fatalf("read bin/pack-sidecars.sh: %v", err)
	}
	src := string(raw)

	if !strings.Contains(src, `WORKDIR="$(mktemp -d)"`) {
		t.Error("bin/pack-sidecars.sh must create an isolated per-run WORKDIR via mktemp -d")
	}
	if !strings.Contains(src, `trap 'rm -rf "$WORKDIR"' EXIT`) {
		t.Error("bin/pack-sidecars.sh must clean up WORKDIR on EXIT")
	}
	for i, line := range strings.Split(src, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.Contains(trimmed, "/tmp/") {
			t.Errorf("line %d still references hardcoded /tmp/ path: %s", i+1, trimmed)
		}
	}

	if !strings.Contains(src, "verify_sha256()") {
		t.Error("bin/pack-sidecars.sh must define verify_sha256()")
	}
	if n := strings.Count(src, "verify_sha256 "); n < 5 {
		t.Errorf("expected at least 5 verify_sha256 calls on downloaded assets, got %d", n)
	}

	shaPinRe := regexp.MustCompile(`^[0-9a-f]{40}$`)
	for _, varName := range []string{"MTPROTO_ZIG_SHA", "MIERU_SHA", "ANYTLS_SHA"} {
		re := regexp.MustCompile(varName + `="([^"]+)"`)
		m := re.FindStringSubmatch(src)
		if len(m) != 2 || !shaPinRe.MatchString(m[1]) {
			t.Errorf("%s must be pinned to a 40-char commit SHA (match=%v)", varName, m)
		}
	}

	if strings.Contains(src, `rm -f "${DEST}/qwdtt-linux-${ARCH}"`) {
		t.Error("bin/pack-sidecars.sh must not unconditionally delete cached qwdtt binary")
	}
}
