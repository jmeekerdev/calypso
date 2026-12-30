// Package pipewire asks PipeWire to accept connections of an isolated application, of which it remembers what they may do.
package pipewire

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jmeekerdev/calypso/internal/brand"
)

const (
	manager = "PipeWire:Interface:SecurityContext"
	timeout = 5 * time.Second
	// access is what our rules for WirePlumber look for. Until they have set the rights, a client can do nothing.
	access = "isolated"
)

// Objects that this client uses. The first two exist from the start.
const (
	core = iota
	self
	registry
	contexts
)

// Methods and events, by their position in the interfaces.
const (
	coreHello       = 1
	coreSync        = 2
	corePong        = 3
	coreGetRegistry = 5
	coreDone        = 1
	corePing        = 2
	coreError       = 3
	selfUpdate      = 2
	registryBind    = 1
	registryGlobal  = 0
	contextsCreate  = 1
)

const (
	coreVersion     = 4
	registryVersion = 3
	contextVersion  = 3
	headerSize      = 16
	largestSize     = 1<<24 - 1
)

// Application is who connects through the socket.
type Application struct {
	Name, Instance string
	// Plays and Records allow using speakers and the microphone.
	Plays, Records bool
	// AsksToRecord makes WirePlumber ask the portal once the application records.
	AsksToRecord bool
	// Cameras allows using all of them. Such a connection cannot have screens, too.
	Cameras bool
	// Screens are the nodes with shared pictures that it may see.
	Screens []uint32
}

func (a Application) properties() []byte {
	pairs := []string{
		"pipewire.access", access, "pipewire.sec.engine", brand.Engine, "pipewire.sec.app-id", a.Name, "pipewire.sec.instance-id", a.Instance,
	}
	if a.Plays {
		pairs = append(pairs, "pipewire.sec.playback", "true")
	}
	switch {
	case a.Records:
		pairs = append(pairs, "pipewire.sec.microphone", "true")
	case a.AsksToRecord:
		pairs = append(pairs, "pipewire.sec.microphone", "ask")
	}
	if a.Cameras {
		pairs = append(pairs, "pipewire.sec.cameras", "true")
	}
	if len(a.Screens) > 0 {
		var numbers []string
		for _, node := range a.Screens {
			numbers = append(numbers, strconv.FormatUint(uint64(node), 10))
		}
		pairs = append(pairs, "pipewire.sec.screens", strings.Join(numbers, ","))
	}
	return dictionary(pairs...)
}

// Address returns where PipeWire listens, or nothing if it does not run.
func Address(runtimeDir string) string {
	path := filepath.Join(runtimeDir, "pipewire-0")
	if _, err := os.Stat(path); runtimeDir == "" || err != nil {
		return ""
	}
	return path
}

// Accept makes PipeWire accept connections to the listener until the returned function is called.
func Accept(address string, a Application, listener *os.File) (end func(), err error) {
	socket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: address, Net: "unix"})
	if err != nil {
		return nil, fmt.Errorf("reach PipeWire: %w", err)
	}
	defer func() { _ = socket.Close() }()
	if err := socket.SetDeadline(time.Now().Add(timeout)); err != nil {
		return nil, err
	}
	c := client{socket: socket}
	number, err := c.find(manager)
	if err != nil {
		return nil, err
	}
	// PipeWire stops as soon as our end of this pipe is closed.
	alive, own, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer func() { _ = alive.Close() }()
	if err := c.create(number, a, listener, alive); err != nil {
		return nil, errors.Join(err, own.Close())
	}
	return func() { _ = own.Close() }, nil
}

type client struct {
	socket *net.UnixConn
	round  int32
}

// greeting introduces us, and asks for all that PipeWire has.
func greeting() []byte {
	request := message(core, coreHello, 0, structure(integer(coreVersion)))
	request = append(request, message(self, selfUpdate, 0, structure(dictionary("application.name", brand.Name)))...)
	return append(request, message(core, coreGetRegistry, 0, structure(integer(registryVersion), integer(registry)))...)
}

// find returns the number under which PipeWire offers an interface.
func (c *client) find(name string) (number int32, err error) {
	request := greeting()
	number = -1
	err = c.exchange(request, nil, func(id int32, offered string, _ []string) {
		if offered == name {
			number = id
		}
	})
	if err == nil && number < 0 {
		err = errors.New("PipeWire cannot isolate applications")
	}
	return number, err
}

func (c *client) create(number int32, a Application, listener, alive *os.File) error {
	bind := message(registry, registryBind, 0, structure(integer(number), text(manager), integer(contextVersion), integer(contexts)))
	if err := c.exchange(bind, nil, nil); err != nil {
		return err
	}
	create := message(contexts, contextsCreate, 2, structure(file(0), file(1), a.properties()))
	return c.exchange(create, []*os.File{listener, alive}, nil)
}

// exchange sends messages and handles what arrives until PipeWire is done with them.
func (c *client) exchange(request []byte, files []*os.File, global func(id int32, kind string, properties []string)) error {
	c.round++
	request = append(request, message(core, coreSync, 0, structure(integer(core), integer(c.round)))...)
	var rights []byte
	if len(files) > 0 {
		rights = syscall.UnixRights(int(files[0].Fd()), int(files[1].Fd()))
	}
	if _, _, err := c.socket.WriteMsgUnix(request, rights, nil); err != nil {
		return err
	}
	for {
		object, event, content, err := c.receive()
		done := false
		switch {
		case err != nil:
		case object == registry && event == registryGlobal && global != nil:
			err = readGlobal(content, global)
		case object == core:
			done, err = c.handleCore(event, content)
		}
		if done || err != nil {
			return err
		}
	}
}

func readGlobal(content []byte, global func(id int32, kind string, properties []string)) error {
	numbers, texts, err := fields(content)
	if err != nil || len(numbers) == 0 || len(texts) == 0 {
		return errDamaged
	}
	global(numbers[0], texts[0], texts[1:])
	return nil
}

// handleCore reports whether the present round is over.
func (c *client) handleCore(event uint32, content []byte) (done bool, err error) {
	if event != coreDone && event != corePing && event != coreError {
		return false, nil
	}
	numbers, texts, err := fields(content)
	if err != nil || len(numbers) < 2 {
		return false, errDamaged
	}
	switch event {
	case coreDone:
		return numbers[1] == c.round, nil
	case corePing:
		_, err := c.socket.Write(message(core, corePong, 0, structure(integer(numbers[0]), integer(numbers[1]))))
		return false, err
	default:
		return false, fmt.Errorf("PipeWire refused: %q", texts)
	}
}

func (c *client) receive() (object, event uint32, content []byte, err error) {
	header := make([]byte, headerSize)
	if _, err := io.ReadFull(c.socket, header); err != nil {
		return 0, 0, nil, fmt.Errorf("PipeWire does not answer: %w", err)
	}
	rest := binary.NativeEndian.Uint32(header[4:])
	content = make([]byte, rest&largestSize)
	_, err = io.ReadFull(c.socket, content)
	return binary.NativeEndian.Uint32(header), rest >> 24, content, err
}

func message(object, method uint32, files int, content []byte) []byte {
	data := binary.NativeEndian.AppendUint32(nil, object)
	data = binary.NativeEndian.AppendUint32(data, method<<24|uint32(len(content)))
	data = binary.NativeEndian.AppendUint32(data, 0) // The number of the message only matters for errors.
	return append(binary.NativeEndian.AppendUint32(data, uint32(files)), content...)
}
