// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"encoding/json"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// hotApplyNeedsFullRestart reports whether the diff adds an inbound whose
// handler must not be built through the HandlerService API. Xray 26.x
// constructs an XHTTP+REALITY inbound added via AddInbound half-initialized:
// the listener accepts TCP, but the REALITY state machine never answers and
// the handler stays dead until a full restart (#241 — hit at every boot,
// where the core starts from the persisted config and the panel hot-applies
// the fresh render). A restart rebuilds the handler correctly, so such
// additions are declared unsupported and the caller falls back to one.
func hotApplyNeedsFullRestart(diff *xray.HotDiff) bool {
	if diff == nil {
		return false
	}
	for _, raw := range diff.AddedInbounds {
		var probe struct {
			StreamSettings struct {
				Network  string `json:"network"`
				Security string `json:"security"`
			} `json:"streamSettings"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil {
			continue
		}
		if probe.StreamSettings.Network == "xhttp" || probe.StreamSettings.Security == "reality" {
			return true
		}
	}
	return false
}
