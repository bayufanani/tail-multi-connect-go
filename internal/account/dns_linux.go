package account

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"time"
)

// systemd-resolved reserves 127.0.0.53 and 127.0.0.54.
const resolverIP = "127.0.0.55"

var errDNSPolicy = errors.New("Short names unavailable: check systemd-resolved")

func configureDNS(link string, connect, _ bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	run := func(args ...string) bool {
		return exec.CommandContext(ctx, "/usr/bin/resolvectl", args...).Run() == nil
	}
	if !connect {
		if !run("revert", link) {
			return errDNSPolicy
		}
		return nil
	}
	if !run("default-route", link, "no") || !run("domain", link, strings.TrimPrefix(suffix, ".")) || !run("dns", link, resolverIP) {
		run("revert", link)
		return errDNSPolicy
	}
	return nil
}
