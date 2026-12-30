// Package application is how the program that stands in place of an isolated application asks the daemon to start the real one.
package application

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"syscall"
)

const (
	// largestMessage leaves enough room for long arguments. The kernel allows a little more.
	largestMessage = 128 << 10
	mostFiles      = 253 // The kernel does not allow more.
	descriptorSize = 4
)

// Connection exchanges messages that can carry files. The kernel keeps them apart.
type Connection struct{ socket *net.UnixConn }

// NewConnection expects a socket of the kind "unixpacket".
func NewConnection(socket *net.UnixConn) Connection { return Connection{socket} }

// Close ends the connection. The other side notices it.
func (c Connection) Close() error { return c.socket.Close() }

// Send passes on copies of the files.
func (c Connection) Send(message any, files ...*os.File) error {
	data, err := json.Marshal(message)
	if err != nil {
		return err
	}
	if len(data) > largestMessage {
		return errors.New("the arguments are too long for an isolated application")
	}
	var descriptors []int
	for _, file := range files {
		descriptors = append(descriptors, int(file.Fd()))
	}
	var rights []byte
	if len(descriptors) > 0 {
		rights = syscall.UnixRights(descriptors...)
	}
	_, _, err = c.socket.WriteMsgUnix(data, rights, nil)
	return err
}

// Receive returns the files that came with the message. They belong to the caller.
func (c Connection) Receive(message any) ([]*os.File, error) {
	data, rights := make([]byte, largestMessage), make([]byte, syscall.CmsgSpace(mostFiles*descriptorSize))
	n, size, flags, _, err := c.socket.ReadMsgUnix(data, rights)
	if err != nil {
		return nil, err
	}
	files, err := received(rights[:size])
	switch {
	case err != nil:
	case flags&(syscall.MSG_TRUNC|syscall.MSG_CTRUNC) != 0:
		err = errors.New("the message is too long")
	default:
		err = json.Unmarshal(data[:n], message)
	}
	if err != nil {
		CloseAll(files)
		return nil, err
	}
	return files, nil
}

func received(rights []byte) (files []*os.File, err error) {
	messages, err := syscall.ParseSocketControlMessage(rights)
	if err != nil {
		return nil, err
	}
	for _, message := range messages {
		descriptors, err := syscall.ParseUnixRights(&message)
		if err != nil {
			continue // It carries something else.
		}
		for _, descriptor := range descriptors {
			files = append(files, os.NewFile(uintptr(descriptor), "received"))
		}
	}
	return files, nil
}

// Expect receives a message that must come with a number of files.
func (c Connection) Expect(message any, count int) ([]*os.File, error) {
	files, err := c.Receive(message)
	if err == nil && len(files) != count {
		CloseAll(files)
		return nil, errors.New("the message has another number of files than expected")
	}
	return files, err
}

// CloseAll releases files that were received.
func CloseAll(files []*os.File) {
	for _, file := range files {
		_ = file.Close()
	}
}
