package ipc

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestRejectMessages(t *testing.T) {
	for _, v := range []string{`{"Op":"status","SID":"someone"}`, `{"Path":"abc"}`, `{}{}`, `{`} {
		var b bytes.Buffer
		binary.Write(&b, binary.LittleEndian, uint32(len(v)))
		b.WriteString(v)
		if read(&b, new(Request)) == nil {
			t.Fatal("bad request accepted")
		}
	}
	if read(bytes.NewReader([]byte{255, 255, 255, 255}), new(Request)) == nil {
		t.Fatal("oversized frame")
	}
}

func TestTruncatedFrame(t *testing.T) {
	if err := read(bytes.NewReader([]byte{2, 0, 0, 0, '{'}), new(Request)); err == nil {
		t.Fatal("accepted truncated request")
	}
}
