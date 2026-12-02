// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// Both preview and install accept JSON and form-urlencoded payloads without
// failing JSON decoding on the leading 'u' of "url=...".
func TestPluginLinkEndpointsBindJSONAndForm(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterPluginRoutes(router.Group("/panel/api/plugins"))

	nonGitHub := "https://example.invalid/owner/repo"
	formBody := url.Values{"url": {nonGitHub}}.Encode()
	jsonBody := `{"url":"` + nonGitHub + `"}`

	cases := []struct {
		name        string
		path        string
		contentType string
		body        string
		wantSubstr  string
	}{
		{
			name:        "preview form-urlencoded",
			path:        "/panel/api/plugins/install/url/preview",
			contentType: "application/x-www-form-urlencoded; charset=UTF-8",
			body:        formBody,
			wantSubstr:  "plugin link preview failed (plugin link must point at a public GitHub repository)",
		},
		{
			name:        "preview json",
			path:        "/panel/api/plugins/install/url/preview",
			contentType: "application/json",
			body:        jsonBody,
			wantSubstr:  "plugin link preview failed (plugin link must point at a public GitHub repository)",
		},
		{
			name:        "install form-urlencoded",
			path:        "/panel/api/plugins/install/url",
			contentType: "application/x-www-form-urlencoded; charset=UTF-8",
			body:        formBody,
			wantSubstr:  "plugin link install failed (plugin link must point at a public GitHub repository)",
		},
		{
			name:        "install json",
			path:        "/panel/api/plugins/install/url",
			contentType: "application/json",
			body:        jsonBody,
			wantSubstr:  "plugin link install failed (plugin link must point at a public GitHub repository)",
		},
		{
			name:        "preview malformed json",
			path:        "/panel/api/plugins/install/url/preview",
			contentType: "application/json",
			body:        "{bad",
			wantSubstr:  "plugin link required",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			var resp struct {
				Success bool   `json:"success"`
				Msg     string `json:"msg"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
				t.Fatalf("unmarshal response %q: %v", w.Body.String(), err)
			}
			if w.Code != http.StatusOK || resp.Success {
				t.Fatalf("status=%d success=%v msg=%q, want 200 with success=false", w.Code, resp.Success, resp.Msg)
			}
			if !strings.Contains(resp.Msg, tc.wantSubstr) {
				t.Fatalf("msg = %q, want substring %q", resp.Msg, tc.wantSubstr)
			}
		})
	}
}
