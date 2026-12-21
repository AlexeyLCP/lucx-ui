package netproxy

import (
	"net/http"
	"testing"
	"time"
)

func TestNewHTTPClientResponseHeaderTimeoutAppliesOnlyToZeroTimeout(t *testing.T) {
	for _, proxyURL := range []string{"http://127.0.0.1:9", "socks5://127.0.0.1:9"} {
		zero, err := NewHTTPClient(proxyURL, 0)
		if err != nil {
			t.Fatalf("%s zero timeout: %v", proxyURL, err)
		}
		transport, ok := zero.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("%s zero timeout transport = %T", proxyURL, zero.Transport)
		}
		if transport.ResponseHeaderTimeout != defaultResponseHeaderTimeout {
			t.Fatalf("%s zero timeout ResponseHeaderTimeout = %v, want %v", proxyURL, transport.ResponseHeaderTimeout, defaultResponseHeaderTimeout)
		}

		scoped, err := NewHTTPClient(proxyURL, 45*time.Second)
		if err != nil {
			t.Fatalf("%s scoped timeout: %v", proxyURL, err)
		}
		scopedTransport, ok := scoped.Transport.(*http.Transport)
		if !ok {
			t.Fatalf("%s scoped transport = %T", proxyURL, scoped.Transport)
		}
		if scopedTransport.ResponseHeaderTimeout != 0 {
			t.Fatalf("%s scoped timeout ResponseHeaderTimeout = %v, want 0", proxyURL, scopedTransport.ResponseHeaderTimeout)
		}
		if scoped.Timeout != 45*time.Second {
			t.Fatalf("%s scoped client Timeout = %v, want 45s", proxyURL, scoped.Timeout)
		}
	}
}
