package main

import (
	"context"

	"path/filepath"
	"sync/atomic"
	"testing"

	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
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
	first, second := "1000", "1001"
	if !validUser(first) {
		first, second = "S-1-5-21-1", "S-1-5-21-2"
	}
	for _, sid := range []string{first, second} {
		attach(m, sid)
		if r := m.dispatch(sid, ipc.Request{Op: "open"}); r.NeedImport {
			if m.dispatch(sid, ipc.Request{Op: "import", Legacy: &ipc.Legacy{}}).Error != "" {
				t.Fatal("initialization")
			}
		} else if r.Error != "" {
			t.Fatal(r.Error)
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
