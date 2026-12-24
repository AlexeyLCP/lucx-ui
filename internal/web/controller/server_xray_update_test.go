// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package controller

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/web/entity"
	"github.com/mhsanaei/3x-ui/v3/internal/web/locale"

	"github.com/gin-gonic/gin"
)

func TestRespondXrayUpdate(t *testing.T) {
	const failure = "xray v26.12.22 failed the config check and was not installed"
	for _, tc := range []struct {
		name    string
		err     error
		success bool
		msg     string
	}{
		{"success", nil, true, "pages.index.xraySwitchVersionPopover"},
		{"rejected config", errors.New(failure), false, "pages.index.xraySwitchVersionError (" + failure + ")"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/panel/api/server/installXray/v26.12.22", nil)
			c.Set("I18n", func(_ locale.I18nType, key string, _ ...string) string { return key })
			respondXrayUpdate(c, tc.err)

			var response entity.Msg
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusOK || response.Success != tc.success || response.Msg != tc.msg {
				t.Fatalf("status=%d, response=%+v, want success=%t msg=%q", rec.Code, response, tc.success, tc.msg)
			}
		})
	}
}
