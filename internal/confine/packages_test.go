package confine

import (
	"slices"
	"testing"
)

func TestNothingIsHiddenTwice(t *testing.T) {
	got := outermost([]string{"/usr/local", "/usr/lib/a", "/usr/local/bin/b", "/usr/lib-c", "/usr/local", "/usr/lib/a/b/c"})
	if want := []string{"/usr/lib-c", "/usr/lib/a", "/usr/local"}; !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}
