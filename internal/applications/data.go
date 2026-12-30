package applications

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/policy"
)

// data has a directory for each application of each user. Its owner is the ID of that application, so both stay together.
type data struct {
	dir   string
	mutex sync.Mutex
}

// open returns the directory and the ID, which it creates for a new application.
func (d *data) open(user uint32, application string) (path string, id uint32, err error) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	path = filepath.Join(d.dir, strconv.FormatUint(uint64(user), 10), application)
	// Only root can enter the parents, so nobody can swap the directories below.
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.Chmod(d.dir, 0o700)); err != nil {
		return "", 0, err
	}
	if err := os.Mkdir(path, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", 0, err
	}
	if id, err = ownerOf(path); err != nil || isApplication(id) {
		return path, id, err
	}
	taken, err := d.taken()
	if err != nil {
		return "", 0, err
	}
	if id, err = nextID(taken); err != nil {
		return "", 0, err
	}
	return path, id, os.Lchown(path, int(id), int(id))
}

func (d *data) taken() (ids []uint32, err error) {
	paths, err := filepath.Glob(filepath.Join(d.dir, "*", "*"))
	if err != nil {
		return nil, err
	}
	for _, path := range paths {
		id, err := ownerOf(path)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func ownerOf(path string) (uint32, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	return info.Sys().(*syscall.Stat_t).Uid, nil
}

func isApplication(id uint32) bool {
	return id >= policy.FirstApplicationID && id <= policy.LastApplicationID
}

// nextID follows the highest one in use, so that one is not soon used again after its data was removed.
func nextID(taken []uint32) (uint32, error) {
	next := policy.FirstApplicationID
	for _, id := range taken {
		if isApplication(id) {
			next = max(next, id+1)
		}
	}
	if !isApplication(next) {
		return 0, errors.New("there are too many applications")
	}
	return next, nil
}
