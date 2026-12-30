// Package watch notices when others change files.
package watch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const changes = syscall.IN_CLOSE_WRITE | syscall.IN_MOVED_TO | syscall.IN_DELETE

// Files returns a channel that receives a value after any of the files was changed. Their directories must exist.
func Files(paths ...string) (<-chan struct{}, error) {
	fd, events, err := listen()
	if err != nil {
		return nil, err
	}
	watched := map[string]bool{}
	directories := map[int32]string{}
	for _, path := range paths {
		watched[path] = true
		directory := filepath.Dir(path)
		id, err := syscall.InotifyAddWatch(fd, directory, changes)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("watch %s: %w", directory, err), events.Close())
		}
		directories[int32(id)] = directory
	}
	return follow(events, func(data []byte) bool { return concerns(data, directories, watched) }), nil
}

func listen() (int, *os.File, error) {
	fd, err := syscall.InotifyInit1(syscall.IN_CLOEXEC | syscall.IN_NONBLOCK)
	if err != nil {
		return 0, nil, fmt.Errorf("watch files: %w", err)
	}
	return fd, os.NewFile(uintptr(fd), "inotify"), nil
}

// follow passes on that there were interesting events, until they can no longer be read.
func follow(events *os.File, interesting func(data []byte) bool) <-chan struct{} {
	changed := make(chan struct{}, 1)
	go func() {
		defer func() { _ = events.Close() }()
		buffer := make([]byte, 16<<10)
		for {
			size, err := events.Read(buffer)
			if err != nil {
				return
			}
			if interesting(buffer[:size]) {
				select {
				case changed <- struct{}{}:
				default: // Nobody has looked at the last change yet.
				}
			}
		}
	}()
	return changed
}

// concerns reports whether one of the events is about a watched file.
func concerns(data []byte, directories map[int32]string, watched map[string]bool) bool {
	for len(data) >= syscall.SizeofInotifyEvent {
		event := (*syscall.InotifyEvent)(unsafe.Pointer(&data[0]))
		end := syscall.SizeofInotifyEvent + int(event.Len)
		name := strings.TrimRight(string(data[syscall.SizeofInotifyEvent:end]), "\x00")
		if watched[filepath.Join(directories[event.Wd], name)] {
			return true
		}
		data = data[end:]
	}
	return false
}
