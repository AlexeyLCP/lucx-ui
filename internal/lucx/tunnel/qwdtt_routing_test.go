// Copyright (c) 2025 LucX-UI Project.
// Licensed under the PolyForm Noncommercial License 1.0.0.
// LucX-UI Component. Free for personal and educational use.
// Commercial use (including VPN resale) requires explicit written permission from the author.
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0

package tunnel

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
)

func TestQwdttAndCsqttSubnetsDisjoint(t *testing.T) {
	_, wg, err := net.ParseCIDR(qwdttSubnetWG)
	if err != nil {
		t.Fatal(err)
	}
	_, cs, err := net.ParseCIDR(csqttSubnet)
	if err != nil {
		t.Fatal(err)
	}
	if wg.Contains(cs.IP) || cs.Contains(wg.IP) {
		t.Fatalf("overlap: qWDTT %s CSQTT %s", qwdttSubnetWG, csqttSubnet)
	}
}

func TestQwdttTunHelpers(t *testing.T) {
	if got := QwdttTunName(35); got != "tun35" {
		t.Fatalf("TunName: %s", got)
	}
	if got := QwdttRouteTable(35); got != 1935 {
		t.Fatalf("RouteTable: %d", got)
	}
	if got := QwdttTunGateway(35); got != "10.253.35.1/30" {
		t.Fatalf("Gateway: %s", got)
	}
	if QwdttTunGateway(1) == QwdttTunGateway(255) {
		t.Fatal("gateway must not wrap id 1 onto id 255")
	}
	if QwdttRouteTable(1) == QwdttRouteTable(91) {
		t.Fatal("route table must not wrap at %90")
	}
}

func TestRuleMissingLookup(t *testing.T) {
	out := "0:\tfrom all lookup local\n32765:\tfrom all iif wdtt0 lookup 1935\n"
	if ruleMissingLookup(out, 1935) {
		t.Fatal("should find 1935")
	}
	if !ruleMissingLookup(out, 1900) {
		t.Fatal("should miss 1900")
	}
}

func TestQwdttConfigFromInbound_DefaultRouteThroughXray(t *testing.T) {
	ib := &model.Inbound{
		Id:       35,
		Protocol: model.Qwdtt,
		Enable:   true,
		Settings: `{"listenAddr":"0.0.0.0:52285","password":"x","dns":"8.8.8.8"}`,
	}
	cfg, ok := QwdttConfigFromInbound(ib)
	if !ok || !cfg.RouteThroughXray {
		t.Fatalf("missing key should default routeThroughXray=true, got %+v ok=%v", cfg, ok)
	}
	inst, ok := QwdttInstanceFromInbound(ib)
	if !ok || !inst.RouteThroughXray || inst.TunName != "tun35" || inst.RouteTable != 1935 {
		t.Fatalf("instance routing: %+v", inst)
	}

	ib2 := &model.Inbound{
		Id: 1, Protocol: model.Qwdtt, Enable: true,
		Settings: `{"listenAddr":"0.0.0.0:56000","password":"x","dns":"8.8.8.8","routeThroughXray":false}`,
	}
	cfg2, _ := QwdttConfigFromInbound(ib2)
	if cfg2.RouteThroughXray {
		t.Fatal("explicit false must stay false")
	}
	inst2, _ := QwdttInstanceFromInbound(ib2)
	if inst2.RouteThroughXray {
		t.Fatal("instance must not route when false")
	}
}

func TestInstanceFingerprintIncludesRoute(t *testing.T) {
	a := Instance{Core: Qwdtt, Key: QwdttKey, Args: []string{"-listen", "x"}, RouteThroughXray: false}
	b := Instance{Core: Qwdtt, Key: QwdttKey, Args: []string{"-listen", "x"}, RouteThroughXray: true, TunName: "tun1", RouteTable: 1901}
	if a.Fingerprint() == b.Fingerprint() {
		t.Fatal("fingerprint must change when routeThroughXray toggles")
	}
}

func TestParseLookupTables(t *testing.T) {
	out := "0:\tfrom all lookup local\n32764:\tfrom all iif wdtt0 lookup 1935\n32765:\tfrom all iif wdtt0 lookup 1935\n32766:\tfrom all iif wdtt0 lookup 1901\n"
	got := parseLookupTables(out)
	if len(got) != 2 || got[0] != 1935 || got[1] != 1901 {
		t.Fatalf("parseLookupTables = %v, want [1935 1901]", got)
	}
}

func TestCancelManagedRouteWaitsForGoroutine(t *testing.T) {
	rctx, rcancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var finished atomic.Bool
	go func() {
		defer close(done)
		<-rctx.Done()
		time.Sleep(25 * time.Millisecond)
		finished.Store(true)
	}()
	mc := &managed{routeCancel: rcancel, routeDone: done}
	cancelManagedRoute(mc)
	if !finished.Load() {
		t.Fatal("cancelManagedRoute returned before the background routing goroutine exited")
	}
	if mc.routeCancel != nil || mc.routeDone != nil {
		t.Fatal("cancelManagedRoute must clear routeCancel and routeDone")
	}
}

func TestTableReferencedByOtherCorePreservesSharedTable(t *testing.T) {
	cases := []struct {
		name    string
		table   int
		cleared []string
		rules   map[string]string
		want    bool
	}{
		{
			name:    "qwdtt clearing 1910 keeps table while csqtt1 uses it",
			table:   1910,
			cleared: []string{qwdttIfaceWG, qwdttIfaceRaw},
			rules:   map[string]string{csqttIface: "32765:\tfrom all iif csqtt1 lookup 1910\n"},
			want:    true,
		},
		{
			name:    "csqtt clearing 1910 keeps table while wdtt0 uses it",
			table:   1910,
			cleared: []string{csqttIface},
			rules:   map[string]string{qwdttIfaceWG: "32765:\tfrom all iif wdtt0 lookup 1910\n"},
			want:    true,
		},
		{
			name:    "csqtt clearing 1910 flushes when qwdtt uses another table",
			table:   1910,
			cleared: []string{csqttIface},
			rules:   map[string]string{qwdttIfaceWG: "32765:\tfrom all iif wdtt0 lookup 1935\n"},
			want:    false,
		},
		{
			name:    "qwdtt clearing 1935 flushes when csqtt uses 1910",
			table:   1935,
			cleared: []string{qwdttIfaceWG, qwdttIfaceRaw},
			rules:   map[string]string{csqttIface: "32765:\tfrom all iif csqtt1 lookup 1910\n"},
			want:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := tableReferencedByOtherCore(tc.table, tc.cleared, func(iface string) (string, error) {
				return tc.rules[iface], nil
			})
			if got != tc.want {
				t.Fatalf("tableReferencedByOtherCore(%d, %v) = %v, want %v", tc.table, tc.cleared, got, tc.want)
			}
		})
	}
}
