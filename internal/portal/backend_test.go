package portal

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/pipewire"
)

const backendOwner = ":1.77"

// fakeBackend asks and shares like the program of COSMIC. It notes calls, and answers the last one with code and results.
type fakeBackend struct {
	mutex   sync.Mutex // Sessions end in the background.
	calls   []dbus.Message
	code    uint32
	results map[string]dbus.Variant
	// during runs while a person would decide.
	during func()
}

func (f *fakeBackend) answer(ctx context.Context, m dbus.Message) ([]any, error) {
	f.mutex.Lock()
	f.calls = append(f.calls, m)
	f.mutex.Unlock()
	switch m.Member {
	case "CreateSession", "SelectSources":
		return []any{success, []any{}}, nil
	case "Start", "Screenshot":
		if f.during != nil {
			f.during()
		}
		return []any{f.code, options(f.results)}, ctx.Err()
	case "Close":
		return nil, nil
	}
	return nil, errors.New("unexpected call of " + m.Member)
}

// last returns the last call of a method.
func (f *fakeBackend) last(member string) *dbus.Message {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	for i := len(f.calls) - 1; i >= 0; i-- {
		if f.calls[i].Member == member {
			return &f.calls[i]
		}
	}
	return nil
}

var sharedPictures = map[string]dbus.Variant{"streams": {Signature: "a(ua{sv})", Value: []any{
	dbus.Struct{uint32(45), options(map[string]dbus.Variant{
		"size": {Signature: "(ii)", Value: dbus.Struct{int32(1280), int32(800)}}, "source_type": dbus.Uint32Variant(wholeScreen), "secret": dbus.StringVariant("x"),
	})},
}}}

func newCosmic(t *testing.T) *desktop {
	t.Helper()
	d := newDesktop(t)
	d.Backend = "org.example.Backend"
	d.backend.results = sharedPictures
	return d
}

func (d *desktop) share(t *testing.T, pid int) (path dbus.ObjectPath, code uint32, result map[string]any) {
	t.Helper()
	path = d.newSession(t, pid, bothKinds)
	if _, err := d.call(pid, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err != nil {
		t.Fatal(err)
	}
	code, result = d.response(t)
	return path, code, result
}

func TestDesktopsAskAboutTheirScreen(t *testing.T) {
	for pid, id := range map[int]string{notesPID: "notes", plainPID: ""} {
		d := newCosmic(t)
		path, code, result := d.share(t, pid)
		streams, _ := result["streams"].([]any)
		if code != success || len(streams) != 1 || streams[0].(dbus.Struct)[0] != uint32(45) || len(d.asked) != 0 {
			t.Fatalf("code %d, %+v, asked %q", code, result, d.asked)
		}
		if about := dbus.Options(streams[0].(dbus.Struct)[1]); about["size"] == nil || about["secret"] != nil {
			t.Errorf("described as %v", about)
		}
		d.checkConsulted(t, path, id)
		if _, err := d.call(pid, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err != nil {
			t.Fatal(err)
		}
		if want := []pipewire.Application{{Name: d.shared[pid].Application, Screens: []uint32{45}}}; !reflect.DeepEqual(d.connected, want) {
			t.Errorf("connected %+v", d.connected)
		}
	}
}

// checkConsulted expects the desktop to know who asks for what.
func (d *desktop) checkConsulted(t *testing.T, path dbus.ObjectPath, id string) {
	t.Helper()
	for _, member := range []string{"CreateSession", "SelectSources", "Start"} {
		m := d.backend.last(member)
		if m == nil || m.Destination != d.Backend || m.Interface != "org.freedesktop.impl.portal.ScreenCast" || m.Body[1] != path || m.Body[2] != id {
			t.Fatalf("%s: %+v", member, m)
		}
	}
	wishes := dbus.Options(d.backend.last("SelectSources").Body[3])
	if want := map[string]any{"types": wholeScreen | oneWindow, "multiple": true, "cursor_mode": drawnPointer}; !reflect.DeepEqual(wishes, want) {
		t.Errorf("wishes %v", wishes)
	}
}

func TestDesktopsRefuseToShare(t *testing.T) {
	damaged := map[string]dbus.Variant{"streams": dbus.StringVariant("x")}
	for name, tc := range map[string]struct {
		code, want uint32
		results    map[string]dbus.Variant
	}{
		"canceled": {canceled, canceled, nil}, "failed": {failed, failed, nil}, "nothing": {success, failed, nil}, "damaged": {success, failed, damaged},
	} {
		d := newCosmic(t)
		d.backend.code, d.backend.results = tc.code, tc.results
		path, code, _ := d.share(t, notesPID)
		if code != tc.want {
			t.Errorf("%s: code %d", name, code)
		}
		if _, err := d.call(notesPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err == nil {
			t.Errorf("%s: the session goes on", name)
		}
	}
}

func TestDesktopsWithdrawQuestions(t *testing.T) {
	d := newCosmic(t)
	d.backend.during = func() {
		d.Notice(dbus.Message{Interface: busName, Member: "NameOwnerChanged", Signature: "sss", Body: []any{fmt.Sprintf(":1.%d", notesPID), "x", ""}})
	}
	path := d.newSession(t, notesPID, nil)
	if _, err := d.call(notesPID, "ScreenCast", "Start", "osa{sv}", nil, path, "", options(nil)); err != nil {
		t.Fatal(err)
	}
	question := d.backend.last("Start").Body[0]
	withdrawn := false
	d.backend.mutex.Lock()
	defer d.backend.mutex.Unlock()
	for _, m := range d.backend.calls {
		withdrawn = withdrawn || m.Member == "Close" && m.Path == question && m.Interface == "org.freedesktop.impl.portal.Request"
	}
	if !withdrawn || len(d.told) != 0 {
		t.Errorf("withdrawn: %v, told %d", withdrawn, len(d.told))
	}
}

func TestDesktopsEndSharing(t *testing.T) {
	d := newCosmic(t)
	path, _, _ := d.share(t, notesPID)
	if _, err := d.call(notesPID, "ScreenCast", "OpenPipeWireRemote", "oa{sv}", nil, path, options(nil)); err != nil {
		t.Fatal(err)
	}
	closed := dbus.Message{Path: path, Interface: "org.freedesktop.impl.portal.Session", Member: "Closed"}
	for _, sender := range []string{":1.50", backendOwner} {
		if d.cut != 0 {
			t.Error("somebody else has ended it")
		}
		closed.Sender = sender
		d.Notice(closed)
	}
	if m := <-d.told; d.cut != 1 || m.Member != "Closed" || m.Path != path {
		t.Errorf("cut %d times, told %+v", d.cut, m)
	}
}

func TestDesktopsTakePictures(t *testing.T) {
	take := func(d *desktop, pid int) error {
		_, err := d.call(pid, "Screenshot", "Screenshot", "sa{sv}", nil, "", options(map[string]dbus.Variant{"interactive": dbus.BoolVariant(true)}))
		return err
	}
	d := newCosmic(t)
	d.backend.results = map[string]dbus.Variant{"uri": dbus.StringVariant("file:///picture.png")}
	if err := take(d, plainPID); err != nil {
		t.Fatal(err)
	}
	if code, result := d.response(t); code != success || result["uri"] != "file:///picture.png" {
		t.Errorf("code %d, %v", code, result)
	}
	if asked := dbus.Options(d.backend.last("Screenshot").Body[3]); asked["interactive"] != true {
		t.Errorf("asked for %v", asked)
	}
	if err := take(d, notesPID); err == nil || !strings.Contains(err.Error(), "isolated") {
		t.Errorf("an isolated application gets a picture: %v", err)
	}
	if err := take(newDesktop(t), plainPID); err == nil {
		t.Error("a desktop without this program takes pictures")
	}
}

func TestDesktopsAreKnownByName(t *testing.T) {
	if d := Known("COSMIC"); d.Backend != "org.freedesktop.impl.portal.desktop.cosmic" || !d.IsLight("false\n") || d.IsLight("true") || d.IsLight("") {
		t.Errorf("got %+v", d)
	}
	for _, name := range []string{"niri", "", "other:niri"} {
		if d := Known(name); d.Backend != "" || !d.IsLight("light\n") || d.IsLight("dark") || d.IsLight("") {
			t.Errorf("%s: got %+v", name, d)
		}
	}
}
