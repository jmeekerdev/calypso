package pipewire

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

// server answers each round like PipeWire. It takes what is due in a round from answers, and tells what it was asked.
func server(t *testing.T, answers ...[]byte) (address string, asked <-chan []byte, files <-chan int) {
	t.Helper()
	address = filepath.Join(t.TempDir(), "pipewire-0")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: address, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	requests, descriptors := make(chan []byte, len(answers)), make(chan int, 2)
	go func() {
		socket, err := listener.AcceptUnix()
		if err != nil {
			return
		}
		defer func() { _ = socket.Close() }()
		for i, answer := range answers {
			data, rights := make([]byte, 4096), make([]byte, 64)
			n, size, _, _, err := socket.ReadMsgUnix(data, rights)
			if err != nil {
				return
			}
			messages, _ := syscall.ParseSocketControlMessage(rights[:size])
			for _, m := range messages {
				received, _ := syscall.ParseUnixRights(&m)
				for _, descriptor := range received {
					descriptors <- descriptor
				}
			}
			requests <- data[:n]
			_, _ = socket.Write(append(answer, message(core, coreDone, 0, structure(integer(core), integer(int32(i+1))))...))
		}
	}()
	return address, requests, descriptors
}

func offer(kind string) []byte {
	return append(message(core, 0, 0, structure(integer(1))),
		message(registry, registryGlobal, 0, structure(integer(7), integer(0), text(kind), integer(3), dictionary("object.serial", "7")))...)
}

func openNull(t *testing.T) *os.File {
	t.Helper()
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = null.Close() })
	return null
}

func TestPipeWireAcceptsUntilTheEnd(t *testing.T) {
	address, asked, files := server(t, offer(manager), nil, nil)
	end, err := Accept(address, Application{Name: "notes", Instance: "app-1", Records: true}, openNull(t))
	if err != nil {
		t.Fatal(err)
	}
	<-asked
	if bind := <-asked; !bytes.Contains(bind, integer(7)) {
		t.Errorf("bound something else: %x", bind)
	}
	create := <-asked
	for _, want := range []string{"isolated\x00", "notes\x00", "app-1\x00", "pipewire.sec.microphone\x00"} {
		if !bytes.Contains(create, []byte(want)) {
			t.Errorf("no %q in %q", want, create)
		}
	}
	<-files
	alive := os.NewFile(uintptr(<-files), "alive")
	end()
	if n, err := alive.Read(make([]byte, 1)); n != 0 || err != io.EOF {
		t.Errorf("PipeWire does not notice the end: %d, %v", n, err)
	}
}

func TestProblemsAreReported(t *testing.T) {
	refusal := message(core, coreError, 0, structure(integer(contexts), integer(1), integer(-1), text("not allowed")))
	for want, answers := range map[string][][]byte{
		"cannot isolate":  {offer("PipeWire:Interface:Node")},
		"not allowed":     {offer(manager), refusal},
		"damaged message": {message(core, coreError, 0, []byte("short"))},
	} {
		address, _, _ := server(t, answers...)
		if _, err := Accept(address, Application{}, openNull(t)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

// The bytes follow from the documentation of PipeWire, so that a mistake cannot hide in both directions.
func TestValues(t *testing.T) {
	want := "20000000" + "0e000000" + "0400000004000000" + "0500000000000000" + "0300000008000000" + "6162000000000000"
	data := structure(integer(5), text("ab"))
	if got := hex.EncodeToString(data); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	numbers, texts, err := fields(structure(integer(5), file(1), text("ab"), integer(-6)))
	if err != nil || !reflect.DeepEqual(numbers, []int32{5, -6}) || !reflect.DeepEqual(texts, []string{"ab"}) {
		t.Errorf("read %v, %v, %v", numbers, texts, err)
	}
	for i := range data {
		if _, _, err := fields(data[:i]); err == nil {
			t.Errorf("accepted only %d bytes", i)
		}
	}
}

func TestAddress(t *testing.T) {
	dir := t.TempDir()
	if got := Address(dir) + Address(""); got != "" {
		t.Errorf("found %q", got)
	}
	path := filepath.Join(dir, "pipewire-0")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Address(dir); got != path {
		t.Errorf("found %q", got)
	}
}

func TestApplicationsHaveOnlyTheirRights(t *testing.T) {
	for want, a := range map[string]Application{
		"": {}, "pipewire.sec.playback=true": {Plays: true}, "pipewire.sec.microphone=true": {Records: true, AsksToRecord: true},
		"pipewire.sec.cameras=true":   {Cameras: true},
		"pipewire.sec.microphone=ask": {AsksToRecord: true}, "pipewire.sec.screens=45,7": {Screens: []uint32{45, 7}},
	} {
		_, texts, err := fields(a.properties())
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(texts[8:], "="); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestOpenedConnectionsEndWithTheirApplication(t *testing.T) {
	address, _, files := server(t, offer(manager), nil, nil)
	dir := t.TempDir()
	file, end, err := Open(address, dir, Application{Screens: []uint32{45}})
	if err != nil {
		t.Fatal(err)
	}
	listener, err := net.FileListener(os.NewFile(uintptr(<-files), "listener"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	socket, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = socket.Close() }()
	_, err = file.WriteString("hello")
	// Nobody else has the connection, so it ends with this.
	if err := errors.Join(err, file.Close(), socket.SetDeadline(time.Now().Add(time.Second))); err != nil {
		t.Fatal(err)
	}
	if got, err := io.ReadAll(socket); string(got) != "hello" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	// PipeWire cuts everything off once nobody can write to the other file.
	alive := os.NewFile(uintptr(<-files), "alive")
	defer func() { _ = alive.Close() }()
	end()
	if got, err := io.ReadAll(alive); len(got) != 0 || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	if left, err := os.ReadDir(dir); len(left) != 0 || err != nil {
		t.Errorf("left %v, %v", left, err)
	}
}
