package xray

import (
	"sync"
	"testing"

	"google.golang.org/grpc/connectivity"
)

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
