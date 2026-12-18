package web

import (
	"os"
	"strings"
	"testing"
)

// TestMaxBodyBytesExemptsAllLargeUploadRoutes ensures every large binary/archive
// upload endpoint (plugin zip up to 200 MiB and tunnel core uploads up to 100-150 MiB)
// is exempted from the global 10 MiB MaxBodyBytes middleware in web.go.
func TestMaxBodyBytesExemptsAllLargeUploadRoutes(t *testing.T) {
	raw, err := os.ReadFile("web.go")
	if err != nil {
		t.Fatalf("read web.go: %v", err)
	}
	src := string(raw)
	start := strings.Index(src, "middleware.MaxBodyBytes(")
	if start < 0 {
		t.Fatal("web.go does not configure middleware.MaxBodyBytes")
	}
	block := src[start:]
	end := strings.Index(block, "))")
	if end < 0 {
		t.Fatal("could not find end of middleware.MaxBodyBytes call")
	}
	block = block[:end]

	wantRoutes := []string{
		"/panel/api/server/importDB",
		"/panel/api/plugins/install",
		"/panel/api/tunnel/aivpn/upload",
		"/panel/api/tunnel/wgo/upload",
		"/panel/api/tunnel/telemt/upload",
		"/panel/api/tunnel/mtproto-zig/upload",
	}
	for _, route := range wantRoutes {
		if !strings.Contains(block, `"`+route+`"`) {
			t.Errorf("middleware.MaxBodyBytes exemption list is missing %q", route)
		}
	}
}
