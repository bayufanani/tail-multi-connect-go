package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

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

// Task Scheduler runs the installed executable at interactive logon, never a development build.
func startup(action string) (bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return false, err
	}
	if action == "on" {
		dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
		if err != nil {
			return false, err
		}
		if !strings.EqualFold(filepath.Dir(exe), filepath.Join(dir, "Tail Multi Connect")) {
			return false, errors.New(`Install in Program Files\Tail Multi Connect before enabling startup.`)
		}
	}
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return false, err
	}
	const script = `
 $ErrorActionPreference='Stop'
 $user=[Security.Principal.WindowsIdentity]::GetCurrent()
 $name='Tail Multi Connect - '+$user.User.Value
 if ($env:TMC_ACTION -eq 'on') {
   $a=New-ScheduledTaskAction -Execute $env:TMC_EXE
   $t=New-ScheduledTaskTrigger -AtLogOn -User $user.Name
   $p=New-ScheduledTaskPrincipal -UserId $user.Name -LogonType Interactive -RunLevel Highest
   $s=New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([timespan]::Zero) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
   Register-ScheduledTask -TaskName $name -Trigger $t -Action $a -Principal $p -Settings $s -Force | Out-Null
 } elseif ($env:TMC_ACTION -eq 'off') {
   Unregister-ScheduledTask -TaskName $name -Confirm:$false
 }
 if (Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue) { 'on' }
 `
	c := exec.Command(filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	c.Env = append(os.Environ(), "TMC_ACTION="+action, "TMC_EXE="+exe)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, err := c.Output()
	if err != nil {
		return false, errors.New("Task Scheduler failed. Run the installed app as administrator.")
	}
	return strings.TrimSpace(string(out)) == "on", nil
}
