// Package applications starts programs for people so that each of them reaches only its own data and what it is allowed to.
package applications

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/jmeekerdev/calypso/internal/layout"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// find returns the application whose program a user gets by a name. Different users can have different applications with the same one.
func find(m policy.Policy, root, user, program string) (policy.Application, error) {
	if program == "" || program == "." || program == ".." || strings.ContainsAny(program, "/\x00") {
		return policy.Application{}, fmt.Errorf("%q is not the name of a program", program)
	}
	for _, p := range m.Applications {
		if p.Trusted || !p.IsFor(user) {
			continue
		}
		if _, err := os.Lstat(filepath.Join(root, layout.ApplicationPrograms, p.Name, "usr/bin", program)); err == nil {
			return p, nil
		}
	}
	return policy.Application{}, fmt.Errorf("%s has no application %s", user, program)
}

// layers are the real programs of an application, which appear in place of our starter.
func layers(application string) []string {
	return []string{filepath.Join(layout.ApplicationPrograms, application, "usr")}
}

// busNames reads what was found out about the application.
func busNames(root, application string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(root, layout.ApplicationPrograms, application, layout.ApplicationNames))
	return strings.Fields(string(data)), err
}
