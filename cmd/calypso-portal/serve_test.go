package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jmeekerdev/calypso/internal/layout"
)

func TestStartersAreRecognizedByName(t *testing.T) {
	if isStarter(os.Getpid()) {
		t.Error("this program is taken for a starter")
	}
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Fatal(err)
	}
	program, err := os.ReadFile(sleep)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), layout.Starter)
	if err := os.WriteFile(path, program, 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command(path, "60")
	command.Args[0] = "sleep" // The program can have the names of many.
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	if !isStarter(command.Process.Pid) {
		t.Error("a starter is not recognized")
	}
	if err := os.Remove(path); err != nil || !isStarter(command.Process.Pid) {
		t.Errorf("a starter from before an update is not recognized, %v", err)
	}
	_ = command.Process.Kill()
	_ = command.Wait()
	if !isStarter(command.Process.Pid) {
		t.Error("a process that is gone is taken for a program without isolation")
	}
}
