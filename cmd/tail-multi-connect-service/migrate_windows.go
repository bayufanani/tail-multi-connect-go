package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"tail-multi-connect-go/internal/ipc"
	"tail-multi-connect-go/internal/profile"
	"tailscale.com/ipn"
)

// Import once into a private staging directory. Never open a client-provided path
// or let an old ID choose a privileged adapter GUID.
func (m *manager) migrate(root string, l *ipc.Legacy) error {
	if len(l.Config.Accounts) > maxAccounts {
		return invalid
	}
	tmp, err := os.MkdirTemp(m.root, "import-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	cfg := profile.Config{Theme: l.Config.Theme}
	if cfg.Theme != "dark" && cfg.Theme != "light" {
		cfg.Theme = "system"
	}
	seen := map[string]bool{}
	for _, old := range l.Config.Accounts {
		if old.Validate() != nil || seen[old.ID] || len(old.ControlURL) > 2048 {
			return invalid
		}
		seen[old.ID] = true
		a, err := profile.New(old.Name, old.ControlURL)
		if err != nil {
			return err
		}
		a.Enabled = old.Enabled
		cfg.Accounts = append(cfg.Accounts, a)
		if b, ok := l.State[old.ID]; ok {
			data, err := identity(b, a.ControlURL)
			if err != nil {
				return err
			}
			if err = os.MkdirAll(a.Dir(tmp), 0700); err != nil {
				return err
			}
			if err = os.WriteFile(filepath.Join(a.Dir(tmp), "tailscaled.state"), data, 0600); err != nil {
				return err
			}
		}
	}
	if err = cfg.Save(tmp); err != nil {
		return err
	}
	return os.Rename(tmp, root)
}

// Retain login identity only. In particular, never import Serve file mappings,
// network preferences or arbitrary keys from a user-writable tsnet store.
func identity(data []byte, server string) ([]byte, error) {
	var src map[ipn.StateKey][]byte
	if json.Unmarshal(data, &src) != nil || src == nil {
		return nil, invalid
	}
	dst := map[ipn.StateKey][]byte{}
	for _, k := range []ipn.StateKey{ipn.MachineKeyStateKey, ipn.MachineKeySetStateKey} {
		if b := src[k]; len(b) > 0 {
			dst[k] = b
		}
	}
	var profiles map[ipn.ProfileID]ipn.LoginProfile
	if b := src[ipn.KnownProfilesStateKey]; len(b) > 0 {
		if json.Unmarshal(b, &profiles) != nil {
			return nil, invalid
		}
		for id, p := range profiles {
			if _, err := hex.DecodeString(string(id)); err != nil || len(id) != 4 || p.ID != id || string(p.Key) != "profile-"+string(id) {
				return nil, invalid
			}
			var old ipn.Prefs
			if json.Unmarshal(src[p.Key], &old) != nil {
				return nil, invalid
			}
			if old.ControlURL != "" && strings.TrimRight(old.ControlURL, "/") != server && !(server == "" && ipn.IsLoginServerSynonym(old.ControlURL)) {
				return nil, invalid
			}
			p.ControlURL = server
			profiles[id] = p
			prefs := ipn.NewPrefs()
			prefs.ControlURL = server
			prefs.Persist = old.Persist
			prefs.LoggedOut = old.LoggedOut
			prefs.WantRunning = old.WantRunning
			dst[p.Key] = prefs.ToBytes()
		}
		b, err := json.Marshal(profiles)
		if err != nil {
			return nil, err
		}
		dst[ipn.KnownProfilesStateKey] = b
		for _, k := range []ipn.StateKey{ipn.CurrentProfileStateKey, ipn.ServerModeStartKey} {
			if b := src[k]; len(dst[ipn.StateKey(b)]) > 0 && strings.HasPrefix(string(b), "profile-") {
				dst[k] = b
			}
		}
	}
	return json.Marshal(dst)
}

func (m *manager) prepare(root string, q *ipc.Request) (ipc.Reply, bool) {
	var r ipc.Reply
	if _, err := os.Stat(root); errors.Is(err, os.ErrNotExist) {
		if q.Op == "disconnectAll" {
			return r, false
		}
		if q.Op == "open" || q.Op == "status" {
			return ipc.Reply{NeedImport: true}, false
		}
		if q.Op != "import" || q.Legacy == nil {
			return ipc.Reply{Error: invalid.Error()}, false
		}
		if err := m.migrate(root, q.Legacy); err != nil {
			return ipc.Reply{Error: "Migration failed. Check the old account data and service storage."}, false
		}
		*q = ipc.Request{Op: "open"}
	}
	return r, true
}
