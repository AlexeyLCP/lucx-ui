// Copyright (c) 2026 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package caddylucx

import (
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/mholt/caddy-l4/layer4"
)

func TestHandleAcceptCloseRaceDoesNotDropAcceptedConn(t *testing.T) {
	for i := range 200 {
		name := fmt.Sprintf("t-reload-race-%d", i)
		l := mustListener(t, name)
		srv, cli := net.Pipe()

		h := &HTTPBridge{Name: name}
		handleDone := make(chan error, 1)
		go func() {
			handleDone <- h.Handle(&layer4.Connection{Conn: srv}, nil)
		}()

		acceptCh := make(chan net.Conn, 1)
		go func() {
			c, err := l.Accept()
			if err == nil {
				acceptCh <- c
			} else {
				acceptCh <- nil
			}
		}()

		// Trigger reload close concurrently with Accept().
		_ = l.Close()

		c := <-acceptCh
		if c != nil {
			// Because Accept() claimed the connection, Handle() must wait until
			// the accepted connection is closed rather than killing it on reload.
			select {
			case <-handleDone:
				_ = c.Close()
				_ = cli.Close()
				t.Fatalf("iteration %d: Handle returned early for an accepted connection", i)
			case <-time.After(2 * time.Millisecond):
			}
			_ = c.Close()
		}

		select {
		case err := <-handleDone:
			if err != nil {
				_ = cli.Close()
				t.Fatalf("iteration %d: Handle error: %v", i, err)
			}
		case <-time.After(2 * time.Second):
			_ = cli.Close()
			t.Fatalf("iteration %d: Handle did not exit", i)
		}
		_ = cli.Close()
	}
}
