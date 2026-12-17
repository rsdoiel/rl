// rl compiles and runs a Robert's Lisp program.
package main

import (
	"os"

	"github.com/rsdoiel/rl/internal/cli"
)

func main() {
	os.Exit(cli.Run("rl", os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
