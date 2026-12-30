package applications

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"

	"github.com/jmeekerdev/calypso/internal/accounts"
	"github.com/jmeekerdev/calypso/internal/application"
	"github.com/jmeekerdev/calypso/internal/files"
	"github.com/jmeekerdev/calypso/internal/hosts"
	"github.com/jmeekerdev/calypso/internal/policy"
)

// mostRemembered is how many files or hosts an application can use again. Each file takes time at every start.
const mostRemembered = 200

// answers keeps what each person has decided about the permissions of their applications.
type answers struct {
	dir   string
	mutex sync.Mutex
}

// decisions are what one person lets an application do.
type decisions struct {
	Permissions map[policy.Permission]application.Answer `json:"permissions,omitempty"`
	// Files are the paths of those that the person has picked, the latest one at the end.
	Files []string `json:"files,omitempty"`
	// Hosts are those that the person has allowed for good, the latest one at the end.
	Hosts []string `json:"hosts,omitempty"`
}

// given has the decisions of one person for each application.
type given map[string]decisions

func (a *answers) path(user uint32) string {
	return filepath.Join(a.dir, strconv.FormatUint(uint64(user), 10)+".json")
}

func (a *answers) of(user uint32) (given, error) {
	all := given{}
	data, err := os.ReadFile(a.path(user))
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &all)
	}
	if err != nil {
		return nil, fmt.Errorf("read the answers about permissions: %w", err)
	}
	return all, nil
}

// change keeps an answer, or forgets it. Without a permission, a file or a host, it forgets all about the application.
func (a *answers) change(user uint32, c application.Change) error {
	return a.update(user, c.Application, func(d decisions) decisions {
		switch {
		case c.File != "":
			d.Files = slices.DeleteFunc(d.Files, func(path string) bool { return path == c.File })
		case c.Host != "" && c.Answer == application.Allowed:
			d.Hosts = withRecent(d.Hosts, []string{c.Host}, mostRemembered)
		case c.Host != "":
			d.Hosts = slices.DeleteFunc(d.Hosts, func(host string) bool { return host == c.Host })
		case c.Permission == "":
			return decisions{}
		case c.Answer == application.Unanswered:
			delete(d.Permissions, c.Permission)
		default:
			if d.Permissions == nil {
				d.Permissions = map[policy.Permission]application.Answer{}
			}
			d.Permissions[c.Permission] = c.Answer
		}
		return d
	})
}

// remember keeps files that the application can use again after its next start.
func (a *answers) remember(user uint32, name string, paths []string) error {
	return a.update(user, name, func(d decisions) decisions {
		d.Files = withRecent(d.Files, paths, mostRemembered)
		return d
	})
}

func (a *answers) update(user uint32, name string, change func(decisions) decisions) error {
	a.mutex.Lock()
	defer a.mutex.Unlock()
	all, err := a.of(user)
	if err != nil {
		return err
	}
	if all[name] = change(all[name]); len(all[name].Permissions)+len(all[name].Files)+len(all[name].Hosts) == 0 {
		delete(all, name)
	}
	data, err := json.MarshalIndent(all, "", "\t")
	if err != nil {
		return err
	}
	return files.Replace(a.path(user), bytes.NewReader(data), 0o600)
}

// states lists all that the policy declares, and leaves out answers about anything else.
func (g given) states(p policy.Application) []application.State {
	states := []application.State{}
	for _, permission := range p.Permissions {
		answer := g[p.Name].Permissions[permission]
		if answer == application.Unanswered && !permission.Asks() {
			answer = application.Allowed
		}
		states = append(states, application.State{Permission: permission, Answer: answer})
	}
	return states
}

// granted returns what the application may do now.
func (g given) granted(p policy.Application) (granted []policy.Permission) {
	for _, state := range g.states(p) {
		if state.Answer == application.Allowed {
			granted = append(granted, state.Permission)
		}
	}
	return granted
}

// asks tells whether the application may do something only after its user has allowed it.
func (g given) asks(p policy.Application, permission policy.Permission) bool {
	return slices.Contains(g.states(p), application.State{Permission: permission, Answer: application.Unanswered})
}

// isolated returns the applications of a user.
func isolated(m policy.Policy, user string) []policy.Application {
	return slices.DeleteFunc(slices.Clone(m.Applications), func(p policy.Application) bool { return !p.IsFor(user) })
}

func checkChange(applications []policy.Application, c application.Change) error {
	i := slices.IndexFunc(applications, func(p policy.Application) bool { return p.Name == c.Application })
	if i < 0 {
		return fmt.Errorf("there is no isolated application %q", c.Application)
	}
	if c.Host != "" {
		return checkHost(applications[i], c)
	}
	if c.File != "" && (c.Answer != application.Revoked || c.Permission != "") {
		return errors.New("files are allowed only by picking them in the application")
	}
	if c.File != "" {
		return nil
	}
	switch c.Answer {
	case application.Unanswered:
		return nil // Also about permissions that the policy does not declare anymore.
	case application.Allowed, application.Revoked:
	default:
		return fmt.Errorf("%q is not an answer", c.Answer)
	}
	if !applications[i].Allows(c.Permission) {
		return fmt.Errorf("the policy does not declare the permission %q for %s", c.Permission, c.Application)
	}
	return nil
}

func checkHost(p policy.Application, c application.Change) error {
	spelling, err := hosts.Canonical(c.Host)
	switch {
	case err != nil:
		return err
	case spelling != c.Host || c.File != "" || c.Permission != "":
		return errors.New("a host has one spelling, and an answer of its own")
	case c.Answer == application.Revoked, c.Answer == application.Allowed && p.Allows(policy.NetworkHosts):
		return nil
	}
	return fmt.Errorf("%s cannot have the answer %q about a host", p.Name, c.Answer)
}

// manage answers with the applications of a user and their permissions, after a change if there is one.
func (s *Server) manage(user accounts.User, problem error, m application.Manage) application.Managed {
	if problem != nil {
		return application.Managed{Error: problem.Error()}
	}
	system, err := s.Policy()
	if err != nil {
		return application.Managed{Error: err.Error()}
	}
	list := isolated(system, user.Name)
	if m.Change != nil {
		if err := checkChange(list, *m.Change); err != nil {
			return application.Managed{Error: err.Error()}
		}
		if err := s.answers.change(user.UID, *m.Change); err != nil {
			return application.Managed{Error: err.Error()}
		}
	}
	given, err := s.answers.of(user.UID)
	if err != nil {
		return application.Managed{Error: err.Error()}
	}
	var managed application.Managed
	for _, p := range list {
		managed.Applications = append(managed.Applications, application.Permissions{Application: p.Name, States: given.states(p), Files: given[p.Name].Files, Hosts: given[p.Name].Hosts})
	}
	return managed
}
