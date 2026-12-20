package xray

import (
	"sync"
	"testing"

	"google.golang.org/grpc/connectivity"
)

// TestProcessTrafficDoesNotCollideInboundAndOutboundTags verifies that an
// inbound and an outbound sharing the same tag maintain independent counters.
func TestProcessTrafficDoesNotCollideInboundAndOutboundTags(t *testing.T) {
	trafficMap := make(map[string]*Traffic)

	processTraffic([]string{"inbound>>>shared>>>uplink", "inbound", "shared", "uplink"}, 111, trafficMap)
	processTraffic([]string{"inbound>>>shared>>>downlink", "inbound", "shared", "downlink"}, 222, trafficMap)
	processTraffic([]string{"outbound>>>shared>>>uplink", "outbound", "shared", "uplink"}, 333, trafficMap)
	processTraffic([]string{"outbound>>>shared>>>downlink", "outbound", "shared", "downlink"}, 444, trafficMap)

	if len(trafficMap) != 2 {
		t.Fatalf("len(trafficMap) = %d, want 2 (separate inbound and outbound entries)", len(trafficMap))
	}

	var gotIn, gotOut *Traffic
	for _, tr := range trafficMap {
		if tr.Tag != "shared" {
			t.Fatalf("unexpected tag %q", tr.Tag)
		}
		if tr.IsInbound && !tr.IsOutbound {
			gotIn = tr
		} else if tr.IsOutbound && !tr.IsInbound {
			gotOut = tr
		} else {
			t.Fatalf("invalid direction flags: %+v", tr)
		}
	}
	if gotIn == nil || gotIn.Up != 111 || gotIn.Down != 222 {
		t.Fatalf("inbound traffic = %+v, want Up=111 Down=222", gotIn)
	}
	if gotOut == nil || gotOut.Up != 333 || gotOut.Down != 444 {
		t.Fatalf("outbound traffic = %+v, want Up=333 Down=444", gotOut)
	}
}

// TestXrayAPIInitClosesPriorConn verifies that repeated Init shuts down the
// prior grpc.ClientConn and Close shuts down the active one.
func TestXrayAPIInitClosesPriorConn(t *testing.T) {
	api := &XrayAPI{}
	if err := api.Init(10085); err != nil {
		t.Fatalf("first Init: %v", err)
	}
	first := api.grpcClient
	if first == nil {
		t.Fatal("expected non-nil grpcClient after first Init")
	}

	if err := api.Init(10086); err != nil {
		t.Fatalf("second Init: %v", err)
	}
	second := api.grpcClient
	if second == nil || second == first {
		t.Fatal("expected second Init to replace grpcClient")
	}
	if got := first.GetState(); got != connectivity.Shutdown {
		t.Fatalf("first conn state = %v, want %v", got, connectivity.Shutdown)
	}

	api.Close()
	if got := second.GetState(); got != connectivity.Shutdown {
		t.Fatalf("second conn state after Close = %v, want %v", got, connectivity.Shutdown)
	}
}

// TestProcessConcurrentSetConfigAndRefreshAPIPort exercises SetConfig and
// refreshAPIPort concurrently under -race.
func TestProcessConcurrentSetConfigAndRefreshAPIPort(t *testing.T) {
	p := NewProcess(&Config{
		InboundConfigs: []InboundConfig{{Tag: "api", Port: 10085}},
	})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(offset int) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				p.SetConfig(&Config{
					InboundConfigs: []InboundConfig{{Tag: "api", Port: 10085 + offset + (j % 3)}},
				})
				p.refreshAPIPort()
				_ = p.GetAPIPort()
			}
		}(i)
	}
	wg.Wait()
}
