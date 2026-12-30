package account

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"

	"github.com/tailscale/wireguard-go/tun"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/types/key"
)

func TestPersistDisconnected(t *testing.T) {
	root := t.TempDir()
	a, err := New(" Office ", "https://headscale.example.org/")
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Office" || a.ControlURL != "https://headscale.example.org" {
		t.Fatal(a)
	}
	c := Config{Theme: "dark", Accounts: []Account{a}}
	if err = c.Save(root); err != nil {
		t.Fatal(err)
	}
	c.Accounts[0].Enabled = false
	if err = c.Save(root); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root)
	if err != nil || got.Theme != "dark" || got.Accounts[0] != c.Accounts[0] {
		t.Fatal(got, err)
	}
}
func TestRejectUnsafeConfig(t *testing.T) {
	for _, s := range []string{"file:///windows", "http://example.org", "https://a:b@example.org", "https://"} {
		if _, err := New("Office", s); err == nil {
			t.Error(s)
		}
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"accounts":[{"id":"../","name":"x"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("unsafe account path")
	}
}
func TestAddresses(t *testing.T) {
	for ip, ok := range map[string]bool{"100.64.1.2": true, "fd7a:115c:a1e0::1": true, "127.0.0.1": false, "100.100.100.100": false, "8.8.8.8": false, "192.168.1.1": false, "::ffff:100.64.1.2": false} {
		addr := netip.MustParseAddr(ip)
		if allowed(addr) != ok || !host(addr).IsSingleIP() {
			t.Error(ip)
		}
	}
}
func TestDeviceList(t *testing.T) {
	ip := netip.MustParseAddr("100.64.0.1")
	s := &ipnstate.Status{Peer: map[key.NodePublic]*ipnstate.PeerStatus{
		key.NewNode().Public(): {HostName: "android"},
		key.NewNode().Public(): {HostName: "server", DNSName: "server.example.ts.net.", Online: true, TailscaleIPs: []netip.Addr{ip}},
	}}
	d := devices(s, map[netip.Addr]bool{ip: true})
	if len(d) != 2 || !d[0].Online || d[0].DNS != "server.example.ts.net" || !d[0].Conflict || d[0].IPv4 != ip.String() || d[1].Online {
		t.Fatal(d)
	}
}

func TestRouteConflict(t *testing.T) {
	local := netip.MustParseAddr("100.64.1.1")
	other := netip.MustParseAddr("100.64.1.2")
	free := netip.MustParseAddr("100.64.1.3")
	local6 := netip.MustParseAddr("fd7a:115c:a1e0::10")
	other6 := netip.MustParseAddr("fd7a:115c:a1e0::11")
	busy := map[netip.Addr]bool{other: true, local6: true}
	got, err := plan([]netip.Addr{local, local6}, map[netip.Addr]bool{other: true, free: true, other6: true}, busy)
	if err != nil || len(got) != 1 || got[0] != local || !busy[other] || busy[free] || !busy[other6] {
		t.Fatal(got, busy, err)
	}
	if _, err = plan([]netip.Addr{local6}, nil, busy); err == nil {
		t.Fatal("accepted conflicting local address")
	}
}

func TestAdapterGUID(t *testing.T) {
	const id = "00112233445566778899aabbccddeeff"
	first, err := adapterGUID(id)
	if err != nil {
		t.Fatal(err)
	}
	second, err := adapterGUID("ffeeddccbbaa99887766554433221100")
	if err != nil {
		t.Fatal(err)
	}
	again, err := adapterGUID(id)
	if err != nil || first != again || first == second {
		t.Fatal("expected a stable, distinct GUID per account")
	}
	if reserved := tun.WintunStaticRequestedGUID; reserved != nil && (first == *reserved || second == *reserved) {
		t.Fatal("adapter conflicts with the official Tailscale client")
	}
}
