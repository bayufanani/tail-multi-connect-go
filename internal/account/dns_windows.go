package account

import (
	"context"
	"encoding/hex"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/sys/windows"
	"tailscale.com/ipn/ipnstate"
)

type records map[string][]netip.Addr

var tailDomain = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.ts\.net$`)

func magicRecords(st *ipnstate.Status, routes map[netip.Addr]bool) (string, records) {
	t := st.CurrentTailnet
	if st.BackendState != "Running" || t == nil || !t.MagicDNSEnabled {
		return "", nil
	}
	domain := strings.ToLower(strings.TrimSuffix(t.MagicDNSSuffix, "."))
	if !tailDomain.MatchString(domain) {
		return "", nil
	}
	hosts := records{}
	for _, peer := range st.Peer {
		name := strings.ToLower(strings.TrimSuffix(peer.DNSName, "."))
		if !strings.HasSuffix(name, "."+domain) {
			continue
		}
		for _, ip := range peer.TailscaleIPs {
			if routes[ip] {
				hosts[name+"."] = append(hosts[name+"."], ip)
			}
		}
	}
	return domain, hosts
}

func (hosts records) answer(packet []byte) []byte {
	var q dnsmessage.Message
	if q.Unpack(packet) != nil || q.Response || q.OpCode != 0 || len(q.Questions) != 1 {
		return nil
	}
	question := q.Questions[0]
	if question.Class != dnsmessage.ClassINET {
		return nil
	}
	r := dnsmessage.Message{Header: dnsmessage.Header{ID: q.ID, Response: true, Authoritative: true, RecursionDesired: q.RecursionDesired}, Questions: q.Questions}
	ips := hosts[strings.ToLower(question.Name.String())]
	if len(ips) == 0 {
		r.RCode = dnsmessage.RCodeNameError
	}
	for _, ip := range ips {
		h := dnsmessage.ResourceHeader{Name: question.Name, Class: question.Class, TTL: 5}
		switch {
		case ip.Is4() && question.Type == dnsmessage.TypeA:
			r.Answers = append(r.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AResource{A: ip.As4()}})
		case ip.Is6() && question.Type == dnsmessage.TypeAAAA:
			r.Answers = append(r.Answers, dnsmessage.Resource{Header: h, Body: &dnsmessage.AAAAResource{AAAA: ip.As16()}})
		}
	}
	b, err := r.Pack()
	if err != nil {
		return nil
	}
	return b
}

type splitDNS struct {
	id, domain string
	conn       *net.UDPConn
	mu         sync.Mutex
	hosts      records
}

func (d *splitDNS) serve(conn *net.UDPConn) {
	var buf [4096]byte
	for {
		n, addr, err := conn.ReadFromUDPAddrPort(buf[:])
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		if !addr.Addr().IsLoopback() {
			continue
		}
		d.mu.Lock()
		hosts := d.hosts
		d.mu.Unlock()
		if reply := hosts.answer(buf[:n]); reply != nil {
			conn.WriteToUDPAddrPort(reply, addr)
		}
	}
}

func (d *splitDNS) update(domain string, hosts records) error {
	d.mu.Lock()
	d.hosts = hosts
	d.mu.Unlock()
	if domain == d.domain {
		return nil
	}
	if d.conn != nil {
		if err := d.rule("", ""); err != nil {
			return err
		}
		d.conn.Close()
		d.conn = nil
		d.domain = ""
	}
	if domain == "" {
		return nil
	}
	// Each account has its own loopback address, independent of the Tailscale service IP.
	raw, _ := hex.DecodeString(d.id)
	ip := net.IPv4(127, raw[0], raw[1], raw[2])
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: 53})
	if err != nil {
		return errors.New("Split DNS: local port 53 unavailable")
	}
	go d.serve(conn)
	if err = d.rule(domain, ip.String()); err != nil {
		conn.Close()
		return err
	}
	d.conn = conn
	d.domain = domain
	return nil
}

var policyLock sync.Mutex
var errDNSPolicy = errors.New("Split DNS: check Windows NRPT rules")

func (d *splitDNS) rule(domain, ip string) error {
	policyLock.Lock()
	defer policyLock.Unlock()
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return errors.Join(errDNSPolicy, err)
	}
	const script = `
 $ErrorActionPreference='Stop'
 $tag='TailMultiConnect:'+$env:TMC_ID
 $ns='.'+$env:TMC_DOMAIN
 $rules=Get-DnsClientNrptRule
 foreach ($r in $rules) {
   if ($r.Comment -eq $tag) { Remove-DnsClientNrptRule -Name $r.Name -Force }
   elseif ($env:TMC_DOMAIN -and $r.Namespace -contains $ns) { throw 'Conflict' }
 }
 if ($env:TMC_DOMAIN) {
   Add-DnsClientNrptRule -Namespace $ns -NameServers $env:TMC_IP -Comment $tag
 }
 `
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(sys, `WindowsPowerShell\v1.0\powershell.exe`), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "TMC_ID="+d.id, "TMC_DOMAIN="+domain, "TMC_IP="+ip)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if cmd.Run() != nil {
		return errDNSPolicy
	}
	return nil
}
