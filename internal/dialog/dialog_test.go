package dialog

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"testing"
)

// TestMain also plays the program that shows dialogs. It answers with the question, or ends.
func TestMain(m *testing.M) {
	path := os.Getenv(SocketVariable)
	if path == "" {
		os.Exit(m.Run())
	}
	if os.Getenv("DIALOG_FAILS") != "" {
		os.Exit(1)
	}
	socket, err := net.Dial("unix", path)
	if err != nil {
		os.Exit(1)
	}
	for input := json.NewDecoder(socket); ; {
		var question string
		if input.Decode(&question) != nil || question == "end" {
			os.Exit(0)
		}
		_ = json.NewEncoder(socket).Encode("answer to " + question)
	}
}

func opener(t *testing.T) *Opener {
	t.Helper()
	return &Opener{Program: "/proc/self/exe", Directory: t.TempDir()}
}

func TestQuestionsAreAnsweredUntilTheEnd(t *testing.T) {
	d, err := opener(t).Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, question := range []string{"one", "two"} {
		var answer string
		if err := d.Ask(question, &answer); err != nil || answer != "answer to "+question {
			t.Errorf("got %q, %v", answer, err)
		}
	}
	if err := d.Ask("end", new(string)); !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
}

func TestDialogsCloseWithTheirReason(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	d, err := opener(t).Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	for err == nil {
		err = d.Ask("x", new(string))
	}
	if !errors.Is(err, ErrClosed) {
		t.Errorf("got %v", err)
	}
	d.Close()
}

func TestMissingProgramsAreReported(t *testing.T) {
	t.Setenv("DIALOG_FAILS", "1")
	if _, err := opener(t).Open(t.Context()); err == nil {
		t.Error("a program that ends at once has shown something")
	}
	if _, err := (&Opener{Program: "/nowhere", Directory: t.TempDir()}).Open(t.Context()); err == nil {
		t.Error("a missing program has shown something")
	}
}
