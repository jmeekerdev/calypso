package pipewire

import (
	"net"
	"slices"

	"github.com/jmeekerdev/calypso/internal/brand"
)

// Our rules for WirePlumber ask in metadata with our name. The key is the instance of an application, and the answer replaces the value.
const (
	metadataKind     = "PipeWire:Interface:Metadata"
	metadataName     = "metadata.name"
	metadataVersion  = 3
	metadataSet      = 1
	metadataProperty = 0
	textType         = "Spa:String"
	asking           = "asking"
	yes              = "yes"
	no               = "no"
)

// firstMetadata is the number of the first metadata here. Later ones, which come with another WirePlumber, count on.
const firstMetadata = registry + 1

// Answer lets somebody decide whether an application may record, whenever our rules ask that, until the returned function is called.
func Answer(address, instance string, allowed func() bool) (end func(), err error) {
	socket, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: address, Net: "unix"})
	if err != nil {
		return nil, err
	}
	a := answerer{client: client{socket: socket}, instance: instance, allowed: allowed, next: firstMetadata}
	if _, err := socket.Write(greeting()); err != nil {
		_ = socket.Close()
		return nil, err
	}
	go func() {
		// Without PipeWire there are no questions.
		for a.handle() == nil {
			continue
		}
		_ = socket.Close()
	}()
	return func() { _ = socket.Close() }, nil
}

type answerer struct {
	client
	instance string
	allowed  func() bool
	next     uint32
}

// handle takes one message.
func (a *answerer) handle() error {
	object, event, content, err := a.receive()
	switch {
	case err != nil:
		return err
	case object == core && event == corePing:
		_, err = a.handleCore(event, content)
	case object == registry && event == registryGlobal:
		err = readGlobal(content, a.follow)
	case object >= firstMetadata && event == metadataProperty:
		err = a.notice(object, content)
	}
	return err
}

// follow asks for all that our metadata has and will have.
func (a *answerer) follow(id int32, kind string, properties []string) {
	i := slices.Index(properties, metadataName)
	if kind != metadataKind || i < 0 || i+1 == len(properties) || properties[i+1] != brand.Name {
		return
	}
	// If this fails, so does the next message.
	_, _ = a.socket.Write(message(registry, registryBind, 0, structure(integer(id), text(metadataKind), integer(metadataVersion), integer(int32(a.next)))))
	a.next++
}

func (a *answerer) notice(object uint32, content []byte) error {
	_, texts, err := fields(content)
	if err != nil || !slices.Equal(texts, []string{a.instance, textType, asking}) {
		return err
	}
	go func() {
		word := no
		if a.allowed() {
			word = yes
		}
		_, _ = a.socket.Write(message(object, metadataSet, 0, structure(integer(0), text(a.instance), text(textType), text(word))))
	}()
	return nil
}
