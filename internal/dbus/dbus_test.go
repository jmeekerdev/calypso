package dbus

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValuesSurviveTheTrip(t *testing.T) {
	m := Message{
		Kind: Call, Path: "/a/b", Interface: "x.Y", Member: "Do", Destination: "x.Z", Sender: ":1.5", Serial: 7, files: 1,
		Signature: "ybnqiuxtdsoghva{sv}a(si)aas",
		Body: []any{
			byte(1), true, int16(-2), uint16(3), int32(-4), uint32(5), int64(-6), uint64(7), 1.5, "text", ObjectPath("/o"), Signature("a{sv}"), File(0),
			Variant{"(bv)", Struct{false, Variant{"y", byte(9)}}},
			[]any{Entry{"one", Variant{"u", uint32(1)}}, Entry{"two", Variant{"as", []any{"x"}}}},
			[]any{Struct{"s", int32(1)}, Struct{"longer", int32(2)}}, []any{[]any{}, []any{"a", "b"}},
		},
	}
	data, err := m.encode()
	if err != nil {
		t.Fatal(err)
	}
	got, err := readMessage(bytes.NewReader(data))
	if err != nil || !reflect.DeepEqual(got, m) {
		t.Errorf("got %+v, %v\nwant %+v", got, err, m)
	}
}

// The bytes follow from the specification, so that a mistake cannot hide in both directions.
func TestEncodingMatchesTheSpecification(t *testing.T) {
	var e encoder
	if err := e.encodeAll("yas(yt)", []any{byte(1), []any{"ab"}, Struct{byte(2), uint64(3)}}); err != nil {
		t.Fatal(err)
	}
	want := "01000000" + "07000000" + "02000000" + "616200" + "00" + "0200000000000000" + "0300000000000000"
	if got := hex.EncodeToString(e.data); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	var empty encoder
	if err := empty.encodeAll("a{sv}", []any{[]any{}}); err != nil || hex.EncodeToString(empty.data) != "0000000000000000" {
		t.Errorf("an empty dictionary is %x, %v", empty.data, err)
	}
}

func TestDamagedMessagesAreRefused(t *testing.T) {
	good, err := Message{Kind: Signal, Path: "/a", Interface: "x.Y", Member: "Z", Serial: 1, Signature: "as", Body: []any{[]any{"text"}}}.encode()
	if err != nil {
		t.Fatal(err)
	}
	for i := range good {
		for _, b := range []byte{0, 0x7f, 0xff} {
			bad := bytes.Clone(good)
			bad[i] = b
			_, _ = readMessage(bytes.NewReader(bad)) // Must not crash.
		}
		if _, err := readMessage(bytes.NewReader(good[:i])); err == nil {
			t.Errorf("accepted only %d bytes", i)
		}
	}
	for _, signature := range []string{"a", "(", "()", "{sv}", "a{vs}", "a{s}", "a{sss}", "z", ")", strings.Repeat("a", 100) + "s"} {
		if _, _, err := next(signature); err == nil {
			t.Errorf("accepted the signature %.10q", signature)
		}
	}
	for _, m := range []Message{{Signature: "s", Body: []any{1}}, {Signature: "u"}, {Body: []any{"x"}}, {Signature: "as", Body: []any{[]any{uint32(1)}}}} {
		if _, err := m.encode(); err == nil {
			t.Errorf("encoded %+v", m)
		}
	}
}

// fakeBus accepts one member and answers each of its calls. What it sends itself comes from the channel.
func fakeBus(t *testing.T, answer func(Message) Message) (path string, socket chan *net.UnixConn) {
	t.Helper()
	path, socket = filepath.Join(t.TempDir(), "bus"), make(chan *net.UnixConn, 1)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		connection, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		for _, reply := range []string{"OK 1234\r\n", "AGREE_UNIX_FD\r\n", ""} {
			line := make([]byte, 0, 100)
			for b := make([]byte, 1); !bytes.HasSuffix(line, []byte("\r\n")); line = append(line, b[0]) {
				if _, err := io.ReadFull(connection, b); err != nil {
					return
				}
			}
			_, _ = io.WriteString(connection, reply)
		}
		socket <- connection
		for answer != nil {
			m, err := readMessage(connection)
			if err != nil {
				return
			}
			reply := answer(m)
			reply.ReplyTo, reply.Serial = m.Serial, 1
			data, err := reply.encode()
			if err != nil {
				t.Error(err)
			}
			_, _ = connection.Write(data)
		}
	}()
	return path, socket
}

// answerAsBus knows one name that is taken and one program that is gone.
func answerAsBus(m Message) Message {
	switch m.Member {
	case "RequestName":
		owner := uint32(1)
		if m.Body[0] == "taken" {
			owner = 3
		}
		return Message{Kind: Reply, Signature: "u", Body: []any{owner}}
	case "GetConnectionCredentials":
		if m.Body[0] == ":1.9" {
			return Message{Kind: Failure, ErrorName: "x.Gone", Signature: "s", Body: []any{"gone"}}
		}
		return Message{Kind: Reply, Signature: "a{sv}", Body: []any{Properties(map[string]Variant{"UnixUserID": Uint32Variant(5), "ProcessID": Uint32Variant(6)})}}
	default:
		return Message{Kind: Reply, Signature: "s", Body: []any{":1.1"}}
	}
}

func TestJoiningAndIdentifying(t *testing.T) {
	path, _ := fakeBus(t, answerAsBus)
	c, err := Connect(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.Serve() }()
	if err := c.Join(t.Context(), "free"); err != nil {
		t.Error(err)
	}
	if err := c.Join(t.Context(), "taken"); err == nil {
		t.Error("joined with a name that is taken")
	}
	if caller, err := c.Identify(t.Context(), ":1.2"); err != nil || caller != (Caller{UID: 5, PID: 6}) {
		t.Errorf("caller %v, %v", caller, err)
	}
	var known Error
	if _, err := c.Identify(t.Context(), ":1.9"); !errors.As(err, &known) || known.Name != "x.Gone" {
		t.Errorf("got %v", err)
	}
	_ = c.Close()
	if _, err := c.Call(context.Background(), Message{Member: "Late"}); err == nil {
		t.Error("a call without a connection succeeded")
	}
}

func answerWithFile(call Message) (Answer, error) {
	if call.Member == "Fail" {
		return Answer{}, Error{"x.No", "never"}
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return Answer{}, err
	}
	return Answer{Signature: "h", Values: []any{File(0)}, Files: []*os.File{writer}, After: func() { _ = reader.Close() }}, nil
}

func sendCall(t *testing.T, socket io.Writer, member string) {
	t.Helper()
	data, err := Message{Kind: Call, Path: "/", Member: member, Sender: ":1.3", Serial: 4}.encode()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := socket.Write(data); err != nil {
		t.Fatal(err)
	}
}

func TestCallsAreAnsweredWithFiles(t *testing.T) {
	path, sockets := fakeBus(t, nil)
	c, err := Connect(path, answerWithFile)
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = c.Serve() }()
	socket := <-sockets
	ask := func(member string) { sendCall(t, socket, member) }
	ask("Open")
	data, rights := make([]byte, 1000), make([]byte, 100)
	n, extra, _, _, err := socket.ReadMsgUnix(data, rights)
	if err != nil || extra == 0 {
		t.Fatalf("%d bytes and %d for files, %v", n, extra, err)
	}
	reply, err := readMessage(bytes.NewReader(data[:n]))
	if err != nil || reply.ReplyTo != 4 || reply.files != 1 || reply.Destination != ":1.3" {
		t.Errorf("reply %+v, %v", reply, err)
	}
	ask("Fail")
	if reply, err = readMessage(socket); err != nil || reply.ErrorName != "x.No" || reply.Body[0] != "never" {
		t.Errorf("reply %+v, %v", reply, err)
	}
}

func TestCallsAndSignalsArriveWithFiles(t *testing.T) {
	path, sockets := fakeBus(t, nil)
	texts, signals := make(chan string, 1), make(chan Message, 1)
	c, err := Connect(path, func(call Message) (Answer, error) {
		data, err := io.ReadAll(call.Files[call.Body[0].(File)])
		texts <- string(data)
		return Answer{}, err
	})
	if err != nil {
		t.Fatal(err)
	}
	c.Signals = func(m Message) { signals <- m }
	go func() { _ = c.Serve() }()
	name := filepath.Join(t.TempDir(), "note")
	if err := os.WriteFile(name, []byte("tea"), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	other := NewStream(<-sockets)
	for _, m := range []Message{
		{Kind: Signal, Path: "/a", Interface: "x.Y", Member: "Changed", Serial: 1, Signature: "s", Body: []any{"news"}},
		{Kind: Call, Path: "/a", Member: "Read", Serial: 2, Signature: "h", Body: []any{File(0)}, Files: []*os.File{file}},
	} {
		p, err := Pack(m)
		if err == nil {
			err = other.Send(p)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if m, text := <-signals, <-texts; m.Body[0] != "news" || text != "tea" {
		t.Errorf("got %+v and %q", m, text)
	}
}
