// Package accounts tells which person a process belongs to.
package accounts

import (
	"errors"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// User is an account of the machine.
type User struct {
	Name     string
	UID, GID uint32
	Home     string
	Shell    string
}

// noShells are what the system gives to accounts that nobody can log in to.
var noShells = []string{"nologin", "false", "."}

// CanLogIn reports whether the account belongs to a person.
func (u User) CanLogIn() bool { return !slices.Contains(noShells, path.Base(u.Shell)) }

// Find looks for an account in a file like /etc/passwd.
func Find(file string, uid uint32) (User, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return User{}, err
	}
	for line := range strings.Lines(string(data)) {
		if u, err := parse(strings.TrimSpace(line)); err == nil && u.UID == uid {
			return u, nil
		}
	}
	return User{}, fmt.Errorf("there is no account with the ID %d", uid)
}

func parse(line string) (User, error) {
	fields := strings.Split(line, ":")
	if len(fields) != 7 || fields[0] == "" {
		return User{}, errors.New("this is not an account")
	}
	uid, uidError := strconv.ParseUint(fields[2], 10, 32)
	gid, gidError := strconv.ParseUint(fields[3], 10, 32)
	return User{Name: fields[0], UID: uint32(uid), GID: uint32(gid), Home: fields[5], Shell: fields[6]}, errors.Join(uidError, gidError)
}

// SessionUser returns the ID of the user in whose session a process runs.
func SessionUser(pid int) (uint32, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
	if err != nil {
		return 0, err
	}
	return sessionUser(string(data))
}

// sessionUser reads the slice that systemd has given to a user. Only root can move a process into another one.
func sessionUser(membership string) (uint32, error) {
	for line := range strings.Lines(membership) {
		rest, found := strings.CutPrefix(strings.TrimSpace(line), "0::/user.slice/user-")
		number, _, inside := strings.Cut(rest, ".slice/")
		if !found || !inside {
			continue
		}
		uid, err := strconv.ParseUint(number, 10, 32)
		return uint32(uid), err
	}
	return 0, errors.New("the process does not belong to the session of a user")
}
