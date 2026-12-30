package portal

import (
	"slices"
	"strings"
)

// Desktop is what differs between desktops.
type Desktop struct {
	// Backend is the program that asks about the screen in place of this service, and shares it. Without one, the service does this itself.
	Backend string
	// Appearance is the file below the user's configuration that says whether applications should be light, with the text in light.
	Appearance string
	light      string
}

// Known returns the desktop with one of the names, which are divided by colons. Others behave like niri with quickAdapt.
func Known(names string) Desktop {
	if slices.Contains(strings.Split(names, ":"), "COSMIC") {
		return Desktop{"org.freedesktop.impl.portal.desktop.cosmic", "cosmic/com.system76.CosmicTheme.Mode/v1/is_dark", "false"}
	}
	return Desktop{Appearance: "appearance", light: "light"}
}

// IsLight understands the content of the file.
func (d Desktop) IsLight(content string) bool { return strings.TrimSpace(content) == d.light }
