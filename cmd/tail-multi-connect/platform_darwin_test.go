package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoginAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, "Library", "LaunchAgents", "org.tailmulticonnect.desktop.plist")
	for _, tc := range []struct {
		op   string
		want bool
	}{{"query", false}, {"on", true}, {"query", true}, {"off", false}, {"off", false}} {
		if on, err := startup(tc.op); err != nil || on != tc.want {
			t.Fatal(tc, err)
		}
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
