//go:build linux || darwin

package ipc

import (
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

func TestUnixIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ipc")
	l, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	peer, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if id, err := peerID(peer); err != nil || id != strconv.Itoa(os.Getuid()) {
		t.Fatal(id, err)
	}
	if os.Getuid() == 0 {
		if _, err := clientID(peer); err == nil {
			t.Fatal("root client accepted")
		}
		return
	} else {
		if _, err := authenticatedExchange(c, Request{Op: "status"}); err == nil {
			t.Fatal("accepted non-root service")
		}
		peer.SetReadDeadline(time.Now().Add(30 * time.Millisecond))
		if n, _ := peer.Read(make([]byte, 1)); n != 0 {
			t.Fatal("sent data before authentication")
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); Serve(peer, func(id string, q Request) Reply { return Reply{Added: id} }) }()
	r, err := exchange(c, Request{Op: "status"})
	if err != nil || r.Added != strconv.Itoa(os.Getuid()) {
		t.Fatal(r, err)
	}
	<-done
}
