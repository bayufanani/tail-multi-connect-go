//go:build linux || darwin

package main

import (
	"os"
	"path/filepath"
	"testing"

	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
)

func TestUnixProfiles(t *testing.T) {
	for _, s := range []string{"", "0", "01", "-1", "4294967295", "../1000"} {
		if validUser(s) {
			t.Fatal(s)
		}
	}
	m := manager{root: t.TempDir()}
	if err := os.Symlink(t.TempDir(), filepath.Join(m.root, "1000")); err != nil {
		t.Fatal(err)
	}
	if m.dispatch("1000", ipc.Request{Op: "open"}).Error == "" {
		t.Fatal("accepted symlink")
	}
	if m.dispatch("1001", ipc.Request{Op: "import", Legacy: &ipc.Legacy{}}).Error == "" {
		t.Fatal("accepted Windows import")
	}
	u := user{config: account.Config{Accounts: make([]account.Account, maxAccounts)}}
	if u.apply(ipc.Request{Op: "add", Name: "one more"}, new(ipc.Reply)) == nil {
		t.Fatal("account limit ignored")
	}
}
