package main

import (
	_ "embed"
	"errors"
	"gioui.org/app"
	"gioui.org/io/system"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var user32 = windows.NewLazySystemDLL("user32.dll")

func wide(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func alert(err error) {
	windows.MessageBox(0, wide(err.Error()), wide(title), windows.MB_ICONERROR)
}
func hide(hwnd uintptr) { user32.NewProc("ShowWindowAsync").Call(hwnd, 0) }
func openBrowser(link string) error {
	return windows.ShellExecute(0, wide("open"), wide(link), nil, nil, windows.SW_SHOWNORMAL)
}

func systemDark() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	n, _, err := k.GetIntegerValue("AppsUseLightTheme")
	return err == nil && n == 0
}

// The installer migrates the old elevated task. This menu only updates HKCU.
func startup(action string) (bool, error) {
	const name = "TailMultiConnect"
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	switch action {
	case "on":
		exe, err := os.Executable()
		if err != nil {
			return false, err
		}
		dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
		if err != nil {
			return false, err
		}
		if !strings.EqualFold(exe, filepath.Join(dir, "Tail Multi Connect", "TailMultiConnect.exe")) {
			return false, errors.New("Install the app in Program Files before enabling startup.")
		}
		err = k.SetStringValue(name, `"`+exe+`"`)
		return err == nil, err
	case "off":
		err = k.DeleteValue(name)
		if errors.Is(err, registry.ErrNotExist) {
			err = nil
		}
		return false, err
	default:
		_, _, err = k.GetStringValue(name)
		if errors.Is(err, registry.ErrNotExist) {
			return false, nil
		}
		return err == nil, err
	}
}

// If the service has already completed shutdown there is nothing left to drain.
func serviceStopped() bool {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(scm)
	h, err := windows.OpenService(scm, wide("TailMultiConnect"), windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return errors.Is(err, windows.ERROR_SERVICE_DOES_NOT_EXIST)
	}
	defer windows.CloseServiceHandle(h)
	var status windows.SERVICE_STATUS
	return windows.QueryServiceStatus(h, &status) == nil && status.CurrentState == windows.SERVICE_STOPPED
}

const startupLabel = "Start with Windows"

//go:embed tray.ico
var icon []byte

func singleInstance(show func()) (func(), error) {
	event, err := windows.CreateEvent(nil, 0, 0, wide(`Local\TailMultiConnect.Show`))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		defer windows.CloseHandle(event)
		return nil, windows.SetEvent(event)
	}
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			if _, err := windows.WaitForSingleObject(event, windows.INFINITE); err != nil {
				return
			}
			show()
		}
	}()
	return func() { windows.CloseHandle(event) }, nil
}

type nativeWindow uintptr

func (h *nativeWindow) observe(e any) {
	if v, ok := e.(app.Win32ViewEvent); ok {
		*h = nativeWindow(v.HWND)
	}
}
func (h nativeWindow) hide(_ *app.Window) { hide(uintptr(h)) }

func raiseWindow(w *app.Window) { w.Perform(system.ActionRaise) }
