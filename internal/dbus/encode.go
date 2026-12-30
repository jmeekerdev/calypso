package dbus

import (
	"encoding/binary"
	"fmt"
	"math"
)

var order = binary.LittleEndian

// encoder appends values. Alignment counts from the start of the buffer.
type encoder struct{ data []byte }

func (e *encoder) align(multiple int) {
	for len(e.data)%multiple != 0 {
		e.data = append(e.data, 0)
	}
}

// encodeAll appends one value for each type of the signature.
func (e *encoder) encodeAll(signature string, values []any) error {
	for _, value := range values {
		if signature == "" {
			return fmt.Errorf("more values than types: %w", errSignature)
		}
		first, rest, err := next(signature)
		if err != nil {
			return err
		}
		if err := e.encode(first, value); err != nil {
			return err
		}
		signature = rest
	}
	if signature != "" {
		return fmt.Errorf("no value for %q: %w", signature, errSignature)
	}
	return nil
}

func (e *encoder) encode(signature string, value any) error {
	e.align(alignment(signature[0]))
	switch signature[0] {
	case 'a':
		return e.array(signature[1:], value)
	case '(':
		if fields, ok := value.(Struct); ok {
			return e.encodeAll(signature[1:len(signature)-1], fields)
		}
	case '{':
		if entry, ok := value.(Entry); ok {
			return e.encodeAll(signature[1:len(signature)-1], []any{entry.Key, entry.Value})
		}
	case 'v':
		if variant, ok := value.(Variant); ok {
			return e.variant(variant)
		}
	case 's', 'o', 'g':
		return e.text(signature[0], value)
	default:
		return e.number(signature[0], value)
	}
	return mismatch(signature, value)
}

func mismatch(signature string, value any) error {
	return fmt.Errorf("a value of type %T does not fit %q", value, signature)
}

func (e *encoder) array(element string, value any) error {
	values, ok := value.([]any)
	if !ok {
		return mismatch("a"+element, value)
	}
	position := len(e.data)
	e.data = order.AppendUint32(e.data, 0)
	e.align(alignment(element[0]))
	start := len(e.data)
	for _, item := range values {
		if element[0] == '{' {
			e.align(alignment('{'))
		}
		if err := e.encode(element, item); err != nil {
			return err
		}
	}
	order.PutUint32(e.data[position:], uint32(len(e.data)-start))
	return nil
}

func (e *encoder) variant(v Variant) error {
	if length, err := measure(string(v.Signature), 0); err != nil || length != len(v.Signature) {
		return errSignature
	}
	if err := e.text('g', v.Signature); err != nil {
		return err
	}
	return e.encode(string(v.Signature), v.Value)
}

func (e *encoder) text(kind byte, value any) error {
	switch text := value.(type) {
	case string:
		if kind == 's' {
			e.data = order.AppendUint32(e.data, uint32(len(text)))
			e.data = append(append(e.data, text...), 0)
			return nil
		}
	case ObjectPath:
		if kind == 'o' {
			e.data = order.AppendUint32(e.data, uint32(len(text)))
			e.data = append(append(e.data, text...), 0)
			return nil
		}
	case Signature:
		if kind == 'g' && len(text) <= math.MaxUint8 {
			e.data = append(append(append(e.data, byte(len(text))), text...), 0)
			return nil
		}
	}
	return mismatch(string(kind), value)
}

func bit(value bool) uint32 {
	if value {
		return 1
	}
	return 0
}

func (e *encoder) number(kind byte, value any) error {
	want := byte(0)
	switch n := value.(type) {
	case byte:
		want, e.data = 'y', append(e.data, n)
	case bool:
		want, e.data = 'b', order.AppendUint32(e.data, bit(n))
	case int16:
		want, e.data = 'n', order.AppendUint16(e.data, uint16(n))
	case uint16:
		want, e.data = 'q', order.AppendUint16(e.data, n)
	case int32:
		want, e.data = 'i', order.AppendUint32(e.data, uint32(n))
	case uint32:
		want, e.data = 'u', order.AppendUint32(e.data, n)
	case File:
		want, e.data = 'h', order.AppendUint32(e.data, uint32(n))
	case int64:
		want, e.data = 'x', order.AppendUint64(e.data, uint64(n))
	case uint64:
		want, e.data = 't', order.AppendUint64(e.data, n)
	case float64:
		want, e.data = 'd', order.AppendUint64(e.data, math.Float64bits(n))
	}
	if want != kind {
		return mismatch(string(kind), value)
	}
	return nil
}
