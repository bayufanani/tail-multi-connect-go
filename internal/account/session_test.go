package account

import (
	"context"
	"net/http/httptest"
	"tailscale.com/types/key"
	"testing"
	"time"

	"tailscale.com/net/tstun"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

// Real tsnet state and control protocol, with no changes to Windows networking.
func TestParallelTailnets(t *testing.T) {
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE", "TSNET_FORCE_LOGIN"} {
		t.Setenv(k, "")
	}
	start := func(domain, auth string) (*tsnet.Server, key.NodePublic) {
		control := &testcontrol.Server{MagicDNSDomain: domain, DERPMap: integration.RunDERPAndSTUN(t, t.Logf, "127.0.0.1"), RequireAuthKey: auth}
		control.HTTPTestServer = httptest.NewUnstartedServer(control)
		control.HTTPTestServer.Start()
		t.Cleanup(control.HTTPTestServer.Close)
		server := &tsnet.Server{Dir: t.TempDir(), Hostname: "desktop", ControlURL: control.HTTPTestServer.URL, AuthKey: auth, Tun: tstun.NewFake()}
		ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
		defer cancel()
		st, err := server.Up(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { server.Close() })
		return server, st.Self.PublicKey
	}
	a, identity := start("first.example", "")
	b, _ := start("second.example", "test-only")
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	lc, err := b.LocalClient()
	if err != nil {
		t.Fatal(err)
	}
	st, err := lc.Status(t.Context())
	if err != nil || st.BackendState != "Running" {
		t.Fatal("second session interrupted", err)
	}
	again := &tsnet.Server{Dir: a.Dir, Hostname: a.Hostname, ControlURL: a.ControlURL, Tun: tstun.NewFake()}
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	st, err = again.Up(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if st.Self.PublicKey != identity {
		t.Fatal("lost saved identity")
	}
}
