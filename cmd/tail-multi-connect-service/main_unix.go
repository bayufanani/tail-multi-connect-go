//go:build linux || darwin

package main

import (
	"context"
	"errors"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"

	"tail-multi-connect-go/internal/ipc"
)

func validUser(name string) bool {
	n, err := strconv.ParseUint(name, 10, 32)
	return err == nil && n > 0 && n < 1<<32-1 && strconv.FormatUint(n, 10) == name
}

func privateDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode().Perm()&0022 == 0 && info.Sys().(*syscall.Stat_t).Uid == 0
}

func main() {
	clearCredentials()
	if os.Geteuid() != 0 || !privateDir(dataDir) || !privateDir(filepath.Dir(ipc.Path)) {
		os.Exit(1)
	}
	if err := serve(); err != nil {
		os.Exit(1)
	}
}

func serve() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if info, err := os.Lstat(ipc.Path); err == nil {
		if info.Mode()&os.ModeSocket == 0 {
			return errors.New("Invalid socket path")
		}
		if err := os.Remove(ipc.Path); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", ipc.Path)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := os.Chmod(ipc.Path, 0660); err != nil {
		return err
	}
	m := manager{root: dataDir}
	defer m.close()
	if err := m.restore(); err != nil {
		return err
	}
	go m.watchUpdates(ctx)
	go func() { <-ctx.Done(); l.Close() }()
	err = m.accept(l)
	if ctx.Err() != nil {
		return nil
	}
	return err
}
func (m *manager) prepare(root string, q *ipc.Request) (ipc.Reply, bool) {
	info, err := os.Lstat(root)
	if q.Legacy != nil || q.Op == "import" || (err == nil && !info.IsDir()) || (err != nil && !errors.Is(err, os.ErrNotExist)) {
		return ipc.Reply{Error: invalid.Error()}, false
	}
	return ipc.Reply{}, true
}
