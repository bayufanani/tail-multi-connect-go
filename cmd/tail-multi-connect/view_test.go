package main

import (
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"image"
	"tail-multi-connect-go/internal/account"
	"testing"
	"time"
)

func TestWindowActions(t *testing.T) {
	c := client{root: t.TempDir(), window: new(app.Window)}
	c.th = material.NewTheme()
	a, err := account.New("Office", "")
	if err != nil {
		t.Fatal(err)
	}
	a.Enabled = false
	c.config = account.Config{Theme: "system", Accounts: []account.Account{a}}
	var router input.Router
	var ops op.Ops
	frame := func() {
		g := app.NewContext(&ops, app.FrameEvent{Source: router.Source(), Now: time.Now(), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}, Size: image.Pt(940, 620)})
		c.draw(g)
		router.Frame(&ops)
	}
	click := func(x, y float32) {
		p := f32.Pt(x, y)
		router.Queue(pointer.Event{Kind: pointer.Press, Position: p, Buttons: pointer.ButtonPrimary}, pointer.Event{Kind: pointer.Release, Position: p})
		frame()
		frame()
	}
	frame()
	click(85, 204)
	if c.selected != a.ID {
		t.Fatal("sidebar selection")
	}
	click(800, 42)
	if c.modal != "rename" || c.name.Text() != a.Name {
		t.Fatal("rename dialog")
	}
	c.name.SetText("  ")
	click(610, 390)
	if c.formError == "" || c.config.Accounts[0] != a {
		t.Fatal("empty rename")
	}
	c.name.SetText("  Work  ")
	click(610, 390)
	saved, err := account.Load(c.root)
	a.Name = "Work"
	if err != nil || len(saved.Accounts) != 1 || saved.Accounts[0] != a || c.selected != a.ID || c.modal != "" {
		t.Fatal("rename persistence", saved, err)
	}
	click(843, 42)
	if c.modal != "remove" {
		t.Fatal("missing remove confirmation", c.modal)
	}
	click(490, 382)
	if c.modal != "" || len(c.config.Accounts) != 1 {
		t.Fatal("cancel removal")
	}
	click(892, 41)
	got, err := account.Load(c.root)
	if err != nil || got.Theme != "dark" {
		t.Fatal("theme", err, got.Theme)
	}
	click(88, 582)
	if c.modal != "add" {
		t.Fatal("add dialog")
	}
	click(560, 295)
	if !c.custom {
		t.Fatal("custom server")
	}
	click(30, 25)
	if c.modal != "" {
		t.Fatal("outside dismissal")
	}
	c.device = account.Device{Name: "device", IPv4: "100.64.1.1"}
	c.modal = "copy"
	c.menuY = 210
	frame()
	click(765, 330)
	if c.modal != "copy" {
		t.Fatal("disabled address")
	}
	click(765, 240)
	if c.modal != "" || c.notice != "IPv4 copied" {
		t.Fatal("copy option", c.modal, c.notice)
	}
	c.modal = "copy"
	frame()
	click(765, 372)
	if c.modal != "" || c.notice != "Device Name copied" {
		t.Fatal("copy device name", c.modal, c.notice)
	}
}
