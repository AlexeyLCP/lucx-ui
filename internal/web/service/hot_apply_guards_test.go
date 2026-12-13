// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package service

import (
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

func TestHotApplyNeedsFullRestart(t *testing.T) {
	xhttpReality := []byte(`{"listen":"0.0.0.0","port":10443,"protocol":"vless","tag":"in-10443",` +
		`"streamSettings":{"network":"xhttp","security":"reality","realitySettings":{"target":"example.com:443"}}}`)
	realityTcp := []byte(`{"listen":"0.0.0.0","port":8443,"protocol":"vless","tag":"in-8443",` +
		`"streamSettings":{"network":"tcp","security":"reality","realitySettings":{"target":"example.com:443"}}}`)
	xhttpPlain := []byte(`{"listen":"0.0.0.0","port":2087,"protocol":"vless","tag":"in-2087",` +
		`"streamSettings":{"network":"xhttp","security":"none"}}`)
	plainVless := []byte(`{"listen":"0.0.0.0","port":2087,"protocol":"vless","tag":"in-2087",` +
		`"streamSettings":{"network":"tcp","security":"tls"}}`)

	cases := []struct {
		name string
		diff *xray.HotDiff
		want bool
	}{
		{"nil diff", nil, false},
		{"user-only diff", &xray.HotDiff{AddedUsers: []xray.UserOp{{Tag: "in-2087", Email: "a@b.c"}}}, false},
		{"plain vless added", &xray.HotDiff{AddedInbounds: [][]byte{plainVless}}, false},
		{"xhttp+reality added", &xray.HotDiff{AddedInbounds: [][]byte{xhttpReality}}, true},
		{"reality over tcp added", &xray.HotDiff{AddedInbounds: [][]byte{realityTcp}}, true},
		{"xhttp without reality added", &xray.HotDiff{AddedInbounds: [][]byte{xhttpPlain}}, true},
		{
			"mixed: plain and xhttp+reality",
			&xray.HotDiff{AddedInbounds: [][]byte{plainVless, xhttpReality}},
			true,
		},
		{
			"reality inbound changed = removed + re-added",
			&xray.HotDiff{
				RemovedInboundTags: []string{"in-10443"},
				AddedInbounds:      [][]byte{xhttpReality},
			},
			true,
		},
		{"malformed inbound json", &xray.HotDiff{AddedInbounds: [][]byte{[]byte(`{broken`)}}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hotApplyNeedsFullRestart(tc.diff); got != tc.want {
				t.Fatalf("hotApplyNeedsFullRestart = %v, want %v", got, tc.want)
			}
		})
	}
}
