package scanguard

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Issue #272 (list trust): a per-source `url@<sha256>` pin must verify the
// fetched bytes (a poisoned mirror aborts the refresh), and the growth guard
// must refuse a refresh whose collected prefix count explodes over the cap.

func TestSplitSourceChecksum(t *testing.T) {
	sha := strings.Repeat("ab", 32)
	url, pin := splitSourceChecksum("https://l.test/a@" + sha)
	if url != "https://l.test/a" || pin != sha {
		t.Fatalf("url=%q pin=%q", url, pin)
	}
	url, pin = splitSourceChecksum("https://l.test/a@" + strings.Repeat("zz", 32))
	if url != "https://l.test/a@"+strings.Repeat("zz", 32) || pin != "" {
		t.Fatalf("non-hex suffix must stay a plain URL: url=%q pin=%q", url, pin)
	}
	url, pin = splitSourceChecksum("https://user@l.test/a")
	if url != "https://user@l.test/a" || pin != "" {
		t.Fatalf("userinfo URL must not pin: url=%q pin=%q", url, pin)
	}
	url, pin = splitSourceChecksum("https://l.test/a")
	if url != "https://l.test/a" || pin != "" {
		t.Fatalf("plain URL: url=%q pin=%q", url, pin)
	}
}

func TestCollectChecksumPinVerify(t *testing.T) {
	body := "203.0.113.0/24\n"
	sum := sha256.Sum256([]byte(body))
	pin := hex.EncodeToString(sum[:])
	old := httpFetch
	t.Cleanup(func() { httpFetch = old })
	httpFetch = func(url string) ([]byte, error) {
		switch url {
		case "https://l.test/pinned":
			return []byte(body), nil
		case "https://l.test/evil":
			return []byte("11.0.0.0/8\n"), nil
		}
		return nil, nil
	}

	good := Config{Enabled: true, Sources: []string{"https://l.test/pinned@" + pin}}
	v4, _, _, err := Collect(good)
	if err != nil || len(v4) != 1 {
		t.Fatalf("pinned source should collect: v4=%v err=%v", v4, err)
	}

	// Corrupt one nibble: hex.EncodeToString returns a new string, so flip it
	// via a rebuild (strings are not addressable).
	pinBytes := []byte(pin)
	pinBytes[0] = '0'
	bad := Config{Enabled: true, Sources: []string{"https://l.test/pinned@" + string(pinBytes)}}
	if _, _, _, err := Collect(bad); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("mismatched pin must abort, got %v", err)
	}

	// The mismatch aborts BEFORE the evil mirror is consulted: swap the evil
	// body in and confirm the poisoned content never collects.
	httpFetch = func(url string) ([]byte, error) {
		if url == "https://l.test/pinned" {
			return []byte("198.51.100.0/24\n"), nil // poisoned
		}
		return nil, nil
	}
	if _, _, _, err := Collect(bad); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("poisoned pinned source must abort, got %v", err)
	}
}

func TestCollectGrowthGuard(t *testing.T) {
	old := httpFetch
	t.Cleanup(func() { httpFetch = old })
	body := "203.0.113.0/24\n198.51.100.0/24\n"
	httpFetch = func(url string) ([]byte, error) {
		if url == "https://l.test/a" {
			return []byte(body), nil
		}
		return nil, nil
	}
	cfg := Config{Enabled: true, Sources: []string{"https://l.test/a"}}

	cfg.MaxPrefixes = 1
	if _, _, _, err := Collect(cfg); err == nil || !strings.Contains(err.Error(), "anomalous list growth") {
		t.Fatalf("over-cap refresh must abort, got %v", err)
	}
	cfg.MaxPrefixes = 2
	v4, v6, _, err := Collect(cfg)
	if err != nil || len(v4)+len(v6) != 2 {
		t.Fatalf("at-cap refresh must pass: v4=%d v6=%d err=%v", len(v4), len(v6), err)
	}
	cfg.MaxPrefixes = 0 // off
	if _, _, _, err := Collect(cfg); err != nil {
		t.Fatalf("guard off must pass: %v", err)
	}
}
