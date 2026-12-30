package dbus

import (
	"errors"
	"strings"
)

// deepest is how far types may be nested. The specification allows 64 levels in total.
const deepest = 64

var errSignature = errors.New("invalid signature")

// next splits off the first complete type of a signature.
func next(signature string) (first, rest string, err error) {
	length, err := measure(signature, 0)
	if err != nil {
		return "", "", err
	}
	return signature[:length], signature[length:], nil
}

// measure returns the length of the first complete type.
func measure(signature string, depth int) (int, error) {
	if signature == "" || depth > deepest {
		return 0, errSignature
	}
	switch kind := signature[0]; {
	case strings.IndexByte("ybnqiuxtdsoghv", kind) >= 0:
		return 1, nil
	case kind == 'a':
		length, err := measureElement(signature[1:], depth+1)
		return length + 1, err
	case kind == '(':
		length, count, err := measureUntil(signature[1:], ')', depth+1)
		if err == nil && count == 0 {
			err = errSignature
		}
		return length + 1, err
	default:
		return 0, errSignature
	}
}

// measureElement also accepts the entry of a dictionary, which exists only inside an array.
func measureElement(signature string, depth int) (int, error) {
	if !strings.HasPrefix(signature, "{") {
		return measure(signature, depth)
	}
	if len(signature) < 2 || strings.IndexByte("ybnqiuxtdsogh", signature[1]) < 0 {
		return 0, errSignature
	}
	length, count, err := measureUntil(signature[1:], '}', depth+1)
	if err == nil && count != 2 {
		err = errSignature
	}
	return length + 1, err
}

// measureUntil returns the length including the end, and the number of types before it.
func measureUntil(signature string, end byte, depth int) (length, count int, err error) {
	for {
		if length >= len(signature) {
			return 0, 0, errSignature
		}
		if signature[length] == end {
			return length + 1, count, nil
		}
		step, err := measure(signature[length:], depth)
		if err != nil {
			return 0, 0, err
		}
		length, count = length+step, count+1
	}
}

// alignment is the multiple at which a value of the type starts.
func alignment(kind byte) int {
	switch kind {
	case 'n', 'q':
		return 2
	case 'b', 'i', 'u', 'h', 's', 'o', 'a':
		return 4
	case 'x', 't', 'd', '(', '{':
		return 8
	default:
		return 1
	}
}

// Types splits a signature into its complete types.
func (s Signature) Types() (types []Signature, err error) {
	for rest := string(s); rest != ""; {
		var first string
		if first, rest, err = next(rest); err != nil {
			return nil, err
		}
		types = append(types, Signature(first))
	}
	return types, nil
}
