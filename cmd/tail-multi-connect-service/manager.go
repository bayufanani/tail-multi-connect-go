package main

import (
	"crypto/rand"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
	"tail-multi-connect-go/internal/profile"
)

type manager struct {
	root   string
	users  sync.Map
	update atomic.Value
}

type user struct {
	sync.Mutex
	dirty            atomic.Bool
	revision, update string
	dns              uint64
	root             string
	config           profile.Config
	sessions         map[string]*account.Session
	connect          func(profile.Account, string, string, func()) *account.Session
}

// Restore only canonical user directories from the service-owned data folder.
func (m *manager) restore() error {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !validUser(entry.Name()) {
			continue
		}
		// A broken profile must not prevent other users from connecting.
		m.dispatch(entry.Name(), ipc.Request{Op: "open"})
	}
	return nil
}

// Scope account IDs to the OS-authenticated user.
func (m *manager) dispatch(userID string, q ipc.Request) ipc.Reply {
	v, _ := m.users.LoadOrStore(userID, &user{root: filepath.Join(m.root, userID), connect: account.Connect})
	u := v.(*user)
	u.Lock()
	defer u.Unlock()
	var r ipc.Reply
	if u.sessions == nil {
		if r, ok := m.prepare(u.root, &q); !ok {
			return r
		}
		cfg, err := profile.Load(u.root)
		if err != nil {
			return ipc.Reply{Error: "Cannot read service account configuration."}
		}
		u.config = cfg
		u.sessions = make(map[string]*account.Session)
		if q.Op == "status" {
			q.Op = "open"
		}
	}
	if err := u.apply(q, &r); err != nil {
		r.Error = err.Error()
	}
	update, _ := m.update.Load().(string)
	dns := account.DNSRevision()
	// Consume notifications before reading sessions so concurrent changes survive.
	if u.dirty.Swap(false) || q.Op != "status" || u.revision == "" || u.update != update || u.dns != dns {
		u.revision = rand.Text()
		u.update, u.dns = update, dns
	}
	if q.Op == "status" && strings.HasPrefix(q.ID, ipc.StatusPrefix) && r.Error == "" {
		r.Revision = u.revision
		if q.ID == ipc.StatusPrefix+u.revision {
			return r
		}
	}
	r.Config = u.config
	r.Update = update
	r.Status = make(map[string]profile.Status)
	for id, s := range u.sessions {
		st := s.Status()
		st.Active = !s.Finished()
		st.Devices = slices.Clone(st.Devices)
		for i, d := range st.Devices {
			st.Devices[i].Duplicate = account.NameConflict(d)
		}
		r.Status[id] = st
	}
	return r
}

func (u *user) start(a profile.Account, key string) {
	if s := u.sessions[a.ID]; s == nil || s.Finished() {
		u.sessions[a.ID] = u.connect(a, u.root, key, func() { u.dirty.Store(true) })
	}
}

func (u *user) stopAll() {
	for _, s := range u.sessions {
		s.Stop()
	}
	for _, s := range u.sessions {
		<-s.Done
	}
	clear(u.sessions)
}

// Called after the IPC workers have drained.
func (m *manager) close() {
	var wg sync.WaitGroup
	m.users.Range(func(_, v any) bool { wg.Go(v.(*user).stopAll); return true })
	wg.Wait()
}

var invalid = errors.New("Invalid request")

const maxAccounts = 128

func (u *user) apply(q ipc.Request, r *ipc.Reply) error {
	if len(q.Key) > 4096 || strings.ContainsAny(q.Key, "\x00\r\n") || strings.HasPrefix(strings.ToLower(q.Key), "file:") || len(q.Server) > 2048 || q.Legacy != nil {
		return invalid
	}
	if q.Op == "status" {
		return nil
	}
	next := u.config
	next.Accounts = slices.Clone(next.Accounts)
	i := slices.IndexFunc(next.Accounts, func(a profile.Account) bool { return a.ID == q.ID })
	if q.Op == "add" || q.Op == "rename" {
		q.Name = strings.TrimSpace(q.Name)
		for j, a := range next.Accounts {
			if (q.Op == "add" || j != i) && strings.EqualFold(a.Name, q.Name) {
				return errors.New("Choose a unique account name")
			}
		}
	}
	var a profile.Account
	switch q.Op {
	case "open":
		for _, a := range next.Accounts {
			if a.Enabled {
				u.start(a, "")
			}
		}
		return nil
	case "disconnectAll":
		u.stopAll()
		return nil
	case "theme":
		if q.Theme != "dark" && q.Theme != "light" && q.Theme != "system" {
			return invalid
		}
		next.Theme = q.Theme
	case "add":
		if len(next.Accounts) >= maxAccounts {
			return errors.New("Account limit reached")
		}
		var err error
		a, err = profile.New(q.Name, q.Server)
		if err != nil {
			return err
		}
		next.Accounts = append(next.Accounts, a)
	case "rename", "connect", "disconnect", "remove":
		if i < 0 {
			return errors.New("Account not found")
		}
		a = next.Accounts[i]
		switch q.Op {
		case "rename":
			a.Name = q.Name
			if err := a.Validate(); err != nil {
				return err
			}
		case "connect", "disconnect":
			a.Enabled = q.Op == "connect"
		}
		next.Accounts[i] = a
		if q.Op == "remove" {
			next.Accounts = slices.Delete(next.Accounts, i, i+1)
		}
	default:
		return invalid
	}
	if next.Save(u.root) != nil {
		return errors.New("Unable to save account settings")
	}
	u.config = next
	switch q.Op {
	case "add":
		r.Added = a.ID
		fallthrough
	case "connect":
		u.start(a, q.Key)
	case "disconnect", "remove":
		if s := u.sessions[a.ID]; s != nil {
			s.Stop()
			<-s.Done
			delete(u.sessions, a.ID)
		}
		if q.Op == "remove" && os.RemoveAll(a.Dir(u.root)) != nil {
			return errors.New("Account removed but saved login cleanup failed")
		}
	}
	return nil
}

func (m *manager) accept(l net.Listener) error {
	var workers sync.WaitGroup
	defer workers.Wait()
	slots := make(chan struct{}, 16)
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		select {
		case slots <- struct{}{}:
			workers.Go(func() { defer func() { <-slots }(); ipc.Serve(c, m.dispatch) })
		default:
			c.Close()
		}
	}
}
func clearCredentials() {
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CONTROL_URL", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE", "TSNET_FORCE_LOGIN"} {
		os.Unsetenv(k)
	}
}
