package busfilter

import (
	"reflect"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/dbus"
)

const portal = "org.freedesktop.portal.Desktop"

// packet has a text as its only value.
func packet(t *testing.T, m dbus.Message, values ...any) *dbus.Packet {
	t.Helper()
	if len(values) > 0 && m.Signature == "" {
		m.Signature = dbus.Signature(strings.Repeat("s", len(values)))
	}
	m.Body = values
	p, err := dbus.Pack(m)
	if err != nil {
		t.Fatal(err)
	}
	return &p
}

func testFilter() *filter {
	f := newFilter([]string{"org.example.App"})
	f.self = ":1.7"
	f.setOwner(portal, ":1.2")
	return f
}

func TestApplicationsCallOnlyWhatTheyMayKnow(t *testing.T) {
	for destination, want := range map[string]bool{
		portal: true, "org.freedesktop.portal": true, ":1.2": true, ":1.7": true, "org.example.App": true, "org.example.App.Part": true,
		"org.example.Application": false, "org.example": false, "org.freedesktop.portals": false, "org.freedesktop.secrets": false, ":1.3": false, "": false,
	} {
		p := packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "Do", Destination: destination, Serial: 9, Sender: "forged"})
		pass, answer := testFilter().outgoing(p)
		if pass != want || (answer == nil) != want {
			t.Errorf("a call to %q passes: %v, %+v", destination, pass, answer)
		}
		if pass && p.Sender != "" {
			t.Errorf("the application chooses the sender")
		}
		if answer != nil && (answer.ReplyTo != 9 || answer.ErrorName != "org.freedesktop.DBus.Error.ServiceUnknown") {
			t.Errorf("answer %+v", answer)
		}
	}
}

func TestMethodsOfTheBus(t *testing.T) {
	denied, unowned := "org.freedesktop.DBus.Error.AccessDenied", "org.freedesktop.DBus.Error.NameHasNoOwner"
	for _, test := range []struct{ member, value, problem string }{
		{"GetId", "", ""}, {"AddMatch", "type='signal'", ""}, {"AddMatch", "eavesdrop='true'", denied},
		{"RequestName", "org.example.App", ""}, {"RequestName", portal, denied}, {"RequestName", "org.example", denied}, {"RequestName", "", denied},
		{"GetNameOwner", portal, ""}, {"GetNameOwner", driver, ""}, {"GetNameOwner", "org.kde.kwalletd", unowned},
		{"GetConnectionCredentials", ":1.3", unowned}, {"GetConnectionUnixProcessID", ":1.2", ""},
		{"StartServiceByName", "org.kde.kwalletd", "org.freedesktop.DBus.Error.ServiceUnknown"},
		{"UpdateActivationEnvironment", "", denied}, {"BecomeMonitor", "", denied}, {"GetMachineId", "", denied}, {"Hello", "", denied},
	} {
		var values []any
		if test.value != "" {
			values = []any{test.value}
		}
		pass, answer := testFilter().outgoing(packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: test.member, Destination: driver}, values...))
		if problem := problemOf(answer); problem != test.problem || pass != (test.problem == "") {
			t.Errorf("%s(%s): %v, %q, want %q", test.member, test.value, pass, problem, test.problem)
		}
	}
}

func problemOf(answer *dbus.Message) string {
	if answer == nil {
		return ""
	}
	return answer.ErrorName
}

func TestHiddenNamesHaveNoOwner(t *testing.T) {
	pass, answer := testFilter().outgoing(packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "NameHasOwner", Destination: driver, Serial: 3}, "x.Hidden"))
	if pass || answer == nil || answer.Kind != dbus.Reply || answer.Body[0] != false || answer.ReplyTo != 3 {
		t.Errorf("a hidden name: %v, %+v", pass, answer)
	}
	quiet := packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "Do", Destination: "x.Hidden", Quiet: true})
	if pass, answer := testFilter().outgoing(quiet); pass || answer != nil {
		t.Errorf("a call without an answer got %+v", answer)
	}
}

func TestAnswersFindTheirWayBack(t *testing.T) {
	f := testFilter()
	call := packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "ListNames", Destination: driver, Serial: 40})
	first := packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "Do", Destination: portal, Serial: 41})
	for _, p := range []*dbus.Packet{first, call} {
		if pass, _ := f.outgoing(p); !pass {
			t.Fatal("a call does not pass")
		}
	}
	list := []any{driver, ":1.7", ":1.3", portal, ":1.2", "org.kde.kwalletd", "org.example.App"}
	answer := packet(t, dbus.Message{Kind: dbus.Reply, ReplyTo: call.Serial, Sender: driver, Destination: ":1.7", Signature: "as"}, list)
	if !f.incoming(answer) || answer.ReplyTo != 40 {
		t.Fatalf("the answer became %+v", answer)
	}
	if values, err := answer.Values(); err != nil || !reflect.DeepEqual(values[0], []any{driver, ":1.7", portal, ":1.2", "org.example.App"}) {
		t.Errorf("names %v, %v", values, err)
	}
	if f.incoming(packet(t, dbus.Message{Kind: dbus.Reply, ReplyTo: call.Serial, Sender: driver, Destination: ":1.7"})) {
		t.Error("a second answer passes")
	}
	problem := packet(t, dbus.Message{Kind: dbus.Failure, ErrorName: "x.Y", ReplyTo: first.Serial, Sender: ":1.2", Destination: ":1.7"})
	if !f.incoming(problem) || problem.ReplyTo != 41 {
		t.Errorf("the problem became %+v", problem)
	}
}

func TestOthersCanCallTheApplication(t *testing.T) {
	f := testFilter()
	reply := dbus.Message{Kind: dbus.Reply, ReplyTo: 5, Destination: ":1.3"}
	if pass, _ := f.outgoing(packet(t, reply)); pass {
		t.Error("an answer without a question passes")
	}
	if !f.incoming(packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "Open", Sender: ":1.3", Serial: 5, Destination: "org.example.App"})) {
		t.Fatal("a call from others does not pass")
	}
	if pass, _ := f.outgoing(packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "Do", Destination: ":1.3"})); pass {
		t.Error("whoever has called can be called")
	}
	for i, want := range []bool{true, false} {
		if pass, _ := f.outgoing(packet(t, reply)); pass != want {
			t.Errorf("answer %d passes: %v", i+1, pass)
		}
	}
	if f.incoming(packet(t, dbus.Message{Kind: dbus.Call, Path: "/", Member: "Open", Sender: ":1.3", Destination: "org.kde.kwalletd"})) {
		t.Error("a call to others passes")
	}
}

func TestSignals(t *testing.T) {
	signal := func(sender, destination, name string) *dbus.Packet {
		return packet(t, dbus.Message{Kind: dbus.Signal, Path: "/", Interface: name, Member: "Changed", Sender: sender, Destination: destination, Quiet: true})
	}
	for _, test := range []struct {
		sender, destination string
		want                bool
	}{{":1.2", "", true}, {":1.2", ":1.7", true}, {":1.3", "", false}, {":1.3", ":1.7", false}, {":1.2", ":1.3", false}, {driver, "", false}} {
		if got := testFilter().incoming(signal(test.sender, test.destination, "x.Y")); got != test.want {
			t.Errorf("a signal from %s to %q passes: %v", test.sender, test.destination, got)
		}
	}
	for _, test := range []struct {
		destination, name string
		want              bool
	}{{":1.2", "org.freedesktop.Notifications", false},
		{"", "org.freedesktop.DBus.Properties", true}, {":1.2", "x.Y", true}, {":1.3", "x.Y", false},
		{"", driver, false}, {"", "org.freedesktop.portal.Request", false},
	} {
		if got, _ := testFilter().outgoing(signal("", test.destination, test.name)); got != test.want {
			t.Errorf("a signal of %s to %q passes: %v", test.name, test.destination, got)
		}
	}
}

func TestFollowsOwners(t *testing.T) {
	f := testFilter()
	change := func(name, before, after string) bool {
		return f.incoming(packet(t, dbus.Message{Kind: dbus.Signal, Path: "/", Sender: driver, Member: "NameOwnerChanged"}, name, before, after))
	}
	if !change(portal, ":1.2", "") || f.knows(":1.2") {
		t.Error("a portal that is gone is still known")
	}
	if !change(portal, "", ":1.9") || !f.knows(":1.9") {
		t.Error("a new portal is not known")
	}
	if change("org.kde.kwalletd", "", ":1.8") || f.knows(":1.8") || change(":1.8", ":1.8", "") {
		t.Error("the application learns about others")
	}
}
