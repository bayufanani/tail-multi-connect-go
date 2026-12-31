package account

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"testing"
	"time"

	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestSplitDNS(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	start := func(domain, ipv4 string, conflict bool) *net.Resolver {
		v4 := netip.MustParseAddr(ipv4)
		v6 := netip.MustParseAddr("fd7a:115c:a1e0::1")
		st := &ipnstate.Status{BackendState: "Running", CurrentTailnet: &ipnstate.TailnetStatus{MagicDNSSuffix: domain, MagicDNSEnabled: true},
			Peer: map[key.NodePublic]*ipnstate.PeerStatus{{}: {DNSName: "NAS." + domain + ".", TailscaleIPs: []netip.Addr{v4, v6}}}}
		suffix, hosts := magicRecords(st, map[netip.Addr]bool{v4: true, v6: !conflict})
		if suffix != domain {
			t.Fatal("missing suffix")
		}
		conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 33, 11, 2)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })
		d := &splitDNS{hosts: hosts}
		go d.serve(conn)
		return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "udp4", conn.LocalAddr().String())
		}}
	}
	a := start("one.ts.net", "100.64.0.1", false)
	b := start("two.ts.net", "100.64.0.2", true)
	ips, err := a.LookupNetIP(ctx, "ip", "nas.one.ts.net.")
	if err != nil || len(ips) != 2 || !slices.Contains(ips, netip.MustParseAddr("fd7a:115c:a1e0::1")) {
		t.Fatal(ips, err)
	}
	ips, err = b.LookupNetIP(ctx, "ip", "nas.two.ts.net.")
	if err != nil || len(ips) != 1 || ips[0].String() != "100.64.0.2" {
		t.Fatal(ips, err)
	}
	if _, err = b.LookupNetIP(ctx, "ip", "nas.one.ts.net."); err == nil {
		t.Fatal("answered for a different tailnet")
	}
}

func TestSplitDNSBoundaries(t *testing.T) {
	st := &ipnstate.Status{BackendState: "Running", CurrentTailnet: &ipnstate.TailnetStatus{MagicDNSEnabled: true}}
	for _, domain := range []string{"ts.net", "bad..ts.net", "example.org", "a.ts.net.example.org", "*.ts.net"} {
		st.CurrentTailnet.MagicDNSSuffix = domain
		if suffix, _ := magicRecords(st, nil); suffix != "" {
			t.Fatal(domain)
		}
	}
	st.CurrentTailnet.MagicDNSSuffix = "one.ts.net"
	st.CurrentTailnet.MagicDNSEnabled = false
	if suffix, _ := magicRecords(st, nil); suffix != "" {
		t.Fatal("MagicDNS disabled")
	}
}
