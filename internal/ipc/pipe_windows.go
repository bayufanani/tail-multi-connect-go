package ipc

import (
	"context"

	"errors"

	"net"
	"os"
	"runtime"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
)

const Path = `\\.\pipe\TailMultiConnect.v1`

// FILE_GENERIC_READ | FILE_WRITE_DATA excludes FILE_CREATE_PIPE_INSTANCE.
const access = 0x12008b
const ACL = "O:SYD:P(A;;GA;;;SY)(A;;0x12008b;;;IU)"

func handle(c net.Conn) windows.Handle { return windows.Handle(c.(interface{ Fd() uintptr }).Fd()) }

func Call(q Request) (Reply, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	c, err := winio.DialPipeAccessImpLevel(ctx, Path, access, winio.PipeImpLevelIdentification)
	if err != nil {
		return Reply{}, err
	}
	defer c.Close()
	// Authenticate the pipe before sending credentials, even when the service is offline.
	sd, err := windows.GetSecurityInfo(handle(c), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		return Reply{}, err
	}
	owner, _, err := sd.Owner()
	if err != nil || !owner.IsWellKnown(windows.WinLocalSystemSid) {
		return Reply{}, errors.New("Untrusted pipe owner")
	}
	return exchange(c, q)
}

var impersonate = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

func clientID(c net.Conn) (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if ok, _, err := impersonate.Call(uintptr(handle(c))); ok == 0 {
		return "", err
	}
	var token windows.Token
	err := windows.OpenThreadToken(windows.CurrentThread(), windows.TOKEN_QUERY, true, &token)
	if windows.RevertToSelf() != nil {
		os.Exit(1)
	}
	if err != nil {
		return "", err
	}
	defer token.Close()
	u, err := token.GetTokenUser()
	if err != nil {
		return "", err
	}
	if u.User.Sid.IsWellKnown(windows.WinAnonymousSid) {
		return "", errors.New("Anonymous client")
	}
	return u.User.Sid.String(), nil
}
