package account

import (
	"net/netip"
	"syscall"
	"testing"

	"golang.org/x/net/route"
)

func TestDarwinHostOwnership(t *testing.T) {
	local := netip.MustParseAddr("100.64.1.1")
	other := netip.MustParseAddr("100.64.1.2")
	peer := netip.MustParseAddr("fd7a:115c:a1e0::2")
	messages := []route.Message{
		&route.RouteMessage{Index: 1, Flags: syscall.RTF_HOST | syscall.RTF_LOCAL, Addrs: []route.Addr{&route.Inet4Addr{IP: local.As4()}}},
		&route.RouteMessage{Index: 4, Flags: syscall.RTF_HOST, Addrs: []route.Addr{&route.Inet4Addr{IP: other.As4()}}},
		&route.RouteMessage{Index: 5, Flags: syscall.RTF_HOST, Addrs: []route.Addr{&route.Inet6Addr{IP: peer.As16()}}},
		&route.RouteMessage{Index: 4, Addrs: []route.Addr{&route.Inet6Addr{IP: peer.As16()}}},
	}
	busy, ours := darwinHosts(messages, 5, []netip.Addr{local})
	if len(busy) != 1 || !busy[other] || len(ours) != 1 || !ours[peer] {
		t.Fatal(busy, ours)
	}
}

func TestDarwinDNSLifecycle(t *testing.T) {
	original := setResolver
	defer func() { setResolver = original }()
	var changes []bool
	setResolver = func(enabled bool) bool { changes = append(changes, enabled); return true }
	for _, step := range []struct {
		link       string
		on, change bool
	}{{"utun3", true, true}, {"utun7", true, false}, {"utun3", false, false}, {"utun7", false, true}} {
		if err := configureDNS(step.link, step.on, step.change); err != nil {
			t.Fatal(err)
		}
	}
	if len(changes) != 2 || !changes[0] || changes[1] {
		t.Fatal(changes)
	}
	setResolver = nil
	if configureDNS("utun3", true, true) != errDNSPolicy {
		t.Fatal("missing resolver must report an error")
	}
}
