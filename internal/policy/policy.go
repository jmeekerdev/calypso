// Package policy describes which applications are isolated and what each of them may ever do.
package policy

import "slices"

// Every application has an ID of its own for each person who uses it. They are taken from this range.
const (
	FirstApplicationID uint32 = 1 << 20
	LastApplicationID  uint32 = 1<<21 - 1
)

// Policy is what the administrator of the machine has decided, and the accounts that it is about.
type Policy struct {
	Applications []Application `json:"applications"`
	Users        []User        `json:"users"`
	Groups       []Group       `json:"groups"`
}

// Application is a program with everything that belongs to it.
type Application struct {
	Name string `json:"name"`
	// Trusted applications run without isolation.
	Trusted bool `json:"trusted,omitempty"`
	// Permissions are all that it may ever have.
	Permissions []Permission `json:"permissions,omitempty"`
	// Users are those who have it, or everyone if there are none.
	Users []string `json:"users,omitempty"`
}

// Allows reports whether the application may ever have a permission.
func (a Application) Allows(permission Permission) bool {
	return slices.Contains(a.Permissions, permission)
}

// IsFor reports whether a user has the application.
func (a Application) IsFor(user string) bool {
	return len(a.Users) == 0 || slices.Contains(a.Users, user)
}

// User is an account of the machine.
type User struct {
	Name  string `json:"name"`
	UID   uint32 `json:"uid"`
	Group string `json:"group"`
	// Shell is empty for accounts that nobody can log in to.
	Shell string `json:"shell,omitempty"`
}

// CanLogIn reports whether the account belongs to a person.
func (u User) CanLogIn() bool { return u.Shell != "" }

// Group is a group of accounts.
type Group struct {
	Name string `json:"name"`
	GID  uint32 `json:"gid"`
}
