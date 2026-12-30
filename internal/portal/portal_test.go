package portal

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/dialog"
	"github.com/jmeekerdev/calypso/internal/menu"
	"github.com/jmeekerdev/calypso/internal/pipewire"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// desktop plays the bus, the daemon and the person at the same time.
type desktop struct {
	*Portal
	told    chan dbus.Message
	calling sync.Mutex // Protects called.
	called  []dbus.Message
	shared  map[int]application.Shared // By the process that has started the application.
	given   []string
	answers []string
	asked   []string
	started chan string
	// These are what the user has decided about them for all applications that declare it.
	microphone, camera application.Answer
	connected          []pipewire.Application
	cut                int
	desktop            fakeRecorder
	backend            fakeBackend
}

const (
	notesPID  = 5 // An application that may open links.
	otherPID  = 6 // One that may only use the network itself.
	plainPID  = 7 // A program without isolation.
	hiddenPID = 8 // An application that the daemon does not know.
)

func newDesktop(t *testing.T) *desktop {
	t.Helper()
	home := t.TempDir()
	menus := home + "/menu"
	err := os.Mkdir(menus, 0o755)
	for id, types := range map[string]string{"notes": "text/plain", "web": "x-scheme-handler/https;x-scheme-handler/mailto", "mail": "x-scheme-handler/mailto"} {
		text := "[Desktop Entry]\nType=Application\nName=" + strings.ToUpper(id) + "\nIcon=" + id + "\nExec=" + id + " %u\nMimeType=" + types + "\n"
		err = errors.Join(err, os.WriteFile(filepath.Join(menus, id+".desktop"), []byte(text), 0o600))
	}
	if err != nil {
		t.Fatal(err)
	}
	d := &desktop{told: make(chan dbus.Message, 10), started: make(chan string, 1), shared: map[int]application.Shared{
		notesPID: {Application: "notes-package", Program: "notes", Granted: []policy.Permission{policy.OpenLinks}},
		otherPID: {Application: "other", Granted: []policy.Permission{policy.NetworkClient}},
	}}
	d.Portal = &Portal{
		Bus: d, Home: home, Copies: home + "/copies", Choices: []string{home + "/mimeapps.list"}, Log: t.Logf,
		Entries: func() []menu.Entry { return menu.Read([]string{menus}) },
		Unknown: func(pid int) bool { return pid == hiddenPID },
		Share: func(pid int, paths []string) (application.Shared, error) {
			d.given = append(d.given, paths...)
			return d.shared[pid], nil
		},
		Open:    func(ctx context.Context) (Dialog, error) { return window{d, ctx}, nil },
		Running: d.running, Manage: d.manage, Connect: d.connect,
		Start: func(command, variables []string) error {
			d.started <- strings.Join(append(command, variables...), " ")
			return nil
		},
	}
	return d
}

func (d *desktop) Identify(_ context.Context, sender string) (dbus.Caller, error) {
	pid := 0
	_, err := fmt.Sscanf(sender, ":1.%d", &pid)
	return dbus.Caller{UID: uint32(os.Getuid()), PID: uint32(pid)}, err
}

func (d *desktop) Call(ctx context.Context, m dbus.Message) ([]any, error) {
	d.calling.Lock()
	d.called = append(d.called, m)
	d.calling.Unlock()
	if m.Member == "GetCapabilities" {
		return []any{[]any{"body-markup"}}, nil
	}
	if d.Backend != "" && m.Destination == d.Backend {
		return d.backend.answer(ctx, m)
	}
	if d.Backend != "" && m.Member == "GetNameOwner" {
		return []any{backendOwner}, nil
	}
	if strings.HasPrefix(m.Destination, "org.gnome.") || m.Member == "GetNameOwner" {
		return d.desktop.answer(d.Portal, m)
	}
	return []any{uint32(9)}, nil
}

func (d *desktop) Await(ctx context.Context, m dbus.Message) ([]any, error) { return d.Call(ctx, m) }

func (d *desktop) Tell(destination string, path dbus.ObjectPath, name, member string, signature dbus.Signature, values ...any) error {
	m := dbus.Message{Kind: dbus.Signal, Destination: destination, Path: path, Interface: name, Member: member, Signature: signature, Body: values}
	_, err := dbus.Pack(m)
	d.told <- m
	return err
}

type window struct {
	*desktop
	ctx context.Context
}

func (w window) Close() {}

func (w window) Ask(question, answer any) error {
	data, err := json.Marshal(question)
	w.asked = append(w.asked, string(data))
	if len(w.answers) == 0 {
		<-w.ctx.Done()
		return dialog.ErrClosed
	}
	text := w.answers[0]
	if w.answers = w.answers[1:]; text == "" {
		return dialog.ErrClosed
	}
	return errors.Join(err, json.Unmarshal([]byte(text), answer))
}

// call makes a call as a process, and does what follows after the answer.
func (d *desktop) call(pid int, name, member string, signature dbus.Signature, files []*os.File, values ...any) ([]any, error) {
	answer, err := d.Handle(dbus.Message{
		Kind: dbus.Call, Sender: fmt.Sprintf(":1.%d", pid), Path: desktopPath, Interface: prefix + name, Member: member, Signature: signature, Body: values, Files: files,
	})
	if err != nil {
		return nil, err
	}
	if _, err := dbus.Pack(dbus.Message{Signature: answer.Signature, Body: answer.Values}); err != nil {
		return nil, err
	}
	if answer.After != nil {
		answer.After()
	}
	return answer.Values, nil
}

func options(values map[string]dbus.Variant) []any { return dbus.Properties(values) }

// response returns the code and what came with it.
func (d *desktop) response(t *testing.T) (uint32, map[string]any) {
	t.Helper()
	select {
	case m := <-d.told:
		if m.Member != "Response" {
			t.Fatalf("got %+v", m)
		}
		return m.Body[0].(uint32), dbus.Options(m.Body[1])
	default:
		t.Fatal("there is no response")
		return 0, nil
	}
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPickedFilesAreHandedOver(t *testing.T) {
	d := newDesktop(t)
	path := write(t, d.Home+"/a b.txt", "")
	pick := `{"pick":["` + path + `"]}`
	d.answers = []string{pick, pick, ""}
	filter := dbus.Struct{"Text", []any{dbus.Struct{uint32(0), "*.txt"}}}
	asked := options(map[string]dbus.Variant{
		"handle_token": dbus.StringVariant("t1"), "filters": {Signature: "a(sa(us))", Value: []any{filter}}, "accept_label": dbus.StringVariant("_Import"),
	})
	for pid, want := range map[int]string{notesPID: application.Link(application.Inside(path)), plainPID: application.Link(path)} {
		d.given = nil
		handle, err := d.call(pid, "FileChooser", "OpenFile", "ssa{sv}", nil, "", "Choose", asked)
		if err != nil || handle[0] != dbus.ObjectPath(fmt.Sprintf("/org/freedesktop/portal/desktop/request/1_%d/t1", pid)) {
			t.Fatalf("got %v, %v", handle, err)
		}
		code, result := d.response(t)
		if code != success || result["uris"].([]any)[0] != want || result["current_filter"] == nil || (len(d.given) == 1) != (pid == notesPID) {
			t.Errorf("process %d: %d, %v, given %q", pid, code, result, d.given)
		}
	}
	if !strings.Contains(strings.Join(d.asked, ""), `"application":"NOTES","title":"Choose","accept":"Import"`) {
		t.Errorf("asked %s", d.asked)
	}
	if _, err := d.call(notesPID, "FileChooser", "OpenFile", "ssa{sv}", nil, "", "Choose", options(nil)); err != nil {
		t.Fatal(err)
	}
	if code, _ := d.response(t); code != canceled {
		t.Errorf("a closed dialog has the code %d", code)
	}
}

func TestSavedFilesExistBeforeTheyAreHandedOver(t *testing.T) {
	d := newDesktop(t)
	d.answers = []string{`{"save":"new.txt"}`, `{"pick":["` + d.Home + `"]}`}
	if _, err := d.call(otherPID, "FileChooser", "SaveFile", "ssa{sv}", nil, "", "Save", options(map[string]dbus.Variant{"current_name": dbus.StringVariant("x")})); err != nil {
		t.Fatal(err)
	}
	if code, _ := d.response(t); code != success || !slices.Equal(d.given, []string{d.Home + "/new.txt"}) {
		t.Errorf("code %d, given %q", code, d.given)
	}
	names := []any{dbus.List([]byte("new.txt\x00")), dbus.List([]byte("../other.txt\x00"))}
	if _, err := d.call(otherPID, "FileChooser", "SaveFiles", "ssa{sv}", nil, "", "Save", options(map[string]dbus.Variant{"files": {Signature: "aay", Value: names}})); err != nil {
		t.Fatal(err)
	}
	if code, _ := d.response(t); code != success || !slices.Equal(d.given[1:], []string{d.Home + "/new (1).txt", d.Home + "/other.txt"}) {
		t.Errorf("code %d, given %q", code, d.given)
	}
}

func TestLinksAreConfirmedWithoutThePermission(t *testing.T) {
	d := newDesktop(t)
	for _, tc := range []struct {
		pid     int
		link    string
		answer  string
		started string
		asks    bool
	}{
		{notesPID, "https://example.org/?a=b", "", "web https://example.org/?a=b", false},
		{otherPID, "https://example.org", `{"id":"web.desktop"}`, "web https://example.org", true},
		{otherPID, "https://example.org", "", "", true},
		{notesPID, "mailto:a@example.org", `{"id":"mail.desktop","always":true}`, "mail mailto:a@example.org", true},
		{plainPID, "mailto:a@example.org", "", "mail mailto:a@example.org", false},
		{otherPID, "strange:x", `{"id":"web.desktop"}`, "", true},
	} {
		d.asked, d.answers = nil, []string{tc.answer}
		if _, err := d.call(tc.pid, "OpenURI", "OpenURI", "ssa{sv}", nil, "", tc.link, options(nil)); err != nil {
			t.Fatal(err)
		}
		code, _ := d.response(t)
		started := ""
		if code == success {
			started = <-d.started
		}
		if started != tc.started || (len(d.asked) > 0) != tc.asks {
			t.Errorf("%d opens %s: started %q, asked %q", tc.pid, tc.link, started, d.asked)
		}
	}
	for _, link := range []string{"file:///etc/passwd", "nothing", "%"} {
		if _, err := d.call(plainPID, "OpenURI", "OpenURI", "ssa{sv}", nil, "", link, options(nil)); err == nil {
			t.Errorf("opened %s", link)
		}
	}
}

func TestFilesAreOpenedWithOthers(t *testing.T) {
	d := newDesktop(t)
	path := write(t, d.Home+"/letter", "Dear Ann")
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if _, err := d.call(plainPID, "OpenURI", "OpenFile", "sha{sv}", []*os.File{file}, "", dbus.File(0), options(nil)); err != nil {
		t.Fatal(err)
	}
	if code, _ := d.response(t); code != success || <-d.started != "notes "+path {
		t.Errorf("code %d", code)
	}
}

func TestOthersGetCopiesOfWhatOnlyAnApplicationHas(t *testing.T) {
	d := newDesktop(t)
	file, err := os.Open(write(t, d.Home+"/letter", "Dear Ann"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	d.answers = []string{`{"id":"notes.desktop"}`}
	if _, err := d.call(otherPID, "OpenURI", "OpenFile", "sha{sv}", []*os.File{file}, "", dbus.File(0), options(nil)); err != nil {
		t.Fatal(err)
	}
	code, _ := d.response(t)
	if code != success {
		t.Fatalf("code %d", code)
	}
	_, copied, _ := strings.Cut(<-d.started, " ")
	if data, err := os.ReadFile(copied); err != nil || string(data) != "Dear Ann" || !strings.HasPrefix(copied, d.Copies) || filepath.Base(copied) != "letter" {
		t.Errorf("copy %s: %q, %v", copied, data, err)
	}
	if _, err := d.call(plainPID, "OpenURI", "OpenFile", "sha{sv}", nil, "", dbus.File(0), options(nil)); err == nil {
		t.Error("opened a file that is missing")
	}
	if err := d.Clean(); err != nil || !isThere(copied) {
		t.Errorf("a new copy is gone, %v", err)
	}
}

func isThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestDialogsEndWithTheirApplication(t *testing.T) {
	for name, end := range map[string]func(*desktop, dbus.ObjectPath) error{
		"close": func(d *desktop, path dbus.ObjectPath) error {
			if _, err := d.Handle(dbus.Message{Sender: fmt.Sprintf(":1.%d", otherPID), Path: path, Interface: requestInterface, Member: "Close"}); err == nil {
				t.Error("another application has closed the dialog")
			}
			_, err := d.Handle(dbus.Message{Sender: fmt.Sprintf(":1.%d", notesPID), Path: path, Interface: requestInterface, Member: "Close"})
			return err
		},
		"gone": func(d *desktop, _ dbus.ObjectPath) error {
			d.Notice(dbus.Message{Interface: busName, Member: "NameOwnerChanged", Signature: "sss", Body: []any{fmt.Sprintf(":1.%d", notesPID), "x", ""}})
			return nil
		},
	} {
		d := newDesktop(t)
		m := dbus.Message{Sender: fmt.Sprintf(":1.%d", notesPID), Path: desktopPath, Interface: prefix + "FileChooser", Member: "OpenFile", Signature: "ssa{sv}", Body: []any{"", "", options(nil)}}
		answer, err := d.Handle(m)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() {
			answer.After()
			close(done)
		}()
		if _, err := d.Handle(m); err == nil {
			t.Errorf("%s: a second dialog is possible", name)
		}
		if err := end(d, answer.Values[0].(dbus.ObjectPath)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		<-done
		if len(d.told) != 0 {
			t.Errorf("%s: there is a response", name)
		}
	}
}

func TestNotificationsKeepTheirSender(t *testing.T) {
	d := newDesktop(t)
	content := options(map[string]dbus.Variant{
		"title": dbus.StringVariant("Tea"), "body": dbus.StringVariant("a < b"), "priority": dbus.StringVariant("urgent"),
		"default-action": dbus.StringVariant("app.show"), "default-action-target": dbus.StringVariant("x"),
		"buttons": {Signature: "aa{sv}", Value: []any{options(map[string]dbus.Variant{"label": dbus.StringVariant("Later"), "action": dbus.StringVariant("app.later")})}},
	})
	if _, err := d.call(notesPID, "Notification", "AddNotification", "sa{sv}", nil, "tea", content); err != nil {
		t.Fatal(err)
	}
	sent := d.called[len(d.called)-1]
	if sent.Body[0] != "NOTES" || sent.Body[2] != "notes" || sent.Body[4] != "a &lt; b" || fmt.Sprint(sent.Body[5]) != "[default Open app.later Later]" {
		t.Errorf("sent %+v", sent.Body)
	}
	if _, err := dbus.Pack(sent); err != nil {
		t.Error(err)
	}
	for action, want := range map[string]string{"default": "[tea app.show [{s x}]]", "app.later": "[tea app.later []]"} {
		d.Notice(dbus.Message{Interface: notifier, Member: "ActionInvoked", Body: []any{uint32(9), action}})
		if m := <-d.told; fmt.Sprint(m.Body) != want || m.Destination != fmt.Sprintf(":1.%d", notesPID) {
			t.Errorf("%s: told %+v", action, m)
		}
	}
	d.Notice(dbus.Message{Interface: notifier, Member: "ActionInvoked", Body: []any{uint32(9), "app.other"}})
	if len(d.told) != 0 {
		t.Error("told about an unknown action")
	}
}

func TestOnlyTheSenderRemovesNotifications(t *testing.T) {
	d := newDesktop(t)
	if _, err := d.call(notesPID, "Notification", "AddNotification", "sa{sv}", nil, "tea", options(map[string]dbus.Variant{"default-action": dbus.StringVariant("x")})); err != nil {
		t.Fatal(err)
	}
	before := len(d.called)
	if _, err := d.call(otherPID, "Notification", "RemoveNotification", "s", nil, "tea"); err != nil || len(d.called) != before {
		t.Errorf("removed the notification of another application, %v", err)
	}
	if _, err := d.call(notesPID, "Notification", "RemoveNotification", "s", nil, "tea"); err != nil || d.called[len(d.called)-1].Member != "CloseNotification" {
		t.Errorf("the notification stays, %v", err)
	}
	d.Notice(dbus.Message{Interface: notifier, Member: "ActionInvoked", Body: []any{uint32(9), "default"}})
	if len(d.told) != 0 {
		t.Error("told about something that is gone")
	}
}

func TestSettingsFollowTheDesktop(t *testing.T) {
	d := newDesktop(t)
	read := func(member string) any {
		t.Helper()
		got, err := d.call(otherPID, "Settings", member, "ss", nil, "org.freedesktop.appearance", "color-scheme")
		if err != nil {
			t.Fatal(err)
		}
		return got[0]
	}
	if got := read("ReadOne"); got != dbus.Uint32Variant(prefersDark) {
		t.Errorf("got %+v", got)
	}
	if got := read("Read"); got != (dbus.Variant{Signature: "v", Value: dbus.Uint32Variant(prefersDark)}) {
		t.Errorf("got %+v", got)
	}
	d.SetAppearance(Appearance{Light: true})
	if got := read("ReadOne"); got != dbus.Uint32Variant(prefersLight) || len(d.told) != 3 {
		t.Errorf("got %+v, told %d times", got, len(d.told))
	}
	for pattern, want := range map[string]int{"": 2, "org.gnome.*": 1, "org.freedesktop.appearance": 1, "org.kde": 0} {
		got, err := d.call(otherPID, "Settings", "ReadAll", "as", nil, []any{pattern})
		if err != nil || len(got[0].([]any)) != want {
			t.Errorf("%q: %v, %v", pattern, got, err)
		}
	}
	if _, err := d.call(otherPID, "Settings", "ReadOne", "ss", nil, "x", "y"); err == nil {
		t.Error("read a missing setting")
	}
}

func TestOnlyKnownCallersAreServed(t *testing.T) {
	d := newDesktop(t)
	if _, err := d.call(hiddenPID, "Settings", "ReadAll", "as", nil, []any{}); err == nil {
		t.Error("served an application that the daemon does not know")
	}
	for _, tc := range []struct {
		pid  int
		want bool
	}{{notesPID, false}, {otherPID, true}, {plainPID, true}} {
		if got, err := d.call(tc.pid, "NetworkMonitor", "GetAvailable", "", nil); err != nil || got[0] != tc.want {
			t.Errorf("process %d: %v, %v", tc.pid, got, err)
		}
	}
	for _, m := range []dbus.Message{
		{Interface: prefix + "Settings", Member: "ReadOne", Signature: "s", Body: []any{"x"}}, {Interface: prefix + "Location", Member: "CreateSession"}, {Interface: busName + ".Properties", Member: "Get", Signature: "s", Body: []any{"x"}},
	} {
		m.Sender, m.Path = fmt.Sprintf(":1.%d", plainPID), desktopPath
		if _, err := d.Handle(m); err == nil {
			t.Errorf("answered %+v", m)
		}
	}
	m := dbus.Message{Sender: fmt.Sprintf(":1.%d", plainPID), Path: desktopPath, Interface: busName + ".Properties", Member: "Get", Signature: "ss", Body: []any{prefix + "FileChooser", "version"}}
	if answer, err := d.Handle(m); err != nil || answer.Values[0] != dbus.Uint32Variant(4) {
		t.Errorf("got %+v, %v", answer, err)
	}
}

func TestQuestionsAboutLinksStayUntilTheApplicationEnds(t *testing.T) {
	d := newDesktop(t)
	runs := make(chan bool, 1)
	runs <- true
	d.Running = func(string) (application.Shared, error) {
		select {
		case <-runs:
			return d.shared[otherPID], nil
		default:
			return application.Shared{}, nil
		}
	}
	answer, err := d.Handle(dbus.Message{Sender: fmt.Sprintf(":1.%d", otherPID), Path: desktopPath, Interface: openInterface, Member: "OpenURI", Signature: "ssa{sv}", Body: []any{"", "https://example.org", options(nil)}})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		answer.After()
		close(done)
	}()
	d.Notice(dbus.Message{Interface: busName, Member: "NameOwnerChanged", Signature: "sss", Body: []any{fmt.Sprintf(":1.%d", otherPID), "x", ""}})
	select {
	case <-done:
		t.Error("the question is gone while the application runs")
	case <-time.After(lookAgain / 2):
	}
	<-done
}

func TestTellsWhatMethodsTake(t *testing.T) {
	d := newDesktop(t)
	for path, want := range map[dbus.ObjectPath]bool{desktopPath: true, "/": false} {
		answer, err := d.Handle(dbus.Message{Sender: fmt.Sprintf(":1.%d", notesPID), Path: path, Interface: introspectable, Member: "Introspect"})
		if err != nil {
			t.Fatal(err)
		}
		text := answer.Values[0].(string)
		method := `<method name="OpenURI"><arg type="s" direction="in"/><arg type="s" direction="in"/><arg type="a{sv}" direction="in"/></method>`
		if strings.Contains(text, method) != want || xml.Unmarshal([]byte(text), new(struct{})) != nil {
			t.Errorf("%s: %s", path, text)
		}
	}
}

func TestFilesInAFolderOfTheApplicationAreNotLentAgain(t *testing.T) {
	d := newDesktop(t)
	home, err := filepath.EvalSymlinks(d.Home)
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(home, "Downloads")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	d.shared[otherPID] = application.Shared{Application: "other", Files: []string{folder}}
	d.answers = []string{`{"save":"new.txt"}`}
	if _, err := d.call(otherPID, "FileChooser", "SaveFile", "ssa{sv}", nil, "", "Save", options(nil)); err != nil {
		t.Fatal(err)
	}
	code, results := d.response(t)
	want := application.Link(application.Inside(folder) + "/new.txt")
	if links := fmt.Sprint(results["uris"]); code != success || !strings.Contains(links, want) || len(d.given) > 0 {
		t.Errorf("code %d, links %s, given %q", code, links, d.given)
	}
	if _, err := os.Stat(filepath.Join(folder, "new.txt")); err != nil {
		t.Errorf("the picker did not start in the folder for downloads: %v", err)
	}
}

func TestCrashesConcernOnlyTheirCaller(t *testing.T) {
	d := newDesktop(t)
	var logged []string
	d.Log = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	works := d.Manage
	d.Manage = func(*application.Change) ([]application.Permissions, error) { panic("before the answer") }
	if _, err := d.call(notesPID, "ScreenCast", "CreateSession", "a{sv}", nil, options(nil)); err == nil || strings.Contains(err.Error(), "before") {
		t.Errorf("got %v", err)
	}
	d.Manage, d.Open = works, func(context.Context) (Dialog, error) { panic("after the answer") }
	if _, err := d.call(otherPID, "OpenURI", "OpenURI", "ssa{sv}", nil, "", "https://example.org", options(nil)); err != nil {
		t.Error(err)
	}
	if len(logged) != 2 || !strings.Contains(logged[0], "before the answer") || !strings.Contains(logged[1], "after the answer") {
		t.Errorf("logged %q", logged)
	}
}
