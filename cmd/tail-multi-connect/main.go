package main

import (
	"context"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"github.com/energye/systray"
	"golang.org/x/sys/windows"

	"tail-multi-connect-go/internal/account"
)

const title = "Tail Multi Connect"

//go:embed tray.ico
var icon []byte

type client struct {
	window      *app.Window
	root        string
	config      account.Config
	sessions    map[string]*account.Session
	tasks       chan func()
	quitting    atomic.Bool
	removals    sync.WaitGroup
	startupItem *systray.MenuItem
	startupBusy bool
	trayLabels  map[string]string
	trayRows    map[string]*systray.MenuItem
	view
}

func main() {
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CONTROL_URL", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE", "TSNET_FORCE_LOGIN"} {
		os.Unsetenv(k)
	}
	event, err := windows.CreateEvent(nil, 0, 0, wide(`Local\TailMultiConnect.Show`))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.SetEvent(event)
		windows.CloseHandle(event)
		return
	}
	if err != nil {
		alert(err)
		return
	}
	defer windows.CloseHandle(event)
	root, err := os.UserConfigDir()
	if err != nil {
		alert(err)
		return
	}
	c := &client{window: new(app.Window), root: filepath.Join(root, "TailMultiConnect"), sessions: map[string]*account.Session{}, tasks: make(chan func(), 32), trayRows: map[string]*systray.MenuItem{}}
	c.config, err = account.Load(c.root)
	if err != nil {
		alert(err)
		return
	}
	c.th = material.NewTheme()
	c.trayLabels = map[string]string{}
	c.window.Option(app.Title(title), app.Size(1010, 680), app.MinSize(780, 565))
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip(title)
		systray.SetOnClick(func(systray.IMenu) { c.show() })
		systray.AddMenuItem("Open "+title, "").Click(c.show)
		c.startupItem = systray.AddMenuItemCheckbox("Start with Windows", "", false)
		c.startupItem.Click(func() {
			c.post(func() {
				if c.startupItem.Checked() {
					c.setStartup("off")
				} else {
					c.setStartup("on")
				}
			})
		})
		systray.AddMenuItem("Quit", "").Click(func() { c.quitting.Store(true); c.window.Perform(system.ActionClose) })
		systray.AddSeparator()
		c.setStartup("query")
		go func() {
			for {
				if _, err := windows.WaitForSingleObject(event, windows.INFINITE); err != nil {
					return
				}
				c.show()
			}
		}()
		c.loop()
		systray.Quit()
	}, func() {})
}
func (c *client) show()          { c.window.Perform(system.ActionRaise) }
func (c *client) post(fn func()) { c.tasks <- fn; c.window.Invalidate() }
func (c *client) setStartup(action string) {
	if c.startupBusy {
		return
	}
	c.startupBusy = true
	c.startupItem.Disable()
	go func() {
		on, err := startup(action)
		c.post(func() {
			c.startupBusy = false
			c.startupItem.Enable()
			if err != nil {
				c.show()
				c.toast(err.Error())
				return
			}
			if on {
				c.startupItem.Check()
			} else {
				c.startupItem.Uncheck()
			}
		})
	}()
}

func (c *client) loop() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.dark = systemDark()
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		last := systemDark()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				now := systemDark()
				if now != last {
					last = now
					c.post(func() { c.dark = now })
				}
			}
		}
	}()
	for _, a := range c.config.Accounts {
		if a.Enabled {
			c.connect(a, "")
		}
	}
	var ops op.Ops
	var hwnd uintptr
	for {
		e := c.window.Event()
		for len(c.tasks) > 0 {
			(<-c.tasks)()
		}
		c.syncTray()
		switch e := e.(type) {
		case app.Win32ViewEvent:
			hwnd = e.HWND
		case *app.ClosingEvent:
			if !c.quitting.Load() {
				e.Abort()
				hide(hwnd)
			}
		case app.DestroyEvent:
			for _, s := range c.sessions {
				s.Stop()
			}
			for _, s := range c.sessions {
				<-s.Done
			}
			c.removals.Wait()
			if e.Err != nil {
				alert(e.Err)
			}
			return
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			c.draw(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

func (c *client) syncTray() {
	for _, a := range c.config.Accounts {
		row := c.trayRows[a.ID]
		label := a.Name + "  ·  " + c.status(a.ID).State
		if row == nil {
			row = systray.AddMenuItem(label, "")
			c.trayRows[a.ID] = row
			row.Click(func() { c.post(func() { c.selectAccount(a.ID) }); c.show() })
		} else if c.trayLabels[a.ID] != label {
			row.SetTitle(label)
		}
		c.trayLabels[a.ID] = label
	}
}

func (c *client) status(id string) account.Status {
	if s := c.sessions[id]; s != nil {
		return s.Status()
	}
	return account.Status{State: "Disconnected"}
}
func (c *client) save(next account.Config) bool {
	if err := next.Save(c.root); err != nil {
		c.toast(err.Error())
		return false
	}
	c.config = next
	c.window.Invalidate()
	return true
}
func (c *client) connect(a account.Account, key string) {
	c.sessions[a.ID] = a.Connect(c.root, key, c.window.Invalidate)
}
func (c *client) toggle(i int, key string) {
	next := c.config
	next.Accounts = slices.Clone(next.Accounts)
	a := &next.Accounts[i]
	s := c.sessions[a.ID]
	a.Enabled = s == nil || s.Finished()
	if !c.save(next) {
		return
	}
	if a.Enabled {
		c.connect(*a, key)
	} else {
		s.Stop()
	}
}
func (c *client) remove(i int) {
	next := c.config
	a := next.Accounts[i]
	next.Accounts = slices.Delete(slices.Clone(next.Accounts), i, i+1)
	if !c.save(next) {
		return
	}
	s := c.sessions[a.ID]
	delete(c.sessions, a.ID)
	if row := c.trayRows[a.ID]; row != nil {
		row.Hide()
		delete(c.trayRows, a.ID)
		delete(c.trayLabels, a.ID)
	}
	c.selectAccount("")
	c.removals.Go(func() {
		if s != nil {
			s.Stop()
			<-s.Done
		}
		if err := os.RemoveAll(a.Dir(c.root)); err != nil {
			c.post(func() { c.toast(err.Error()) })
		}
	})
}

func (c *client) selectAccount(id string) {
	c.selected = id
	c.search.SetText("")
	c.list.Position = layout.Position{}
	c.modal = ""
	c.key = widget.Editor{}
	c.window.Invalidate()
}
func (c *client) saveAccount(idx int) error {
	name := strings.TrimSpace(c.name.Text())
	for i, old := range c.config.Accounts {
		if i != idx && strings.EqualFold(name, old.Name) {
			return errors.New("Choose a unique account name")
		}
	}
	next := c.config
	next.Accounts = slices.Clone(next.Accounts)
	if idx >= 0 {
		next.Accounts[idx].Name = name
		if err := next.Accounts[idx].Validate(); err != nil {
			return err
		}
		if !c.save(next) {
			return errors.New("Could not save account")
		}
		c.toast("Account renamed")
		return nil
	}
	server := ""
	if c.custom {
		server = strings.TrimSpace(c.server.Text())
		if server == "" {
			return errors.New("Enter your Headscale server URL")
		}
	}
	a, err := account.New(name, server)
	if err != nil {
		return err
	}
	next.Accounts = append(next.Accounts, a)
	if !c.save(next) {
		return errors.New("Could not save account")
	}
	c.connect(a, strings.TrimSpace(c.key.Text()))
	c.selectAccount(a.ID)
	return nil
}
