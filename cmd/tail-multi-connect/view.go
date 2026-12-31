package main

import (
	"fmt"
	"runtime"
	"strings"
	"tail-multi-connect-go/internal/ipc"
	"time"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"tail-multi-connect-go/internal/account"
)

type view struct {
	outside, inside widget.Clickable
	palette
	th                                             *material.Theme
	dark, wasDark, custom                          bool
	buttons                                        map[string]*button
	selected, modal, formError, notice, lastSearch string
	opened, notified, themeStart                   time.Time
	search, name, server, key                      widget.Editor
	list, sidebar                                  layout.List
	device                                         account.Device
	menuY                                          int
}

func (v *view) toast(msg string) { v.notice = msg; v.notified = time.Now() }
func (v *view) open(g C, modal string) {
	v.modal = modal
	v.formError = ""
	v.opened = g.Now
	g.Execute(op.InvalidateCmd{})
}
func (v *view) colors(g C, mode string) {
	dark := mode == "dark" || mode == "system" && v.dark
	if v.buttons == nil {
		v.buttons = map[string]*button{}
		v.wasDark = dark
		v.sidebar.Axis = layout.Vertical
		v.list.Axis = layout.Vertical
	}
	if dark != v.wasDark {
		v.wasDark = dark
		v.themeStart = g.Now
	}
	from, to := light, night
	if !dark {
		from, to = to, from
	}
	t := progress(g, v.themeStart, 200)
	v.palette = to
	v.bg = mix(from.bg, to.bg, t)
	v.side = mix(from.side, to.side, t)
	v.fg = mix(from.fg, to.fg, t)
	v.th.Fg = v.fg
	v.th.Bg = v.bg
	v.th.ContrastBg = v.accent
}

const sideWidth = 228

func (c *client) draw(g C) {
	if runtime.GOOS == "linux" {
		if ev, ok := g.Event(key.Filter{Name: "Q", Required: key.ModCtrl}); ok && ev.(key.Event).State == key.Press {
			c.send(ipc.Request{Op: "disconnectAll"})
		}
	}
	c.colors(g, c.config.Theme)
	w, h := units(g, g.Constraints.Max.X), units(g, g.Constraints.Max.Y)
	if c.modal != "" {
		if ev, ok := g.Event(key.Filter{Name: key.NameEscape}); ok && ev.(key.Event).State == key.Press {
			c.closeModal(g)
		}
	}
	body := g
	if c.modal != "" {
		body = g.Disabled()
	}
	rect(g, 0, 0, w+1, h+1, 0, c.bg)
	states := make([]account.Status, len(c.config.Accounts))
	total, connected := 0, 0
	for i, a := range c.config.Accounts {
		states[i] = c.status(a.ID)
		total += len(states[i].Devices)
		if states[i].State == "Connected" {
			connected++
		}
	}
	c.drawSidebar(body, h, states, total)
	area(body, sideWidth+28, 0, w-sideWidth-56, h, func(g C) { c.content(g, w-sideWidth-56, h, states, connected) })
	if c.modal != "" {
		c.dialog(g, w, h)
	} else if c.buttons["theme"].Hovered() {
		rect(g, w-310, 66, 282, 32, 7, c.fg)
		c.label(g, w-298, 66, 258, 32, 13, c.themeHint(), c.bg, false)
	}
	if c.problem != "" {
		c.label(g, sideWidth+28, h-55, w-sideWidth-56, 40, 13, c.problem, c.danger, true)
	} else if c.notice != "" {
		age := g.Now.Sub(c.notified)
		if age >= 4*time.Second {
			c.notice = ""
		} else {
			y := h - 64 + int(12*(1-progress(g, c.notified, 170)))
			rect(g, w-514, y, 490, 44, 10, c.fg)
			c.label(g, w-500, y, 462, 44, 14, c.notice, c.bg, true)
			g.Execute(op.InvalidateCmd{At: c.notified.Add(4 * time.Second)})
		}
	}
}
func provider(a account.Account) string {
	if a.ControlURL == "" {
		return "Tailscale"
	}
	return "Headscale"
}
func (c *client) drawSidebar(g C, h int, st []account.Status, total int) {
	rect(g, 0, 0, sideWidth, h+1, 0, c.side)
	rect(g, sideWidth-1, 0, 1, h, 0, c.line)
	rect(g, 19, 24, 34, 34, 11, rgb(0x2563eb))
	symbol(g, 24, 29, 24, "brand", light.bg)
	c.label(g, 63, 24, 157, 34, 15, title, c.fg, true)
	bg, col := c.side, c.fg
	if c.selected == "" {
		bg, col = c.active, c.accent
	}
	if c.click(g, "all", "All devices", 12, 84, 204, 44, bg, func(g C) {
		symbol(g, 12, 12, 20, "all", col)
		c.label(g, 43, 0, 122, 44, 14, "All devices", col, true)
		c.label(g, 167, 0, 36, 44, 13, fmt.Sprint(total), col, true)
	}) {
		c.selectAccount("")
	}
	c.label(g, 24, 146, 160, 28, 11, "ACCOUNTS", c.muted, true)
	area(g, 12, 180, 204, h-260, func(g C) {
		c.sidebar.Layout(g, len(st), func(g C, i int) layout.Dimensions {
			a, s := c.config.Accounts[i], st[i]
			bg, col := c.side, c.fg
			if a.ID == c.selected {
				bg, col = c.active, c.accent
			}
			if c.click(g, a.ID, a.Name+" "+s.State, 0, 0, 204, 58, bg, func(g C) {
				c.dot(g, 15, 24, s.State)
				c.label(g, 39, 7, 126, 23, 14, a.Name, col, true)
				c.label(g, 39, 29, 160, 21, 12, provider(a), c.muted, false)
				c.label(g, 167, 7, 36, 23, 13, fmt.Sprint(len(s.Devices)), c.muted, false)
			}) {
				c.selectAccount(a.ID)
			}
			return dims(g, 62)
		})
	})
	rect(g, 20, h-76, 188, 1, 0, c.line)
	if c.click(g, "add", "Add account", 12, h-62, 204, 44, c.side, func(g C) {
		symbol(g, 11, 11, 22, "add", c.accent)
		c.label(g, 43, 0, 145, 44, 14, "Add account", c.accent, true)
	}) {
		c.custom = false
		c.name = widget.Editor{}
		c.server = widget.Editor{}
		c.key = widget.Editor{}
		c.open(g, "add")
	}
}
func dims(g C, h int) layout.Dimensions {
	size := g.Constraints.Max
	size.Y = dp(g, h)
	return layout.Dimensions{Size: size}
}

type row struct {
	group  string
	count  int
	id     string
	device account.Device
}

func (c *client) themeHint() string {
	active := "Light"
	if c.wasDark {
		active = "Dark"
	}
	if c.config.Theme == "system" {
		active = "System (" + active + ")"
	}
	return "Change theme · Current: " + active
}

func (c *client) content(g C, w, h int, states []account.Status, connected int) {
	mode := c.config.Theme
	if c.btn(g, "theme", c.themeHint(), mode, w-36, 24, 36, c.side, c.fg) {
		next := c.config
		next.Theme = map[string]string{"system": "dark", "dark": "light", "light": "system"}[mode]
		c.send(ipc.Request{Op: "theme", Theme: next.Theme})
	}
	heading, sub := "All devices", fmt.Sprintf("%d of %d accounts connected", connected, len(states))
	y := 100
	if c.selected != "" {
		for i, a := range c.config.Accounts {
			if a.ID != c.selected {
				continue
			}
			s := states[i]
			heading = a.Name
			sub = provider(a) + "  ·  " + s.State
			if s.User != "" {
				sub += "  ·  " + s.User
			}
			if s.Message != "" {
				msgWidth := w
				if s.Login != "" {
					msgWidth -= 120
				}
				c.label(g, 0, 86, msgWidth, 24, 13, s.Message, c.danger, false)
				y += 25
			}
			label := "Connect"
			if s.Active {
				label = "Disconnect"
			} else if s.State == "Error" {
				label = "Retry"
			}
			if c.btn(g, "toggle"+a.ID, label, "", w-247, 24, 108, c.active, c.accent) {
				if label == "Retry" {
					c.open(g, "retry")
				} else {
					c.toggle(i, "")
				}
			}
			if c.btn(g, "rename", "Rename account", "rename", w-130, 24, 36, c.side, c.fg) {
				c.name = widget.Editor{SingleLine: true}
				c.name.SetText(a.Name)
				c.name.SetCaret(c.name.Len(), 0)
				c.open(g, "rename")
				g.Execute(key.FocusCmd{Tag: &c.name})
			}
			if c.btn(g, "delete", "Remove account", "remove", w-85, 24, 36, c.side, c.danger) {
				c.open(g, "remove")
			}
			if s.Login != "" && s.Message == "" {
				y += 20
			}
			if s.Login != "" && c.btn(g, "login", "Sign in", "", w-202, 67, 108, c.active, c.accent) {
				if err := openBrowser(s.Login); err != nil {
					c.toast(err.Error())
				}
			}
		}
	}
	limit := w - 52
	if c.selected != "" {
		limit = w - 257
	}
	c.label(g, 0, 18, limit, 40, 26, heading, c.fg, true)
	c.label(g, 0, 57, limit, 26, 13, sub, c.muted, false)
	if len(states) == 0 {
		symbol(g, w/2-24, h/2-85, 48, "brand", c.accent)
		c.center(g, w, h/2-23, 21, "Connect your first account", c.fg)
		c.center(g, w, h/2+9, 14, "Use Tailscale or your own Headscale server.", c.muted)
		if c.btn(g, "first", "Add account", "", w/2-72, h/2+60, 144, rgb(0x2563eb), light.bg) {
			c.custom = false
			c.open(g, "add")
		}
		return
	}
	c.field(g, 0, y, w, &c.search, "Search name, IP or MagicDNS", true)
	y += 55
	q := strings.ToLower(strings.TrimSpace(c.search.Text()))
	if q != c.lastSearch {
		c.list.Position = layout.Position{}
		c.lastSearch = q
	}
	var rows []row
	for i, a := range c.config.Accounts {
		if c.selected != "" && a.ID != c.selected {
			continue
		}
		start := len(rows)
		if c.selected == "" {
			rows = append(rows, row{group: a.Name, id: states[i].State})
		}
		for _, d := range states[i].Devices {
			if q != "" && !strings.Contains(strings.ToLower(d.Name+" "+d.DNS+" "+d.IPv4+" "+d.IPv6), q) {
				continue
			}
			rows = append(rows, row{id: a.ID + d.DNS + d.IPv4 + d.IPv6, device: d})
		}
		if c.selected == "" {
			rows[start].count = len(rows) - start - 1
			if q != "" && rows[start].count == 0 {
				rows = rows[:start]
			}
		}
	}
	if len(rows) == 0 {
		text := "No devices to display"
		if q != "" {
			text = "No matching devices"
		}
		c.center(g, w, y+65, 15, text, c.muted)
	}
	area(g, 0, y, w, h-y-12, func(g C) {
		c.list.Layout(g, len(rows), func(g C, i int) layout.Dimensions {
			r := rows[i]
			if r.group != "" {
				c.dot(g, 1, 24, r.id)
				c.label(g, 22, 0, w-145, 58, 15, r.group, c.fg, true)
				summary := fmt.Sprintf("%d devices", r.count)
				if r.id != "Connected" {
					summary = r.id
				}
				c.label(g, w-120, 0, 120, 58, 13, summary, c.muted, false)
			} else {
				d := r.device
				state := "Disconnected"
				if d.Online {
					state = "Connected"
				}
				c.dot(g, 3, 24, state)
				ic := "system"
				switch strings.ToLower(d.OS) {
				case "android", "ios":
					ic = "phone"
				case "linux":
					ic = "all"
				}
				symbol(g, 27, 19, 20, ic, c.muted)
				suffix := ""
				if d.Self {
					suffix = " (This device)"
				}
				c.labelWithSuffix(g, 60, 7, w-237, 23, 14, d.Name, suffix, c.fg, true)
				desc, col := d.DNS, c.muted
				if duplicate := d.Duplicate; duplicate && d.Conflict {
					desc, col = "Duplicate device name and address conflict", c.danger
				} else if duplicate {
					desc, col = "Duplicate device name — use IP", c.danger
				} else if d.Conflict {
					desc, col = "Address conflict or unsupported range", c.danger
				}
				c.label(g, 60, 29, w-237, 20, 12, desc, col, false)
				c.label(g, w-170, 0, 130, 58, 13, d.IPv4, c.muted, false)
				if c.btn(g, "dev"+r.id, "Copy from "+d.Name, "more", w-36, 11, 36, c.bg, c.fg) {
					c.device = d
					c.menuY = y + (i-c.list.Position.First)*58 - units(g, c.list.Position.Offset) + 46
					c.open(g, "copy")
				}
			}
			rect(g, 0, 57, w, 1, 0, c.line)
			return dims(g, 58)
		})
	})
}
func (v *view) center(g C, w, y, size int, text string, col ink) {
	area(g, 0, y, w, 32, func(g C) {
		l := material.Label(v.th, unit.Sp(size), text)
		l.Color = col
		layout.Center.Layout(g, l.Layout)
	})
}
