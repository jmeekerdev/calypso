package dbus

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
)

// Kind says what a message is for.
type Kind byte

// Kinds of messages.
const (
	Call Kind = iota + 1
	Reply
	Failure
	Signal
)

const (
	protocolVersion = 1
	fixedHeader     = 16
	noReplyExpected = 1
	// passedOptions are not to start a program for a call, and that the caller can wait for a question to a person.
	passedOptions = 2 | 4
)

// Codes of the fields in a header.
const (
	fieldPath = iota + 1
	fieldInterface
	fieldMember
	fieldErrorName
	fieldReplySerial
	fieldDestination
	fieldSender
	fieldSignature
	fieldFiles
)

// Message is one unit of communication on the bus.
type Message struct {
	Kind        Kind
	Quiet       bool // The caller does not want a reply.
	Path        ObjectPath
	Interface   string
	Member      string
	ErrorName   string
	Destination string
	Sender      string
	Signature   Signature
	Body        []any
	// Files travel along. Values refer to them with File.
	Files []*os.File
	// Serial numbers the messages of a sender, and ReplyTo names the one that this message answers. Connection sets both.
	Serial  uint32
	ReplyTo uint32
	files   uint32
	options byte // Flags that only matter to the bus.
}

func (m Message) encode() ([]byte, error) {
	var body encoder
	if err := body.encodeAll(string(m.Signature), m.Body); err != nil {
		return nil, err
	}
	return m.encodeWith(body.data)
}

// encodeWith puts a header in front of a body that is encoded already.
func (m Message) encodeWith(body []byte) ([]byte, error) {
	flags := m.options
	if m.Quiet {
		flags |= noReplyExpected
	}
	header := encoder{data: []byte{'l', byte(m.Kind), flags, protocolVersion}}
	err := header.encodeAll("uua(yv)", []any{uint32(len(body)), m.Serial, m.fields()})
	header.align(8)
	return append(header.data, body...), err
}

func (m Message) fields() []any {
	var fields []any
	add := func(code byte, signature Signature, value any) {
		fields = append(fields, Struct{code, Variant{signature, value}})
	}
	if m.Path != "" {
		add(fieldPath, "o", m.Path)
	}
	for _, field := range []struct {
		code byte
		text string
	}{{fieldInterface, m.Interface}, {fieldMember, m.Member}, {fieldErrorName, m.ErrorName}, {fieldDestination, m.Destination}, {fieldSender, m.Sender}} {
		if field.text != "" {
			add(field.code, "s", field.text)
		}
	}
	if m.ReplyTo != 0 {
		add(fieldReplySerial, "u", m.ReplyTo)
	}
	if m.Signature != "" {
		add(fieldSignature, "g", m.Signature)
	}
	if m.files != 0 {
		add(fieldFiles, "u", m.files)
	}
	return fields
}

// readMessage waits for a complete message.
func readMessage(r io.Reader) (Message, error) {
	m, d, err := readHeader(r)
	if err != nil {
		return m, err
	}
	if m.Body, err = d.decodeAll(string(m.Signature)); err == nil && d.position != len(d.data) {
		err = errDamaged
	}
	return m, err
}

// readHeader returns a message without its values, which the decoder has.
func readHeader(r io.Reader) (Message, decoder, error) {
	var d decoder
	start := make([]byte, fixedHeader)
	if _, err := io.ReadFull(r, start); err != nil {
		return Message{}, d, err
	}
	switch start[0] {
	case 'l':
		d.order = binary.LittleEndian
	case 'B':
		d.order = binary.BigEndian
	default:
		return Message{}, d, errDamaged
	}
	bodySize, fieldsSize := d.order.Uint32(start[4:]), d.order.Uint32(start[12:])
	if start[3] != protocolVersion || bodySize > largestMessage || fieldsSize > largestArray {
		return Message{}, d, errDamaged
	}
	// The buffer grows with what really arrives, because anyone can announce a large message.
	content := bytes.NewBuffer(start)
	size := int64((int(fieldsSize)+7)&^7) + int64(bodySize)
	if _, err := io.CopyN(content, r, size); err != nil {
		return Message{}, d, err
	}
	d.data = content.Bytes()
	m, err := d.header()
	return m, d, err
}

// header leaves the decoder at the start of the body.
func (d *decoder) header() (Message, error) {
	flags := d.data[2]
	m := Message{Kind: Kind(d.data[1]), Quiet: flags&noReplyExpected != 0, options: flags & passedOptions, Serial: d.order.Uint32(d.data[8:])}
	d.position = fixedHeader - 4
	fields, err := d.decode("a(yv)")
	if err != nil {
		return m, err
	}
	for _, field := range fields.([]any) {
		pair := field.(Struct)
		if err := m.set(pair[0].(byte), pair[1].(Variant).Value); err != nil {
			return m, err
		}
	}
	err = d.align(8)
	d.data, d.position = d.data[d.position:], 0
	return m, err
}

// set ignores fields that a newer protocol may have.
func (m *Message) set(code byte, value any) error {
	ok := true
	switch code {
	case fieldPath:
		m.Path, ok = value.(ObjectPath)
	case fieldInterface:
		m.Interface, ok = value.(string)
	case fieldMember:
		m.Member, ok = value.(string)
	case fieldErrorName:
		m.ErrorName, ok = value.(string)
	case fieldReplySerial:
		m.ReplyTo, ok = value.(uint32)
	case fieldDestination:
		m.Destination, ok = value.(string)
	case fieldSender:
		m.Sender, ok = value.(string)
	case fieldSignature:
		m.Signature, ok = value.(Signature)
	case fieldFiles:
		m.files, ok = value.(uint32)
	}
	if !ok {
		return fmt.Errorf("field %d: %w", code, errDamaged)
	}
	return nil
}
