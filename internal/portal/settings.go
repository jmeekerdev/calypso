package portal

import (
	"strings"

	"github.com/jmeekerdev/calypso/internal/dbus"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

const settingsInterface = prefix + "Settings"

var settings = map[string]method{
	"Read":    {"ss", (*Portal).readOldSetting},
	"ReadOne": {"ss", (*Portal).readSetting},
	"ReadAll": {"as", (*Portal).readSettings},
}

// Appearance is how applications should look.
type Appearance struct{ Light bool }

// Values that the interface has for bright and dark.
const (
	prefersDark  = uint32(1)
	prefersLight = uint32(2)
)

// values are those that toolkits look for, by their namespaces. The accent is that of quickAdapt.
func (a Appearance) values() map[string]map[string]dbus.Variant {
	scheme, name, theme := prefersDark, "prefer-dark", "Adwaita-dark"
	if a.Light {
		scheme, name, theme = prefersLight, "prefer-light", "Adwaita"
	}
	return map[string]map[string]dbus.Variant{
		"org.freedesktop.appearance": {
			"color-scheme": dbus.Uint32Variant(scheme), "contrast": dbus.Uint32Variant(0),
			"accent-color": {Signature: "(ddd)", Value: dbus.Struct{0x7a / 255.0, 0xa2 / 255.0, 0xf7 / 255.0}},
		},
		"org.gnome.desktop.interface": {
			"color-scheme": dbus.StringVariant(name), "gtk-theme": dbus.StringVariant(theme),
			"font-name": dbus.StringVariant("Inter 11"), "monospace-font-name": dbus.StringVariant("JetBrains Mono 11"),
		},
	}
}

func (p *Portal) currentSettings() map[string]map[string]dbus.Variant {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	return p.appearance.values()
}

func (p *Portal) readSetting(c call) (dbus.Answer, error) {
	value, found := p.currentSettings()[c.text(0)][c.text(1)]
	if !found {
		return dbus.Answer{}, dbus.Error{Name: prefix + "Error.NotFound", Text: "there is no such setting"}
	}
	return one("v", value)
}

// readOldSetting has one more variant around the value, which programs rely on.
func (p *Portal) readOldSetting(c call) (dbus.Answer, error) {
	answer, err := p.readSetting(c)
	if err == nil {
		answer.Values[0] = dbus.Variant{Signature: "v", Value: answer.Values[0]}
	}
	return answer, err
}

func (p *Portal) readSettings(c call) (dbus.Answer, error) {
	wanted, _ := c.Body[0].([]any)
	list := []any{}
	for namespace, values := range p.currentSettings() {
		if isWanted(namespace, wanted) {
			list = append(list, dbus.Entry{Key: namespace, Value: dbus.Properties(values)})
		}
	}
	return one("a{sa{sv}}", list)
}

func isWanted(namespace string, wanted []any) bool {
	for _, item := range wanted {
		pattern, _ := item.(string)
		start, open := strings.CutSuffix(pattern, "*")
		if pattern == "" || pattern == namespace || open && strings.HasPrefix(namespace, start) {
			return true
		}
	}
	return len(wanted) == 0
}

// SetAppearance also tells those programs that are running.
func (p *Portal) SetAppearance(a Appearance) {
	p.mutex.Lock()
	before := p.appearance
	p.appearance = a
	p.mutex.Unlock()
	if a == before {
		return
	}
	for namespace, values := range a.values() {
		for _, key := range []string{"color-scheme", "gtk-theme"} {
			value, found := values[key]
			if !found {
				continue
			}
			if err := p.Bus.Tell("", desktopPath, settingsInterface, "SettingChanged", "ssv", namespace, key, value); err != nil {
				p.Log("tell about a setting: %v", err)
			}
		}
	}
}

var proxies = map[string]method{
	"Lookup": {"s", func(_ *Portal, c call) (dbus.Answer, error) {
		if c.caller.isolated() && c.caller.uses(policy.NetworkHosts) {
			return one("as", []any{"http://" + layout.ApplicationProxy})
		}
		return one("as", []any{"direct://"})
	}},
}

// connected is the highest of the values that the interface has.
const connected = uint32(4)

var network = map[string]method{
	"GetAvailable":    {"", func(_ *Portal, c call) (dbus.Answer, error) { return one("b", c.caller.networked()) }},
	"GetMetered":      {"", func(*Portal, call) (dbus.Answer, error) { return one("b", false) }},
	"CanReach":        {"su", func(_ *Portal, c call) (dbus.Answer, error) { return one("b", c.caller.networked()) }},
	"GetConnectivity": {"", func(_ *Portal, c call) (dbus.Answer, error) { return one("u", connectivity(c.caller)) }},
	"GetStatus": {"", func(_ *Portal, c call) (dbus.Answer, error) {
		return one("a{sv}", dbus.Properties(map[string]dbus.Variant{
			"available": dbus.BoolVariant(c.caller.networked()), "metered": dbus.BoolVariant(false), "connectivity": dbus.Uint32Variant(connectivity(c.caller)),
		}))
	}},
}

func (c caller) networked() bool { return c.uses(policy.NetworkClient) || c.uses(policy.NetworkHosts) }

// connectivity says whether the application may use the network, and not whether there is one.
func connectivity(c caller) uint32 {
	if c.networked() {
		return connected
	}
	return 1
}
