package busfilter

import (
	"bytes"
	"io"
	"maps"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/testsockets"
)

// What a method of the bus may be about.
const (
	itself   = "the application itself"
	signals  = "signals"
	allNames = "all names"
	itsName  = "a name of the application"
	aName    = "a name that it may know"
)

// harmlessMethods are those of the bus that an application may call. A new one has to be added here, too.
var harmlessMethods = map[string]string{
	"GetId": itself, "Ping": itself, "Introspect": itself, "Get": itself, "GetAll": itself, "AddMatch": signals, "RemoveMatch": signals,
	"ListNames": allNames, "ListActivatableNames": allNames, "RequestName": itsName, "ReleaseName": itsName,
	"GetNameOwner": aName, "NameHasOwner": aName, "StartServiceByName": aName, "ListQueuedOwners": aName,
	"GetConnectionUnixUser": aName, "GetConnectionUnixProcessID": aName, "GetConnectionCredentials": aName,
}

// raw returns messages as they are on the wire. Those with a sender come from the bus.
func raw(f *testing.F, messages ...dbus.Message) []byte {
	f.Helper()
	ours, theirs := testsockets.Pair(f, syscall.SOCK_STREAM)
	s := dbus.NewStream(ours)
	for i, m := range messages {
		m.Serial = uint32(i + 1)
		p, err := dbus.Pack(m)
		if err == nil {
			err = s.Send(p)
		}
		if err != nil {
			f.Fatal(err)
		}
	}
	_ = ours.CloseWrite()
	data, err := io.ReadAll(theirs)
	if err != nil {
		f.Fatal(err)
	}
	return data
}

// ownName does not use the filter's own way to compare names.
func ownName(name string) bool {
	return strings.HasPrefix(name+".", "org.example.App.")
}

// state is what the test knows about a filter without asking it.
type state struct {
	*filter
	asked map[string]bool // Who waits for an answer of the application.
	lists map[uint32]bool // Questions of the application for lists of names.
}

// mayReach tells whether a name on the bus stands for our portal, the bus or the application.
func (s *state) mayReach(name string) bool {
	if name == driver || name == ours || name == ":1.7" || ownName(name) {
		return true
	}
	for visible, owner := range s.owners {
		if owner == name && (visible == portal || ownName(visible)) {
			return true
		}
	}
	return false
}

func (s *state) checkSent(t *testing.T, p *dbus.Packet) {
	reachable := s.mayReach(p.Destination)
	allowed := map[dbus.Kind]bool{
		dbus.Call: reachable, dbus.Signal: (p.Destination == "" || reachable) && !forged(p.Interface),
		dbus.Reply: s.asked[p.Destination], dbus.Failure: s.asked[p.Destination],
	}
	if p.Sender != "" || !allowed[p.Kind] {
		t.Errorf("this message passes: %+v", p)
	}
	if p.Kind == dbus.Call && p.Destination == driver {
		s.checkBusCall(t, p)
	}
}

func forged(name string) bool {
	return name == driver || name == notifications || strings.HasPrefix(name+".", "org.freedesktop.portal.")
}

func (s *state) checkBusCall(t *testing.T, p *dbus.Packet) {
	name, fine := firstText(*p), true
	switch harmlessMethods[p.Member] {
	case itself:
	case signals:
		fine = !bytes.Contains(p.Content, []byte("eavesdrop"))
	case allNames:
		s.lists[p.Serial] = !p.Quiet
	case itsName:
		fine = ownName(name)
	case aName:
		fine = s.mayReach(name)
	default:
		fine = false
	}
	if !fine {
		t.Errorf("%s(%q) passes", p.Member, name)
	}
}

func (s *state) checkReceived(t *testing.T, p *dbus.Packet, number uint32) {
	if p.Kind == dbus.Signal && !s.mayReach(p.Sender) {
		t.Errorf("a signal of somebody hidden passes: %+v", p)
	}
	for _, name := range s.told(p, number) {
		if text, _ := name.(string); text != portal && (text == ours || !s.mayReach(text)) {
			t.Errorf("the application learns about %q: %+v", name, p)
		}
	}
}

// told returns the names in a message of the bus.
func (s *state) told(p *dbus.Packet, number uint32) (names []any) {
	values, _ := p.Values()
	switch {
	case len(values) == 0:
	case p.Kind == dbus.Reply && s.lists[number]:
		names, _ = values[0].([]any)
	case p.Kind == dbus.Signal && p.Sender == driver && p.Member == "NameOwnerChanged":
		names = values[:1]
	}
	return names
}

// FuzzFilter lets an application and others on the bus say anything, one after the other.
func FuzzFilter(f *testing.F) {
	text := func(kind dbus.Kind, sender, destination, member string, values ...any) dbus.Message {
		return dbus.Message{Kind: kind, Path: "/", Interface: "x.Y", Sender: sender, Destination: destination, Member: member, Signature: dbus.Signature(strings.Repeat("s", len(values))), Body: values}
	}
	for _, name := range []string{portal, ours, "org.example.App", "org.kde.kwalletd", ":1.3"} {
		var calls []dbus.Message
		for _, member := range slices.Sorted(maps.Keys(harmlessMethods)) {
			calls = append(calls, text(dbus.Call, "", driver, member, name))
		}
		f.Add(raw(f, append(calls, text(dbus.Call, "", name, "Do"), text(dbus.Signal, "", name, "Do"))...))
		f.Add(raw(f, text(dbus.Signal, driver, "", "NameOwnerChanged", name, "", ":1.8"), text(dbus.Call, "", ":1.8", "Do")))
	}
	list, call := text(dbus.Call, "", driver, "ListNames"), text(dbus.Call, ":1.3", ":1.7", "Do")
	names := dbus.Message{Kind: dbus.Reply, Sender: driver, Destination: ":1.7", ReplyTo: 1, Signature: "as", Body: []any{[]any{portal, ours, "org.kde.kwalletd", ":1.2"}}}
	f.Add(raw(f, list, names, call, dbus.Message{Kind: dbus.Reply, Destination: ":1.3", ReplyTo: 3}))
	f.Add(raw(f, text(dbus.Call, "", driver, "AddMatch", "type='signal',eavesdrop='true'")))
	f.Fuzz(func(t *testing.T, data []byte) {
		ours, theirs := testsockets.Pair(t, syscall.SOCK_STREAM)
		go func() {
			_, _ = theirs.Write(data)
			_ = theirs.Close()
		}()
		stream := dbus.NewStream(ours)
		s := &state{testFilter(), map[string]bool{}, map[uint32]bool{}}
		for p, err := stream.Receive(); err == nil; p, err = stream.Receive() {
			s.take(t, &p, p.Sender != "")
		}
		_ = ours.Close()
	})
}

func (s *state) take(t *testing.T, p *dbus.Packet, fromBus bool) {
	if fromBus && p.Sender != driver && !strings.HasPrefix(p.Sender, ":") {
		return // The bus itself fills in the sender, which is never another name.
	}
	if !fromBus {
		if pass, _ := s.outgoing(p); pass {
			s.checkSent(t, p)
		}
		return
	}
	if number := p.ReplyTo; s.incoming(p) {
		s.asked[p.Sender] = s.asked[p.Sender] || p.Kind == dbus.Call
		s.checkReceived(t, p, number)
	}
}

// Parts of messages from which the next target chooses.
var (
	someNames   = []string{"", driver, portal, ours, ":1.7", ":1.2", ":1.3", ":1.8", "org.example.App", "org.example.App.Part", "org.example.Application", "org.kde.kwalletd", "org.freedesktop.portal.Documents"}
	someMethods = append(slices.Sorted(maps.Keys(harmlessMethods)), "NameOwnerChanged", "NameAcquired", "Hello", "BecomeMonitor", "UpdateActivationEnvironment", "ReloadConfig", "GetMachineId")
	interfaces  = []string{"", "x.Y", driver, driver + ".Properties", driver + ".Monitoring", notifications, portals, portals + ".Request", portals + "s"}
)

const (
	// partsOfMessage is how many bytes choose one message.
	partsOfMessage = 8
	// quiet and fromBus are parts of the first byte, next to the kind.
	quiet, fromBus = 128, 64
)

func messageFrom(parts []byte) dbus.Message {
	name := func(i int) string { return someNames[int(parts[i])%len(someNames)] }
	m := dbus.Message{
		Kind: dbus.Kind(parts[0] % 8), Quiet: parts[0]&quiet != 0, Path: "/", Destination: name(1), Sender: name(2), Serial: uint32(parts[6] % 8), ReplyTo: uint32(parts[6] / 8 % 8),
		Interface: interfaces[int(parts[3])%len(interfaces)], Member: someMethods[int(parts[4])%len(someMethods)],
	}
	switch parts[7] % 6 {
	case 0:
		m.Signature, m.Body = "s", []any{name(5)}
	case 1:
		m.Signature, m.Body = "sss", []any{name(5), name(6), name(7)}
	case 2:
		m.Signature, m.Body = "as", []any{[]any{name(5), name(6), portal, "org.kde.kwalletd"}}
	case 3:
		m.Signature, m.Body = "s", []any{"type='signal',sender='" + name(5) + "'"}
	case 4:
		m.Signature, m.Body = "vs", []any{dbus.StringVariant(name(5)), name(6)}
	}
	return m
}

// FuzzConversations chooses whole messages, and so gets further into conversations than FuzzFilter.
func FuzzConversations(f *testing.F) {
	for member := range someMethods {
		for name := range someNames {
			call := []byte{1, 1, 0, 0, byte(member), byte(name), 9, 0}
			from := []byte{4 | fromBus, 0, 1, 2, byte(member), byte(name), 9, 1}
			reply := []byte{2 | fromBus, 4, 1, 0, 0, byte(name), 9, 2}
			f.Add(slices.Concat(call, reply, from, []byte{4, byte(name), 6, byte(member), 0, 0, 0, 0}, []byte{1, byte(name), 0, 0, 0, 0, 0, 0}))
		}
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		s := &state{testFilter(), map[string]bool{}, map[uint32]bool{}}
		for parts := range slices.Chunk(data, partsOfMessage) {
			if len(parts) == partsOfMessage {
				p, err := dbus.Pack(messageFrom(parts))
				if err != nil {
					t.Fatal(err)
				}
				s.take(t, &p, parts[0]&fromBus != 0)
			}
		}
	})
}
