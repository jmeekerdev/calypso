package wayland

import (
	"syscall"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/testsockets"
)

// FuzzDesktop plays a desktop that says anything.
func FuzzDesktop(f *testing.F) {
	f.Add(append(message(registry, registryGlobal, number(23), text(manager), number(1)), message(listed, 0, number(0))...))
	f.Add(message(display, displayError, number(1), number(2), text("no")))
	f.Fuzz(func(t *testing.T, data []byte) {
		ours, theirs := testsockets.Pair(t, syscall.SOCK_STREAM)
		_, _ = theirs.Write(data)
		_ = theirs.CloseWrite()
		_ = ours.SetDeadline(time.Now().Add(timeout))
		_, _ = client{ours}.find(manager)
		_, _ = ours.Close(), theirs.Close()
	})
}
