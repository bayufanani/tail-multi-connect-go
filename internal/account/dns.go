package account

import (
	"errors"
	"golang.org/x/net/dns/dnsmessage"
	"net"
	"net/netip"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"tail-multi-connect-go/internal/profile"
)

type records map[string][]netip.Addr

const suffix = ".tmc.internal"

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

type shortDNS struct {
	revision atomic.Uint64
	mu       sync.Mutex
	sessions map[string]records
	hosts    atomic.Pointer[records]
	conn     *net.UDPConn
}

var names = shortDNS{sessions: make(map[string]records)}

func validName(name string) bool {
	return label.MatchString(name) && name != "localhost" && name != "wpad" && name != "isatap"
}

func peerRecords(devices []profile.Device, routes map[netip.Addr]bool, domain string) records {
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	hosts := records{}
	for _, d := range devices {
		if d.Self {
			continue
		}
		name := strings.ToLower(d.Name)
		alias := ""
		if domain != "" {
			if short, ok := strings.CutSuffix(strings.ToLower(d.DNS), "."+domain); ok {
				alias = short
			}
		}
		ips := []netip.Addr{}
		for _, s := range []string{d.IPv4, d.IPv6} {
			if ip, err := netip.ParseAddr(s); err == nil && routes[ip] {
				ips = append(ips, ip)
			}
		}
		if validName(name) {
			hosts.add(name+suffix+".", ips)
		}
		if alias != name && validName(alias) {
			hosts.add(alias+suffix+".", ips)
		}
	}
	return hosts
}

// A nil slice marks a duplicate, even if one peer has no usable routes.
func (hosts records) add(name string, ips []netip.Addr) {
	if _, exists := hosts[name]; exists {
		ips = nil
	}
	hosts[name] = ips
}

func (d *shortDNS) publish() {
	all := records{}
	for _, session := range d.sessions {
		for name, ips := range session {
			all.add(name, ips)
		}
	}
	d.hosts.Store(&all)
	d.revision.Add(1)
}

// DNSRevision tracks name conflicts across all users.
func DNSRevision() uint64 { return names.revision.Load() }

func NameConflict(dev profile.Device) bool {
	hosts := names.hosts.Load()
	if dev.Self || hosts == nil {
		return false
	}
	duplicate := func(name string) bool {
		ips, ok := (*hosts)[strings.ToLower(name)+suffix+"."]
		return ok && ips == nil
	}
	alias, _, _ := strings.Cut(dev.DNS, ".")
	return duplicate(dev.Name) || duplicate(alias)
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
		h := dnsmessage.ResourceHeader{Name: question.Name, Class: question.Class, TTL: 1}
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

func (d *shortDNS) serve(conn *net.UDPConn) {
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
		hosts := *d.hosts.Load()
		if reply := hosts.answer(buf[:n]); reply != nil {
			conn.WriteToUDPAddrPort(reply, addr)
		}
	}
}

func (d *shortDNS) update(id string, hosts records) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, active := d.sessions[id]
	if hosts == nil {
		if !active {
			return nil
		}
		delete(d.sessions, id)
		d.publish()
		last := len(d.sessions) == 0
		if last {
			defer d.conn.Close()
			d.conn = nil
		}
		return configureDNS(id, false, last)
	}
	if !active {
		first := d.conn == nil
		if first {
			conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.ParseIP(resolverIP), Port: 53})
			if err != nil {
				return errors.New("Short names: UDP port 53 unavailable")
			}
			d.conn = conn
			d.publish()
			go d.serve(conn)
		}
		if err := configureDNS(id, true, first); err != nil {
			if first {
				d.conn.Close()
				d.conn = nil
			}
			return err
		}
	}
	d.sessions[id] = hosts
	d.publish()
	return nil
}
