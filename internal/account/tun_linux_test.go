//go:build linux && integration

package account

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http/httptest"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"tailscale.com/net/tstun"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

// Run only under unshare --net with loopback up. Never configure host DNS.
func TestIsolatedTailnets(t *testing.T) {
	here, err := os.Stat("/proc/self/ns/net")
	if err != nil {
		t.Fatal(err)
	}
	init, err := os.Stat("/proc/1/ns/net")
	if err != nil || os.SameFile(here, init) {
		t.Fatal("requires an isolated network namespace")
	}
	if links, err := net.Interfaces(); err != nil || len(links) != 1 || links[0].Name != "lo" {
		t.Fatal("expected loopback only")
	}
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE", "TSNET_FORCE_LOGIN"} {
		t.Setenv(k, "")
	}
	quiet := func(string, ...any) {}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	start := func(n int) (func(), []netip.Addr) {
		control := &testcontrol.Server{DERPMap: integration.RunDERPAndSTUN(t, t.Logf, "127.0.0.1")}
		control.HTTPTestServer = httptest.NewServer(control)
		t.Cleanup(control.HTTPTestServer.Close)
		node := func(name string) *tsnet.Server {
			s := &tsnet.Server{Logf: quiet, UserLogf: quiet, Dir: t.TempDir(), Hostname: name, ControlURL: control.HTTPTestServer.URL, Tun: tstun.NewFake()}
			if _, err := s.Up(ctx); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			return s
		}
		// The test control server allocates IPs in registration order.
		for i := 0; i < n*2; i++ {
			node(fmt.Sprintf("reserve%d", i))
		}
		peer := node("peer")
		l, err := peer.Listen("tcp", ":8080")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
		go func() {
			for {
				c, err := l.Accept()
				if err != nil {
					return
				}
				fmt.Fprint(c, n)
				c.Close()
			}
		}()
		dev, nic, cleanup, err := openAdapter(fmt.Sprintf("%032x", n+1))
		if err != nil {
			t.Fatal(err)
		}

		s := &tsnet.Server{Logf: quiet, UserLogf: quiet, Dir: t.TempDir(), Hostname: "desktop", ControlURL: control.HTTPTestServer.URL, Tun: dev}
		stop := sync.OnceFunc(func() { s.Close(); cleanup() })
		t.Cleanup(stop)
		st, err := s.Up(ctx)
		if err != nil {
			t.Fatal(err)
		}
		v4, v6 := peer.TailscaleIPs()
		if _, err := nic.apply(st.TailscaleIPs, map[netip.Addr]bool{v4: true, v6: true}); err != nil {
			t.Fatal(err)
		}
		return stop, []netip.Addr{v4, v6}
	}
	check := func(want int, ips []netip.Addr) {
		for _, ip := range ips {
			c, err := net.DialTimeout("tcp", netip.AddrPortFrom(ip, 8080).String(), 8*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			c.SetDeadline(time.Now().Add(5 * time.Second))
			b, err := io.ReadAll(c)
			c.Close()
			if err != nil || string(b) != fmt.Sprint(want) {
				t.Fatal("wrong tailnet", err)
			}
		}
	}
	stop, a := start(0)
	_, b := start(1)
	check(0, a)
	check(1, b)
	stop()
	check(1, b)
}
