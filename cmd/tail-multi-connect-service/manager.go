package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/windows"
	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
)

type manager struct {
	root   string
	users  sync.Map
	update atomic.Value
}

type user struct {
	sync.Mutex
	root     string
	config   account.Config
	sessions map[string]*account.Session
	connect  func(account.Account, string, string, func()) *account.Session
}

// Restore only canonical SID directories from the service-owned data folder.
func (m *manager) restore() error {
	entries, err := os.ReadDir(m.root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		sid, err := windows.StringToSid(entry.Name())
		if err != nil || sid.String() != entry.Name() {
			continue
		}
		// A broken profile must not prevent other users from connecting.
		m.dispatch(entry.Name(), ipc.Request{Op: "open"})
	}
	return nil
}

// IPC requests use the impersonation token. IDs are scoped to that SID.
func (m *manager) dispatch(sid string, q ipc.Request) ipc.Reply {
	v, _ := m.users.LoadOrStore(sid, &user{root: filepath.Join(m.root, sid), connect: account.Account.Connect})
	u := v.(*user)
	u.Lock()
	defer u.Unlock()
	var r ipc.Reply
	if u.sessions == nil {
		if _, err := os.Stat(u.root); errors.Is(err, os.ErrNotExist) {
			if q.Op == "disconnectAll" {
				return r
			}
			if q.Op == "open" || q.Op == "status" {
				return ipc.Reply{NeedImport: true}
			}
			if q.Op != "import" || q.Legacy == nil {
				return ipc.Reply{Error: invalid.Error()}
			}
			if err := m.migrate(u.root, q.Legacy); err != nil {
				return ipc.Reply{Error: "Migration failed. Check the old account data and service storage."}
			}
			q = ipc.Request{Op: "open"}
		}
		cfg, err := account.Load(u.root)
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
	r.Config = u.config
	r.Update, _ = m.update.Load().(string)
	r.Status = make(map[string]account.Status)
	for id, s := range u.sessions {
		st := s.Status()
		st.Active = !s.Finished()
		st.Devices = slices.Clone(st.Devices)
		for i, d := range st.Devices {
			st.Devices[i].Duplicate = d.NameConflict()
		}
		r.Status[id] = st
	}
	return r
}

func (u *user) start(a account.Account, key string) {
	if s := u.sessions[a.ID]; s == nil || s.Finished() {
		u.sessions[a.ID] = u.connect(a, u.root, key, func() {})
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

// Called after the pipe workers have drained.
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
	next := u.config
	next.Accounts = slices.Clone(next.Accounts)
	i := slices.IndexFunc(next.Accounts, func(a account.Account) bool { return a.ID == q.ID })
	if q.Op == "add" || q.Op == "rename" {
		q.Name = strings.TrimSpace(q.Name)
		for j, a := range next.Accounts {
			if (q.Op == "add" || j != i) && strings.EqualFold(a.Name, q.Name) {
				return errors.New("Choose a unique account name")
			}
		}
	}
	var a account.Account
	switch q.Op {
	case "status":
		return nil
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
		a, err = account.New(q.Name, q.Server)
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
