// Package version compares 3x-ui release versions ("v3.8.0" or "3.8.0") and dev commits.
package version

import (
	"math"
	"strconv"
	"strings"
)

// PanelChannel identifies the release track of an installed panel binary.
type PanelChannel string

const (
	ChannelUnknown PanelChannel = ""
	ChannelStable  PanelChannel = "stable"
	ChannelDev     PanelChannel = "dev"

	// MinExplicitUpdateChannelVersion is the first release that honors an explicit dev flag on updatePanel.
	MinExplicitUpdateChannelVersion = "3.4.1"
)

// Compare returns -1, 0 or 1 as a is older than, equal to or newer than b, and
// false when either side is not a plain MAJOR.MINOR.PATCH version.
func Compare(a, b string) (int, bool) {
	aParts, okA := parse(a)
	bParts, okB := parse(b)
	if !okA || !okB {
		return 0, false
	}
	for i := range len(aParts) {
		if aParts[i] > bParts[i] {
			return 1, true
		}
		if aParts[i] < bParts[i] {
			return -1, true
		}
	}
	return 0, true
}

// Normalize strips surrounding space and a leading "v" from a version tag.
func Normalize(v string) string {
	return strings.TrimPrefix(strings.TrimSpace(v), "v")
}

func isHexSHA(s string) bool {
	if len(s) < 7 || len(s) > 40 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') && (r < 'A' || r > 'F') {
			return false
		}
	}
	return true
}

// IsCommitSHA reports whether s is a 7-to-40 character hexadecimal git commit SHA.
func IsCommitSHA(s string) bool {
	return isHexSHA(strings.TrimSpace(s))
}

// ParseDevCommit extracts the normalized commit SHA from a "dev+<hex>" build version.
func ParseDevCommit(v string) (string, bool) {
	s := strings.TrimSpace(v)
	// LUCX-HOOK: fork dev builds advertise "lucx.<N>+dev+<hex>" (config.GetPanelVersion).
	if strings.HasPrefix(s, "lucx.") {
		marker := strings.Index(s, "+dev+")
		if marker < 0 || !isLucxMinor(s[:marker]) {
			return "", false
		}
		s = s[marker+1:]
	}
	if !strings.HasPrefix(s, "dev+") {
		return "", false
	}
	commit := s[len("dev+"):]
	if !isHexSHA(commit) {
		return "", false
	}
	return strings.ToLower(commit), true
}

func isLucxMinor(s string) bool {
	rest, ok := strings.CutPrefix(s, "lucx.")
	if !ok || rest == "" {
		return false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// CommitsEqual matches short and full git commit SHAs by case-insensitive prefix.
func CommitsEqual(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if !isHexSHA(a) || !isHexSHA(b) {
		return false
	}
	if len(a) > len(b) {
		a, b = b, a
	}
	return strings.HasPrefix(b, a)
}

// ClassifyPanelVersion classifies an official stable release or "dev+<sha>" build.
func ClassifyPanelVersion(v string) (PanelChannel, string) {
	if commit, ok := ParseDevCommit(v); ok {
		return ChannelDev, commit
	}
	if _, ok := parse(v); ok {
		return ChannelStable, Normalize(v)
	}
	return ChannelUnknown, ""
}

// SupportsExplicitUpdateChannel reports whether a panel version honors explicit dev=true/false overrides.
func SupportsExplicitUpdateChannel(v string) bool {
	ch, _ := ClassifyPanelVersion(v)
	switch ch {
	case ChannelDev:
		return true
	case ChannelStable:
		cmp, ok := Compare(v, MinExplicitUpdateChannelVersion)
		return ok && cmp >= 0
	default:
		return false
	}
}

func parse(v string) ([3]int, bool) {
	var result [3]int
	// LUCX-HOOK: "3.9.0-lucx.280" is still 3.9.0 for the base compare.
	// The fork minor is decided separately (panel.lucxMinor).
	v = Normalize(v)
	if i := strings.Index(v, "-lucx."); i >= 0 {
		if !isLucxMinor(v[i+1:]) {
			return result, false
		}
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return result, false
	}
	for i, part := range parts {
		if part == "" {
			return result, false
		}
		for _, r := range part {
			if r < '0' || r > '9' {
				return result, false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil || n < 0 || n > math.MaxInt32 {
			return result, false
		}
		result[i] = n
	}
	return result, true
}
