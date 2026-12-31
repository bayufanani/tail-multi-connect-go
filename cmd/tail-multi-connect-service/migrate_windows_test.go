package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"

	"testing"
	"time"

	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
	"tailscale.com/net/tstun"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

func TestMigrationRollback(t *testing.T) {
	m := manager{root: t.TempDir()}
	a, _ := account.New("Home", "")
	a.Enabled = false
	legacy := &ipc.Legacy{Config: account.Config{Theme: "dark", Accounts: []account.Account{a}}, State: map[string][]byte{a.ID: {0}}}
	root := filepath.Join(m.root, "user")
	if m.migrate(root, legacy) == nil {
		t.Fatal("invalid store accepted")
	}
	if entries, _ := os.ReadDir(m.root); len(entries) != 0 {
		t.Fatal("partial import")
	}
	delete(legacy.State, a.ID)
	if err := m.migrate(root, legacy); err != nil {
		t.Fatal(err)
	}
	cfg, err := account.Load(root)
	if err != nil || cfg.Theme != "dark" || len(cfg.Accounts) != 1 || cfg.Accounts[0].Name != a.Name || cfg.Accounts[0].Enabled || cfg.Accounts[0].ID == a.ID {
		t.Fatal("migration failed")
	}
}

// Exercise the real file store with short-lived local identities only.
func TestIdentityMigration(t *testing.T) {
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE", "TSNET_FORCE_LOGIN"} {
		t.Setenv(k, "")
	}
	control := &testcontrol.Server{MagicDNSDomain: "test.example", DERPMap: integration.RunDERPAndSTUN(t, t.Logf, "127.0.0.1")}
	control.HTTPTestServer = httptest.NewServer(control)
	defer control.HTTPTestServer.Close()
	start := func(dir string) *tsnet.Server {
		return &tsnet.Server{Dir: dir, Hostname: "desktop", ControlURL: control.HTTPTestServer.URL, Tun: tstun.NewFake(), UserLogf: func(string, ...any) {}}
	}
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	s := start(t.TempDir())
	original, err := s.Up(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.Close()
	b, err := os.ReadFile(filepath.Join(s.Dir, "tailscaled.state"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := identity(b, s.ControlURL)
	if err != nil {
		t.Fatal(err)
	}
	again := start(t.TempDir())
	if err = os.WriteFile(filepath.Join(again.Dir, "tailscaled.state"), data, 0600); err != nil {
		t.Fatal(err)
	}
	st, err := again.Up(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if st.Self.PublicKey != original.Self.PublicKey {
		t.Fatal("changed node identity")
	}
}
