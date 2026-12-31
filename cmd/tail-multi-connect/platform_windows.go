package main

import (
	"errors"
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
