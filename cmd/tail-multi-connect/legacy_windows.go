package main

import (
	"errors"
	"os"
	"path/filepath"
	"tail-multi-connect-go/internal/account"
	"tail-multi-connect-go/internal/ipc"
)

const unavailable = "Service unavailable. Run install.ps1 or start TailMultiConnect."

// Read legacy files only as the interactive user. The service never opens AppData.
func legacy() (*ipc.Legacy, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	root = filepath.Join(root, "TailMultiConnect")
	cfg, err := account.Load(root)
	if err != nil {
		return nil, err
	}
	l := &ipc.Legacy{Config: cfg, State: map[string][]byte{}}
	total := 0
	for _, a := range cfg.Accounts {
		b, err := os.ReadFile(filepath.Join(a.Dir(root), "tailscaled.state"))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		total += len(b)
		if total > ipc.MaxSize*3/4 {
			return nil, errors.New("legacy data too large")
		}
		l.State[a.ID] = b
	}
	return l, nil
}
