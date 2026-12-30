package pipewire

import (
	"encoding/binary"
	"net"
	"syscall"
	"testing"
	"time"

	"github.com/jmeekerdev/calypso/internal/testsockets"
)

func TestValuesAreNestedOnlyAsFarAsNeeded(t *testing.T) {
	const levels = largestSize / valueHeader
	data := make([]byte, 0, levels*valueHeader)
	for level := range levels {
		data = binary.NativeEndian.AppendUint32(data, uint32((levels-level-1)*valueHeader))
		data = binary.NativeEndian.AppendUint32(data, typeStruct)
	}
	if _, _, err := fields(data); err == nil {
		t.Error("accepted structures without end")
	}
}

// FuzzAnswers plays a PipeWire that says anything.
func FuzzAnswers(f *testing.F) {
	f.Add(append(offer(manager), message(core, coreDone, 0, structure(integer(core), integer(1)))...))
	f.Add(message(core, coreError, 0, structure(integer(0), integer(0), integer(-1), text("no"))))
	f.Add(append(message(registry, registryGlobal, 0, structure(integer(4), integer(0), text(metadataKind), integer(3), dictionary(metadataName, "calypso"))),
		property(firstMetadata, "app-notes-1", asking)...))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = fields(data)
		for _, use := range []func(*net.UnixConn){
			func(socket *net.UnixConn) {
				c := client{socket: socket}
				_, _ = c.find(manager)
			},
			func(socket *net.UnixConn) {
				a := answerer{client: client{socket: socket}, instance: "app-notes-1", allowed: func() bool { return false }, next: firstMetadata}
				for a.handle() == nil {
					continue
				}
			},
		} {
			ours, theirs := testsockets.Pair(t, syscall.SOCK_STREAM)
			_, _ = theirs.Write(data)
			_ = theirs.CloseWrite()
			_ = ours.SetDeadline(time.Now().Add(timeout))
			use(ours)
			_, _ = ours.Close(), theirs.Close()
		}
	})
}
