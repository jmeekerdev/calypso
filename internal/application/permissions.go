package application

import (
	"errors"

	"github.com/jmeekerdev/calypso/internal/policy"
)

// Answer is what a person has decided about a permission.
type Answer string

// Unanswered permissions count as allowed, unless they are of the kind that asks first.
const (
	Unanswered Answer = ""
	Allowed    Answer = "allowed"
	Revoked    Answer = "revoked"
)

// Manage asks for the applications of a user and their permissions, instead of starting one.
type Manage struct {
	Change *Change `json:"change,omitempty"`
}

// Change replaces an answer. Unanswered forgets it, or all of an application if there is neither a permission nor a file or host.
type Change struct {
	Application string            `json:"application"`
	Permission  policy.Permission `json:"permission,omitempty"`
	Answer      Answer            `json:"answer,omitempty"`
	// File is the path of one that the application must not use anymore.
	File string `json:"file,omitempty"`
	// Host is one that the application may reach from now on, or not anymore without a question.
	Host string `json:"host,omitempty"`
}

// Managed is the state after a change.
type Managed struct {
	Error        string        `json:"error,omitempty"`
	Applications []Permissions `json:"applications"`
}

// Permissions are all that the policy declares for an application, and the files and hosts that its user has added.
type Permissions struct {
	Application string   `json:"application"`
	States      []State  `json:"states"`
	Files       []string `json:"files"`
	Hosts       []string `json:"hosts"`
}

// State is Unanswered only if the application has to ask.
type State struct {
	Permission policy.Permission `json:"permission"`
	Answer     Answer            `json:"answer"`
}

// Manage returns the applications of whoever runs this program, after a change if there is one.
func (c Client) Manage(change *Change) ([]Permissions, error) {
	var managed Managed
	if err := c.ask(Request{Manage: &Manage{Change: change}}, &managed); err != nil {
		return nil, err
	}
	if managed.Error != "" {
		return nil, errors.New(managed.Error)
	}
	return managed.Applications, nil
}
