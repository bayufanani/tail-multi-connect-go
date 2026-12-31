package main

import (
	"gioui.org/io/clipboard"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/widget"
	"io"
	"strings"
	"tail-multi-connect-go/internal/ipc"
)

func (c *client) closeModal(g C) {
	c.modal = ""
	c.key = widget.Editor{}
	g.Execute(key.FocusCmd{})
	g.Execute(op.InvalidateCmd{})
}
func (c *client) dialog(g C, w, h int) {
	menu := c.modal == "copy"
	shade := ink{A: 88}
	width, height := 440, 382
	switch c.modal {
	case "copy":
		width, height = 226, 192
		shade = ink{}
	case "remove":
		height = 206
	case "retry", "rename":
		height = 235
	}
	if c.modal == "add" && c.custom {
		height += 64
	}
	x, y := (w-width)/2, (h-height)/2
	if menu {
		x = w - width - 28
		y = min(c.menuY, h-height-16)
	}
	y += int(9 * (1 - progress(g, c.opened, 155)))
	if c.outside.Clicked(g) {
		c.closeModal(g)
		return
	}
	c.outside.Layout(g, func(g C) layout.Dimensions {
		rect(g, 0, 0, w, h, 0, shade)
		return layout.Dimensions{Size: g.Constraints.Max}
	})
	rect(g, x-3, y+2, width+6, height+4, 15, ink{A: 21})
	rect(g, x-1, y-1, width+2, height+2, 14, c.line)
	rect(g, x, y, width, height, 14, c.bg)
	area(g, x, y, width, height, func(g C) {
		c.inside.Layout(g, func(g C) layout.Dimensions {
			if menu {
				c.copyMenu(g)
			} else {
				c.form(g, width, height)
			}
			return layout.Dimensions{Size: g.Constraints.Max}
		})
	})
}
func (c *client) copyMenu(g C) {
	for i, opt := range []struct{ label, value string }{
		{"Copy IPv4", c.device.IPv4}, {"Copy MagicDNS", c.device.DNS}, {"Copy IPv6", c.device.IPv6},
		{"Copy Device Name", c.device.Name},
	} {
		item, col := g, c.fg
		if opt.value == "" {
			item = g.Disabled()
			col = c.gray
		}
		if c.click(item, opt.label, opt.label, 8, 8+i*44, 210, 44, c.bg, func(g C) {
			symbol(g, 12, 13, 18, "copy", col)
			c.label(g, 44, 0, 165, 44, 14, opt.label, col, false)
		}) {
			g.Execute(clipboard.WriteCmd{Type: "text/plain", Data: io.NopCloser(strings.NewReader(opt.value))})
			c.toast(strings.TrimPrefix(opt.label, "Copy ") + " copied")
			c.closeModal(g)
		}
	}
}
func (c *client) form(g C, w, h int) {
	heading, action, bg := "Add account", "Connect", rgb(0x2563eb)
	idx := -1
	for i, a := range c.config.Accounts {
		if a.ID == c.selected {
			idx = i
		}
	}
	if c.modal != "add" && idx < 0 {
		c.closeModal(g)
		return
	}
	switch c.modal {
	case "remove":
		heading, action, bg = "Remove account?", "Remove", rgb(0xc13441)
		c.label(g, 24, 65, w-48, 26, 15, c.config.Accounts[idx].Name, c.fg, true)
		c.label(g, 24, 92, w-48, 27, 14, "This deletes the saved login on this PC.", c.muted, false)
	case "retry":
		heading = "Reconnect"
	case "rename":
		heading, action = "Rename account", "Save"
	case "add":
		idx = -1
	}
	if c.modal == "add" || c.modal == "rename" {
		c.label(g, 24, 68, w-48, 22, 13, "Account name", c.muted, true)
		c.field(g, 24, 96, w-48, &c.name, "Personal, office, homelab…", false)
	}
	if c.modal == "add" {
		for i, text := range []string{"Tailscale", "Custom server"} {
			b, f := c.side, c.muted
			if c.custom == (i == 1) {
				b, f = c.active, c.accent
			}
			if c.btn(g, "provider"+text, text, "", 24+200*i, 156, 192, b, f) {
				c.custom = i == 1
				g.Execute(op.InvalidateCmd{})
			}
		}
		if c.custom {
			c.field(g, 24, 207, w-48, &c.server, "https://headscale.example.com", false)
		}
	}
	c.label(g, 24, 17, w-48, 40, 21, heading, c.fg, true)
	if c.modal == "add" || c.modal == "retry" {
		c.key.Mask = '•'
		c.label(g, 24, h-174, w-48, 24, 13, "Auth key  ·  leave blank for browser login", c.muted, true)
		c.field(g, 24, h-145, w-48, &c.key, "Optional auth key or pre-auth key", false)
	}
	c.label(g, 24, h-96, w-48, 30, 13, c.formError, c.danger, false)
	if c.btn(g, "cancel", "Cancel", "", w-244, h-58, 98, c.side, c.fg) {
		c.closeModal(g)
		return
	}
	if c.btn(g, "confirm"+action, action, "", w-134, h-58, 110, bg, light.bg) {
		switch c.modal {
		case "remove":
			c.send(ipc.Request{Op: "remove", ID: c.config.Accounts[idx].ID})
		case "retry":
			c.toggle(idx, strings.TrimSpace(c.key.Text()))
		case "add", "rename":
			if err := c.saveAccount(idx); err != nil {
				c.formError = err.Error()
				g.Execute(op.InvalidateCmd{})
				return
			}
		}
		c.closeModal(g)
	}
}
