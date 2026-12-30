// Package devshell finds out what a shell of "nix develop" offers, so that isolated programs can have its tools without using Nix.
package devshell

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jmeekerdev/calypso/internal/accounts"
)

// Variable is where Nix names the file that describes the shell and refers to all that belongs to it.
const Variable = "NIX_GCROOT"

const (
	// largest is far more than any shell needs, for its description and for the list of its paths.
	largest = 16 << 20
	// patience is how long Nix may take, which usually answers in a fraction of a second.
	patience = 5 * time.Second
)

// Shell is what "nix develop" has prepared.
type Shell struct {
	// Paths are all that it needs of /nix/store.
	Paths []string
	// Variables are only those that it defines itself. Others of the user may hold secrets.
	Variables map[string]string
}

// Of describes the shell to which the file belongs. Nix runs as the user, because it needs no other rights.
func Of(nixStore string, user accounts.User, path string) (Shell, error) {
	if err := check(path); err != nil {
		return Shell{}, err
	}
	file, err := open(path)
	if err != nil {
		return Shell{}, err
	}
	defer func() { _ = file.Close() }()
	defined, err := variables(io.LimitReader(file, largest))
	if err != nil {
		return Shell{}, fmt.Errorf("%s does not describe a shell: %w", path, err)
	}
	paths, err := requisites(nixStore, user, path)
	return Shell{Paths: paths, Variables: defined}, err
}

var inStore = regexp.MustCompile(`\A/nix/store/[0-9a-z]{32}-[A-Za-z0-9+._?=-]+\z`)

func check(path string) error {
	if !inStore.MatchString(path) {
		return fmt.Errorf("%q is not in the store of Nix", path)
	}
	return nil
}

// open refuses links, because anybody can put one into the store that leads to a secret.
func open(path string) (*os.File, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	information, err := file.Stat()
	if err == nil && !information.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a file", path)
	}
	if err != nil {
		return nil, errors.Join(err, file.Close())
	}
	return file, nil
}

var variableName = regexp.MustCompile(`\A[A-Za-z_][A-Za-z0-9_]*\z`)

// ofBuilds only make sense while Nix builds something. "nix develop" leaves most of them out, too.
var ofBuilds = []string{
	"HOME", "NIX_BUILD_TOP", "NIX_ENFORCE_PURITY", "NIX_LOG_FD", "NIX_REMOTE", "OLDPWD", "PWD", "SHLVL",
	"SSL_CERT_FILE", "NIX_SSL_CERT_FILE", "TEMP", "TEMPDIR", "TERM", "TMP", "TMPDIR", "TZ",
}

func variables(description io.Reader) (map[string]string, error) {
	var shell struct {
		Variables map[string]struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"variables"`
	}
	if err := json.NewDecoder(description).Decode(&shell); err != nil {
		return nil, err
	}
	defined := map[string]string{}
	for name, variable := range shell.Variables {
		if variable.Type != "exported" || !variableName.MatchString(name) || slices.Contains(ofBuilds, name) {
			continue
		}
		var value string
		if err := json.Unmarshal(variable.Value, &value); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		defined[name] = value
	}
	return defined, nil
}

// requisites asks Nix for everything to which a path refers, directly or not.
func requisites(nixStore string, user accounts.User, path string) ([]string, error) {
	command := exec.Command(nixStore, "--query", "--requisites", path)
	command.Env = []string{"HOME=/var/empty", "NIX_USER_CONF_FILES=/dev/null"}
	command.Dir, command.WaitDelay = "/", patience
	if user.UID != uint32(os.Geteuid()) {
		command.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: user.UID, Gid: user.GID}}
	}
	var problem bytes.Buffer
	command.Stderr = &limited{&problem, 1 << 10}
	output, err := command.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := command.Start(); err != nil {
		return nil, err
	}
	timer := time.AfterFunc(patience, func() { _ = command.Process.Kill() })
	defer timer.Stop()
	list, err := io.ReadAll(io.LimitReader(output, largest+1))
	if len(list) > largest {
		err = errors.New("the list is too long")
	}
	if err != nil {
		_ = command.Process.Kill()
	}
	if err := errors.Join(err, command.Wait()); err != nil {
		return nil, fmt.Errorf("ask Nix what the shell needs: %w: %s", err, strings.TrimSpace(problem.String()))
	}
	paths := strings.Fields(string(list))
	if len(paths) == 0 {
		return nil, errors.New("nix knows nothing about the shell")
	}
	return paths, nil
}

// limited keeps the beginning of what is written, and drops the rest.
type limited struct {
	kept *bytes.Buffer
	most int
}

func (l *limited) Write(data []byte) (int, error) {
	l.kept.Write(data[:min(len(data), l.most-l.kept.Len())])
	return len(data), nil
}
