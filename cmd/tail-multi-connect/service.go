package main

import (
	"context"

	"slices"
	"time"

	"gioui.org/io/system"
	"tail-multi-connect-go/internal/ipc"
	"tail-multi-connect-go/internal/profile"
)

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
	var revision string
	var offline bool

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
			revision = ""
			if !offline {
				c.post(func() { c.problem = unavailable; c.states = nil })
			}
			offline = true
		} else if r.Revision == "" || r.Revision != revision {
			offline = false
			revision = r.Revision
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
			q = ipc.Request{Op: "status", ID: ipc.StatusPrefix + revision}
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
		return slices.ContainsFunc(c.config.Accounts, func(a profile.Account) bool { return a.ID == id })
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

func (c *client) status(id string) profile.Status {
	if c.problem != "" {
		return profile.Status{State: "Unavailable"}
	}
	if s, ok := c.states[id]; ok {
		return s
	}
	return profile.Status{State: "Disconnected"}
}

func (c *client) toggle(i int, key string) {
	id := c.config.Accounts[i].ID
	op := "connect"
	if c.status(id).Active {
		op = "disconnect"
	}
	c.send(ipc.Request{Op: op, ID: id, Key: key})
}
