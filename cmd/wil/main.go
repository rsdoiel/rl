// wil compiles and runs a WAT Implemented Lisp program.
package main

import (
	"os"

	"github.com/rsdoiel/wil/internal/cli"
)

func main() {
	os.Exit(cli.Run("wil", os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
