// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package middleware

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/lucx/tunnel"
	"github.com/mhsanaei/3x-ui/v3/internal/util/wirecodec"
)

// A node advertises anytls-users only when its AnyTLS binary takes a users
// file: the master hands out seed-derived passwords for a node-hosted AnyTLS
// inbound only to a node that says so. The stock caps always stay.
func TestConfigEnvelopeMiddleware_AnytlsUsersCap(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, users := range []bool{true, false} {
		t.Run(map[bool]string{true: "users-file binary", false: "binary without users file"}[users], func(t *testing.T) {
			restore := tunnel.SetAnytlsCapsForTest(users, false)
			defer restore()

			router := gin.New()
			router.Use(ConfigEnvelopeMiddleware())
			router.GET("/x", func(c *gin.Context) { c.Status(http.StatusOK) })
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/x", nil))

			caps := strings.Split(w.Header().Get(wirecodec.CapsHeader), ",")
			if got := slices.Contains(caps, tunnel.AnytlsUsersCap); got != users {
				t.Fatalf("caps = %v, anytls-users present = %v, want %v", caps, got, users)
			}
			if !slices.Contains(caps, wirecodec.CapZstd) || !slices.Contains(caps, wirecodec.CapTrafficSnapshot) {
				t.Fatalf("caps = %v, want the stock node caps kept", caps)
			}
		})
	}
}
