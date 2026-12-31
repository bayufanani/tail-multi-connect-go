package ipc

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"os"
	"testing"
	"time"
)

func TestPipeIdentity(t *testing.T) {
	path := fmt.Sprintf(`\\.\pipe\TailMultiConnect.Test.%d`, os.Getpid())
	l, err := winio.ListenPipe(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := l.Accept()
		if err != nil {
			return
		}
		Serve(c, func(sid string, q Request) Reply { return Reply{Added: sid, Error: q.Op} })
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c, err := winio.DialPipeAccessImpLevel(ctx, path, access, winio.PipeImpLevelIdentification)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := windows.SecurityDescriptorFromString(ACL); err != nil {
		t.Fatal(err)
	}
	sd, err := windows.GetSecurityInfo(handle(c), windows.SE_KERNEL_OBJECT, windows.OWNER_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if owner, _, err := sd.Owner(); err != nil || owner == nil {
		t.Fatal("pipe owner unavailable", err)
	}
	r, err := exchange(c, Request{Op: "status"})
	if err != nil || r.Added != user.User.Sid.String() || r.Error != "status" {
		t.Fatal("client identity mismatch", err)
	}
	<-done
	if access&windows.FILE_APPEND_DATA != 0 {
		t.Fatal("client may create pipe instances")
	}
}

func TestRejectMessages(t *testing.T) {
	for _, v := range []string{`{"Op":"status","SID":"someone"}`, `{"Path":"abc"}`, `{}{}`, `{`} {
		var b bytes.Buffer
		binary.Write(&b, binary.LittleEndian, uint32(len(v)))
		b.WriteString(v)
		if read(&b, new(Request)) == nil {
			t.Fatal("bad request accepted")
		}
	}
	if read(bytes.NewReader([]byte{255, 255, 255, 255}), new(Request)) == nil {
		t.Fatal("oversized frame")
	}
}
