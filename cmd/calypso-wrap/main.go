// Command calypso-wrap creates a package that stands in place of another one, for the packaging of a distribution.
package main

import (
	"fmt"
	"os"

	"github.com/jmeekerdev/calypso/internal/wrap"
)

const argumentCount = 4

func main() {
	if len(os.Args) != argumentCount {
		log("usage: calypso-wrap ORIGINAL STARTER NEW")
		os.Exit(2)
	}
	p := wrap.Package{Original: os.Args[1], Starter: os.Args[2], New: os.Args[3], Log: log}
	if err := p.Create(); err != nil {
		log("%v", err)
		os.Exit(1)
	}
}

func log(format string, args ...any) { fmt.Fprintf(os.Stderr, "calypso-wrap: "+format+"\n", args...) }
