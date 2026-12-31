package profile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPersistDisconnected(t *testing.T) {
	root := t.TempDir()
	a, err := New(" Office ", "https://headscale.example.org/")
	if err != nil {
		t.Fatal(err)
	}
	if a.Name != "Office" || a.ControlURL != "https://headscale.example.org" {
		t.Fatal(a)
	}
	c := Config{Theme: "dark", Accounts: []Account{a}}
	if err = c.Save(root); err != nil {
		t.Fatal(err)
	}
	c.Accounts[0].Enabled = false
	if err = c.Save(root); err != nil {
		t.Fatal(err)
	}
	got, err := Load(root)
	if err != nil || got.Theme != "dark" || got.Accounts[0] != c.Accounts[0] {
		t.Fatal(got, err)
	}
}
func TestRejectUnsafeConfig(t *testing.T) {
	for _, s := range []string{"file:///windows", "http://example.org", "https://a:b@example.org", "https://"} {
		if _, err := New("Office", s); err == nil {
			t.Error(s)
		}
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "config.json"), []byte(`{"accounts":[{"id":"../","name":"x"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(root); err == nil {
		t.Fatal("unsafe account path")
	}
}
