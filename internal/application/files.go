package application

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf8"
	"unsafe"

	"github.com/jmeekerdev/calypso/internal/layout"
)

// MostFiles is how many files one message can carry for an application.
const MostFiles = mostFiles - Streams - mostCurrent

// Argument is a file or directory that is named on the command line. The application finds it somewhere else.
type Argument struct {
	// Index is the position of the argument.
	Index int `json:"index"`
	// Path is where the person has it.
	Path string `json:"path"`
	// Link tells that the argument is written as a link.
	Link bool `json:"link"`
}

// From linux/openat2.h.
const (
	sysOpenat2       = 437
	resolveNoMagic   = 0x2
	resolveNoSymlink = 0x4
	pathOnly         = 0x200000 // O_PATH
	currentDirectory = -100     // AT_FDCWD
)

// OpenOwn opens a file only to pass it on. It must be there under exactly this path.
// Links are refused, because an application that can write to a directory could lead others somewhere else with them.
func OpenOwn(path string) (*os.File, error) {
	if err := CheckPath(path); err != nil {
		return nil, err
	}
	name, err := syscall.BytePtrFromString(path)
	if err != nil {
		return nil, err
	}
	how := struct{ flags, mode, resolve uint64 }{pathOnly | syscall.O_CLOEXEC, 0, resolveNoSymlink | resolveNoMagic}
	directory := currentDirectory
	fd, _, code := syscall.Syscall6(sysOpenat2, uintptr(directory), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&how)), unsafe.Sizeof(how), 0, 0)
	if code != 0 {
		return nil, &os.PathError{Op: "open", Path: path, Err: code}
	}
	return os.NewFile(fd, path), nil
}

// CheckPath accepts only complete paths of which no part is superfluous.
func CheckPath(path string) error {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path || strings.Contains(path, "\x00") {
		return fmt.Errorf("%q is not a complete path", path)
	}
	if !utf8.ValidString(path) {
		return fmt.Errorf("the name %q is not valid text", path)
	}
	return nil
}

// Inside returns where an application finds a file of its user. It is always the same, so that lists of recent files stay valid.
func Inside(path string) string {
	sum := sha256.Sum256([]byte(path))
	name := filepath.Base(path)
	if name == "/" {
		name = "system"
	}
	return filepath.Join(layout.ApplicationFiles, hex.EncodeToString(sum[:8]), name)
}

// Within returns where an application finds something in one of the directories that it has.
func Within(path string, files []string) (string, bool) {
	for _, file := range files {
		if rest, below := strings.CutPrefix(path, file+"/"); below {
			return filepath.Join(Inside(file), rest), true
		}
	}
	return "", false
}

// Outside is the reverse of Inside for something in one of the files and directories that an application has.
func Outside(path string, files []string) (string, bool) {
	for _, file := range files {
		inside := Inside(file)
		if path == inside {
			return file, true
		}
		if rest, below := strings.CutPrefix(path, inside+"/"); below {
			return filepath.Join(file, rest), true
		}
	}
	return "", false
}

// Link writes a path as a link.
func Link(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }

// FromLink returns the path of a link to a file on this machine.
func FromLink(link string) (string, bool) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "file" || u.Host != "" && u.Host != "localhost" || !filepath.IsAbs(u.Path) {
		return "", false
	}
	return u.Path, true
}

// Named finds files and directories among the arguments and opens them.
// A directory counts only if it is written like one, because its name could be anything else, too.
func Named(arguments []string) (named []Argument, files []*os.File, err error) {
	for i, argument := range arguments {
		path, link := FromLink(argument)
		if !link {
			if argument == "" || argument[0] == '-' || strings.Contains(argument, "://") {
				continue
			}
			path = argument
		}
		path, wanted := own(path)
		if !wanted {
			continue
		}
		file, err := OpenOwn(path)
		if err != nil {
			CloseAll(files)
			return nil, nil, err
		}
		named, files = append(named, Argument{Index: i, Path: path, Link: link}), append(files, file)
	}
	if len(files) > MostFiles {
		CloseAll(files)
		return nil, nil, errors.New("these are too many files for an isolated application")
	}
	return named, files, nil
}

// own returns the complete path of what belongs to a person. The files of the system are inside anyway.
func own(argument string) (string, bool) {
	path, err := filepath.Abs(argument)
	if err == nil {
		path, err = filepath.EvalSymlinks(path)
	}
	if err != nil || strings.HasPrefix(path, "/usr/") || strings.HasPrefix(argument, "/usr/") {
		return "", false
	}
	information, err := os.Stat(path)
	if err != nil {
		return "", false
	}
	if information.IsDir() {
		return path, argument == "." || argument == ".." || strings.Contains(argument, "/")
	}
	return path, information.Mode().IsRegular()
}
