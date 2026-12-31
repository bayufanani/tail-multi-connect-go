package ipc

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"tail-multi-connect-go/internal/account"
	"time"
)

const MaxSize = 16 << 20

// Status requests use ID to opt into conditional replies with older strict JSON decoders.
const StatusPrefix = "status:"

type Request struct {
	Op, ID, Name, Server, Key, Theme string
	Legacy                           *Legacy `json:",omitempty"`
}
type Legacy struct {
	Config account.Config
	State  map[string][]byte
}
type Reply struct {
	Revision     string `json:",omitempty"`
	Config       account.Config
	Status       map[string]account.Status
	Added, Error string
	NeedImport   bool
	Update       string `json:",omitempty"`
}

func write(w io.Writer, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > MaxSize {
		return errors.New("Message too large")
	}
	if err = binary.Write(w, binary.LittleEndian, uint32(len(b))); err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}

func read(r io.Reader, v any) error {
	var n uint32
	if err := binary.Read(r, binary.LittleEndian, &n); err != nil {
		return err
	}
	if n == 0 || n > MaxSize {
		return errors.New("Invalid message size")
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.InputOffset() != int64(n) {
		return errors.New("Trailing data")
	}
	return nil
}

func exchange(c net.Conn, q Request) (Reply, error) {
	var r Reply
	c.SetDeadline(time.Now().Add(2 * time.Minute))
	if err := write(c, q); err != nil {
		return r, err
	}
	err := read(c, &r)
	if err == nil {
		c.Write([]byte{1})
	}
	return r, err
}

// One authenticated operation per connection. Never take an identity from the wire.
func Serve(c net.Conn, dispatch func(string, Request) Reply) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	var q Request
	if read(c, &q) != nil {
		return
	}
	sid, err := clientID(c)
	if err != nil || sid == "" {
		return
	}
	r := dispatch(sid, q)
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if write(c, r) == nil {
		// Closing a Windows pipe discards unread bytes. Wait for the reader.
		var ack [1]byte
		c.Read(ack[:])
	}
}
