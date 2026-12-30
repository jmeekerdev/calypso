package dbus

// ObjectPath names an object, such as /org/freedesktop/DBus.
type ObjectPath string

// Signature describes the types of values in D-Bus notation.
type Signature string

// File is the position of an open file among those that travel with a message.
type File uint32

// Variant is a value together with its type.
type Variant struct {
	Signature Signature
	Value     any
}

// Struct holds the fields of a structure in order.
type Struct []any

// Entry is one element of a dictionary, which is an array of entries.
type Entry struct{ Key, Value any }

// Properties returns a dictionary with the type a{sv}.
func Properties(values map[string]Variant) []any {
	entries := make([]any, 0, len(values))
	for name, value := range values {
		entries = append(entries, Entry{name, value})
	}
	return entries
}

// StringVariant wraps a text.
func StringVariant(value string) Variant { return Variant{"s", value} }

// BoolVariant wraps a truth value.
func BoolVariant(value bool) Variant { return Variant{"b", value} }

// Uint32Variant wraps a number.
func Uint32Variant(value uint32) Variant { return Variant{"u", value} }

// Uint64Variant wraps a number.
func Uint64Variant(value uint64) Variant { return Variant{"t", value} }

// Options turns a dictionary with the type a{sv} into a map.
func Options(value any) map[string]any {
	options := map[string]any{}
	entries, _ := value.([]any)
	for _, item := range entries {
		entry, _ := item.(Entry)
		name, named := entry.Key.(string)
		if content, ok := entry.Value.(Variant); ok && named {
			options[name] = content.Value
		}
	}
	return options
}

// Bytes returns the content of a value with the type ay, and nothing for any other.
func Bytes(value any) []byte {
	items, _ := value.([]any)
	data := make([]byte, 0, len(items))
	for _, item := range items {
		b, ok := item.(byte)
		if !ok {
			return nil
		}
		data = append(data, b)
	}
	return data
}

// List prepares a list for a message.
func List[T any](items []T) []any {
	list := make([]any, 0, len(items))
	for _, item := range items {
		list = append(list, item)
	}
	return list
}
