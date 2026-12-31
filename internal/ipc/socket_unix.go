//go:build linux || darwin

package ipc

import (
	"errors"
	"net"
	"time"

	"github.com/tailscale/peercred"
)

func peerID(c net.Conn) (string, error) {
	creds, err := peercred.Get(c)
	if err != nil {
		return "", err
	}
	id, ok := creds.UserID()
	if !ok {
		return "", errors.New("Missing peer credentials")
	}
	return id, nil
}

func Call(q Request) (Reply, error) {
	c, err := net.DialTimeout("unix", Path, 2*time.Second)
	if err != nil {
		return Reply{}, err
	}
	defer c.Close()
	return authenticatedExchange(c, q)
}

func authenticatedExchange(c net.Conn, q Request) (Reply, error) {
	if id, err := peerID(c); err != nil || id != "0" {
		return Reply{}, errors.New("Untrusted service identity")
	}
	return exchange(c, q)
}

func clientID(c net.Conn) (string, error) {
	id, err := peerID(c)
	if id == "0" {
		return "", errors.New("Use an unprivileged client")
	}
	return id, err
}
