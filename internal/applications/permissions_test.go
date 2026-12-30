package applications

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestAnswersDecideWithinTheConfiguration(t *testing.T) {
	store := answers{dir: filepath.Join(t.TempDir(), "permissions")}
	p := policy.Application{Name: "voice", Permissions: []policy.Permission{policy.NetworkClient, policy.Microphone, policy.Camera}}
	granted := func(uid uint32) []policy.Permission {
		t.Helper()
		given, err := store.of(uid)
		if err != nil {
			t.Fatal(err)
		}
		return given.granted(p)
	}
	if got := granted(1000); !reflect.DeepEqual(got, []policy.Permission{policy.NetworkClient}) {
		t.Errorf("without answers: %q", got)
	}
	for _, change := range []application.Change{
		{Application: "voice", Permission: policy.Microphone, Answer: application.Allowed},
		{Application: "voice", Permission: policy.NetworkClient, Answer: application.Revoked},
		{Application: "voice", Permission: policy.Location, Answer: application.Allowed},
	} {
		if err := store.change(1000, change); err != nil {
			t.Fatal(err)
		}
	}
	if got := granted(1000); !reflect.DeepEqual(got, []policy.Permission{policy.Microphone}) {
		t.Errorf("with answers: %q", got)
	}
	if got := granted(1001); !reflect.DeepEqual(got, []policy.Permission{policy.NetworkClient}) {
		t.Errorf("somebody else: %q", got)
	}
	given, err := store.of(1000)
	if err != nil {
		t.Fatal(err)
	}
	want := []application.State{
		{Permission: policy.NetworkClient, Answer: application.Revoked}, {Permission: policy.Microphone, Answer: application.Allowed},
		{Permission: policy.Camera, Answer: application.Unanswered},
	}
	if got := given.states(p); !reflect.DeepEqual(got, want) {
		t.Errorf("states %+v", got)
	}
	if err := store.change(1000, application.Change{Application: "voice"}); err != nil {
		t.Fatal(err)
	}
	if got := granted(1000); !reflect.DeepEqual(got, []policy.Permission{policy.NetworkClient}) {
		t.Errorf("after forgetting: %q", got)
	}
}

func TestOnlyOpenPermissionsAsk(t *testing.T) {
	p := policy.Application{Name: "voice", Permissions: []policy.Permission{policy.NetworkClient, policy.Microphone, policy.Camera}}
	g := given{"voice": {Permissions: map[policy.Permission]application.Answer{policy.Camera: application.Allowed}}}
	for permission, want := range map[policy.Permission]bool{
		policy.Microphone: true, policy.Camera: false, policy.NetworkClient: false, policy.Location: false,
	} {
		if g.asks(p, permission) != want {
			t.Errorf("%s asks: %t", permission, !want)
		}
	}
}

func TestDamagedAnswersGrantNothing(t *testing.T) {
	store := answers{dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(store.dir, "1000.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.of(1000); err == nil {
		t.Error("read damaged answers")
	}
}

func TestOnlyDeclaredPermissionsCanBeAnswered(t *testing.T) {
	m := policy.Policy{Applications: []policy.Application{
		{Name: "library", Users: []string{"bob"}}, {Name: "voice", Permissions: []policy.Permission{policy.Microphone, policy.NetworkHosts}, Users: []string{"ann"}}, {Name: "notes", Users: []string{"ann"}},
	}}
	list := isolated(m, "ann")
	if len(list) != 2 || list[0].Name != "voice" || len(isolated(m, "eve")) != 0 {
		t.Fatalf("applications %+v", list)
	}
	for _, tc := range []struct {
		change application.Change
		want   bool
	}{
		{application.Change{Application: "voice", Permission: policy.Microphone, Answer: application.Allowed}, true},
		{application.Change{Application: "voice", Permission: policy.Camera, Answer: application.Allowed}, false},
		{application.Change{Application: "voice", Permission: policy.Microphone, Answer: "maybe"}, false},
		{application.Change{Application: "voice", Answer: application.Allowed}, false},
		{application.Change{Application: "voice"}, true}, {application.Change{Application: "voice", Permission: policy.Camera}, true},
		{application.Change{Application: "voice", File: "/a", Answer: application.Revoked}, true}, {application.Change{Application: "voice", File: "/a", Answer: application.Allowed}, false},
		{application.Change{Application: "voice", Host: "a.org", Answer: application.Allowed}, true}, {application.Change{Application: "voice", Host: "a.org", Answer: application.Revoked}, true},
		{application.Change{Application: "voice", Host: "A.org", Answer: application.Allowed}, false}, {application.Change{Application: "voice", Host: "*.org", Answer: application.Allowed}, false},
		{application.Change{Application: "voice", Host: "a.org"}, false}, {application.Change{Application: "voice", Host: "a.org", File: "/a", Answer: application.Revoked}, false},
		{application.Change{Application: "notes", Host: "a.org", Answer: application.Allowed}, false}, {application.Change{Application: "notes", Host: "a.org", Answer: application.Revoked}, true},
		{application.Change{Application: "library"}, false}, {application.Change{Application: "../x"}, false},
	} {
		if err := checkChange(list, tc.change); (err == nil) != tc.want {
			t.Errorf("%+v: %v", tc.change, err)
		}
	}
}

func TestHostsAreRememberedUntilTheyAreRevoked(t *testing.T) {
	store := answers{dir: t.TempDir()}
	for _, tc := range []struct {
		host   string
		answer application.Answer
		want   []string
	}{
		{"a.org", application.Allowed, []string{"a.org"}}, {"b.org", application.Allowed, []string{"a.org", "b.org"}}, {"a.org", application.Allowed, []string{"b.org", "a.org"}},
		{"b.org", application.Revoked, []string{"a.org"}}, {"a.org", application.Revoked, nil},
	} {
		if err := store.change(1000, application.Change{Application: "agent", Host: tc.host, Answer: tc.answer}); err != nil {
			t.Fatal(err)
		}
		given, err := store.of(1000)
		if _, there := given["agent"]; err != nil || !slices.Equal(given["agent"].Hosts, tc.want) || there != (tc.want != nil) {
			t.Errorf("after %s %s: got %+v, %v", tc.host, tc.answer, given, err)
		}
	}
}
