package account

import (
	"context"
	"errors"

	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"tailscale.com/ipn"
	"tailscale.com/ipn/ipnstate"
	"tailscale.com/tsnet"
)

type Device struct {
	Name, DNS, IPv4, IPv6, OS         string
	Online, Conflict, Duplicate, Self bool
}

type Status struct {
	Active                      bool
	State, Message, Login, User string
	Devices                     []Device
}

type Session struct {
	mu     sync.Mutex
	status Status
	cancel context.CancelFunc
	Done   chan struct{}
}

func (s *Session) Status() Status { s.mu.Lock(); defer s.mu.Unlock(); return s.status }
func (s *Session) Stop()          { s.cancel() }
func (s *Session) Finished() bool {
	select {
	case <-s.Done:
		return true
	default:
		return false
	}
}

func (a Account) Connect(root, key string, refresh func()) *Session {
	return StartSession(key, refresh, func(ctx context.Context, update func(Status)) error { return a.run(ctx, root, key, update) })
}

func StartSession(key string, refresh func(), run func(context.Context, func(Status)) error) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Session{cancel: cancel, Done: make(chan struct{}), status: Status{State: "Connecting"}}
	update := func(st Status) { s.mu.Lock(); s.status = st; s.mu.Unlock(); refresh() }
	go func() {
		err := run(ctx, update)
		st := Status{State: "Disconnected"}
		if err != nil && (ctx.Err() == nil || errors.Is(err, errDNSPolicy)) {
			st = Status{State: "Error", Message: err.Error()}
			if key != "" {
				st.Message = strings.ReplaceAll(st.Message, key, "[redacted]")
			}
		}
		cancel()
		update(st)
		close(s.Done)
		refresh()
	}()
	return s
}

func (a Account) run(ctx context.Context, root, key string, update func(Status)) (runErr error) {
	if !validID.MatchString(a.ID) {
		return errors.New("invalid account ID")
	}
	if err := os.MkdirAll(a.Dir(root), 0700); err != nil {
		return err
	}
	dev, nic, cleanup, err := openAdapter(a.ID)
	if err != nil {
		return err
	}
	defer cleanup()
	name, _ := os.Hostname()
	srv := &tsnet.Server{Dir: a.Dir(root), Hostname: name + "-tmc-" + a.ID[:5], ControlURL: a.ControlURL, AuthKey: key, Tun: dev, Logf: func(string, ...any) {}, UserLogf: func(string, ...any) {}}
	if err := srv.Start(); err != nil {
		return err
	}
	defer srv.Close()
	lc, err := srv.LocalClient()
	if err != nil {
		return err
	}
	watcher, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState|ipn.NotifyPeerChanges)
	if err != nil {
		return err
	}
	defer watcher.Close()
	changed := make(chan struct{}, 1)
	failed := make(chan error, 1)
	go func() {
		for {
			n, err := watcher.Next()
			if err != nil {
				failed <- err
				return
			}
			if n.ErrMessage != nil && *n.ErrMessage != "" {
				failed <- errors.New(*n.ErrMessage)
				return
			}
			select {
			case changed <- struct{}{}:
			default:
			}
		}
	}()
	defer func() {
		if err := names.update(nic.dnsID(a.ID), nil); err != nil {
			runErr = errors.Join(runErr, err)
		}
	}()
	// Recheck external route changes and addresses released by another account.
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err := <-failed:
			return err
		case <-changed:
		case <-tick.C:
		}
		st, err := lc.Status(ctx)
		if err != nil {
			return err
		}
		status, err := nic.sync(st)
		if err != nil {
			return err
		}
		var hosts records
		if status.State == "Connected" {
			domain := ""
			if st.CurrentTailnet != nil {
				domain = st.CurrentTailnet.MagicDNSSuffix
			}
			hosts = peerRecords(status.Devices, nic.routes, domain)
		}
		if err := names.update(nic.dnsID(a.ID), hosts); err != nil {
			status.Message = strings.TrimSpace(status.Message + " " + err.Error())
		}
		update(status)
	}
}

func (a *adapter) sync(st *ipnstate.Status) (Status, error) {
	out := Status{State: st.BackendState}
	if st.BackendState != "Running" {
		if len(a.local) > 0 {
			if _, err := a.apply(nil, nil); err != nil {
				return out, err
			}
		}
		if u, err := url.Parse(st.AuthURL); err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil {
			out.Login = st.AuthURL
		}
		if len(st.Health) > 0 {
			out.Message = st.Health[0]
		}
		return out, nil
	}
	if st.Self != nil {
		out.User = st.User[st.Self.UserID].LoginName
	}
	ips := make(map[netip.Addr]bool)
	for _, p := range st.Peer {
		for _, ip := range p.TailscaleIPs {
			ips[ip] = true
		}
	}
	blocked, err := a.apply(st.TailscaleIPs, ips)
	if err != nil {
		return out, err
	}
	out.State = "Connected"
	if len(a.local) != len(st.TailscaleIPs) {
		out.Message = "Local address conflict or unsupported range"
	}
	out.Devices = devices(st, blocked)
	return out, nil
}

func devices(st *ipnstate.Status, blocked map[netip.Addr]bool) []Device {
	result := make([]Device, 0, len(st.Peer)+1)
	add := func(p *ipnstate.PeerStatus) {
		d := Device{Name: p.HostName, DNS: strings.TrimSuffix(p.DNSName, "."), OS: p.OS, Online: p.Online, Self: p == st.Self}
		if d.Name == "" {
			d.Name = d.DNS
		}
		for _, ip := range p.TailscaleIPs {
			if ip.Is4() {
				d.IPv4 = ip.String()
			} else if ip.Is6() {
				d.IPv6 = ip.String()
			}
			d.Conflict = d.Conflict || (!d.Self && blocked[ip])
		}
		result = append(result, d)
	}
	if st.Self != nil {
		add(st.Self)
	}
	for _, p := range st.Peer {
		add(p)
	}
	slices.SortFunc(result, func(a, b Device) int {
		if a.Online != b.Online {
			if a.Online {
				return -1
			}
			return 1
		}
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return result
}
