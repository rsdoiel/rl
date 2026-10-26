// rlharness runs data-driven test cases (see package harness) against a
// WebAssembly module with wazero.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/harness"
)

// Exit codes: the workspace convention (DR-0003). rlharness uses the subset
// it needs.
const (
	exitOK      = 0  // every assertion held
	exitFailed  = 1  // the cases ran and some assertion did not hold
	exitUsage   = 2  // the command line is wrong
	exitData    = 65 // a case file or the module is malformed
	exitNoInput = 66 // a named file is missing or unreadable
	exitIO      = 74 // a read failed part way
)

const helpText = `%{app_name}(1) user manual | version {version} {release_hash}

# NAME

{app_name} - run data-driven test cases against a WebAssembly module

# SYNOPSIS

{app_name} MODULE.wasm CASES [CASES...]

{app_name} -h | -v | -l

# DESCRIPTION

Runs each CASES file against MODULE.wasm with wazero. The case file grammar is
described in package harness. On a failing assertion, a line starting "error: "
goes to standard error naming the file, line, case and what was wanted, so a
script or a coding agent can find it.

# EXIT STATUS

0
: every assertion held

1
: the cases ran and an assertion did not hold

2
: the command line is wrong

65
: a case file or the module is malformed

66
: a named file is missing or unreadable

74
: reading a file failed part way
`

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

/** run is the testable body of main.
 *
 * Parameters:
 *   args ([]string) — the command line without the program name
 *   stdout, stderr (io.Writer) — destinations
 *
 * Returns:
 *   int — the exit code
 *
 * Example:
 *   code := run([]string{"seed.wasm", "t.cases"}, os.Stdout, os.Stderr)
 */
func run(args []string, stdout, stderr io.Writer) int {
	fs_ := flag.NewFlagSet("rlharness", flag.ContinueOnError)
	fs_.SetOutput(io.Discard)
	var help, version, license bool
	fs_.BoolVar(&help, "h", false, "")
	fs_.BoolVar(&help, "help", false, "")
	fs_.BoolVar(&version, "v", false, "")
	fs_.BoolVar(&version, "version", false, "")
	fs_.BoolVar(&license, "l", false, "")
	fs_.BoolVar(&license, "license", false, "")
	if err := fs_.Parse(args); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return exitUsage
	}
	switch {
	case help:
		fmt.Fprint(stdout, rl.FmtHelp(helpText, "rlharness", rl.Version, rl.ReleaseDate, rl.ReleaseHash))
		return exitOK
	case version:
		fmt.Fprintf(stdout, "rlharness %s %s\n", rl.Version, rl.ReleaseHash)
		return exitOK
	case license:
		fmt.Fprintln(stdout, "GNU Affero General Public License, version 3. See the LICENSE file.")
		return exitOK
	}
	if fs_.NArg() < 2 {
		fmt.Fprintln(stderr, "error: usage: rlharness MODULE.wasm CASES [CASES...]")
		return exitUsage
	}
	wasm, err := os.ReadFile(fs_.Arg(0))
	if err != nil {
		return fileError(stderr, err)
	}
	var passed, failed int
	code := exitOK
	ctx := context.Background()
	for _, path := range fs_.Args()[1:] {
		f, err := os.Open(path)
		if err != nil {
			return fileError(stderr, err)
		}
		res, err := harness.Run(ctx, wasm, f, harness.DefaultOptions())
		f.Close()
		if err != nil {
			fmt.Fprintf(stderr, "error: %s: %v\n", path, err)
			return exitData
		}
		passed += res.Passed
		failed += len(res.Failures)
		for _, fl := range res.Failures {
			fmt.Fprintf(stderr, "error: %s:%d: case %q: %s\n", path, fl.Line, fl.Case, fl.Message)
		}
		if len(res.Failures) > 0 {
			code = exitFailed
		}
	}
	fmt.Fprintf(stdout, "%d passed, %d failed\n", passed, failed)
	return code
}

func fileError(stderr io.Writer, err error) int {
	fmt.Fprintf(stderr, "error: %v\n", err)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
		return exitNoInput
	}
	return exitIO
}
