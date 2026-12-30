package applications

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/jmeekerdev/calypso/internal/devshell"
	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// shellOf returns what the application gets of the shell of "nix develop" in which it is started, if any.
func shellOf(a start) (devshell.Shell, error) {
	if a.request.Shell == "" || !a.application.Allows(policy.DevelopmentTools) {
		return devshell.Shell{}, nil
	}
	if a.nixStore == "" {
		return devshell.Shell{}, errors.New("the policy does not say where Nix is, which the tools of nix develop need")
	}
	shell, err := devshell.Of(a.nixStore, a.user, a.request.Shell)
	if err != nil {
		return devshell.Shell{}, fmt.Errorf("find the tools of nix develop: %w", err)
	}
	return shell, nil
}

// searchPath joins places in the order in which programs look there, each once. Empty ones would mean the current folder.
func searchPath(places ...string) string {
	var list []string
	for place := range strings.SplitSeq(strings.Join(places, ":"), ":") {
		if place != "" && !slices.Contains(list, place) {
			list = append(list, place)
		}
	}
	return strings.Join(list, ":")
}

// programPath prefers the application's own programs, then those of the project, and then those of the configuration.
func programPath(p policy.Application, shell map[string]string) string {
	places := []string{filepath.Join(p.Root(), programs), shell["PATH"]}
	for _, tool := range p.Tools {
		places = append(places, filepath.Join(tool, programs))
	}
	return searchPath(append(places, layout.ProgramPath)...)
}

// withShell adds variables of the shell, except for those that the isolation sets itself.
func withShell(environment []string, shell map[string]string) []string {
	set := map[string]bool{}
	for _, variable := range environment {
		name, _, _ := strings.Cut(variable, "=")
		set[name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(shell)) {
		if !set[name] {
			environment = append(environment, name+"="+shell[name])
		}
	}
	return environment
}
