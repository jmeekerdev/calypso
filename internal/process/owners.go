package process

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Owners returns a user namespace in which the files of one account belong to another one, for mounts that show them like that.
func Owners(uid, gid, other uint32) (*os.File, error) {
	// A namespace needs a process to begin with. This one ends as soon as it finds nothing to read.
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, errors.Join(err, reader.Close(), writer.Close())
	}
	command := ownCopy([]*os.File{reader, null}, &syscall.SysProcAttr{
		Cloneflags:  syscall.CLONE_NEWUSER,
		UidMappings: []syscall.SysProcIDMap{{ContainerID: int(uid), HostID: int(other), Size: 1}},
		GidMappings: []syscall.SysProcIDMap{{ContainerID: int(gid), HostID: int(other), Size: 1}},
	})
	err = command.Start()
	_, _ = null.Close(), reader.Close()
	if err != nil {
		return nil, errors.Join(err, writer.Close())
	}
	namespace, err := os.Open(fmt.Sprintf("/proc/%d/ns/user", command.Process.Pid))
	err = errors.Join(err, writer.Close())
	_ = command.Wait() // It fails, because there was nothing to start.
	return namespace, err
}
