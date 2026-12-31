package account

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"slices"
	"syscall"
	"time"

	"tail-multi-connect-go/internal/profile"

	"github.com/tailscale/wireguard-go/tun"
	"golang.org/x/net/route"
)

type adapter struct {
	iface  *net.Interface
	local  []netip.Addr
	routes map[netip.Addr]bool
}

func openAdapter(id string) (tun.Device, *adapter, func(), error) {
	if !profile.ValidID(id) {
		return nil, nil, nil, errors.New("invalid account ID")
	}
	dev, err := tun.CreateTUN("utun", 1280)
	if err != nil {
		return nil, nil, nil, err
	}
	name, err := dev.Name()
	var iface *net.Interface
	if err == nil {
		iface, err = net.InterfaceByName(name)
	}
	if err == nil {
		err = networkCommand("/sbin/ifconfig", name, "up")
	}
	if err != nil {
		dev.Close()
		return nil, nil, nil, err
	}
	return dev, &adapter{iface: iface, routes: make(map[netip.Addr]bool)}, func() { dev.Close() }, nil
}

func (a *adapter) dnsID(_ string) string { return a.iface.Name }

func networkCommand(path string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, path, args...).Run(); err != nil {
		return fmt.Errorf("%s %v: %w", path, args, err)
	}
	return nil
}

func (a *adapter) address(ip netip.Addr, add bool) error {
	family := "inet"
	if ip.Is6() {
		family = "inet6"
	}
	args := []string{a.iface.Name, family, ip.String()}
	switch {
	case !add:
		args = append(args, "-alias")
	case ip.Is4():
		args = append(args, ip.String(), "netmask", "255.255.255.255", "alias")
	default:
		args = append(args, "prefixlen", "128", "alias")
	}
	return networkCommand("/sbin/ifconfig", args...)
}

func (a *adapter) hostRoute(op string, ip netip.Addr) error {
	family := "-inet"
	if ip.Is6() {
		family = "-inet6"
	}
	return networkCommand("/sbin/route", "-n", op, family, "-host", ip.String(), "-interface", a.iface.Name)
}

func darwinHosts(msgs []route.Message, index int, local []netip.Addr) (busy, ours map[netip.Addr]bool) {
	busy, ours = map[netip.Addr]bool{}, map[netip.Addr]bool{}
	for _, msg := range msgs {
		r, ok := msg.(*route.RouteMessage)
		if !ok || r.Flags&syscall.RTF_HOST == 0 || len(r.Addrs) <= syscall.RTAX_DST {
			continue
		}
		var ip netip.Addr
		switch v := r.Addrs[syscall.RTAX_DST].(type) {
		case *route.Inet4Addr:
			ip = netip.AddrFrom4(v.IP)
		case *route.Inet6Addr:
			ip = netip.AddrFrom16(v.IP)
		default:
			continue
		}
		if r.Index == index {
			ours[ip] = true
			continue
		}
		// Darwin also installs an own-address route on lo0.
		if r.Flags&syscall.RTF_LOCAL != 0 && slices.Contains(local, ip) {
			continue
		}
		busy[ip] = true
	}
	return
}

func (a *adapter) table() (map[netip.Addr]bool, map[netip.Addr]bool, error) {
	iface, err := net.InterfaceByIndex(a.iface.Index)
	if err != nil || iface.Name != a.iface.Name {
		return nil, nil, errors.New("Tunnel interface disappeared")
	}
	b, err := route.FetchRIB(syscall.AF_UNSPEC, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, nil, err
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, b)
	if err != nil {
		return nil, nil, err
	}
	busy, ours := darwinHosts(msgs, iface.Index, a.local)
	return busy, ours, nil
}

func (a *adapter) apply(local []netip.Addr, peers map[netip.Addr]bool) (map[netip.Addr]bool, error) {
	routeLock.Lock()
	defer routeLock.Unlock()
	busy, ours, err := a.table()
	if err != nil {
		return nil, err
	}
	next, err := plan(local, peers, busy)
	if err != nil {
		return nil, err
	}
	for ip := range a.routes {
		if !ours[ip] {
			delete(a.routes, ip)
			continue
		}
		if busy[ip] {
			// Closing our utun drops its routes without deleting a competing host route.
			return nil, fmt.Errorf("route conflict: %s", ip)
		}
		if !peers[ip] {
			if err := a.hostRoute("delete", ip); err != nil {
				return nil, err
			}
			delete(a.routes, ip)
		}
	}
	for _, ip := range a.local {
		if !slices.Contains(next, ip) {
			if err := a.address(ip, false); err != nil {
				return nil, err
			}
		}
	}
	for _, ip := range next {
		if !slices.Contains(a.local, ip) {
			if err := a.address(ip, true); err != nil {
				return nil, err
			}
		}
	}
	a.local = next
	changed := false
	for ip := range peers {
		if busy[ip] || a.routes[ip] {
			continue
		}
		if err := a.hostRoute("add", ip); err != nil {
			return nil, err
		}
		a.routes[ip] = true
		changed = true
	}
	// route(8) can report a collision without returning a failing exit code.
	if changed {
		_, installed, err := a.table()
		if err != nil {
			return nil, err
		}
		for ip := range a.routes {
			if !installed[ip] {
				delete(a.routes, ip)
				busy[ip] = true
			}
		}
	}
	return busy, nil
}
