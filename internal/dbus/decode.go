package dbus

import (
	"encoding/binary"
	"errors"
	"math"
	"unicode/utf8"
)

const (
	largestArray   = 64 << 20
	largestMessage = 128 << 20
	// mostValues bounds the memory, because structures take none in the message itself. It is enough for a picture of 1 MiB.
	mostValues = 1<<20 + 1<<10
)

var (
	errDamaged = errors.New("damaged message")
	errTooMany = errors.New("the message has too many values")
)

// decoder reads values. Alignment counts from the start of the data.
type decoder struct {
	data     []byte
	position int
	order    binary.ByteOrder
	depth    int
	values   int // How many it has read so far.
}

func (d *decoder) take(count int) ([]byte, error) {
	if count < 0 || count > len(d.data)-d.position {
		return nil, errDamaged
	}
	d.position += count
	return d.data[d.position-count : d.position], nil
}

func (d *decoder) align(multiple int) error {
	padding, err := d.take((multiple - d.position%multiple) % multiple)
	if err != nil {
		return err
	}
	for _, b := range padding {
		if b != 0 {
			return errDamaged
		}
	}
	return nil
}

func (d *decoder) decodeAll(signature string) ([]any, error) {
	var values []any
	for signature != "" {
		first, rest, err := next(signature)
		if err != nil {
			return nil, err
		}
		value, err := d.decode(first)
		if err != nil {
			return nil, err
		}
		values, signature = append(values, value), rest
	}
	return values, nil
}

// complete expects the values up to the end of the data.
func (d *decoder) complete(signature string) ([]any, error) {
	values, err := d.decodeAll(signature)
	if err == nil && d.position != len(d.data) {
		err = errDamaged
	}
	return values, err
}

func (d *decoder) decode(signature string) (any, error) {
	defer func() { d.depth-- }()
	// The innermost value is no level of its own.
	if d.depth++; d.depth > deepest+1 {
		return nil, errDamaged
	}
	if d.values++; d.values > mostValues {
		return nil, errTooMany
	}
	if err := d.align(alignment(signature[0])); err != nil {
		return nil, err
	}
	switch signature[0] {
	case 'a':
		return d.array(signature[1:])
	case '(':
		fields, err := d.decodeAll(signature[1 : len(signature)-1])
		return Struct(fields), err
	case '{':
		pair, err := d.decodeAll(signature[1 : len(signature)-1])
		if err != nil {
			return nil, err
		}
		return Entry{pair[0], pair[1]}, nil
	case 'v':
		return d.variant()
	case 's', 'o', 'g':
		return d.text(signature[0])
	default:
		return d.number(signature[0])
	}
}

func (d *decoder) array(element string) (any, error) {
	size, err := d.length()
	if err != nil || size > largestArray {
		return nil, errDamaged
	}
	if err := d.align(alignment(element[0])); err != nil {
		return nil, err
	}
	end := d.position + size
	if end > len(d.data) {
		return nil, errDamaged
	}
	values := []any{}
	for d.position < end {
		value, err := d.decode(element)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if d.position != end {
		return nil, errDamaged
	}
	return values, nil
}

func (d *decoder) variant() (any, error) {
	signature, err := d.text('g')
	if err != nil {
		return nil, err
	}
	text := string(signature.(Signature))
	if length, err := measure(text, 0); err != nil || length != len(text) {
		return nil, errDamaged
	}
	value, err := d.decode(text)
	return Variant{Signature(text), value}, err
}

func (d *decoder) length() (int, error) {
	raw, err := d.take(4)
	if err != nil {
		return 0, err
	}
	size := d.order.Uint32(raw)
	if size > largestMessage {
		return 0, errDamaged
	}
	return int(size), nil
}

func (d *decoder) text(kind byte) (any, error) {
	size := 0
	if kind == 'g' {
		raw, err := d.take(1)
		if err != nil {
			return nil, err
		}
		size = int(raw[0])
	} else {
		var err error
		if size, err = d.length(); err != nil {
			return nil, err
		}
	}
	raw, err := d.take(size + 1)
	if err != nil || raw[size] != 0 || !utf8.Valid(raw) {
		return nil, errDamaged
	}
	switch text := string(raw[:size]); kind {
	case 'o':
		return ObjectPath(text), nil
	case 'g':
		return Signature(text), nil
	default:
		return text, nil
	}
}

func (d *decoder) number(kind byte) (any, error) {
	size := alignment(kind)
	raw, err := d.take(size)
	if err != nil {
		return nil, err
	}
	switch kind {
	case 'y':
		return raw[0], nil
	case 'b':
		if value := d.order.Uint32(raw); value <= 1 {
			return value == 1, nil
		}
		return nil, errDamaged
	case 'n':
		return int16(d.order.Uint16(raw)), nil
	case 'q':
		return d.order.Uint16(raw), nil
	case 'i':
		return int32(d.order.Uint32(raw)), nil
	case 'u':
		return d.order.Uint32(raw), nil
	case 'h':
		return File(d.order.Uint32(raw)), nil
	case 'x':
		return int64(d.order.Uint64(raw)), nil
	case 't':
		return d.order.Uint64(raw), nil
	default:
		return math.Float64frombits(d.order.Uint64(raw)), nil
	}
}
