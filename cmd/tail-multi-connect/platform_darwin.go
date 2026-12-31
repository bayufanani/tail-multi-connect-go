package main

/*
#cgo LDFLAGS: -framework Cocoa
int tmcActivateExisting(void);
void tmcObserveLaunch(void);
*/
import "C"

import (
	_ "embed"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"gioui.org/app"
	"github.com/energye/systray"
	"tail-multi-connect-go/internal/ipc"
)

//go:embed login_darwin.plist
var loginAgent string

const unavailable = "Service unavailable. Check the installation and your Tail Multi Connect group membership."

func singleInstance(_ func()) (func(), error) {
	if os.Geteuid() == 0 {
		return nil, errors.New("Run Tail Multi Connect as a desktop user")
	}
	if C.tmcActivateExisting() != 0 {
		return nil, nil
	}
	return func() {}, nil
}

var desktop *client

func (c *client) runDesktop(ready func()) {
	desktop = c
	// Gio owns NSApplication.run and the window delegate.
	start, _ := systray.RunWithExternalLoop(ready, func() {})
	start()
	C.tmcObserveLaunch()
	app.Main()
}

func (c *client) trayClick() { systray.CreateMenu() }

//export tmcRequestQuit
func tmcRequestQuit() C.int {
	c := desktop
	if c.quitting.Load() {
		return 1
	}
	go c.post(func() { c.send(ipc.Request{Op: "disconnectAll"}) })
	return 0
}

func openBrowser(link string) error { return exec.Command("/usr/bin/open", link).Run() }

func systemDark() bool {
	b, err := exec.Command("/usr/bin/defaults", "read", "-g", "AppleInterfaceStyle").Output()
	return err == nil && strings.TrimSpace(string(b)) == "Dark"
}

func serviceStopped() bool {
	conn, err := net.DialTimeout("unix", ipc.Path, time.Second)
	if err == nil {
		conn.Close()
		return false
	}
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.ECONNREFUSED)
}

func startup(action string) (bool, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return false, err
	}
	path := filepath.Join(home, "Library", "LaunchAgents", "org.tailmulticonnect.desktop.plist")
	return updateStartup(action, path, loginAgent)
}
