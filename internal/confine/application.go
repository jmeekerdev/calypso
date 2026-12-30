package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/mounts"
)

// storeFiles creates them where the program cannot change them, because the root is protected in the end.
func (s Spec) storeFiles(root string) error {
	for path, content := range s.Files {
		stored := root + path
		if err := errors.Join(os.MkdirAll(filepath.Dir(stored), 0o755), os.WriteFile(stored, []byte(content), 0o600), os.Chmod(stored, 0o444)); err != nil {
			return err
		}
	}
	return nil
}

func (s Spec) show(root string) error {
	for _, shown := range s.Shown {
		target := root + shown.Target
		err := os.MkdirAll(filepath.Dir(target), 0o755)
		if shown.Directory {
			err = errors.Join(err, os.MkdirAll(target, 0o755))
		} else {
			err = errors.Join(err, os.WriteFile(target, nil, 0o600))
		}
		if err := errors.Join(err, mounts.Bind(shown.Source, target)); err != nil {
			return err
		}
	}
	return nil
}

// showGraphics adds the devices that can only draw, and their drivers. Those that control screens stay hidden.
func (s Spec) showGraphics(root string) error {
	if !s.Graphics {
		return nil
	}
	devices, err := filepath.Glob("/dev/dri/renderD*")
	if err != nil {
		return err
	}
	for _, path := range devices {
		if err := errors.Join(os.MkdirAll(filepath.Dir(root+path), 0o755), os.WriteFile(root+path, nil, 0o600), mounts.Bind(path, root+path)); err != nil {
			return fmt.Errorf("show the graphics card: %w", err)
		}
	}
	for _, path := range driverLinks {
		if err := copyLink(path, root+path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// firstLent is the number of the first open copy that the program has inherited for Lent.
func (s Spec) firstLent() int {
	if s.Listens {
		return socketFile + 1
	}
	return socketFile
}

// keepFiles keeps what is inherited from the program itself. A socket gets another number later.
func (s Spec) keepFiles() {
	for number := socketFile; number < s.firstLent()+len(s.Lent); number++ {
		syscall.CloseOnExec(number)
	}
}

func (s Spec) showLent(root string) error {
	for i, lent := range s.Lent {
		mount := mounts.Received(os.NewFile(uintptr(s.firstLent()+i), "lent"))
		file, place := mounts.Lent{Mount: mount, Directory: lent.Directory}, mounts.Lent.Show
		if lent.Covers {
			place = mounts.Lent.Cover
		}
		err := place(file, root+lent.Path)
		if err := errors.Join(err, mount.Close()); err != nil {
			return err
		}
	}
	return nil
}
