package terminal

import (
	"os"
	"syscall"
	"unsafe"
)

// Raw passes on each key as it is, and returns the settings from before. Those of the program's own terminal count instead.
func Raw(file *os.File) (before syscall.Termios, err error) {
	if err := request(file, syscall.TCGETS, unsafe.Pointer(&before)); err != nil {
		return before, err
	}
	return before, Restore(file, raw(before))
}

// Restore applies settings.
func Restore(file *os.File, settings syscall.Termios) error {
	return request(file, syscall.TCSETS, unsafe.Pointer(&settings))
}

// raw does the same as cfmakeraw of the C library.
func raw(settings syscall.Termios) syscall.Termios {
	settings.Iflag &^= syscall.IGNBRK | syscall.BRKINT | syscall.PARMRK | syscall.ISTRIP | syscall.INLCR | syscall.IGNCR | syscall.ICRNL | syscall.IXON
	settings.Oflag &^= syscall.OPOST
	settings.Lflag &^= syscall.ECHO | syscall.ECHONL | syscall.ICANON | syscall.ISIG | syscall.IEXTEN
	settings.Cflag &^= syscall.CSIZE | syscall.PARENB
	settings.Cflag |= syscall.CS8
	settings.Cc[syscall.VMIN], settings.Cc[syscall.VTIME] = 1, 0
	return settings
}
