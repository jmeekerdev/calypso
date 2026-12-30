package portal

import "github.com/jmeekerdev/calypso/internal/menu"

// entry finds the application in the menu, which has its name and icon. Several entries can start the same program.
func (p *Portal) entry(c caller) (menu.Entry, bool) {
	if !c.isolated() {
		return menu.Entry{}, false
	}
	for _, e := range p.Entries() {
		if e.Program() == c.shared.Program {
			return e, true
		}
	}
	return menu.Entry{}, false
}

// title is how dialogs call an application. It never comes from the application itself. Programs without isolation have none.
func (p *Portal) title(c caller) string {
	if e, found := p.entry(c); found {
		return e.Name
	}
	return c.shared.Application
}
