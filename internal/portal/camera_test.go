package portal

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/pipewire"
)

// useCamera asks for access and returns the code of the decision.
func (d *desktop) useCamera(t *testing.T, pid int) uint32 {
	t.Helper()
	if _, err := d.call(pid, "Camera", "AccessCamera", "a{sv}", nil, options(nil)); err != nil {
		t.Fatal(err)
	}
	code, _ := d.response(t)
	return code
}

func (d *desktop) openCamera(pid int) error {
	_, err := d.call(pid, "Camera", "OpenPipeWireRemote", "a{sv}", nil, options(nil))
	return err
}

func TestCamerasAskOnce(t *testing.T) {
	for reply, want := range map[string]struct {
		code   uint32
		answer application.Answer
	}{
		`{"allow":true}`: {success, application.Allowed}, `{"allow":false}`: {canceled, application.Revoked}, "": {canceled, application.Unanswered},
	} {
		d := newDesktop(t)
		d.answers = []string{reply}
		if err := d.openCamera(notesPID); err == nil {
			t.Error("opened a camera without a question")
		}
		if code := d.useCamera(t, notesPID); code != want.code || d.camera != want.answer {
			t.Errorf("%q: code %d, answer %q", reply, code, d.camera)
		}
		if len(d.asked) != 1 || !strings.Contains(d.asked[0], `"application":"NOTES","icon":"notes","permission":"camera"`) {
			t.Errorf("asked %q", d.asked)
		}
		if err := d.openCamera(notesPID); (err == nil) != (want.code == success) {
			t.Errorf("%q: %v", reply, err)
		}
		if want.answer == application.Unanswered {
			continue
		}
		if code := d.useCamera(t, notesPID); code != want.code || len(d.asked) != 1 {
			t.Errorf("%q: code %d after %d questions", reply, code, len(d.asked))
		}
	}
}

func TestCamerasNeedADeclaration(t *testing.T) {
	d := newDesktop(t)
	if code := d.useCamera(t, otherPID); code != canceled || len(d.asked) != 0 {
		t.Errorf("code %d, asked %q", code, d.asked)
	}
	if err := d.openCamera(otherPID); err == nil {
		t.Error("opened the camera")
	}
	if code := d.useCamera(t, plainPID); code != success || len(d.asked) != 0 {
		t.Errorf("a program without isolation: code %d, asked %q", code, d.asked)
	}
}

func TestCameraConnectionsEndWithTheirApplication(t *testing.T) {
	d := newDesktop(t)
	d.camera = application.Allowed
	shared := d.shared[notesPID]
	shared.Instance = "app-notes-1"
	d.shared[notesPID] = shared
	for range mostCameras {
		if err := d.openCamera(notesPID); err != nil {
			t.Fatal(err)
		}
	}
	if want := (pipewire.Application{Name: "notes-package", Instance: "app-notes-1", Cameras: true}); !reflect.DeepEqual(d.connected[0], want) {
		t.Errorf("connected %+v", d.connected[0])
	}
	// Browsers leave the bus at once, but go on using the camera.
	d.Notice(dbus.Message{Interface: busName, Member: "NameOwnerChanged", Signature: "sss", Body: []any{fmt.Sprintf(":1.%d", notesPID), "x", ""}})
	if err := d.openCamera(notesPID); err == nil || d.cut != 0 {
		t.Errorf("%d connections were cut, %v", d.cut, err)
	}
	d.Running = func(string) (application.Shared, error) { return application.Shared{}, nil }
	if err := d.openCamera(notesPID); err != nil || d.cut != mostCameras {
		t.Errorf("%d connections were cut, %v", d.cut, err)
	}
}

func TestPresenceOfCamerasIsKnown(t *testing.T) {
	d := newDesktop(t)
	dir := t.TempDir()
	d.Cameras = filepath.Join(dir, "video[0-9]*")
	for _, want := range []bool{false, true} {
		answer, err := d.Handle(dbus.Message{
			Sender: fmt.Sprintf(":1.%d", otherPID), Path: desktopPath, Interface: busName + ".Properties", Member: "Get", Signature: "ss",
			Body: []any{prefix + "Camera", "IsCameraPresent"},
		})
		if err != nil || answer.Values[0] != dbus.BoolVariant(want) {
			t.Errorf("got %+v, %v, want %v", answer, err, want)
		}
		write(t, filepath.Join(dir, "video0"), "")
	}
}
