package main

import (
	"context"
	"errors"
	"gioui.org/app"
	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/op"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"image"
	"tail-multi-connect-go/internal/ipc"
	"tail-multi-connect-go/internal/profile"
	"testing"
	"time"
)

func TestWindowActions(t *testing.T) {
	c := client{requests: make(chan ipc.Request, 1), window: new(app.Window)}
	c.th = material.NewTheme()
	a, err := profile.New("Office", "")
	if err != nil {
		t.Fatal(err)
	}
	a.Enabled = false
	c.config = profile.Config{Theme: "system", Accounts: []profile.Account{a}}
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
	select {
	case q := <-c.requests:
		if q.Op != "rename" || q.ID != a.ID || q.Name != "Work" || c.modal != "" {
			t.Fatal("rename request")
		}
	default:
		t.Fatal("missing rename")
	}
	click(843, 42)
	if c.modal != "remove" {
		t.Fatal("missing remove confirmation", c.modal)
	}
	click(490, 382)
	if c.modal != "" || len(c.config.Accounts) != 1 {
		t.Fatal("cancel removal")
	}
	router.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(892, 41)})
	frame()
	if !c.buttons["theme"].Hovered() || c.themeHint() != "Change theme · Current: System (Light)" {
		t.Fatal("theme hover", c.themeHint())
	}
	c.dark = true
	frame()
	if c.themeHint() != "Change theme · Current: System (Dark)" {
		t.Fatal(c.themeHint())
	}
	click(892, 41)
	select {
	case q := <-c.requests:
		if q.Op != "theme" || q.Theme != "dark" {
			t.Fatal("theme")
		}
	default:
		t.Fatal("missing theme")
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
	c.device = profile.Device{Name: "device", IPv4: "100.64.1.1"}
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

func TestServiceReconnect(t *testing.T) {
	c := &client{window: new(app.Window), requests: make(chan ipc.Request, 1), tasks: make(chan func(), 4)}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		calls := 0
		c.watch(ctx, func(q ipc.Request) (ipc.Reply, error) {
			calls++
			switch calls {
			case 1, 2, 3:
				return ipc.Reply{Revision: "same", Config: profile.Config{Theme: "dark"}}, nil
			case 4:
				return ipc.Reply{}, errors.New("stopped")
			case 5:
				if q.ID != ipc.StatusPrefix {
					t.Error("stale revision")
				}
				fallthrough
			default:
				return ipc.Reply{Config: profile.Config{Theme: "light"}, Status: map[string]profile.Status{"a": {Active: true, State: "Connected"}}}, nil
			}
		})
	}()
	for i := range 3 {
		select {
		case fn := <-c.tasks:
			fn()
		case <-time.After(4 * time.Second):
			t.Fatal("no service update")
		}
		if i == 1 && c.problem == "" {
			t.Fatal("missing offline warning")
		}
	}
	cancel()
	<-done
	if c.problem != "" || c.config.Theme != "light" || !c.status("a").Active {
		t.Fatal("status not restored")
	}
}
