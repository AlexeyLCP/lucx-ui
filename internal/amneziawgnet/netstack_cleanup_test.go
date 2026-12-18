package amneziawgnet

import (
	"net/netip"
	"testing"

	awgtun "github.com/amnezia-vpn/amneziawg-go/v3/tun"
	"gvisor.dev/gvisor/pkg/buffer"
	"gvisor.dev/gvisor/pkg/tcpip/link/channel"
	"gvisor.dev/gvisor/pkg/tcpip/network/ipv4"
	"gvisor.dev/gvisor/pkg/tcpip/stack"
)

func TestCreateNetTUNWithStackCleansUpOnError(t *testing.T) {
	t.Parallel()

	dup := netip.MustParseAddr("10.200.0.1")
	dev, st, err := createNetTUNWithStack([]netip.Addr{dup, dup}, 1280)
	if err == nil {
		if dev != nil {
			_ = dev.Close()
		}
		t.Fatal("expected error for duplicate local address, got nil")
	}
	if dev != nil || st != nil {
		t.Fatalf("expected nil dev and stack on error, got %v, %v", dev, st)
	}
}

func TestStackTunCloseHandlesNilNotifyHandle(t *testing.T) {
	t.Parallel()

	dev := &stackTun{
		ep:             channel.New(16, 1280, ""),
		stack:          stack.New(stack.Options{NetworkProtocols: []stack.NetworkProtocolFactory{ipv4.NewProtocol}}),
		events:         make(chan awgtun.Event, 1),
		incomingPacket: make(chan *buffer.View, 1),
		done:           make(chan struct{}),
		mtu:            1280,
	}
	if err := dev.Close(); err != nil {
		t.Fatalf("Close() returned unexpected error: %v", err)
	}
	if err := dev.Close(); err != nil {
		t.Fatalf("second Close() returned unexpected error: %v", err)
	}
}
