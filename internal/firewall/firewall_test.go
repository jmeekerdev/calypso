package firewall

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/network"
)

const (
	inside = "CALYPSO_FIREWALL_TEST"
	// self is the ID that the tests have in their namespace.
	self          = 0x78000005
	administrates = 12 // CAP_NET_ADMIN

	nameServer, open, closed = 53, 3000, 8080
)

// TestMain runs all tests in a network of their own, where they may change the firewall.
func TestMain(m *testing.M) {
	if os.Getenv(inside) != "" {
		if err := network.EnableLoopback(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		os.Exit(m.Run())
	}
	command := exec.Command("/proc/self/exe", os.Args[1:]...)
	command.Env = append(os.Environ(), inside+"=1")
	command.Stdout, command.Stderr = os.Stdout, os.Stderr
	command.SysProcAttr = &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER | syscall.CLONE_NEWNET,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: self, HostID: os.Getuid(), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: self, HostID: os.Getgid(), Size: 1}},
		// The first of them is for servers with low ports.
		AmbientCaps: []uintptr{10, administrates},
	}
	if err := command.Run(); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}
}

// serve answers at a port of the machine until the test ends.
func serve(t *testing.T, address string) {
	t.Helper()
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	packets, err := net.ListenPacket("udp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = listener.Close(), packets.Close() })
	go func() {
		for {
			c, err := listener.Accept()
			if err != nil {
				return
			}
			_, _ = c.Write([]byte("x"))
			_ = c.Close()
		}
	}()
	go func() {
		for data := make([]byte, 1); ; {
			_, from, err := packets.ReadFrom(data)
			if err != nil {
				return
			}
			_, _ = packets.WriteTo(data, from)
		}
	}()
}

// ask returns nil if the server answers.
func ask(kind, address string) error {
	c, err := net.DialTimeout(kind, address, time.Second)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := c.SetDeadline(time.Now().Add(time.Second)); err != nil {
		return err
	}
	if kind == "udp" {
		if _, err := c.Write([]byte("x")); err != nil {
			return err
		}
	}
	_, err = c.Read(make([]byte, 1))
	return err
}

// refused is what programs notice at once.
func refused(err error) bool {
	return errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EPERM)
}

func expect(t *testing.T, kind string, port int, want bool) {
	t.Helper()
	for _, host := range []string{"127.0.0.1", "::1"} {
		err := ask(kind, net.JoinHostPort(host, fmt.Sprint(port)))
		if (err == nil) != want || err != nil && !refused(err) {
			t.Errorf("%s to port %d of %s: got %v", kind, port, host, err)
		}
	}
}

func serveAll(t *testing.T) {
	t.Helper()
	for _, port := range []int{nameServer, open, closed} {
		for _, host := range []string{"127.0.0.1", "::1"} {
			serve(t, net.JoinHostPort(host, fmt.Sprint(port)))
		}
	}
}

func protect(t *testing.T, first, last uint32) *Firewall {
	t.Helper()
	f, err := Protect(first, last)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.close() })
	return f
}

func allow(t *testing.T, f *Firewall, id uint32, ports ...uint16) {
	t.Helper()
	if err := f.Allow(id, ports); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyDeclaredPortsOfTheMachineAreReached(t *testing.T) {
	serveAll(t)
	f := protect(t, self-5, self+5)
	expect(t, "tcp", closed, false)
	expect(t, "udp", closed, false)
	expect(t, "tcp", open, false)
	expect(t, "tcp", nameServer, true)
	expect(t, "udp", nameServer, true)

	allow(t, f, self+1, open)
	expect(t, "tcp", open, false)
	allow(t, f, self, open, closed)
	expect(t, "tcp", open, true)
	expect(t, "tcp", closed, true)
	expect(t, "udp", open, false)
	// The policy has changed since the last start.
	allow(t, f, self, open)
	expect(t, "tcp", open, true)
	expect(t, "tcp", closed, false)
	allow(t, f, self)
	expect(t, "tcp", open, false)
}

func TestOnlyApplicationsAreKeptAway(t *testing.T) {
	serveAll(t)
	for _, tc := range []struct {
		first, last uint32
		reaches     bool
	}{{self + 1, self + 9, true}, {self - 9, self - 1, true}, {self, self + 9, false}, {self - 9, self, false}} {
		t.Run(fmt.Sprintf("%x to %x", tc.first, tc.last), func(t *testing.T) {
			protect(t, tc.first, tc.last)
			expect(t, "tcp", closed, tc.reaches)
			expect(t, "udp", closed, tc.reaches)
		})
	}
}

func TestOthersCannotRemoveTheRules(t *testing.T) {
	serveAll(t)
	protect(t, self, self)
	other, err := dial()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = other.close() }()
	if err := other.send(message{kind: deleteTable, attributes: text(1, tableName)}); !errors.Is(err, syscall.EPERM) {
		t.Errorf("remove the table: got %v", err)
	}
	// This is what "nft flush ruleset" does.
	if err := other.send(message{kind: deleteTable}); err != nil {
		t.Errorf("remove all tables: %v", err)
	}
	expect(t, "tcp", closed, false)
}

func TestRulesOutliveTheDaemonUntilTheNextOne(t *testing.T) {
	serveAll(t)
	f, err := Protect(self, self)
	if err != nil {
		t.Fatal(err)
	}
	allow(t, f, self, open)
	if err := f.close(); err != nil {
		t.Fatal(err)
	}
	expect(t, "tcp", closed, false)
	next := protect(t, self, self)
	expect(t, "tcp", open, false)
	allow(t, next, self, open)
	expect(t, "tcp", open, true)
	if _, err := Protect(self, self); err == nil {
		t.Error("two daemons have the same rules")
	}
}

func TestOnlyRulesWithoutADaemonAreRemoved(t *testing.T) {
	serveAll(t)
	f := protect(t, self, self)
	if err := RemoveUnused(); err != nil {
		t.Errorf("with a daemon: %v", err)
	}
	expect(t, "tcp", closed, false)
	if err := f.close(); err != nil {
		t.Fatal(err)
	}
	// The second time, there are no rules anymore.
	for range 2 {
		if err := RemoveUnused(); err != nil {
			t.Fatal(err)
		}
		expect(t, "tcp", closed, true)
	}
}
