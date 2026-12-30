package pipewire

import (
	"encoding/binary"
	"errors"
)

// Types of values in messages.
const (
	typeInt    = 4
	typeString = 8
	typeStruct = 14
	typeFile   = 18
)

const (
	valueHeader = 8
	unit        = 8 // Values fill multiples of this many bytes.
	// deepest is far more than the messages have that we understand.
	deepest = 16
)

var errDamaged = errors.New("PipeWire sent a damaged message")

func value(kind uint32, content []byte) []byte {
	data := binary.NativeEndian.AppendUint32(nil, uint32(len(content)))
	data = append(binary.NativeEndian.AppendUint32(data, kind), content...)
	return append(data, make([]byte, (unit-len(content)%unit)%unit)...)
}

func integer(n int32) []byte {
	return value(typeInt, binary.NativeEndian.AppendUint32(nil, uint32(n)))
}

// file is the position among the files that come with a message.
func file(position uint64) []byte {
	return value(typeFile, binary.NativeEndian.AppendUint64(nil, position))
}

func text(s string) []byte { return value(typeString, append([]byte(s), 0)) }

func structure(fields ...[]byte) []byte {
	var content []byte
	for _, field := range fields {
		content = append(content, field...)
	}
	return value(typeStruct, content)
}

// dictionary takes names and values in turn.
func dictionary(pairs ...string) []byte {
	fields := [][]byte{integer(int32(len(pairs) / 2))}
	for _, item := range pairs {
		fields = append(fields, text(item))
	}
	return structure(fields...)
}

// split returns the content of the first value, and what follows it.
func split(data []byte) (kind uint32, content, rest []byte, err error) {
	if len(data) < valueHeader {
		return 0, nil, nil, errDamaged
	}
	size := int(binary.NativeEndian.Uint32(data))
	kind, data = binary.NativeEndian.Uint32(data[4:]), data[valueHeader:]
	if size > len(data) {
		return 0, nil, nil, errDamaged
	}
	return kind, data[:size], data[min(len(data), (size+unit-1)/unit*unit):], nil
}

// fields returns integers and texts of a structure and of those within it, and leaves out all others.
func fields(data []byte) (numbers []int32, texts []string, err error) {
	kind, content, _, err := split(data)
	if err != nil || kind != typeStruct {
		return nil, nil, errDamaged
	}
	return read(content, 1)
}

// read takes the values one after the other.
func read(content []byte, depth int) (numbers []int32, texts []string, err error) {
	if depth > deepest {
		return nil, nil, errDamaged
	}
	for len(content) > 0 {
		var kind uint32
		var item []byte
		if kind, item, content, err = split(content); err != nil {
			return nil, nil, err
		}
		switch {
		case kind == typeInt && len(item) == 4:
			numbers = append(numbers, int32(binary.NativeEndian.Uint32(item)))
		case kind == typeString && len(item) > 0:
			texts = append(texts, string(item[:len(item)-1]))
		case kind == typeStruct:
			innerNumbers, innerTexts, err := read(item, depth+1)
			if err != nil {
				return nil, nil, err
			}
			numbers, texts = append(numbers, innerNumbers...), append(texts, innerTexts...)
		}
	}
	return numbers, texts, nil
}
