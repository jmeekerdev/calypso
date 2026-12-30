package confine

import (
	"slices"
	"testing"
)

func TestPermissionsBringPackages(t *testing.T) {
	for _, test := range []struct {
		application Application
		want        []string
	}{
		{Application{}, nil},
		{Application{Sound: true}, []string{"pipewire-alsa"}},
		{Application{Graphics: true, Sound: true}, []string{"opengl-driver", "vulkan-driver", "libva-driver", "pipewire-alsa"}},
	} {
		if got := (Spec{Application: test.application}).optional(); !slices.Equal(got, test.want) {
			t.Errorf("got %q, not %q", got, test.want)
		}
	}
}

func TestNothingIsHiddenTwice(t *testing.T) {
	got := outermost([]string{"/usr/local", "/usr/lib/a", "/usr/local/bin/b", "/usr/lib-c", "/usr/local", "/usr/lib/a/b/c"})
	if want := []string{"/usr/lib-c", "/usr/lib/a", "/usr/local"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
