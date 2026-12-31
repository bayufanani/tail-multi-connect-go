package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/tailscale/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"tail-multi-connect-go/internal/ipc"
)

type service struct{}

func main() {
	for _, k := range []string{"TS_AUTHKEY", "TS_AUTH_KEY", "TS_CONTROL_URL", "TS_CLIENT_SECRET", "TS_CLIENT_ID", "TS_ID_TOKEN", "TS_AUDIENCE", "TSNET_FORCE_LOGIN"} {
		os.Unsetenv(k)
	}
	if svc.Run("TailMultiConnect", service{}) != nil {
		os.Exit(1)
	}
}

func (service) Execute(_ []string, requests <-chan svc.ChangeRequest, out chan<- svc.Status) (bool, uint32) {
	out <- svc.Status{State: svc.StartPending}
	dir, err := windows.KnownFolderPath(windows.FOLDERID_ProgramFiles, 0)
	if err != nil {
		return false, 1
	}
	root := filepath.Join(dir, "Tail Multi Connect", "Data")
	if info, err := os.Lstat(root); err != nil || !info.IsDir() {
		return false, 3
	}
	listener, err := winio.ListenPipe(ipc.Path, &winio.PipeConfig{SecurityDescriptor: ipc.ACL, InputBufferSize: 65536, OutputBufferSize: 65536})
	if err != nil {
		return false, 5
	}
	m := manager{root: root}
	if err := m.restore(); err != nil {
		listener.Close()
		return false, 1
	}
	done := make(chan struct{})
	failed := make(chan struct{})
	go func() {
		defer close(done)
		var workers sync.WaitGroup
		defer workers.Wait()
		slots := make(chan struct{}, 16)
		for {
			c, err := listener.Accept()
			if err != nil {
				close(failed)
				return
			}
			select {
			case slots <- struct{}{}:
				workers.Go(func() { defer func() { <-slots }(); ipc.Serve(c, m.dispatch) })
			default:
				c.Close()
			}
		}
	}()
	current := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPreShutdown}
	out <- current
	ctx, cancel := context.WithCancel(context.Background())
	go m.watchUpdates(ctx)
	var code uint32
loop:
	for {
		select {
		case r := <-requests:
			switch r.Cmd {
			case svc.Stop, svc.Shutdown, svc.PreShutdown:
				break loop
			case svc.Interrogate:
				out <- current
			}
		case <-failed:
			code = 1
			break loop
		}
	}
	cancel()
	pending := svc.Status{State: svc.StopPending, WaitHint: 30000}
	out <- pending
	listener.Close()
	stopped := make(chan struct{})
	go func() { <-done; m.close(); close(stopped) }()
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-stopped:
			return false, code
		case <-tick.C:
			pending.CheckPoint++
			out <- pending
		}
	}
}

func validUser(name string) bool {
	sid, err := windows.StringToSid(name)
	return err == nil && sid.String() == name
}
