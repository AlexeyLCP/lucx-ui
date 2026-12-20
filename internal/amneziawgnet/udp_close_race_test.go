package amneziawgnet

import (
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestUDPRelayHandleDoesNotLeakAfterClose(t *testing.T) {
	// Fake SOCKS5 UDP ASSOCIATE server that holds the reply until released,
	// letting us deterministically close UDPRelay while Handle is mid-dial.
	udpRelaySock, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	t.Cleanup(func() { _ = udpRelaySock.Close() })
	udpAddr := udpRelaySock.LocalAddr().(*net.UDPAddr)

	ctrlLn, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp: %v", err)
	}
	t.Cleanup(func() { _ = ctrlLn.Close() })

	dialEntered := make(chan struct{})
	releaseReply := make(chan struct{})
	go func() {
		conn, aerr := ctrlLn.Accept()
		if aerr != nil {
			return
		}
		defer conn.Close()
		var greet [4]byte
		if _, err := io.ReadFull(conn, greet[:]); err != nil {
			return
		}
		_, _ = conn.Write([]byte{0x05, 0x00}) // no auth
		var req [10]byte
		if _, err := io.ReadFull(conn, req[:]); err != nil {
			return
		}
		close(dialEntered)
		<-releaseReply
		ip4 := udpAddr.IP.To4()
		var portBytes [2]byte
		binary.BigEndian.PutUint16(portBytes[:], uint16(udpAddr.Port))
		reply := []byte{0x05, 0x00, 0x00, 0x01, ip4[0], ip4[1], ip4[2], ip4[3], portBytes[0], portBytes[1]}
		_, _ = conn.Write(reply)
		_, _ = io.Copy(io.Discard, conn)
	}()

	relay := NewUDPRelay(SocksRelay{Addr: ctrlLn.Addr().String(), Password: "p"}, nil)
	src := netip.MustParseAddrPort("10.8.1.9:51820")
	dst := netip.MustParseAddrPort("1.1.1.1:53")

	handleDone := make(chan struct{})
	go func() {
		relay.Handle(src, dst, "peer@example.test", []byte("ping"))
		close(handleDone)
	}()

	select {
	case <-dialEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("SOCKS5 associate did not reach server")
	}

	// Close the relay while Handle is still waiting on the SOCKS5 reply.
	relay.Close()
	close(releaseReply)

	select {
	case <-handleDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Handle did not return after Close")
	}

	relay.mu.Lock()
	leakedSessions := len(relay.sessions)
	relay.mu.Unlock()
	if leakedSessions != 0 {
		t.Fatalf("UDPRelay leaked %d session(s) after Close", leakedSessions)
	}
	// Verify the peer slot was released by acquiring all maxUDPSessionsPerPeer slots.
	for i := 0; i < maxUDPSessionsPerPeer; i++ {
		if !relay.slots.acquire("peer@example.test") {
			t.Fatalf("peer slot leaked after Close (acquired only %d/%d)", i, maxUDPSessionsPerPeer)
		}
	}
	for i := 0; i < maxUDPSessionsPerPeer; i++ {
		relay.slots.release("peer@example.test")
	}
}

func TestUDPEgressSessionsRejectsInsertAfterCloseAll(t *testing.T) {
	localAddr := netip.MustParseAddr("10.8.1.2")
	tunDev, st, err := createNetTUNWithStack([]netip.Addr{localAddr}, 1420)
	if err != nil {
		t.Fatalf("createNetTUNWithStack: %v", err)
	}
	t.Cleanup(func() { _ = tunDev.Close() })
	dev := &Device{Stack: st, localAddrs: []netip.Addr{localAddr}}

	pc, err := (&net.ListenConfig{}).ListenPacket(t.Context(), "udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen udp: %v", err)
	}
	udpConn := pc.(*net.UDPConn)
	t.Cleanup(func() { _ = udpConn.Close() })

	sessions := &udpEgressSessions{m: map[netip.AddrPort]*egressUDPSession{}}
	sessions.closeAll()
	if got := sessions.getOrDial(dev, "test", udpConn, netip.MustParseAddrPort("127.0.0.1:1234"), netip.MustParseAddrPort("1.1.1.1:53")); got != nil {
		_ = got.conn.Close()
		t.Fatalf("getOrDial after closeAll returned %v, want nil", got)
	}
	sessions.mu.Lock()
	n := len(sessions.m)
	sessions.mu.Unlock()
	if n != 0 {
		t.Fatalf("sessions map has %d entries after closeAll, want 0", n)
	}
}
