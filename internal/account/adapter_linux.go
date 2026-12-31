package account

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"tail-multi-connect-go/internal/profile"

	"github.com/tailscale/netlink"
	"github.com/tailscale/wireguard-go/tun"
	"golang.org/x/sys/unix"
)

type adapter struct {
	link   netlink.Link
	local  []netip.Addr
	routes map[netip.Addr]bool
}

func openAdapter(id string) (tun.Device, *adapter, func(), error) {
	if !profile.ValidID(id) {
		return nil, nil, nil, errors.New("invalid account ID")
	}
	// Let the kernel allocate a fresh interface, never attach to an existing TUN.
	dev, err := tun.CreateTUN("tmc%d", 1280)
	if err != nil {
		return nil, nil, nil, err
	}
	name, err := dev.Name()
	var link netlink.Link
	if err == nil {
		link, err = netlink.LinkByName(name)
	}
	if err == nil {
		err = netlink.LinkSetUp(link)
	}
	if err != nil {
		dev.Close()
		return nil, nil, nil, err
	}
	return dev, &adapter{link: link, routes: make(map[netip.Addr]bool)}, func() { dev.Close() }, nil
}

func hostNet(ip netip.Addr) *net.IPNet {
	n := ip.BitLen()
	return &net.IPNet{IP: ip.AsSlice(), Mask: net.CIDRMask(n, n)}
}

func occupied(table []netlink.Route, index int) map[netip.Addr]bool {
	busy := map[netip.Addr]bool{}
	for _, row := range table {
		if row.Dst == nil || row.LinkIndex == index {
			continue
		}
		ones, bits := row.Dst.Mask.Size()
		if ip, ok := netip.AddrFromSlice(row.Dst.IP); ok && ones == bits && bits != 0 {
			busy[ip.Unmap()] = true
		}
	}
	return busy
}

func (a *adapter) apply(local []netip.Addr, peers map[netip.Addr]bool) (map[netip.Addr]bool, error) {
	routeLock.Lock()
	defer routeLock.Unlock()
	idx := a.link.Attrs().Index
	// Include local addresses and policy routing tables used by other VPNs.
	table, err := netlink.RouteListFiltered(netlink.FAMILY_ALL, &netlink.Route{}, netlink.RT_FILTER_TABLE)
	if err != nil {
		return nil, err
	}
	busy := occupied(table, idx)
	next, err := plan(local, peers, busy)
	if err != nil {
		return nil, err
	}
	route := func(ip netip.Addr) *netlink.Route {
		return &netlink.Route{LinkIndex: idx, Dst: hostNet(ip), Scope: netlink.SCOPE_LINK, Table: unix.RT_TABLE_MAIN, Protocol: unix.RTPROT_STATIC}
	}
	for ip := range a.routes {
		if !peers[ip] || busy[ip] {
			if err := netlink.RouteDel(route(ip)); err != nil && !errors.Is(err, unix.ESRCH) {
				return nil, err
			}
			delete(a.routes, ip)
		}
	}
	for _, ip := range a.local {
		if !slices.Contains(next, ip) {
			if err := netlink.AddrDel(a.link, &netlink.Addr{IPNet: hostNet(ip)}); err != nil {
				return nil, err
			}
		}
	}
	for _, ip := range next {
		if !slices.Contains(a.local, ip) {
			addr := &netlink.Addr{IPNet: hostNet(ip)}
			if ip.Is6() {
				addr.Flags = unix.IFA_F_NODAD
			}
			if err := netlink.AddrAdd(a.link, addr); err != nil {
				return nil, err
			}
		}
	}
	a.local = next
	for ip := range peers {
		if !busy[ip] && !a.routes[ip] {
			if err := netlink.RouteAdd(route(ip)); err != nil {
				return nil, fmt.Errorf("route %s: %w", ip, err)
			}
			a.routes[ip] = true
		}
	}
	return busy, nil
}
func (a *adapter) dnsID(_ string) string { return a.link.Attrs().Name }
