package crash

import (
	"errors"
	"strings"
	"testing"
)

func TestCrashesAreContained(t *testing.T) {
	err := Contain(func() error {
		var nothing *struct{ text string }
		return errors.New(nothing.text)
	})
	if err == nil || !strings.Contains(err.Error(), "crash: ") {
		t.Errorf("got %v", err)
	}
	if err := Contain(func() error { return nil }); err != nil {
		t.Error(err)
	}
}
