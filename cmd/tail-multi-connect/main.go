package main

import (
	"context"
	_ "embed"
	"errors"
	"strings"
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
	"tail-multi-connect-go/internal/ipc"
)

const title = "Tail Multi Connect"

//go:embed tray.ico
var icon []byte

type client struct {
	window      *app.Window
	problem     string
	exiting     bool
	requests    chan ipc.Request
	config      account.Config
	states      map[string]account.Status
	tasks       chan func()
	quitting    atomic.Bool
	startupItem *systray.MenuItem
	releaseItem *systray.MenuItem
	update      string
	startupBusy bool
	trayLabels  map[string]string
	trayRows    map[string]*systray.MenuItem
	view
}

func main() {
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
	c := &client{window: new(app.Window), requests: make(chan ipc.Request, 16), tasks: make(chan func(), 32), trayRows: map[string]*systray.MenuItem{}}
	c.config.Theme = "system"
	c.th = material.NewTheme()
	c.trayLabels = map[string]string{}
	c.window.Option(app.Title(title), app.Size(1010, 680), app.MinSize(780, 565))
	systray.Run(func() {
		systray.SetIcon(icon)
		systray.SetTooltip(title)
		systray.SetOnClick(func(systray.IMenu) { c.show() })
		systray.AddMenuItem("Open "+title, "").Click(c.show)
		c.releaseItem = systray.AddMenuItem("GitHub Releases", "")
		c.releaseItem.Click(func() {
			if err := openBrowser("https://github.com/bayufanani/tail-multi-connect-go/releases/latest"); err != nil {
				alert(err)
			}
		})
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
		systray.AddMenuItem("Quit", "").Click(func() { c.post(func() { c.send(ipc.Request{Op: "disconnectAll"}) }) })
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
	go c.watch(ctx, ipc.Call)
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
	if idx >= 0 {
		a := c.config.Accounts[idx]
		a.Name = name
		if err := a.Validate(); err != nil {
			return err
		}
		c.send(ipc.Request{Op: "rename", ID: a.ID, Name: name})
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
	c.send(ipc.Request{Op: "add", Name: a.Name, Server: a.ControlURL, Key: strings.TrimSpace(c.key.Text())})
	return nil
}
