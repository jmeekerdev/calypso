// Package terminal creates terminals for isolated programs, and connects them with that of the user.
package terminal

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// Requests to terminals, from asm-generic/ioctls.h.
const (
	setControlling = 0x540e     // TIOCSCTTY
	getSize        = 0x5413     // TIOCGWINSZ
	setSize        = 0x5414     // TIOCSWINSZ
	getNumber      = 0x80045430 // TIOCGPTN
	setLock        = 0x40045431 // TIOCSPTLCK
)

// Size matches struct winsize.
type Size struct {
	Rows    uint16 `json:"rows"`
	Columns uint16 `json:"columns"`
	// Width and Height are in pixels, for programs that show pictures.
	Width  uint16 `json:"width"`
	Height uint16 `json:"height"`
}

// Streams tells which of a program's three files are a terminal.
type Streams struct {
	Input  bool `json:"input"`
	Output bool `json:"output"`
	Errors bool `json:"errors"`
	Size   Size `json:"size"`
}

// Of returns nothing if the output is not a terminal, because then somebody else may use it, such as a pager.
func Of(input, output, problems *os.File) *Streams {
	size, err := SizeOf(output)
	if err != nil {
		return nil
	}
	return &Streams{Input: Is(input), Output: true, Errors: Is(problems), Size: size}
}

// Is reports whether a file is a terminal.
func Is(file *os.File) bool {
	_, err := SizeOf(file)
	return err == nil
}

// Create makes a terminal from those that belong to this view of files. The program uses one end, and whoever plays the user the other.
func Create(size Size, uid, gid uint32) (user, program *os.File, err error) {
	user, err = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		return nil, nil, err
	}
	program, err = open(user, size)
	if err == nil {
		err = program.Chown(int(uid), int(gid))
	}
	if err != nil {
		_ = user.Close()
		if program != nil {
			_ = program.Close()
		}
		return nil, nil, fmt.Errorf("create a terminal: %w", err)
	}
	return user, program, nil
}

func open(user *os.File, size Size) (*os.File, error) {
	var unlocked, number int32
	if err := request(user, setLock, unsafe.Pointer(&unlocked)); err != nil {
		return nil, err
	}
	if err := request(user, getNumber, unsafe.Pointer(&number)); err != nil {
		return nil, err
	}
	if err := Resize(user, size); err != nil {
		return nil, err
	}
	return os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
}

// Control makes the terminal that of this session, so that keys like Ctrl+C reach its programs.
func Control(program *os.File) error {
	if _, _, code := syscall.Syscall(syscall.SYS_IOCTL, program.Fd(), setControlling, 0); code != 0 {
		return fmt.Errorf("use the terminal: %w", code)
	}
	return nil
}

// SizeOf fails if the file is not a terminal.
func SizeOf(file *os.File) (size Size, err error) {
	err = request(file, getSize, unsafe.Pointer(&size))
	return size, err
}

// Resize also tells the programs that use the terminal.
func Resize(file *os.File, size Size) error { return request(file, setSize, unsafe.Pointer(&size)) }

// request keeps the file as it is, because Fd would make reads from it block forever.
func request(file *os.File, number uintptr, value unsafe.Pointer) error {
	raw, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var code syscall.Errno
	err = raw.Control(func(fd uintptr) {
		_, _, code = syscall.Syscall(syscall.SYS_IOCTL, fd, number, uintptr(value))
	})
	runtime.KeepAlive(file)
	if err == nil && code != 0 {
		err = code
	}
	return err
}
