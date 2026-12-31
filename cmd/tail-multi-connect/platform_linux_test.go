package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppImageStartup(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("APPIMAGE", "/home/demo/Tail 100%.AppImage")
	for _, a := range []string{"on", "query"} {
		if ok, err := startup(a); err != nil || !ok {
			t.Fatal(a, err)
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "autostart", "tail-multi-connect.desktop"))
	if err != nil || !strings.Contains(string(b), `Exec="/home/demo/Tail 100%%.AppImage"`) {
		t.Fatal(string(b), err)
	}
	t.Setenv("APPIMAGE", "/tmp/x\nExec=bad")
	if _, err := startup("on"); err == nil {
		t.Fatal("accepted newline")
	}
	if on, err := startup("off"); on || err != nil {
		t.Fatal(err)
	}
}
