package account

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"tail-multi-connect-go/internal/profile"
	"testing"
	"time"
)

func TestShortNames(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(resolverIP)})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, addr string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "udp4", conn.LocalAddr().String())
	}}
	check := func(name string, want ...string) {
		t.Helper()
		ips, err := r.LookupNetIP(ctx, "ip", name+suffix+".")
		if len(want) == 0 {
			var e *net.DNSError
			if !errors.As(err, &e) || !e.IsNotFound {
				t.Fatalf("%s: expected NXDOMAIN, got %v %v", name, ips, err)
			}
			return
		}
		if err != nil || len(ips) != len(want) {
			t.Fatal(name, ips, err)
		}
		for _, ip := range want {
			if !slices.Contains(ips, netip.MustParseAddr(ip)) {
				t.Fatal(name, ips)
			}
		}
	}
	first := profile.Device{Name: "TERASPULSA-1", DNS: "nas-1.one.ts.net", IPv4: "100.64.0.1", IPv6: "fd7a:115c:a1e0::1"}
	second := profile.Device{Name: "backup", DNS: "backup.two.ts.net", IPv4: "100.64.0.2", IPv6: first.IPv6}
	routes := map[netip.Addr]bool{netip.MustParseAddr(first.IPv4): true, netip.MustParseAddr(first.IPv6): true}
	other := map[netip.Addr]bool{netip.MustParseAddr(second.IPv4): true}
	d := shortDNS{sessions: map[string]records{
		"one": peerRecords([]profile.Device{first}, routes, "one.ts.net"),
		"two": peerRecords([]profile.Device{second}, other, "two.ts.net"),
	}}
	d.publish()
	go d.serve(conn)
	check("teraspulsa-1", first.IPv4, first.IPv6)
	check("nas-1", first.IPv4, first.IPv6)
	check("backup", second.IPv4)
	second.Name = "teraspulsa-1"
	second.DNS = ""
	d.sessions["two"] = peerRecords([]profile.Device{second}, other, "two.ts.net")
	d.publish()
	check("backup")
	check("teraspulsa-1")
	if ips, ok := (*d.hosts.Load())["teraspulsa-1"+suffix+"."]; !ok || ips != nil {
		t.Fatal("missing conflict marker")
	}
	delete(d.sessions, "two")
	d.publish()
	check("teraspulsa-1", first.IPv4, first.IPv6)
}

func TestShortNameValidation(t *testing.T) {
	for _, name := range []string{"localhost", "WPAD", "bad.name", "-bad", "bad-", "foo bar", "*", ""} {
		if len(peerRecords([]profile.Device{{Name: name}}, nil, "")) != 0 {
			t.Fatal(name)
		}
	}
}
