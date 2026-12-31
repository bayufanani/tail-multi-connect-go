package ipc

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"runtime"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"tail-multi-connect-go/internal/account"
)

const Path = `\\.\pipe\TailMultiConnect.v1`

// FILE_GENERIC_READ | FILE_WRITE_DATA excludes FILE_CREATE_PIPE_INSTANCE.
const access = 0x12008b
const ACL = "O:SYD:P(A;;GA;;;SY)(A;;0x12008b;;;IU)"
const MaxSize = 16 << 20

type Request struct {
	Op, ID, Name, Server, Key, Theme string
	Legacy                           *Legacy `json:",omitempty"`
}
type Legacy struct {
	Config account.Config
	State  map[string][]byte
}
type Reply struct {
	Config       account.Config
	Status       map[string]account.Status
	Added, Error string
	NeedImport   bool
	Update       string `json:",omitempty"`
}

func write(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > MaxSize {
		return errors.New("Message too large")
	}
	if err = binary.Write(w, binary.LittleEndian, uint32(len(b))); err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func read(r io.Reader, v any) error {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return err
	}
	if n == 0 || n > MaxSize {
		return errors.New("Invalid message size")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.InputOffset() != int64(n) {
		return errors.New("Trailing data")
	}
	return nil
}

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

func exchange(c net.Conn, q Request) (Reply, error) {
	var r Reply
	c.SetDeadline(time.Now().Add(2 * time.Minute))
	if err := write(c, q); err != nil {
		return r, err
	}
	err := read(c, &r)
	if err == nil {
		c.Write([]byte{1})
	}
	return r, err
}

var impersonate = windows.NewLazySystemDLL("advapi32.dll").NewProc("ImpersonateNamedPipeClient")

func clientSID(c net.Conn) (string, error) {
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

// One authenticated operation per connection. Never take a SID from the wire.
func Serve(c net.Conn, dispatch func(string, Request) Reply) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	var q Request
	if read(c, &q) != nil {
		return
	}
	sid, err := clientSID(c)
	if err != nil || sid == "" {
		return
	}
	r := dispatch(sid, q)
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if write(c, r) == nil {
		// Closing a Windows pipe discards unread bytes. Wait for the reader.
		var ack [1]byte
		c.Read(ack[:])
	}
}
