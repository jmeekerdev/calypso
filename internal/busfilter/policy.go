// Package busfilter stands between an isolated application and the message bus of its user.
// The application reaches the portals and its own names there, and learns nothing about others.
package busfilter

import (
	"slices"
	"strings"
)

const (
	driver        = "org.freedesktop.DBus"
	portals       = "org.freedesktop.portal"
	notifications = "org.freedesktop.Notifications"
)

// names are those that an application may have on the bus, each together with all names below it.
type names []string

func (n names) own(name string) bool {
	return slices.ContainsFunc(n, func(own string) bool { return within(name, own) })
}

// visible tells whether the application may know who has a name.
func (n names) visible(name string) bool { return within(name, portals) || n.own(name) }

func within(name, parent string) bool {
	rest, ok := strings.CutPrefix(name, parent)
	return ok && (rest == "" || rest[0] == '.')
}

// access says what a method of the bus itself needs.
type access int

const (
	forbidden access = iota
	free             // It only concerns the application itself.
	filtered         // The answer is a list, which must not have names of others.
	matching         // It chooses signals, of which the filter lets only some through anyway.
	owning           // Its first value is a name that must be one of the application.
	knowing          // Its first value is a name that must be visible.
)

var methods = map[string]access{
	"GetId": free, "Ping": free, "Introspect": free, "Get": free, "GetAll": free, "RemoveMatch": free,
	"ListNames": filtered, "ListActivatableNames": filtered,
	"AddMatch":    matching,
	"RequestName": owning, "ReleaseName": owning,
	"GetNameOwner": knowing, "NameHasOwner": knowing, "StartServiceByName": knowing, "ListQueuedOwners": knowing,
	"GetConnectionUnixUser": knowing, "GetConnectionUnixProcessID": knowing, "GetConnectionCredentials": knowing,
}
