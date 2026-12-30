package dbus

import (
	"bytes"
	"io"
	"syscall"
	"testing"

	"github.com/jmeekerdev/calypso/internal/testsockets"
)

// samples are messages of all kinds, with all types.
func samples(f *testing.F) (all [][]byte) {
	f.Helper()
	for _, m := range []Message{
		{Kind: Call, Path: "/", Interface: "x.Y", Member: "Do", Destination: "x.Z", Serial: 1, options: 4},
		{Kind: Reply, ReplyTo: 1, Serial: 2, Sender: ":1.5", Signature: "ybnqiuxtdsog", Body: []any{
			byte(1), true, int16(-2), uint16(3), int32(-4), uint32(5), int64(-6), uint64(7), 1.5, "text", ObjectPath("/o"), Signature("a{sv}")}},
		{Kind: Failure, ErrorName: "x.No", ReplyTo: 1, Serial: 3, Signature: "s", Body: []any{"never"}},
		{Kind: Signal, Path: "/a", Interface: "x.Y", Member: "New", Serial: 4, Quiet: true, Signature: "a{sv}a(sa(us))v", Body: []any{
			[]any{Entry{"one", nested(3)}}, []any{Struct{"x", []any{Struct{uint32(1), "y"}}}}, Variant{"ay", List([]byte("z"))}}},
	} {
		data, err := m.encode()
		if err != nil {
			f.Fatal(err)
		}
		all = append(all, data)
	}
	return all
}

// FuzzMessage checks that whatever is accepted means the same after it was passed on.
func FuzzMessage(f *testing.F) {
	for _, sample := range samples(f) {
		f.Add(sample)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := readMessage(bytes.NewReader(data))
		if err != nil {
			return
		}
		first, err := m.encode()
		if err != nil {
			t.Fatalf("%+v cannot be passed on: %v", m, err)
		}
		again, err := readMessage(bytes.NewReader(first))
		if err != nil {
			t.Fatalf("%+v is damaged when it is passed on: %v", m, err)
		}
		if second, err := again.encode(); err != nil || !bytes.Equal(first, second) {
			t.Errorf("%+v became %+v, %v", m, again, err)
		}
	})
}

// FuzzStream plays an application from its first byte on.
func FuzzStream(f *testing.F) {
	for _, sample := range samples(f) {
		f.Add(append([]byte("\x00AUTH EXTERNAL 31\r\nNEGOTIATE_UNIX_FD\r\nBEGIN\r\n"), sample...))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		a, b := testsockets.Pair(t, syscall.SOCK_STREAM)
		go func() {
			_, _ = a.Write(data)
			_ = a.CloseWrite()
		}()
		go func() { _, _ = io.Copy(io.Discard, a) }()
		s := NewStream(b)
		err := s.Admit("12ab")
		for err == nil {
			var p Packet
			if p, err = s.Receive(); err == nil {
				_, _ = p.Values()
			}
		}
		s.Release()
		_, _ = a.Close(), b.Close()
	})
}
