// Package brand holds the project name, which is defined only in name.txt.
package brand

import (
	_ "embed"
	"strings"
)

//go:embed name.txt
var nameFile string

// Name is the user-visible project and command name.
var Name = strings.TrimSpace(nameFile)

// Engine tells desktops and PipeWire who isolates an application.
var Engine = "local." + Name
