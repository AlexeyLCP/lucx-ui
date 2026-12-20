// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"testing"
	"time"
)

// TestCollectTrustTunnelTrafficDoesNotHoldMutexDuringHTTPScrape verifies
// Manager.mu is not held across /clients HTTP scrapes so IsRunningKey stays fast.
func TestCollectTrustTunnelTrafficDoesNotHoldMutexDuringHTTPScrape(t *testing.T) {
	clientsEntered := make(chan struct{})
	releaseClients := make(chan struct{})

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/metrics":
			_, _ = fmt.Fprint(w, "outbound_traffic_bytes 100\ninbound_traffic_bytes 200\nclient_sessions 1\n")
		case "/clients":
			select {
			case <-clientsEntered:
			default:
				close(clientsEntered)
			}
			<-releaseClients
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `[{"username":"alice","sessions":1,"inbound":200,"outbound":100}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	port := srv.Listener.Addr().(*net.TCPAddr).Port
	m := newManager()
	p := NewProc("trusttunnel-1")
	p.cmd = &exec.Cmd{Process: &os.Process{Pid: os.Getpid()}}
	m.cores["trusttunnel-1"] = &managed{proc: p}

	done := make(chan []TrustTunnelTraffic, 1)
	go func() {
		done <- m.CollectTrustTunnelTraffic([]TrustTunnelScrapeTarget{
			{Key: "trusttunnel-1", Tag: "tt-1", MetricsPort: port},
		})
	}()

	select {
	case <-clientsEntered:
	case <-time.After(2 * time.Second):
		close(releaseClients)
		t.Fatal("timed out waiting for /clients scrape to start")
	}

	probeDone := make(chan bool, 1)
	go func() {
		probeDone <- m.IsRunningKey("trusttunnel-1")
	}()

	select {
	case running := <-probeDone:
		if !running {
			close(releaseClients)
			t.Fatal("IsRunningKey returned false, want true")
		}
	case <-time.After(500 * time.Millisecond):
		close(releaseClients)
		t.Fatal("Manager.mu was held across scrapeTrustTunnelClients HTTP request")
	}

	close(releaseClients)
	snaps := <-done
	if len(snaps) != 1 || !snaps[0].PerUser || len(snaps[0].Users) != 1 || snaps[0].Users[0].User != "alice" {
		t.Fatalf("unexpected scrape result: %+v", snaps)
	}
}
