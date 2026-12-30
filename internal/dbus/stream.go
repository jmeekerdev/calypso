package dbus

import (
	"bufio"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// mostFiles is how many files the kernel lets travel at once.
const mostFiles = 253

// Packet is a message whose values stay encoded, for programs that pass messages on.
type Packet struct {
	Message
	Content []byte
}

// Pack encodes the values of a message.
func Pack(m Message) (Packet, error) {
	var body encoder
	err := body.encodeAll(string(m.Signature), m.Body)
	m.Body = nil
	return Packet{Message: m, Content: body.data}, err
}

// Values decodes the content, which must have nothing else.
func (p Packet) Values() ([]any, error) {
	d := decoder{data: p.Content, order: order}
	return d.complete(string(p.Signature))
}

// Replace encodes other values in place of the content. The files stay.
func (p *Packet) Replace(signature Signature, values []any) error {
	other, err := Pack(Message{Signature: signature, Body: values})
	if err == nil {
		p.Signature, p.Content = signature, other.Content
	}
	return err
}

// Close releases the files.
func (p Packet) Close() {
	for _, file := range p.Files {
		_ = file.Close()
	}
}

// Stream carries messages together with their files. One goroutine can receive while others send.
type Stream struct {
	socket  *net.UnixConn
	input   *bufio.Reader
	files   []*os.File // They have arrived, but not yet the end of the message that they belong to.
	writing sync.Mutex
}

// NewStream takes over a socket on which nobody has said anything yet.
func NewStream(socket *net.UnixConn) *Stream {
	s := &Stream{socket: socket}
	s.input = bufio.NewReader(fileReader{s})
	return s
}

// Close also ends a Receive that waits.
func (s *Stream) Close() error { return s.socket.Close() }

// Release closes the files of messages that never became complete, after the last Receive.
func (s *Stream) Release() {
	Packet{Message: Message{Files: s.files}}.Close()
	s.files = nil
}

// fileReader keeps the files that arrive with the data.
type fileReader struct{ stream *Stream }

func (r fileReader) Read(data []byte) (int, error) {
	rights := make([]byte, syscall.CmsgSpace(mostFiles*4))
	n, size, flags, _, err := r.stream.socket.ReadMsgUnix(data, rights)
	if err != nil {
		return 0, err
	}
	files, err := receivedFiles(rights[:size])
	r.stream.files = append(r.stream.files, files...)
	if err == nil && (flags&syscall.MSG_CTRUNC != 0 || len(r.stream.files) > mostFiles) {
		err = errors.New("too many files")
	}
	return n, err
}

func receivedFiles(rights []byte) (files []*os.File, err error) {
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

// Receive waits for the next message.
func (s *Stream) Receive() (Packet, error) {
	m, d, err := readHeader(s.input)
	if err != nil {
		return Packet{}, err
	}
	if d.order != order {
		return Packet{}, errors.New("the message comes from another kind of machine")
	}
	count := int(m.files)
	if count > len(s.files) {
		return Packet{}, errors.New("the files of a message are missing")
	}
	if count > 0 {
		m.Files = s.files[:count:count]
	}
	s.files = s.files[count:]
	return Packet{Message: m, Content: d.data}, nil
}

// Send leaves the files open.
func (s *Stream) Send(p Packet) error {
	p.files = uint32(len(p.Files))
	data, err := p.encodeWith(p.Content)
	if err != nil {
		return err
	}
	s.writing.Lock()
	defer s.writing.Unlock()
	return writeWithFiles(s.socket, data, p.Files)
}

func writeWithFiles(socket *net.UnixConn, data []byte, files []*os.File) error {
	if len(files) == 0 {
		_, err := socket.Write(data)
		return err
	}
	numbers := make([]int, len(files))
	for i, file := range files {
		numbers[i] = int(file.Fd())
	}
	sent, _, err := socket.WriteMsgUnix(data, syscall.UnixRights(numbers...), nil)
	if err == nil && sent < len(data) {
		_, err = socket.Write(data[sent:])
	}
	return err
}

// Join introduces this side to a bus and returns the identity of the bus.
func (s *Stream) Join() (identity string, err error) { return authenticate(s.socket, s.input) }

// Admit lets the other side in as if this was the bus with an identity. Who may connect is up to the caller.
func (s *Stream) Admit(identity string) error {
	if err := s.socket.SetDeadline(time.Now().Add(callTimeout)); err != nil {
		return err
	}
	if first, err := s.input.ReadByte(); err != nil || first != 0 {
		return errors.Join(errDamaged, err)
	}
	for {
		line, err := s.input.ReadSlice('\n')
		if err != nil {
			return err
		}
		command := strings.TrimSuffix(string(line), "\r\n")
		if command == "BEGIN" {
			return s.socket.SetDeadline(time.Time{})
		}
		if _, err := fmt.Fprintf(s.socket, "%s\r\n", answerLine(command, identity)); err != nil {
			return err
		}
	}
}

// answerLine accepts what the other side says about itself, because the kernel has already decided that it may connect.
func answerLine(command, identity string) string {
	words := strings.Fields(command)
	switch {
	case command == "AUTH EXTERNAL":
		return "DATA"
	case len(words) == 3 && words[0] == "AUTH" && words[1] == "EXTERNAL", len(words) > 0 && words[0] == "DATA":
		return "OK " + identity
	case command == "NEGOTIATE_UNIX_FD":
		return "AGREE_UNIX_FD"
	case len(words) > 0 && (words[0] == "AUTH" || words[0] == "CANCEL" || words[0] == "ERROR"):
		return "REJECTED EXTERNAL"
	default:
		return `ERROR "unknown command"`
	}
}
