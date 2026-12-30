package accounts

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOnlySessionsOfUsersBelongToThem(t *testing.T) {
	for membership, want := range map[string]uint32{
		"0::/user.slice/user-1000.slice/session-2.scope\n":                               1000,
		"0::/user.slice/user-1001.slice/user@1001.service/app.slice/x.scope\n":           1001,
		"1:name=systemd:/x\n0::/user.slice/user-1000.slice/session-2.scope\n":            1000,
		"0::/system.slice/calypsod.service/app-notes-1\n":                                0,
		"0::/system.slice/calypsod.service/user.slice/user-1000.slice/session-2.scope\n": 0,
		"0::/../user.slice/user-1000.slice/session-2.scope\n":                            0,
		"0::/user.slice/user-1000.slice\n":                                               0,
		"0::/user.slice/user-x.slice/session-2.scope\n":                                  0,
		"1:name=systemd:/user.slice/user-1000.slice/session-2.scope\n":                   0,
		"": 0,
	} {
		if got, err := sessionUser(membership); got != want || (err == nil) != (want != 0) {
			t.Errorf("%q: got %d, %v", membership, got, err)
		}
	}
}

func TestAccountsComeFromTheSystem(t *testing.T) {
	file := filepath.Join(t.TempDir(), "passwd")
	content := "broken\n+::::::\nann:x:1000:100:Ann:/home/ann:/run/current-system/sw/bin/fish\nweb:x:80:81::/var/empty:/run/current-system/sw/bin/nologin\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	ann, err := Find(file, 1000)
	if err != nil || ann.Name != "ann" || ann.GID != 100 || !ann.CanLogIn() {
		t.Errorf("got %+v, %v", ann, err)
	}
	if web, err := Find(file, 80); err != nil || web.CanLogIn() {
		t.Errorf("a service is a person: %+v, %v", web, err)
	}
	// The line that starts with a plus sign has no ID, which must not be taken for that of root.
	if u, err := Find(file, 0); err == nil {
		t.Errorf("found %+v", u)
	}
	if (User{}).CanLogIn() {
		t.Error("an account without a shell can log in")
	}
}
