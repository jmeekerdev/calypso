package watch_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/files"
	"github.com/jmeekerdev/calypso/internal/watch"
)

func TestOnlyWatchedFilesCount(t *testing.T) {
	one, two := filepath.Join(t.TempDir(), "one"), filepath.Join(t.TempDir(), "two")
	changed, err := watch.Files(one, two)
	if err != nil {
		t.Fatal(err)
	}
	replace := func(path string) {
		if err := files.Replace(path, strings.NewReader("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	replace(one + ".other")
	select {
	case <-changed:
		t.Error("noticed another file")
	case <-time.After(50 * time.Millisecond):
	}
	for name, change := range map[string]func(){
		"replace": func() { replace(two) }, "remove": func() { _ = os.Remove(two) },
	} {
		if name == "remove" {
			replace(two)
			<-changed
		}
		change()
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
			t.Fatalf("did not notice %s", name)
		}
	}
	if _, err := watch.Files("/missing/file"); err == nil {
		t.Error("accepted a directory that does not exist")
	}
}
