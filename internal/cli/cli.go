// Package cli is the command line of rl.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/internal/host"
)

// Exit codes: the workspace convention (workspace DR-0003).
const (
	exitOK       = 0
	exitTrapped  = 1
	exitUsage    = 2
	exitData     = 65
	exitNoInput  = 66
	exitInternal = 70
)

/** Run is the rl command.
 *
 * Parameters:
 *   appName (string) — the name the program was called by
 *   args ([]string) — the command line without the program name
 *   stdin (io.Reader) — the program's input
 *   stdout, stderr (io.Writer) — destinations
 *
 * Returns:
 *   int — the exit code
 *
 * Example:
 *   code := Run("rl", []string{"hello.rl"}, os.Stdin, os.Stdout, os.Stderr)
 */
func Run(appName string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet(appName, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	var help, version, license bool
	flags.BoolVar(&help, "h", false, "")
	flags.BoolVar(&help, "help", false, "")
	flags.BoolVar(&version, "v", false, "")
	flags.BoolVar(&version, "version", false, "")
	flags.BoolVar(&license, "l", false, "")
	flags.BoolVar(&license, "license", false, "")
	fail := func(code int, format string, a ...any) int {
		fmt.Fprintf(stderr, appName+": "+format+"\n", a...)
		return code
	}
	if err := flags.Parse(args); err != nil {
		return fail(exitUsage, "%v", err)
	}
	switch {
	case help:
		fmt.Fprint(stdout, rl.FmtHelp(helpText, appName, rl.Version, rl.ReleaseDate, rl.ReleaseHash))
		return exitOK
	case version:
		fmt.Fprintf(stdout, "%s %s %s\n", appName, rl.Version, rl.ReleaseHash)
		return exitOK
	case license:
		fmt.Fprintln(stdout, "GNU Affero General Public License, version 3. See the LICENSE file.")
		return exitOK
	}
	if flags.NArg() != 1 {
		return fail(exitUsage, "usage: %s FILE.rl", appName)
	}
	name := flags.Arg(0)
	source, err := os.ReadFile(name)
	if err != nil {
		return fail(exitNoInput, "%v", err)
	}
	ctx := context.Background()
	module, err := host.Compile(ctx, source)
	var refused *host.CompileError
	switch {
	case errors.As(err, &refused):
		return fail(exitData, "%s: %s", name, compileMessage(source, refused.Message))
	case err != nil:
		return fail(exitData, "%s: %v", name, err)
	}
	err = host.Run(ctx, module, stdin, stdout, stderr)
	var trap *host.TrapError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &trap):
		// the runtime has written its own line for an rl error
		if !trap.Reported {
			return fail(exitTrapped, "%s: %v", name, trap)
		}
		return exitTrapped
	}
	return fail(exitInternal, "%s: %v", name, err)
}
