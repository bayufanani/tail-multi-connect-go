package account

import (
	"fmt"
	"net/netip"
	"slices"
	"sync"
	"tailscale.com/net/tsaddr"
)

// Serialize the check and installation across this process's adapters.
var routeLock sync.Mutex

func host(ip netip.Addr) netip.Prefix { return netip.PrefixFrom(ip, ip.BitLen()) }

// Never let a control server direct arbitrary Internet or LAN traffic.
func allowed(ip netip.Addr) bool {
	return !ip.Is4In6() && ip.Zone() == "" && tsaddr.IsTailscaleIP(ip) && ip != tsaddr.TailscaleServiceIP() && ip != tsaddr.TailscaleServiceIPv6()
}

// Keep a family usable when only the other one overlaps another tailnet.
func plan(local []netip.Addr, peers, busy map[netip.Addr]bool) ([]netip.Addr, error) {
	var next []netip.Addr
	for _, ip := range local {
		if allowed(ip) && !busy[ip] {
			next = append(next, ip)
		}
	}
	if len(local) > 0 && len(next) == 0 {
		return nil, fmt.Errorf("All local addresses conflict or are outside Tailscale ranges")
	}
	for ip := range peers {
		if !allowed(ip) || slices.Contains(next, ip) || !slices.ContainsFunc(next, func(src netip.Addr) bool { return src.Is4() == ip.Is4() }) {
			busy[ip] = true
		}
	}
	return next, nil
}
