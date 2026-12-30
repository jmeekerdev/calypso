package applications

import (
	"errors"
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
	r.users[id]++
	return path, func() error { return r.release(id, path) }, nil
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
