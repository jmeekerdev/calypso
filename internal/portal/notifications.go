package portal

import (
	"context"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/dbus"
)

const (
	notifier              = "org.freedesktop.Notifications"
	notifierPath          = dbus.ObjectPath("/org/freedesktop/Notifications")
	notificationInterface = prefix + "Notification"
	// pressed is what the desktop calls a click on the notification itself.
	pressed = "default"
	// mostNotifications is how many of one application can be open.
	mostNotifications = 50
)

var notification = map[string]method{
	"AddNotification":    {"sa{sv}", (*Portal).addNotification},
	"RemoveNotification": {"s", (*Portal).removeNotification},
}

// shown is a notification on the desktop.
type shown struct {
	key, id string // The application, and how it calls the notification.
	sender  string
	number  uint32
	targets map[string][]any // For each action.
	press   string           // The action for a click on the notification itself.
}

// notifications are those that the desktop shows.
type notifications []shown

func (n notifications) find(key, id string) int {
	return slices.IndexFunc(n, func(s shown) bool { return s.key == key && s.id == id })
}

func (n notifications) numbered(number uint32) int {
	return slices.IndexFunc(n, func(s shown) bool { return s.number == number })
}

func (p *Portal) callNotifier(member string, signature dbus.Signature, values ...any) ([]any, error) {
	return p.Bus.Call(context.Background(), dbus.Message{
		Destination: notifier, Path: notifierPath, Interface: notifier, Member: member, Signature: signature, Body: values,
	})
}

func (p *Portal) addNotification(c call) (dbus.Answer, error) {
	s := shown{key: c.caller.key(), id: c.text(0), sender: c.Sender, targets: map[string][]any{}}
	p.mutex.Lock()
	of := 0
	for _, other := range p.notifications {
		if other.key == s.key {
			of++
		}
	}
	replaces := uint32(0)
	if i := p.notifications.find(s.key, s.id); i >= 0 {
		replaces = p.notifications[i].number
	}
	p.mutex.Unlock()
	if of >= mostNotifications && replaces == 0 {
		return dbus.Answer{}, refused("too many notifications are open")
	}
	content := c.options(1)
	title, _ := content["title"].(string)
	body, _ := content["body"].(string)
	name, icon, hints := p.appearanceOf(c.caller, content)
	result, err := p.callNotifier("Notify", "susssasa{sv}i", name, replaces, icon, title, p.escape(body), s.actions(content), dbus.Properties(hints), int32(-1))
	if err != nil {
		return dbus.Answer{}, err
	}
	if len(result) == 1 {
		s.number, _ = result[0].(uint32)
	}
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.notifications = slices.DeleteFunc(p.notifications, func(o shown) bool { return o.key == s.key && o.id == s.id || o.number == s.number })
	p.notifications = append(p.notifications, s)
	return dbus.Answer{}, nil
}

// appearanceOf takes the name from the menu, so that no application can pose as another.
func (p *Portal) appearanceOf(c caller, content map[string]any) (name, icon string, hints map[string]dbus.Variant) {
	urgency := byte(1)
	switch content["priority"] {
	case "low":
		urgency = 0
	case "urgent":
		urgency = 2
	}
	hints = map[string]dbus.Variant{"urgency": {Signature: "y", Value: urgency}}
	e, found := p.entry(c)
	if found {
		hints["desktop-entry"] = dbus.StringVariant(strings.TrimSuffix(e.ID, ".desktop"))
		return e.Name, e.Icon, hints
	}
	return p.title(c), "", hints
}

// actions returns them as the desktop wants them, and keeps what belongs to each.
func (s *shown) actions(content map[string]any) []any {
	list := []any{}
	if action, _ := content["default-action"].(string); action != "" {
		list, s.press = append(list, pressed, "Open"), action
		s.targets[action] = targetOf(content, "default-action-target")
	}
	buttons, _ := content["buttons"].([]any)
	for _, item := range buttons {
		button := dbus.Options(item)
		label, _ := button["label"].(string)
		action, _ := button["action"].(string)
		if label != "" && action != "" && action != pressed {
			list = append(list, action, label)
			s.targets[action] = targetOf(button, "target")
		}
	}
	return list
}

// targetOf wraps the value again, whose type would be lost otherwise.
func targetOf(content map[string]any, name string) []any {
	switch value := content[name].(type) {
	case string:
		return []any{dbus.StringVariant(value)}
	case uint32:
		return []any{dbus.Uint32Variant(value)}
	case int32:
		return []any{dbus.Variant{Signature: "i", Value: value}}
	case bool:
		return []any{dbus.BoolVariant(value)}
	default:
		return []any{}
	}
}

var markup = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

// escape keeps text as it is on desktops that understand markup.
func (p *Portal) escape(body string) string {
	result, err := p.callNotifier("GetCapabilities", "")
	if err != nil || len(result) != 1 {
		return body
	}
	if list, _ := result[0].([]any); slices.Contains(list, any("body-markup")) {
		return markup.Replace(body)
	}
	return body
}

func (p *Portal) removeNotification(c call) (dbus.Answer, error) {
	p.mutex.Lock()
	i := p.notifications.find(c.caller.key(), c.text(0))
	number := uint32(0)
	if i >= 0 {
		number = p.notifications[i].number
		p.notifications = slices.Delete(p.notifications, i, i+1)
	}
	p.mutex.Unlock()
	if number == 0 {
		return dbus.Answer{}, nil
	}
	_, err := p.callNotifier("CloseNotification", "u", number)
	return dbus.Answer{}, err
}

// noticeNotification passes on what people do with notifications.
func (p *Portal) noticeNotification(m dbus.Message) {
	if len(m.Body) != 2 {
		return
	}
	number, _ := m.Body[0].(uint32)
	p.mutex.Lock()
	defer p.mutex.Unlock()
	i := p.notifications.numbered(number)
	if i < 0 {
		return
	}
	s := p.notifications[i]
	switch m.Member {
	case "NotificationClosed":
		p.notifications = slices.Delete(p.notifications, i, i+1)
	case "ActionInvoked":
		action, _ := m.Body[1].(string)
		if action == pressed {
			action = s.press
		}
		if target, known := s.targets[action]; known {
			if err := p.Bus.Tell(s.sender, desktopPath, notificationInterface, "ActionInvoked", "ssav", s.id, action, target); err != nil {
				p.Log("tell %s about its notification: %v", s.key, err)
			}
		}
	}
}
