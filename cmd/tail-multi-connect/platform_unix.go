//go:build linux || darwin

package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gioui.org/app"
	"gioui.org/io/system"
	"tail-multi-connect-go/internal/ipc"
)

//go:embed tray.png
var icon []byte

const startupLabel = "Start at login"

func legacy() (*ipc.Legacy, error) { return nil, errors.New("Legacy import is Windows-only") }
func alert(err error)              { fmt.Fprintln(os.Stderr, err) }

type nativeWindow struct{}

func (nativeWindow) observe(any)        {}
func (nativeWindow) hide(w *app.Window) { w.Option(app.Minimized.Option()) }

func updateStartup(action, path, entry string) (bool, error) {
	if action == "off" {
		err := os.Remove(path)
		if errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		return false, err
	}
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
