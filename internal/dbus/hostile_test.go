package dbus

import (
	"io"
	"strings"
	"testing"
)

// nested puts a number into many variants.
func nested(levels int) Variant {
	v := Variant{"y", byte(1)}
	for range levels - 1 {
		v = Variant{"v", v}
	}
	return v
}

func TestValuesAreNestedAsFarAsTheSpecificationAllows(t *testing.T) {
	for levels, want := range map[int]bool{deepest: true, deepest + 1: false} {
		p, err := Pack(Message{Signature: "v", Body: []any{nested(levels)}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Values(); (err == nil) != want {
			t.Errorf("%d levels: %v", levels, err)
		}
	}
}

// Structures take no space of their own in a message, but they do in memory.
func TestSmallMessagesStaySmall(t *testing.T) {
	const levels = 31
	list := make([]byte, 8+1<<20)
	order.PutUint32(list, uint32(len(list)-8))
	p := Packet{Message: Message{Signature: Signature("a" + strings.Repeat("(", levels) + "t" + strings.Repeat(")", levels))}, Content: list}
	if _, err := p.Values(); err == nil {
		t.Error("a small message fills the memory")
	}
	icon, err := Pack(Message{Signature: "ay", Body: []any{List(make([]byte, 1<<19))}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := icon.Values(); err != nil {
		t.Errorf("a picture is too large: %v", err)
	}
}

// The bus checks messages in its own way, so one that only we refuse must not cut off all others.
func TestDamagedValuesDoNotEndTheConnection(t *testing.T) {
	path, sockets := fakeBus(t, nil)
	c, err := Connect(path, func(Message) (Answer, error) { return Answer{}, nil })
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.Serve() }()
	socket := <-sockets
	other := NewStream(socket)
	damaged := Packet{Message: Message{Kind: Call, Path: "/", Member: "Do", Serial: 7, Signature: "b"}, Content: []byte{2, 0, 0, 0}}
	for _, kind := range []Kind{Signal, Reply, Call} {
		damaged.Kind = kind
		if err := other.Send(damaged); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := readMessage(socket); err != nil || m.Kind != Failure || m.ReplyTo != 7 || !strings.HasSuffix(m.ErrorName, ".InvalidArgs") {
		t.Fatalf("got %+v, %v", m, err)
	}
	sendCall(t, socket, "Do")
	if m, err := readMessage(socket); err != nil || m.Kind != Reply {
		t.Errorf("got %+v, %v", m, err)
	}
}

func TestDamagedAnswersReachWhoeverWaits(t *testing.T) {
	path, sockets := fakeBus(t, nil)
	c, err := Connect(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.Serve() }()
	socket := <-sockets
	go func() {
		call, err := readMessage(socket)
		if err != nil && err != io.EOF {
			t.Error(err)
		}
		_ = NewStream(socket).Send(Packet{Message: Message{Kind: Reply, Serial: 1, ReplyTo: call.Serial, Signature: "b"}, Content: []byte{2, 0, 0, 0}})
	}()
	if _, err := c.Call(t.Context(), Message{Path: "/", Member: "Do"}); err == nil || !strings.Contains(err.Error(), "InvalidArgs") {
		t.Errorf("got %v", err)
	}
}
