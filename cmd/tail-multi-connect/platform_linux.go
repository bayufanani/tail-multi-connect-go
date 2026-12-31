package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/app"
	"gioui.org/io/system"
	"github.com/godbus/dbus/v5"
	"tail-multi-connect-go/internal/ipc"
)

//go:embed tray.png
var icon []byte

const startupLabel = "Start at login"
const unavailable = "Service unavailable. Check the Tail Multi Connect service and group membership."

func legacy() (*ipc.Legacy, error) { return nil, errors.New("Legacy import is Windows-only") }
func alert(err error)              { fmt.Fprintln(os.Stderr, err) }

type nativeWindow struct{}

func (nativeWindow) observe(any)        {}
func (nativeWindow) hide(w *app.Window) { w.Option(app.Minimized.Option()) }

func singleInstance(show func()) (func(), error) {
	if os.Geteuid() == 0 {
		return nil, errors.New("Run Tail Multi Connect as a desktop user")
	}
	const name = "org.tailmulticonnect.Desktop"
	const path = "/org/tailmulticonnect/Desktop"
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		return nil, err
	}
	if err := bus.ExportMethodTable(map[string]any{"Show": func() *dbus.Error { show(); return nil }}, path, name); err != nil {
		bus.Close()
		return nil, err
	}
	reply, err := bus.RequestName(name, dbus.NameFlagDoNotQueue)
	if err == nil && reply == dbus.RequestNameReplyPrimaryOwner {
		return func() { bus.Close() }, nil
	}
	defer bus.Close()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return nil, bus.Object(name, path).CallWithContext(ctx, name+".Show", 0).Err
}

func openBrowser(link string) error {
	cmd := exec.Command("xdg-open", link)
	if errors.Is(cmd.Err, exec.ErrNotFound) {
		cmd = exec.Command("gio", "open", link)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func systemDark() bool {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "gsettings", "get", "org.gnome.desktop.interface", "color-scheme").Output()
	return err == nil && strings.Contains(string(b), "prefer-dark")
}

func serviceStopped() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	b, _ := exec.CommandContext(ctx, "systemctl", "is-active", "tail-multi-connect.service").Output()
	switch strings.TrimSpace(string(b)) {
	case "failed", "inactive", "unknown":
		return true
	}
	return false
}

func startup(action string) (bool, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return false, err
	}
	path := filepath.Join(root, "autostart", "tail-multi-connect.desktop")
	if action == "off" {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return false, err
	}
	exe := os.Getenv("APPIMAGE")
	if exe == "" {
		exe, err = os.Executable()
		if err != nil {
			return false, err
		}
	}
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\r\n\t") {
		return false, errors.New("Invalid application path")
	}
	// Desktop entries unescape string values before parsing the Exec arguments.
	escaped := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(exe)
	entry := "[Desktop Entry]\nType=Application\nName=" + title + "\nExec=\"" + escaped + "\"\n"
	if action == "query" {
		b, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return string(b) == entry, err
	}
	if action != "on" {
		return false, errors.New("Invalid startup option")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return false, err
	}
	f, err := os.CreateTemp(dir, ".tmc-*")
	if err != nil {
		return false, err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(entry)
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	return err == nil, err
}

func raiseWindow(w *app.Window) { w.Option(app.Windowed.Option()); w.Perform(system.ActionRaise) }
