// Package wayland asks a desktop to accept connections of an isolated application, which can do less than others there.
package wayland

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jmeekerdev/calypso/internal/brand"
)

const (
	manager = "wp_security_context_manager_v1"
	timeout = 5 * time.Second
)

// Objects that this client uses. The first one exists from the start.
const (
	display = iota + 1
	registry
	listed
	contexts
	context
	accepted
)

// Requests and events, by their position in the protocols.
const (
	displaySync        = 0
	displayGetRegistry = 1
	displayError       = 0
	registryBind       = 0
	registryGlobal     = 0
	managerListen      = 1
	contextEngine      = 1
	contextApplication = 2
	contextInstance    = 3
	contextCommit      = 4
)

const headerSize = 8

// Address returns where the desktop listens, or nothing outside of one.
func Address(name, runtimeDir string) string {
	if name == "" || filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(runtimeDir, name)
}

// Accept makes the desktop at an address accept connections to the listener until the returned function is called.
func Accept(address, application, instance string, listener *os.File) (end func(), err error) {
	socket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: address, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("reach the desktop: %w", err)
	}
	defer func() { _ = socket.Close() }()
	if err := socket.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	c := client{socket}
	number, err := c.find(manager)
	if err != nil {
		return nil, err
	}
	// The desktop stops as soon as our end of this pipe is closed.
	alive, own, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = alive.Close() }()
	if err := c.create(number, application, instance, listener, alive); err != nil {
		return nil, errors.Join(err, own.Close())
	}
	return func() { _ = own.Close() }, nil
}

type client struct{ socket *net.UnixConn }

// find returns the number under which the desktop offers an interface.
func (c client) find(name string) (uint32, error) {
	request := append(message(display, displayGetRegistry, number(registry)), message(display, displaySync, number(listed))...)
	if _, err := c.socket.Write(request); err != nil {
		return 0, err
	}
	var found uint32
	err := c.until(listed, func(content []byte) {
		if len(content) > 2*4 && bytes.HasPrefix(content[2*4:], append([]byte(name), 0)) {
			found = binary.NativeEndian.Uint32(content)
		}
	})
	if err == nil && found == 0 {
		err = errors.New("the desktop cannot isolate applications")
	}
	return found, err
}

func (c client) create(global uint32, application, instance string, listener, alive *os.File) error {
	request := message(registry, registryBind, number(global), text(manager), number(1), number(contexts))
	request = append(request, message(contexts, managerListen, number(context))...)
	request = append(request, message(context, contextEngine, text(brand.Engine))...)
	request = append(request, message(context, contextApplication, text(application))...)
	request = append(request, message(context, contextInstance, text(instance))...)
	request = append(request, message(context, contextCommit)...)
	request = append(request, message(display, displaySync, number(accepted))...)
	if _, _, err := c.socket.WriteMsgUnix(request, syscall.UnixRights(int(listener.Fd()), int(alive.Fd())), nil); err != nil {
		return err
	}
	return c.until(accepted, func([]byte) {})
}

// until reads events up to the answer for a callback, and passes on what the registry lists.
func (c client) until(callback uint32, global func(content []byte)) error {
	header := make([]byte, headerSize)
	for {
		if _, err := io.ReadFull(c.socket, header); err != nil {
			return fmt.Errorf("the desktop does not answer: %w", err)
		}
		object, rest := binary.NativeEndian.Uint32(header), binary.NativeEndian.Uint32(header[4:])
		if rest>>16 < headerSize {
			return errors.New("the desktop sent a message without a header")
		}
		content := make([]byte, rest>>16-headerSize)
		if _, err := io.ReadFull(c.socket, content); err != nil {
			return err
		}
		switch event := rest & 0xffff; {
		case object == display && event == displayError:
			return fmt.Errorf("the desktop refused: %q", bytes.TrimRight(content[min(len(content), 3*4):], "\x00"))
		case object == registry && event == registryGlobal:
			global(content)
		case object == callback:
			return nil
		}
	}
}

func message(object, request uint32, arguments ...[]byte) []byte {
	content := bytes.Join(arguments, nil)
	return append(append(number(object), number(uint32(headerSize+len(content))<<16|request)...), content...)
}

func number(value uint32) []byte { return binary.NativeEndian.AppendUint32(nil, value) }

// text has its length in front, a zero at its end, and fills whole numbers.
func text(value string) []byte {
	data := append(number(uint32(len(value)+1)), value...)
	return append(data, make([]byte, 4-len(value)%4)...)
}
