package portal

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/dbus"
)

// allMethods has each one with its interface, always in the same order.
func allMethods() (all []string) {
	for name, s := range services {
		for member := range s.methods {
			all = append(all, name+"."+member)
		}
	}
	slices.Sort(all)
	return all
}

// harmlessValues fit a signature.
func harmlessValues(signature dbus.Signature) (values []any) {
	for _, kind := range strings.ReplaceAll(strings.ReplaceAll(string(signature), "a{sv}", "D"), "as", "L") {
		values = append(values, map[rune]any{
			's': "https://example.org", 'o': desktopPath, 'h': dbus.File(0), 'u': uint32(1), 'L': []any{"*"},
			'D': dbus.Properties(map[string]dbus.Variant{
				"filters":  {Signature: "a(sa(us))", Value: []any{dbus.Struct{"x", []any{dbus.Struct{uint32(0), "*"}}}}},
				"choices":  {Signature: "a(ssa(ss)s)", Value: []any{dbus.Struct{"x", "y", []any{dbus.Struct{"a", "b"}}, "a"}}},
				"buttons":  {Signature: "aa{sv}", Value: []any{dbus.Properties(map[string]dbus.Variant{"label": dbus.StringVariant("x"), "action": dbus.StringVariant("y")})}},
				"files":    {Signature: "aay", Value: []any{dbus.List([]byte("x\x00"))}},
				"multiple": dbus.BoolVariant(true), "types": dbus.Uint32Variant(1), "handle_token": dbus.StringVariant("t"),
			}),
		}[kind])
	}
	return values
}

// addMethods lets the search begin with a call of each method that makes sense.
func addMethods(f *testing.F, methods []string) {
	f.Helper()
	for i, name := range methods {
		service, member, _ := strings.Cut(name, ".")
		arguments := services[service].methods[member].arguments
		p, err := dbus.Pack(dbus.Message{Signature: arguments, Body: harmlessValues(arguments)})
		if err != nil {
			f.Fatal(name, err)
		}
		f.Add(uint8(i), string(arguments), p.Content)
	}
}

// FuzzCalls lets an application without any permission call each method with any values. Its user closes all dialogs.
func FuzzCalls(f *testing.F) {
	methods := allMethods()
	addMethods(f, methods)
	file, err := os.Open(os.DevNull)
	if err != nil {
		f.Fatal(err)
	}
	picture, err := os.Open("fuzz_test.go")
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, index uint8, signature string, content []byte) {
		service, member, _ := strings.Cut(methods[int(index)%len(methods)], ".")
		m := dbus.Message{Kind: dbus.Call, Sender: fmt.Sprintf(":1.%d", otherPID), Path: desktopPath, Interface: prefix + service, Member: member, Signature: dbus.Signature(signature)}
		values, err := dbus.Packet{Message: m, Content: content}.Values()
		if err != nil {
			return
		}
		m.Body, m.Files = values, []*os.File{file, picture}[index%2:]
		checkCall(t, m)
	})
}

func checkCall(t *testing.T, m dbus.Message) {
	d := newDesktop(t)
	d.told = make(chan dbus.Message, 1000)
	d.Open = func(context.Context) (Dialog, error) { return closedWindow{}, nil }
	d.Log = func(format string, args ...any) {
		if text := fmt.Sprintf(format, args...); strings.Contains(text, "crash: ") {
			t.Error(text)
		}
	}
	answer, err := d.handleAsBus(m)
	if err == nil && answer.After != nil {
		answer.After()
	}
	if len(d.given) > 0 || len(d.started) > 0 || len(d.connected) > 0 || isThere(d.Copies) {
		t.Errorf("%s.%s(%v) did something that nobody has allowed", m.Interface, m.Member, m.Body)
	}
}

// handleAsBus also checks that an answer can be sent.
func (d *desktop) handleAsBus(m dbus.Message) (dbus.Answer, error) {
	answer, err := d.Handle(m)
	if err != nil {
		return answer, err
	}
	_, err = dbus.Pack(dbus.Message{Signature: answer.Signature, Body: answer.Values})
	if err != nil {
		panic(err)
	}
	return answer, nil
}

// closedWindow is a dialog that its user closes at once, after its question was written.
type closedWindow struct{}

func (closedWindow) Close() {}
func (closedWindow) Ask(question, _ any) error {
	return window{desktop: &desktop{answers: []string{""}}}.Ask(question, nil)
}

// strangeValues has one of each type, and lists that hold something else than expected.
var strangeValues = []dbus.Variant{
	dbus.StringVariant(""), dbus.StringVariant("x"), dbus.StringVariant("../\x01"), dbus.BoolVariant(true), dbus.Uint32Variant(1 << 31), {Signature: "i", Value: int32(-1)}, {Signature: "h", Value: dbus.File(1 << 31)},
	{Signature: "as", Value: []any{"x"}}, {Signature: "aay", Value: []any{[]any{}, []any{byte(0)}}}, {Signature: "ay", Value: []any{byte('.'), byte('.')}}, {Signature: "a(s)", Value: []any{dbus.Struct{"x"}}},
	{Signature: "a(uu)", Value: []any{dbus.Struct{uint32(1), uint32(1)}}}, {Signature: "a(ssss)", Value: []any{dbus.Struct{"a", "b", "c", "d"}}}, {Signature: "(sa(us))", Value: dbus.Struct{"", []any{}}},
	{Signature: "a{ss}", Value: []any{dbus.Entry{Key: "label", Value: "x"}}}, {Signature: "v", Value: dbus.StringVariant("x")},
}

func TestOptionsOfAnyTypeAreHandled(t *testing.T) {
	names := []string{
		"handle_token", "session_handle_token", "filters", "current_filter", "choices", "current_name", "current_folder", "current_file", "files", "multiple", "directory", "accept_label", "ask", "activation_token",
		"title", "body", "priority", "default-action", "default-action-target", "buttons", "types", "cursor_mode", "interactive",
	}
	for _, name := range allMethods() {
		service, member, _ := strings.Cut(name, ".")
		arguments := services[service].methods[member].arguments
		if !strings.HasSuffix(string(arguments), "a{sv}") {
			continue
		}
		body := harmlessValues(arguments)
		for _, option := range names {
			for _, value := range strangeValues {
				body[len(body)-1] = dbus.Properties(map[string]dbus.Variant{option: value})
				checkCall(t, dbus.Message{Sender: fmt.Sprintf(":1.%d", otherPID), Path: desktopPath, Interface: prefix + service, Member: member, Signature: arguments, Body: body})
			}
		}
	}
}
