package applications

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/runtimedir"
)

// runtime has directories in memory, each of which all running copies of an application share.
type runtime struct {
	dir   string
	mutex sync.Mutex // Protects users.
	users map[uint32]int
}

// open returns the directory of an application, and the function that gives it back.
func (r *runtime) open(id uint32) (path string, release func() error, err error) {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	path = filepath.Join(r.dir, strconv.FormatUint(uint64(id), 10))
	if err := runtimedir.Create(path, id, id); err != nil {
		return "", nil, err
	}
	if err := markPortal(path); err != nil {
		return "", nil, err
	}
	r.users[id]++
	return path, func() error { return r.release(id, path) }, nil
}

// portalMark is a file by which xdg-open and toolkits know that files and links open through the portal.
const portalMark = "flatpak-info"

// markPortal leaves alone what is already there, because the directory belongs to the application, which may run already.
func markPortal(dir string) error {
	mark, err := os.OpenFile(filepath.Join(dir, portalMark), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return mark.Close()
}

func (r *runtime) release(id uint32, path string) error {
	r.mutex.Lock()
	defer r.mutex.Unlock()
	if r.users[id]--; r.users[id] > 0 {
		return nil
	}
	delete(r.users, id)
	return errors.Join(syscall.Unmount(path, syscall.MNT_DETACH), os.Remove(path))
}
