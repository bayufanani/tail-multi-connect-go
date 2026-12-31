package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const unavailable = "Service unavailable. Check the Tail Multi Connect service and group membership."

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
		return updateStartup(action, path, "")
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
	return updateStartup(action, path, entry)
}
