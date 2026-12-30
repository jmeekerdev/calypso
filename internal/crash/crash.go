// Package crash keeps a mistake in answering one program from taking down a service that others need, too.
package crash

import (
	"fmt"
	"runtime/debug"
)

// Contain turns a crash into an error.
func Contain(work func() error) (err error) {
	defer func() {
		if problem := recover(); problem != nil {
			err = fmt.Errorf("crash: %v\n%s", problem, debug.Stack())
		}
	}()
	return work()
}
