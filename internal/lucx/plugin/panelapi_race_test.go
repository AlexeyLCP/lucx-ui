// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package plugin

import (
	"strings"
	"sync"
	"testing"
)

// TestPanelTokenConcurrentAccess exercises panel token grant/match/forget and
// pluginEnv concurrently under -race.
func TestPanelTokenConcurrentAccess(t *testing.T) {
	td := t.TempDir()
	old := binFolder
	binFolder = func() string { return td }
	t.Cleanup(func() { binFolder = old })

	const id = "race-plugin"
	forgetPanelToken(id)
	t.Cleanup(func() { forgetPanelToken(id) })

	m := Manifest{
		ID:          id,
		Permissions: map[string][]string{"panelApi": {"inbounds:read"}},
	}

	tok, err := GrantPanelToken(id)
	if err != nil {
		t.Fatalf("GrantPanelToken: %v", err)
	}
	if gotID, ok := MatchPanelToken(tok); !ok || gotID != id {
		t.Fatalf("MatchPanelToken = (%q, %v), want (%q, true)", gotID, ok, id)
	}
	if gotID, ok := MatchPanelToken(tok + "x"); ok || gotID != "" {
		t.Fatalf("MatchPanelToken(wrong) = (%q, %v), want empty/false", gotID, ok)
	}

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				env := pluginEnv(m)
				found := false
				for _, kv := range env {
					if strings.HasPrefix(kv, PanelTokenEnv+"=") {
						found = true
					}
				}
				if !found {
					t.Errorf("pluginEnv missing %s", PanelTokenEnv)
				}
				_, _ = MatchPanelToken(tok)
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for j := 0; j < 50; j++ {
			forgetPanelToken(id)
			_, _ = GrantPanelToken(id)
		}
	}()
	wg.Wait()
}
