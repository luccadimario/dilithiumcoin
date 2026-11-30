package main

import (
	"net"
	"testing"
	"time"
)

// closedLocalPorts returns n localhost ports that are guaranteed closed.
func closedLocalPorts(t *testing.T, n int) []uint16 {
	t.Helper()
	var ports []uint16
	var ls []net.Listener
	for i := 0; i < n; i++ {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		ls = append(ls, l)
		ports = append(ports, uint16(l.Addr().(*net.TCPAddr).Port))
	}
	for _, l := range ls {
		l.Close()
	}
	return ports
}

func newReconnectTestPM(t *testing.T, ports []uint16) *PeerManager {
	cfg := DefaultPeerConfig()
	cfg.ConnectTimeout = time.Second
	pm := newTestPeerManager(cfg)
	pm.addrBook = make(map[string]*AddrBookEntry)
	for _, p := range ports {
		a := NewNetAddr("127.0.0.1", p, 0)
		pm.addrBook[a.Address()] = &AddrBookEntry{Addr: a}
	}
	return pm
}

func attempted(pm *PeerManager) int {
	n := 0
	for _, e := range pm.addrBook {
		if e.Attempts > 0 {
			n++
		}
	}
	return n
}

// A book full of dead addresses must not be swept in one cycle.
func TestConnectToNewPeersBoundsDials(t *testing.T) {
	pm := newReconnectTestPM(t, closedLocalPorts(t, 60))
	pm.connectToNewPeers(3)
	if got, want := attempted(pm), maxDialsPerCycle(3); got != want {
		t.Fatalf("dialed %d addresses in one cycle, want %d", got, want)
	}
}

// With zero peers, seeds are tried before the address book.
func TestDisconnectedNodeTriesSeedsFirst(t *testing.T) {
	ports := closedLocalPorts(t, 30)
	pm := newReconnectTestPM(t, ports[1:])
	seed := NewNetAddr("127.0.0.1", ports[0], 0)
	pm.addrBook[seed.Address()] = &AddrBookEntry{Addr: seed} // so the attempt is recorded
	pm.seedNodes = []string{seed.Address()}

	pm.checkAndConnectPeers()
	if pm.addrBook[seed.Address()].Attempts == 0 {
		t.Fatal("seed node was not dialed while fully disconnected")
	}
	if got := attempted(pm); got > 1+maxDialsPerCycle(pm.config.MinPeers) {
		t.Fatalf("one cycle dialed %d addresses", got)
	}
}

// A cycle stops dialing once its time budget is spent, even under the dial cap.
func TestConnectToNewPeersRespectsTimeBudget(t *testing.T) {
	old := addrBookDialBudget
	addrBookDialBudget = 0 // budget exhausted before the first dial
	defer func() { addrBookDialBudget = old }()

	pm := newReconnectTestPM(t, closedLocalPorts(t, 20))
	pm.connectToNewPeers(3)
	if got := attempted(pm); got != 0 {
		t.Fatalf("dialed %d addresses with no time budget left, want 0", got)
	}
}
