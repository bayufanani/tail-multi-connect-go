package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"gioui.org/io/system"
	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
)

const unavailable = "Service unavailable. Run install.ps1 or start TailMultiConnect."

// Read legacy files only as the interactive user. The service never opens AppData.
func legacy() (*ipc.Legacy, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	root = filepath.Join(root, "TailMultiConnect")
	cfg, err := account.Load(root)
	if err != nil {
		return nil, err
	}
	l := &ipc.Legacy{Config: cfg, State: map[string][]byte{}}
	total := 0
	for _, a := range cfg.Accounts {
		b, err := os.ReadFile(filepath.Join(a.Dir(root), "tailscaled.state"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		total += len(b)
		if total > ipc.MaxSize*3/4 {
			return nil, errors.New("legacy data too large")
		}
		l.State[a.ID] = b
	}
	return l, nil
}

func (c *client) send(q ipc.Request) {
	if c.exiting {
		return
	}
	if q.Op == "disconnectAll" {
		c.exiting = true
	}
	select {
	case c.requests <- q:
	default:
		c.exiting = false
		c.toast("Please wait and try again.")
	}
}

// Serialize mutations with snapshots. Retry reads and Quit, never replay an add
// or credentials if a reply is lost.
func (c *client) watch(ctx context.Context, call func(ipc.Request) (ipc.Reply, error)) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	q := ipc.Request{Op: "open"}

	for {
		r, err := call(q)
		if err == nil && r.NeedImport {
			l, e := legacy()
			if e != nil {
				r.Error = "Cannot import old accounts. Check AppData and restart."
			} else {
				r, err = call(ipc.Request{Op: "import", Legacy: l})
			}
		}
		quit := q.Op == "disconnectAll"
		if quit && (err == nil && r.Error == "" || err != nil && serviceStopped()) {
			c.post(func() { c.quitting.Store(true); c.window.Perform(system.ActionClose) })
			return
		}
		if err != nil {
			c.post(func() { c.problem = unavailable; c.states = nil })
		} else {

			op := q.Op
			c.post(func() {
				c.apply(r)
				if r.Error == "" {
					switch op {
					case "theme":
						c.toast("Theme: " + c.config.Theme)
					case "rename":
						c.toast("Account renamed")
					}
				}
			})
		}
		if quit {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case q = <-c.requests:
		case <-tick.C:
			q = ipc.Request{Op: "status"}
		}
	}
}

func (c *client) apply(r ipc.Reply) {
	if r.Error != "" && r.Config.Theme == "" {
		c.problem = r.Error
		return
	}
	c.problem = ""
	c.config = r.Config
	c.states = r.Status
	if c.update != r.Update {
		c.update = r.Update
		label := "GitHub Releases"
		if c.update != "" {
			label = "Update available: " + c.update
			c.toast(label + " • Open tray menu")
		}
		c.releaseItem.SetTitle(label)
	}
	contains := func(id string) bool {
		return slices.ContainsFunc(c.config.Accounts, func(a account.Account) bool { return a.ID == id })
	}
	for id, row := range c.trayRows {
		if !contains(id) {
			row.Hide()
			delete(c.trayRows, id)
			delete(c.trayLabels, id)
		}
	}
	if c.selected != "" && !contains(c.selected) {
		c.selectAccount("")
	}
	if r.Added != "" {
		c.selectAccount(r.Added)
	}
	if r.Error != "" {
		c.toast(r.Error)
	}
}

func (c *client) status(id string) account.Status {
	if c.problem != "" {
		return account.Status{State: "Unavailable"}
	}
	if s, ok := c.states[id]; ok {
		return s
	}
	return account.Status{State: "Disconnected"}
}

func (c *client) toggle(i int, key string) {
	id := c.config.Accounts[i].ID
	op := "connect"
	if c.status(id).Active {
		op = "disconnect"
	}
	c.send(ipc.Request{Op: op, ID: id, Key: key})
}
