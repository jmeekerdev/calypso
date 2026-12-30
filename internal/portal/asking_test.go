package portal

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// instances are the names by which WirePlumber knows applications. The last one runs, but declares nothing.
var instances = map[string]int{"app-notes-1": notesPID, "app-notes-2": notesPID, "app-other-3": otherPID}

func (d *desktop) running(instance string) (application.Shared, error) {
	return d.shared[instances[instance]], nil
}

// decided is where an answer of the user is kept.
func (d *desktop) decided(p policy.Permission) *application.Answer {
	return map[policy.Permission]*application.Answer{policy.Microphone: &d.microphone, policy.Camera: &d.camera}[p]
}

func (d *desktop) manage(change *application.Change) ([]application.Permissions, error) {
	if change != nil && (change.Application != "notes-package" || d.decided(change.Permission) == nil) {
		return nil, fmt.Errorf("changed %+v", change)
	}
	if change != nil {
		*d.decided(change.Permission) = change.Answer
	}
	return []application.Permissions{
		{Application: "notes-package", States: []application.State{{Permission: policy.Microphone, Answer: d.microphone}, {Permission: policy.Camera, Answer: d.camera}, {Permission: policy.ScreenCapture}}},
		{Application: "other"},
	}, nil
}

func (d *desktop) connect(a pipewire.Application) (*os.File, func(), error) {
	d.connected = append(d.connected, a)
	file, err := os.Open(os.DevNull)
	return file, func() { d.cut++ }, err
}

const soundPID = plainPID // WirePlumber is a program without isolation.

// lookUp asks like WirePlumber does, and returns the word at once and what follows after it.
func (d *desktop) lookUp(t *testing.T, instance string) (word string, after func()) {
	t.Helper()
	answer, err := d.Handle(dbus.Message{
		Sender: fmt.Sprintf(":1.%d", soundPID), Path: permissionStorePath, Interface: PermissionStore, Member: "Lookup", Signature: "ss", Body: []any{microphoneTable, instance},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dbus.Pack(dbus.Message{Signature: answer.Signature, Body: answer.Values}); err != nil {
		t.Fatal(err)
	}
	return wordOf(answer.Values[0]), answer.After
}

func wordOf(value any) string { return value.([]any)[0].(dbus.Entry).Value.([]any)[0].(string) }

func TestMicrophonesAskOnce(t *testing.T) {
	for reply, want := range map[string]struct {
		word, next string
		answer     application.Answer
	}{
		`{"allow":true}`: {soundYes, soundYes, application.Allowed}, `{"allow":false}`: {soundNo, soundNo, application.Revoked}, "": {soundNo, soundNo, application.Unanswered},
	} {
		d := newDesktop(t)
		d.answers = []string{reply}
		word, ask := d.lookUp(t, "app-notes-1")
		again, second := d.lookUp(t, "app-notes-2")
		if word != soundAsking || again != soundAsking || ask == nil || second != nil {
			t.Fatalf("got %s and %s", word, again)
		}
		ask()
		d.checkQuestion(t, want.word)
		if next, after := d.lookUp(t, "app-notes-1"); next != want.next || after != nil || d.microphone != want.answer {
			t.Errorf("%q: afterwards %s, answer %q", reply, next, d.microphone)
		}
	}
}

// checkQuestion expects a single question, whose answer everybody hears who has asked.
func (d *desktop) checkQuestion(t *testing.T, word string) {
	t.Helper()
	if len(d.asked) != 1 || !strings.Contains(d.asked[0], `"kind":"permission","application":"NOTES","icon":"notes","permission":"microphone"`) {
		t.Errorf("asked %q", d.asked)
	}
	for _, instance := range []string{"app-notes-1", "app-notes-2"} {
		m := <-d.told
		if m.Destination != fmt.Sprintf(":1.%d", soundPID) || m.Interface != PermissionStore || m.Body[1] != instance || wordOf(m.Body[4]) != word {
			t.Errorf("told %+v, want %s", m, word)
		}
	}
}

func TestMicrophonesNeedADeclaration(t *testing.T) {
	d := newDesktop(t)
	for _, instance := range []string{"app-other-3", "app-gone-9"} {
		if word, after := d.lookUp(t, instance); word != soundNo || after != nil {
			t.Errorf("%s: %s", instance, word)
		}
	}
	for _, m := range []dbus.Message{
		{Sender: fmt.Sprintf(":1.%d", notesPID), Member: "Lookup", Signature: "ss", Body: []any{microphoneTable, "app-notes-1"}},
		{Sender: fmt.Sprintf(":1.%d", soundPID), Member: "Lookup", Signature: "ss", Body: []any{"devices", "camera"}},
		{Sender: fmt.Sprintf(":1.%d", soundPID), Member: "Delete", Signature: "ss", Body: []any{microphoneTable, "app-notes-1"}},
	} {
		m.Path, m.Interface = permissionStorePath, PermissionStore
		if answer, err := d.Handle(m); err == nil {
			t.Errorf("answered %+v with %+v", m, answer)
		}
	}
}

func TestMicrophoneQuestionsEndWithTheApplication(t *testing.T) {
	d := newDesktop(t)
	gone := false
	running := d.Running
	d.Running = func(instance string) (application.Shared, error) {
		if gone {
			return application.Shared{}, nil
		}
		return running(instance)
	}
	_, ask := d.lookUp(t, "app-notes-1")
	gone = true
	ask() // Nobody answers the question.
	if m := <-d.told; wordOf(m.Body[4]) != soundNo || d.microphone != application.Unanswered {
		t.Errorf("told %+v, answer %q", m, d.microphone)
	}
}

// fakeRecorder shares screens and windows like niri.
type fakeRecorder struct {
	mutex sync.Mutex
	calls []string
	// forged is told by somebody else before the desktop tells the truth.
	forged bool
}

const recorderOwner = ":1.99"

func (f *fakeRecorder) answer(p *Portal, m dbus.Message) ([]any, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("%s %v", m.Member, m.Body))
	names := func(connector string) dbus.Struct { return dbus.Struct{connector, "", "", ""} }
	stream := dbus.ObjectPath(fmt.Sprintf("/stream/%d", len(f.calls)))
	added := func(sender string, node uint32) {
		for i := range f.calls {
			p.Notice(dbus.Message{Sender: sender, Path: dbus.ObjectPath(fmt.Sprintf("/stream/%d", i+1)), Interface: recorder + ".Stream", Member: "PipeWireStreamAdded", Signature: "u", Body: []any{node}})
		}
	}
	switch m.Member {
	case "GetNameOwner":
		return []any{recorderOwner}, nil
	case "GetCurrentState":
		return []any{uint32(1), []any{
			dbus.Struct{names("HDMI-A-1"), []any{}, options(map[string]dbus.Variant{"display-name": dbus.StringVariant("Big One")})}, dbus.Struct{names("DP-1"), []any{}, []any{}},
		}, []any{}, []any{}}, nil
	case "GetWindows":
		window := func(number uint64, title, id string) dbus.Entry {
			return dbus.Entry{Key: number, Value: options(map[string]dbus.Variant{"title": dbus.StringVariant(title), "app-id": dbus.StringVariant(id)})}
		}
		return []any{[]any{window(7, "Page", "web.desktop"), window(1, "niri Dynamic Cast Target", placeholder)}}, nil
	case "CreateSession":
		return []any{dbus.ObjectPath("/recording")}, nil
	case "RecordMonitor", "RecordWindow":
		return []any{stream}, nil
	case "Start":
		if f.forged {
			added(":1.50", 13)
		}
		added(recorderOwner, 45)
		return nil, nil
	case "Get":
		return []any{dbus.Variant{Signature: "a{sv}", Value: options(map[string]dbus.Variant{"size": {Signature: "(ii)", Value: dbus.Struct{int32(1280), int32(800)}}})}}, nil
	case "Stop":
		return nil, nil
	}
	return nil, errors.New("unexpected call of " + m.Member)
}

func (f *fakeRecorder) called(text string) bool {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return slices.ContainsFunc(f.calls, func(call string) bool { return strings.HasPrefix(call, text) })
}

func (d *desktop) newSession(t *testing.T, pid int, sources map[string]dbus.Variant) dbus.ObjectPath {
	t.Helper()
	if _, err := d.call(pid, "ScreenCast", "CreateSession", "a{sv}", nil, options(map[string]dbus.Variant{"session_handle_token": dbus.StringVariant("s1")})); err != nil {
		t.Fatal(err)
	}
	code, result := d.response(t)
	path, _ := result["session_handle"].(string)
	if want := fmt.Sprintf("/org/freedesktop/portal/desktop/session/1_%d/s1", pid); code != success || path != want {
		t.Fatalf("code %d, session %s", code, path)
	}
	if _, err := d.call(pid, "ScreenCast", "SelectSources", "oa{sv}", nil, dbus.ObjectPath(path), options(sources)); err != nil {
		t.Fatal(err)
	}
	if code, _ := d.response(t); code != success {
		t.Fatalf("code %d", code)
	}
	return dbus.ObjectPath(path)
}

var bothKinds = map[string]dbus.Variant{
	"types": dbus.Uint32Variant(wholeScreen | oneWindow), "multiple": dbus.BoolVariant(true), "cursor_mode": dbus.Uint32Variant(drawnPointer),
}

func TestOnlyWhatIsChosenIsShared(t *testing.T) {
	d := newDesktop(t)
	d.desktop.forged = true
	d.answers = []string{`{"ids":["screen-hdmi-a-1","window-7"]}`}
	path := d.newSession(t, notesPID, bothKinds)
	if _, err := d.call(notesPID, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err != nil {
		t.Fatal(err)
	}
	code, result := d.response(t)
	streams, _ := result["streams"].([]any)
	if code != success || len(streams) != 2 || streams[0].(dbus.Struct)[0] != uint32(45) || dbus.Options(streams[0].(dbus.Struct)[1])["size"] == nil {
		t.Fatalf("code %d, %+v", code, result)
	}
	if want := `"application":"NOTES","multiple":true,"sources":[{"id":"screen-dp-1","kind":"screen","name":"DP-1","icon":""},` +
		`{"id":"screen-hdmi-a-1","kind":"screen","name":"Big One","icon":""},{"id":"window-7","kind":"window","name":"Page","icon":"web"}]`; !strings.Contains(d.asked[0], want) {
		t.Errorf("asked %s", d.asked[0])
	}
	if !d.desktop.called("RecordMonitor [HDMI-A-1 [{cursor-mode {u 1}}]]") || !d.desktop.called("RecordWindow") {
		t.Errorf("called %q", d.desktop.calls)
	}
	if _, err := d.call(notesPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err != nil {
		t.Fatal(err)
	}
	if want := []pipewire.Application{{Name: "notes-package", Screens: []uint32{45, 45}}}; !reflect.DeepEqual(d.connected, want) {
		t.Errorf("connected %+v", d.connected)
	}
}

func TestSessionsBelongToTheirApplication(t *testing.T) {
	d := newDesktop(t)
	path := d.newSession(t, notesPID, nil)
	if _, err := d.call(notesPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err == nil {
		t.Error("connected before anything was shared")
	}
	d.answers = []string{`{"ids":["screen-dp-1"]}`}
	if _, err := d.call(plainPID, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err == nil {
		t.Error("another program has started the session")
	}
	if _, err := d.call(notesPID, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err != nil {
		t.Fatal(err)
	}
	if code, _ := d.response(t); code != success {
		t.Errorf("code %d", code)
	}
	if _, err := d.call(plainPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err == nil {
		t.Error("another program sees the screen")
	}
}

func TestSharingEnds(t *testing.T) {
	closing := dbus.Message{Interface: sessionInterface, Member: "Close"}
	for name, tc := range map[string]struct {
		end  func(d *desktop, path dbus.ObjectPath) error
		told bool
	}{
		"application": {func(d *desktop, path dbus.ObjectPath) error {
			m := closing
			m.Path, m.Sender = path, fmt.Sprintf(":1.%d", otherPID)
			if _, err := d.Handle(m); err == nil {
				t.Error("another application has ended it")
			}
			m.Sender = fmt.Sprintf(":1.%d", notesPID)
			_, err := d.Handle(m)
			return err
		}, false},
		"gone": {func(d *desktop, _ dbus.ObjectPath) error {
			d.Notice(dbus.Message{Interface: busName, Member: "NameOwnerChanged", Signature: "sss", Body: []any{fmt.Sprintf(":1.%d", notesPID), "x", ""}})
			return nil
		}, false},
		"desktop": {func(d *desktop, _ dbus.ObjectPath) error {
			for _, sender := range []string{":1.50", recorderOwner} {
				if d.cut != 0 {
					t.Error("somebody else has ended it")
				}
				d.Notice(dbus.Message{Sender: sender, Path: "/recording", Interface: recorder + ".Session", Member: "Closed"})
			}
			return nil
		}, true},
	} {
		d := newDesktop(t)
		d.answers = []string{`{"ids":["screen-dp-1"]}`}
		path := d.newSession(t, notesPID, nil)
		if _, err := d.call(notesPID, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err != nil {
			t.Fatal(err)
		}
		d.response(t)
		if _, err := d.call(notesPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err != nil {
			t.Fatal(err)
		}
		if err := tc.end(d, path); err != nil || d.cut != 1 || (len(d.told) == 1) != tc.told {
			t.Errorf("%s: cut %d times, told %d, %v", name, d.cut, len(d.told), err)
		}
		if _, err := d.call(notesPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err == nil {
			t.Errorf("%s: the session goes on", name)
		}
	}
}

func TestSharingNeedsPermissionAndAChoice(t *testing.T) {
	d := newDesktop(t)
	if _, err := d.call(otherPID, "ScreenCast", "CreateSession", "a{sv}", nil, options(nil)); err == nil {
		t.Error("shares without a declaration")
	}
	for _, answer := range []string{"", `{"ids":[]}`, `{"ids":["window-7"]}`, `{"ids":["screen-dp-1","screen-hdmi-a-1"]}`} {
		d := newDesktop(t)
		d.answers = []string{answer}
		path := d.newSession(t, plainPID, nil)
		if _, err := d.call(plainPID, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err != nil {
			t.Fatal(err)
		}
		if code, _ := d.response(t); code != canceled || d.desktop.called("CreateSession") {
			t.Errorf("%q: code %d", answer, code)
		}
	}
	for _, sources := range []map[string]dbus.Variant{{"types": dbus.Uint32Variant(4)}, {"cursor_mode": dbus.Uint32Variant(3)}} {
		path := d.newSession(t, plainPID, nil)
		if _, err := d.call(plainPID, "ScreenCast", "SelectSources", "oa{sv}", nil, path, options(sources)); err == nil {
			t.Errorf("accepted %v", sources)
		}
		d.endSession(path, false)
	}
}
