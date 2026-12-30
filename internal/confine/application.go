package confine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/jmeekerdev/calypso/internal/mounts"
)

// ownFiles is where the content of Files is in the view.
const ownFiles = "/run/files"

// finish completes the files that the program sees.
func (s Spec) finish(root string) error {
	stored := root + ownFiles
	if len(s.Layers) > 0 {
		if err := mounts.At("overlay", root+"/usr", "overlay", syscall.MS_RDONLY|syscall.MS_NOSUID|syscall.MS_NODEV, s.layers(root)); err != nil {
			return err
		}
	}
	for path := range s.Files {
		if err := errors.Join(mounts.Bind(stored+path, root+path), mounts.Protect(root+path)); err != nil {
			return err
		}
	}
	return mounts.ProtectPrograms(root)
}

func (s Spec) layers(root string) string {
	var directories []string
	for _, layer := range s.Layers {
		directories = append(directories, root+layer)
	}
	return "lowerdir=" + strings.Join(append(directories, root+"/usr"), ":")
}

func (s Spec) storeFiles(root string) error {
	for path, content := range s.Files {
		stored := root + ownFiles + path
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

// showGraphics adds the devices that can only draw. Those that control screens stay hidden.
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
		err := mounts.Lent{Mount: mount, Directory: lent.Directory}.Show(root + lent.Path)
		if err := errors.Join(err, mount.Close()); err != nil {
			return err
		}
	}
	return nil
}
