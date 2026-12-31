package account

import "errors"

const resolverIP = "127.0.0.1"

var errDNSPolicy = errors.New("Short names unavailable: check macOS DNS settings")

// The dynamic store entry only lives while its owning session is open.
var setResolver func(bool) bool

func configureDNS(_ string, connect, change bool) error {
	if change && (setResolver == nil || !setResolver(connect)) {
		return errDNSPolicy
	}
	return nil
}
