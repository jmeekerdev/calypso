package portal

import (
	"context"

	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// answerFor returns what the user has decided by now. What the policy does not declare counts as revoked.
func (p *Portal) answerFor(name string, permission policy.Permission) (application.Answer, error) {
	list, err := p.Manage(nil)
	if err != nil {
		return application.Revoked, err
	}
	for _, a := range list {
		if a.Application != name {
			continue
		}
		for _, state := range a.States {
			if state.Permission == permission {
				return state.Answer, nil
			}
		}
	}
	return application.Revoked, nil
}

// permissionQuestion is what the window shows.
type permissionQuestion struct {
	Kind        string            `json:"kind"`
	Application string            `json:"application"`
	Icon        string            `json:"icon"`
	Permission  policy.Permission `json:"permission"`
}

type permissionAnswer struct {
	Allow bool `json:"allow"`
}

// askFor lets a person decide about a permission from now on. A closed window decides nothing.
func (p *Portal) askFor(ctx context.Context, c caller, permission policy.Permission) (allowed bool, err error) {
	d, err := p.Open(ctx)
	if err != nil {
		return false, err
	}
	defer d.Close()
	e, _ := p.entry(c)
	var a permissionAnswer
	if err := d.Ask(permissionQuestion{Kind: "permission", Application: p.title(c), Icon: e.Icon, Permission: permission}, &a); err != nil {
		return false, err
	}
	answer := application.Revoked
	if a.Allow {
		answer = application.Allowed
	}
	_, err = p.Manage(&application.Change{Application: c.shared.Application, Permission: permission, Answer: answer})
	return a.Allow && err == nil, err
}
