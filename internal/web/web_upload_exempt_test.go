package web

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestPanelMaxBodyBytesMiddlewareExemptsLargeUploads verifies large upload
// endpoints accept >10 MiB bodies while non-exempt routes fail with 413.
func TestPanelMaxBodyBytesMiddlewareExemptsLargeUploads(t *testing.T) {
	gin.SetMode(gin.TestMode)

	r := gin.New()
	r.Use(panelMaxBodyBytesMiddleware())
	handler := func(c *gin.Context) {
		n, err := io.Copy(io.Discard, c.Request.Body)
		if err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				c.Status(http.StatusRequestEntityTooLarge)
				return
			}
			c.Status(http.StatusInternalServerError)
			return
		}
		if n != panelMaxRequestBodyBytes+1 {
			c.Status(http.StatusBadRequest)
			return
		}
		c.Status(http.StatusOK)
	}

	exemptRoutes := []string{
		"/panel/api/server/importDB",
		"/panel/api/plugins/install",
		"/panel/api/tunnel/aivpn/upload",
		"/panel/api/tunnel/wgo/upload",
		"/panel/api/tunnel/telemt/upload",
		"/panel/api/tunnel/mtproto-zig/upload",
		"/custom/panel/api/plugins/install",
	}
	cappedRoute := "/panel/api/inbounds/add"

	for _, path := range exemptRoutes {
		r.POST(path, handler)
	}
	r.POST(cappedRoute, handler)

	oversized := make([]byte, panelMaxRequestBodyBytes+1)

	for _, path := range exemptRoutes {
		t.Run("exempt "+path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(oversized))
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST %s with >10 MiB body: status = %d, want 200", path, rec.Code)
			}
		})
	}

	t.Run("capped "+cappedRoute, func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, cappedRoute, bytes.NewReader(oversized))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("POST %s with >10 MiB body: status = %d, want 413", cappedRoute, rec.Code)
		}
	})
}
