package portal

import (
	"reflect"
	"slices"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/picker"
)

// Kinds of conditions in a filter.
const (
	byPattern = uint32(0)
	byType    = uint32(1)
)

// filters returns those that a dialog offers, and the position of the one that it begins with.
func filters(options map[string]any) (list []picker.Filter, current int) {
	all, _ := options["filters"].([]any)
	for i, item := range all {
		list = append(list, filter(item))
		if reflect.DeepEqual(item, options["current_filter"]) {
			current = i
		}
	}
	if only, given := options["current_filter"]; given && len(all) == 0 {
		list = append(list, filter(only))
	}
	return list, current
}

func filter(item any) (f picker.Filter) {
	fields, ok := item.(dbus.Struct)
	if !ok || len(fields) != 2 {
		return f
	}
	f.Name, _ = fields[0].(string)
	conditions, _ := fields[1].([]any)
	for _, condition := range conditions {
		pair, ok := condition.(dbus.Struct)
		if !ok || len(pair) != 2 {
			continue
		}
		value, _ := pair[1].(string)
		switch pair[0] {
		case byPattern:
			f.Patterns = append(f.Patterns, value)
		case byType:
			f.Types = append(f.Types, value)
		}
	}
	return f
}

func choices(value any) (list []picker.Choice) {
	items, _ := value.([]any)
	for _, item := range items {
		fields, ok := item.(dbus.Struct)
		if !ok || len(fields) != 4 {
			continue
		}
		c := picker.Choice{Options: []picker.Option{}}
		c.ID, _ = fields[0].(string)
		c.Label, _ = fields[1].(string)
		c.Selected, _ = fields[3].(string)
		options, _ := fields[2].([]any)
		for _, option := range options {
			if pair, ok := option.(dbus.Struct); ok && len(pair) == 2 {
				id, _ := pair[0].(string)
				label, _ := pair[1].(string)
				c.Options = append(c.Options, picker.Option{ID: id, Label: label})
			}
		}
		c.Selected = selected(c)
		list = append(list, c)
	}
	return list
}

func selected(c picker.Choice) string {
	switch {
	case len(c.Options) == 0 && c.Selected != "true":
		return "false"
	case len(c.Options) > 0 && !slices.ContainsFunc(c.Options, func(o picker.Option) bool { return o.ID == c.Selected }):
		return c.Options[0].ID
	default:
		return c.Selected
	}
}

func chosen(links []string, r picker.Result, options map[string]any) results {
	list := []any{}
	for _, c := range r.Choices {
		list = append(list, dbus.Struct{c.ID, c.Selected})
	}
	answer := results{"uris": {Signature: "as", Value: dbus.List(links)}, "choices": {Signature: "a(ss)", Value: list}, "writable": dbus.BoolVariant(true)}
	if all, _ := options["filters"].([]any); r.Filter < len(all) {
		answer["current_filter"] = dbus.Variant{Signature: "(sa(us))", Value: all[r.Filter]}
	}
	return answer
}
