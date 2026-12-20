// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package sub

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSubDomainOrSiteCaseInsensitiveAndTrailingDot(t *testing.T) {
	gin.SetMode(gin.TestMode)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("site:" + r.Host))
	}))
	defer backend.Close()
	u, _ := url.Parse(backend.URL)
	site := httputil.NewSingleHostReverseProxy(u)

	engine := gin.New()
	engine.Use(subDomainOrSite("Sub.Example.Com", site))
	engine.GET("/sub/:id", func(c *gin.Context) { c.String(http.StatusOK, "subscription") })
	engine.NoRoute(func(c *gin.Context) { site.ServeHTTP(c.Writer, c.Request) })

	front := httptest.NewServer(engine)
	defer front.Close()

	cases := []struct {
		host string
		want string
	}{
		{"sub.example.com", "subscription"},
		{"SUB.EXAMPLE.COM", "subscription"},
		{"Sub.Example.Com.", "subscription"},
		{"SUB.example.com.:443", "subscription"},
		{"other.example.com", "site:other.example.com"},
	}

	for _, tc := range cases {
		req, err := http.NewRequest(http.MethodGet, front.URL+"/sub/abc", nil)
		if err != nil {
			t.Fatalf("new request: %v", err)
		}
		req.Host = tc.host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("host %q: %v", tc.host, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if got := string(body); got != tc.want {
			t.Errorf("host %q: got %q, want %q", tc.host, got, tc.want)
		}
	}
}

func TestRoscomVPNClientBlocksLoopbackAndUnsafeRedirects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("happ://routing/onadd/dGVzdA=="))
	}))
	defer srv.Close()

	client := newRoscomVPNHTTPClient()
	resp, err := client.Get(srv.URL)
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("default RoscomVPN HTTP client must block loopback addresses")
	}

	httpTarget, _ := http.NewRequest(http.MethodGet, "http://example.com/deeplink", nil)
	if err := client.CheckRedirect(httpTarget, []*http.Request{httpTarget}); err == nil {
		t.Fatal("CheckRedirect must reject non-https redirect targets")
	}

	httpsTarget, _ := http.NewRequest(http.MethodGet, "https://example.com/deeplink", nil)
	tooMany := make([]*http.Request, roscomvpnMaxRedirects)
	if err := client.CheckRedirect(httpsTarget, tooMany); err == nil {
		t.Fatal("CheckRedirect must reject redirect chains at limit")
	}
}

func TestFetchRoscomVPNDeepLinkRejectsOversizedAndCRLF(t *testing.T) {
	largeValidBody := "happ://routing/onadd/" + strings.Repeat("a", 80<<10)
	largeValidSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(largeValidBody))
	}))
	defer largeValidSrv.Close()

	oversizedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", roscomvpnMaxBodyBytes+1)))
	}))
	defer oversizedSrv.Close()

	crlfSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("happ://ok\r\nX-Injected: 1"))
	}))
	defer crlfSrv.Close()

	prevClient := roscomvpnClient
	t.Cleanup(func() { roscomvpnClient = prevClient })

	roscomvpnClient = largeValidSrv.Client()
	got, err := fetchRoscomVPNDeepLink(largeValidSrv.URL)
	if err != nil {
		t.Fatalf("expected 80 KiB RoscomVPN deeplink within 1 MiB limit to succeed: %v", err)
	}
	if got != largeValidBody {
		t.Fatalf("large deeplink length = %d, want %d", len(got), len(largeValidBody))
	}

	roscomvpnClient = oversizedSrv.Client()
	if _, err := fetchRoscomVPNDeepLink(oversizedSrv.URL); err == nil {
		t.Fatal("expected oversized (>1 MiB) RoscomVPN deeplink body to be rejected")
	}

	roscomvpnClient = crlfSrv.Client()
	if _, err := fetchRoscomVPNDeepLink(crlfSrv.URL); err == nil {
		t.Fatal("expected RoscomVPN deeplink with CR/LF to be rejected")
	}
}
