package main

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
	"tailscale.com/net/tstun"
	"tailscale.com/tsnet"
	"tailscale.com/tstest/integration"
	"tailscale.com/tstest/integration/testcontrol"
)

func TestLifecycle(t *testing.T) {
	root := t.TempDir()
	var starts atomic.Int32
	attach := func(m *manager, sid string) {
		u := &user{root: filepath.Join(root, sid)}
		u.connect = func(a account.Account, root, key string, refresh func()) *account.Session {
			starts.Add(1)
			return account.StartSession(key, refresh, func(ctx context.Context, _ func(account.Status)) error { <-ctx.Done(); return nil })
		}
		m.users.Store(sid, u)
	}
	m := &manager{root: root}
	const first = "S-1-5-21-1"
	const second = "S-1-5-21-2"
	for _, sid := range []string{first, second} {
		attach(m, sid)
		if !m.dispatch(sid, ipc.Request{Op: "open"}).NeedImport {
			t.Fatal("missing migration")
		}
		if m.dispatch(sid, ipc.Request{Op: "import", Legacy: &ipc.Legacy{}}).Error != "" {
			t.Fatal("initialization")
		}
	}
	a := m.dispatch(first, ipc.Request{Op: "add", Name: "Office"})
	if a.Added == "" || !a.Status[a.Added].Active {
		t.Fatal("not connected")
	}
	for _, op := range []string{"rename", "remove", "disconnect", "connect"} {
		if m.dispatch(second, ipc.Request{Op: op, ID: a.Added, Name: "Other"}).Error == "" {
			t.Fatal("cross-user access")
		}
	}
	for _, q := range []ipc.Request{{Op: "run"}, {Op: "theme", Theme: "bad"}, {Op: "add", Name: "office"}, {Op: "add", Name: "x", Server: "file:///x"}, {Op: "connect", ID: "../bad"}, {Op: "import", Legacy: &ipc.Legacy{}}} {
		if m.dispatch(first, q).Error == "" {
			t.Fatal("accepted invalid operation", q.Op)
		}
	}
	m.dispatch(first, ipc.Request{Op: "open"})
	m.dispatch(first, ipc.Request{Op: "connect", ID: a.Added})
	if starts.Load() != 1 {
		t.Fatal("duplicate adapter")
	}
	b := m.dispatch(second, ipc.Request{Op: "add", Name: "Office"})
	if b.Added == a.Added || b.Added == "" {
		t.Fatal("account isolation")
	}
	r := m.dispatch(first, ipc.Request{Op: "disconnectAll"})
	if len(r.Status) != 0 || !r.Config.Accounts[0].Enabled || !m.dispatch(second, ipc.Request{Op: "status"}).Status[b.Added].Active {
		t.Fatal("disconnect all")
	}
	m.close()
	m = &manager{root: root}
	attach(m, first)
	attach(m, second)
	if err := m.restore(); err != nil {
		t.Fatal(err)
	}
	if starts.Load() != 4 {
		t.Fatal("service did not start both users before GUI requests")
	}
	r = m.dispatch(first, ipc.Request{Op: "open"})
	if !r.Status[a.Added].Active || !m.dispatch(second, ipc.Request{Op: "status"}).Status[b.Added].Active || starts.Load() != 4 {
		t.Fatal("GUI should reuse restored sessions")
	}
	m.dispatch(first, ipc.Request{Op: "disconnect", ID: a.Added})
	m.close()
	m = &manager{root: root}
	attach(m, first)
	attach(m, second)
	defer m.close()
	if err := m.restore(); err != nil {
		t.Fatal(err)
	}
	if starts.Load() != 5 || m.dispatch(first, ipc.Request{Op: "open"}).Status[a.Added].Active {
		t.Fatal("disconnected account restarted")
	}
}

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

func TestShutdownWaitsForCleanup(t *testing.T) {
	m := manager{root: t.TempDir()}
	released := make(chan struct{})
	cancelled := make(chan struct{})
	s := account.StartSession("", func() {}, func(ctx context.Context, _ func(account.Status)) error {
		<-ctx.Done()
		close(cancelled)
		<-released
		return nil
	})
	m.users.Store("S-1-5-21-1", &user{sessions: map[string]*account.Session{"one": s}})
	done := make(chan struct{})
	go func() { m.close(); close(done) }()
	<-cancelled
	select {
	case <-done:
		t.Fatal("returned before cleanup")
	default:
	}
	close(released)
	<-done
	if !s.Finished() {
		t.Fatal("session still active")
	}
}
