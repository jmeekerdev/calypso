package portal

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/dbus"
)

const introspectable = busName + ".Introspectable"

// describe lists the methods with what they take, which gdbus and with it xdg-open need to know.
func describe(m dbus.Message) (dbus.Answer, error) {
	var text strings.Builder
	text.WriteString("<node>")
	if m.Path == desktopPath {
		for _, name := range slices.Sorted(maps.Keys(services)) {
			fmt.Fprintf(&text, `<interface name="%s">`, prefix+name)
			for _, member := range slices.Sorted(maps.Keys(services[name].methods)) {
				types, err := services[name].methods[member].arguments.Types()
				if err != nil {
					return dbus.Answer{}, err
				}
				fmt.Fprintf(&text, `<method name="%s">`, member)
				for _, t := range types {
					fmt.Fprintf(&text, `<arg type="%s" direction="in"/>`, t)
				}
				text.WriteString("</method>")
			}
			text.WriteString("</interface>")
		}
	}
	text.WriteString("</node>")
	return one("s", text.String())
}
