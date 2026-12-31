package applications

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

func TestSettingsFollowPermissions(t *testing.T) {
	for name, permission := range map[string]policy.Permission{
		"resolv.conf": policy.NetworkClient, "ssl/certs": policy.NetworkClient, "ssl/trust-source": policy.NetworkClient, "hosts": policy.NetworkServer, "alsa": policy.AudioPlayback,
	} {
		if slices.Contains(settings(policy.Application{}), name) {
			t.Errorf("every application sees %s", name)
		}
		if !slices.Contains(settings(policy.Application{Permissions: []policy.Permission{permission}}), name) {
			t.Errorf("%s does not show %s", permission, name)
		}
	}
	for _, list := range [][]string{basicSettings, networkSettings, soundSettings} {
		for _, secret := range []string{"nixos", "subuid", "machine-id", "hostname", "passwd"} {
			if slices.Contains(list, secret) {
				t.Errorf("%s is shown", secret)
			}
		}
	}
}

func TestApplicationsDoNotKnowTheMachine(t *testing.T) {
	first, second := ownFiles(policy.Application{}, 0x78000001), ownFiles(policy.Application{}, 0x78000002)
	if id := strings.TrimSpace(first["/etc/machine-id"]); len(id) != 32 || first["/etc/machine-id"] == second["/etc/machine-id"] {
		t.Errorf("the machine has the ID %q", id)
	}
	if first["/etc/hosts"] == "" {
		t.Error("localhost has no address without a network")
	}
	online := ownFiles(policy.Application{Permissions: []policy.Permission{policy.NetworkClient}}, 0x78000001)
	if online["/etc/hosts"] != "" {
		t.Error("names in the network differ from those of the machine")
	}
}

func TestPackagesOfTheDistributionAreInUsr(t *testing.T) {
	p := policy.Application{Package: "/a", Packages: []string{"notes"}}
	want := []string{"PATH=/usr/bin:/bin", "XDG_DATA_DIRS=/usr/share"}
	if got := systemEnvironment(p, "", nil); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	s := spec(p, application.Request{Program: "notes"}, places{})
	if !slices.Equal(s.Command, []string{"/usr/bin/notes"}) || !slices.Equal(s.Packages, p.Packages) {
		t.Errorf("got %q with %q", s.Command, s.Packages)
	}
}

func TestProgramsOfTheDistributionCanBeInOpt(t *testing.T) {
	p := policy.Application{Package: t.TempDir(), Packages: []string{"music"}}
	link := filepath.Join(p.Package, "bin/music")
	if err := errors.Join(os.Mkdir(filepath.Dir(link), 0o700), os.Symlink("/opt/music/start", link)); err != nil {
		t.Fatal(err)
	}
	if got := spec(p, application.Request{Program: "music"}, places{}).Command; !slices.Equal(got, []string{"/opt/music/start"}) {
		t.Errorf("got %q", got)
	}
	p.Packages = nil
	if got := spec(p, application.Request{Program: "music"}, places{}).Command; !slices.Equal(got, []string{link}) {
		t.Errorf("without packages: got %q", got)
	}
}

func TestOnlySoundBringsWhatLeadsToPipeWire(t *testing.T) {
	for permission, want := range map[policy.Permission]bool{policy.AudioPlayback: true, policy.Microphone: true, policy.GPUGraphics: false} {
		p := policy.Application{Permissions: []policy.Permission{permission}}
		if got := spec(p, application.Request{}, places{}).Sound; got != want {
			t.Errorf("%s: got %v", permission, got)
		}
	}
}

func TestSharedDataIsOptional(t *testing.T) {
	p := policy.Application{Package: "/a"}
	if got := systemEnvironment(p, "", nil); !slices.Contains(got, "XDG_DATA_DIRS=/a/share:/usr/share") {
		t.Errorf("got %q", got)
	}
	if got := systemEnvironment(p, "/b", nil); !slices.Contains(got, "XDG_DATA_DIRS=/a/share:/b/share") || !slices.Contains(got, "LOCALE_ARCHIVE=/b/lib/locale/locale-archive") {
		t.Errorf("got %q", got)
	}
}
