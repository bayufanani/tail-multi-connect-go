package account

import (
	"fmt"
	"net/netip"
	"slices"

	"golang.org/x/sys/windows"
	"golang.zx2c4.com/wireguard/windows/tunnel/winipcfg"
)

type adapter struct {
	id     winipcfg.LUID
	local  []netip.Addr
	routes map[netip.Addr]bool
}

func gateway(ip netip.Addr) netip.Addr {
	if ip.Is4() {
		return netip.IPv4Unspecified()
	}
	return netip.IPv6Unspecified()
}

func (a *adapter) apply(local []netip.Addr, peers map[netip.Addr]bool) (map[netip.Addr]bool, error) {
	routeLock.Lock()
	defer routeLock.Unlock()
	table, err := winipcfg.GetIPForwardTable2(windows.AF_UNSPEC)
	if err != nil {
		return nil, err
	}
	busy := map[netip.Addr]bool{}
	for _, row := range table {
		p := row.DestinationPrefix.Prefix()
		if row.InterfaceLUID != a.id && p.IsSingleIP() {
			busy[p.Addr()] = true
		}
	}
	next, err := plan(local, peers, busy)
	if err != nil {
		return nil, err
	}
	for ip := range a.routes {
		if !peers[ip] || busy[ip] {
			if err := a.id.DeleteRoute(host(ip), gateway(ip)); err != nil {
				return nil, err
			}
			delete(a.routes, ip)
		}
	}
	if !slices.Equal(a.local, next) {
		var addresses []netip.Prefix
		for _, ip := range next {
			addresses = append(addresses, host(ip))
		}
		if err := a.id.SetIPAddresses(addresses); err != nil {
			return nil, err
		}
		a.local = next
		for _, ip := range next {
			family := winipcfg.AddressFamily(windows.AF_INET)
			if ip.Is6() {
				family = windows.AF_INET6
			}
			row, err := a.id.IPInterface(family)
			if err != nil {
				return nil, err
			}
			row.NLMTU = 1280
			row.DadTransmits = 0
			if err = row.Set(); err != nil {
				return nil, err
			}
		}
	}
	for ip := range peers {
		if busy[ip] {
			continue
		}
		if !a.routes[ip] {
			if err := a.id.AddRoute(host(ip), gateway(ip), 5); err != nil {
				return nil, fmt.Errorf("route %s: %w", ip, err)
			}
			a.routes[ip] = true
		}
	}
	return busy, nil
}
