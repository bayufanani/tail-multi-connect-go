package account

import (
	"github.com/tailscale/netlink"
	"net"
	"net/netip"
	"testing"
)

func TestLinuxRouteConflicts(t *testing.T) {
	v4 := netip.MustParseAddr("100.64.1.2")
	v6 := netip.MustParseAddr("fd7a:115c:a1e0::2")
	_, subnet, _ := net.ParseCIDR("100.64.0.0/10")
	rows := []netlink.Route{{LinkIndex: 2, Dst: hostNet(v4), Table: 52}, {LinkIndex: 1, Dst: hostNet(v6)}, {LinkIndex: 3, Dst: subnet}, {}}
	if busy := occupied(rows, 1); len(busy) != 1 || !busy[v4] {
		t.Fatal(busy)
	}
	if busy := occupied(rows, 2); len(busy) != 1 || !busy[v6] {
		t.Fatal(busy)
	}
}
