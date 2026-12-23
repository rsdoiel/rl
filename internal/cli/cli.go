// Package cli is the command line of wil.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rsdoiel/wil"
	"github.com/rsdoiel/wil/internal/host"
	"github.com/rsdoiel/wil/internal/imports"
	"github.com/rsdoiel/wil/internal/stdlib"
)

// Exit codes: the workspace convention.
const (
	exitOK       = 0
	exitTrapped  = 1
	exitUsage    = 2
	exitData     = 65
	exitNoInput  = 66
	exitInternal = 70
)

/** Run is the wil command.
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
 *   code := Run("wil", []string{"hello.wil"}, os.Stdin, os.Stdout, os.Stderr)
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
	showVersion := func() int {
		fmt.Fprintf(stdout, "%s %s %s\n", appName, wil.Version, wil.ReleaseHash)
		return exitOK
	}
	showLicense := func() int {
		fmt.Fprint(stdout, wil.LicenseText)
		return exitOK
	}
	switch {
	case help:
		return helpVerb(appName, flags.Args(), stdout, fail)
	case version:
		return showVersion()
	case license:
		return showLicense()
	}
	verb := ""
	rest := flags.Args()
	if len(rest) > 0 && slices.Contains(verbs, rest[0]) {
		verb, rest = rest[0], rest[1:]
	}
	// help, version and license are the options -h, -v and -l as verbs
	switch verb {
	case "help":
		return helpVerb(appName, rest, stdout, fail)
	case "version", "license":
		if len(rest) != 0 {
			return fail(exitUsage, "%s takes no arguments", verb)
		}
		if verb == "version" {
			return showVersion()
		}
		return showLicense()
	}
	if verb != "" && isHelp(rest) {
		return showHelp(stdout, appName, verb, fail)
	}
	if verb == "test" {
		return runTests(appName, rest, stdout, stderr, fail)
	}
	if verb == "fmt" {
		return runFmt(appName, rest, stdout, stderr, fail)
	}
	if verb == "vet" {
		return runVet(appName, rest, stdout, stderr, fail)
	}
	if verb == "build" {
		return buildApplication(appName, rest, fail)
	}
	var programArgs []string
	if verb == "run" && len(rest) > 1 {
		rest, programArgs = rest[:1], rest[1:] // the rest of the line is the program's (Os.args)
	}
	if len(rest) != 1 {
		if verb == "" {
			return fail(exitUsage, "usage: %s [compile|build|run] FILE.wil", appName)
		}
		if verb == "run" {
			return fail(exitUsage, "usage: %s run Name [ARG ...]", appName)
		}
		return fail(exitUsage, "usage: %s %s FILE.wil", appName, verb)
	}
	name := rest[0]
	if verb == "run" {
		return runModule(name, programArgs, stdin, stdout, stderr, fail)
	}
	source, err := os.ReadFile(name)
	if err != nil {
		return fail(exitNoInput, "%v", err)
	}
	ctx := context.Background()
	var refused *host.CompileError
	refuse := func(err error) int {
		if errors.As(err, &refused) {
			return fail(exitData, "%s: %s", name, compileMessage(source, refused.Message))
		}
		return fail(exitData, "%s: %v", name, err)
	}
	base := strings.TrimSuffix(name, filepath.Ext(name))
	switch verb {
	case "compile":
		return compileModule(ctx, name, base, source, fail, refuse)
	}
	module, err := host.Compile(ctx, source)
	if err != nil {
		return refuse(err)
	}
	err = host.Run(ctx, module, stdin, stdout, stderr)
	var trap *host.TrapError
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &trap):
		// the runtime has written its own line for a wil error
		if !trap.Reported {
			return fail(exitTrapped, "%s: %v", name, trap)
		}
		return exitTrapped
	}
	return fail(exitInternal, "%s: %v", name, err)
}

// verbs are the words wil takes before its arguments.
var verbs = []string{"compile", "build", "run", "test", "vet", "fmt", "help", "version", "license"}

// helpVerb is wil help [index | TOPIC], and -help with the same arguments.
func helpVerb(appName string, args []string, stdout io.Writer, fail func(int, string, ...any) int) int {
	switch len(args) {
	case 0:
		return showHelp(stdout, appName, "", fail)
	case 1:
		return showHelp(stdout, appName, args[0], fail)
	}
	return fail(exitUsage, "help takes one topic (%s help index lists them)", appName)
}

// exited is what load gives when Os.exit ran; the caller reads the code from
// the Env.
const exited = -1

// trapText is how a trap is told to the user: the message of a failed host
// function with its error code, else what wazero said.
func trapText(trap *host.TrapError) string {
	if trap.Message != "" {
		return fmt.Sprintf("wil error %d: %s", trap.Code, trap.Message)
	}
	return trap.Error()
}

// compileModule writes Name.wasm and Name.symb beside the source.
// The file's name must be the module's name, in the same case.
func compileModule(ctx context.Context, name, base string, source []byte,
	fail func(int, string, ...any) int, refuse func(error) int) int {
	_, symbols, wasm, code := compileNamed(ctx, name, base, source, fail, refuse)
	if code != exitOK {
		return code
	}
	if err := os.WriteFile(base+".wasm", wasm, 0o644); err != nil {
		return fail(exitInternal, "%v", err)
	}
	if err := os.WriteFile(base+".symb", append(symbols, '\n'), 0o644); err != nil {
		return fail(exitInternal, "%v", err)
	}
	return exitOK
}

// compileNamed compiles a module with its imports' symbols and checks that the
// file's name is the module's. code is the exit code on failure.
func compileNamed(ctx context.Context, name, base string, source []byte,
	fail func(int, string, ...any) int, refuse func(error) int) (module string, symbols, wasm []byte, code int) {
	ahead, err := imports.Symbols(source, filepath.Dir(name))
	if err != nil {
		return "", nil, nil, fail(exitData, "%s: %v", name, err)
	}
	module, symbols, wasm, err = host.CompileModule(ctx, ahead, source)
	if err != nil {
		return "", nil, nil, refuse(err)
	}
	if stem := filepath.Base(base); stem != module {
		if strings.EqualFold(stem, module) {
			return "", nil, nil, fail(exitData, "%s: the file name differs from module %s only in case", name, module)
		}
		return "", nil, nil, fail(exitData, "%s: the file must be named %s.wil for module %s", name, module, module)
	}
	return module, symbols, wasm, exitOK
}

// runModule runs what name says: an application
// directory, or a compiled module with the imports wil.imports finds. It does
// not compile.
func runModule(name string, programArgs []string, stdin io.Reader, stdout, stderr io.Writer,
	fail func(int, string, ...any) int) int {
	for i, a := range programArgs {
		if !utf8.ValidString(a) {
			return fail(exitData, "argument %d is not valid UTF-8", i+1)
		}
	}
	target, err := resolveRun(name)
	if err != nil {
		var miss *notFound
		if errors.As(err, &miss) {
			return fail(exitNoInput, "%v", err)
		}
		return fail(exitData, "%v", err)
	}
	base := target.stem
	ctx := context.Background()
	s, err := host.NewSession(ctx, stdin, stdout, stderr)
	if err != nil {
		return fail(exitInternal, "%v", err)
	}
	defer s.Close()
	env := &stdlib.Env{Args: programArgs, Dir: target.appDir, Stdin: stdin, Stdout: stdout, Stderr: stderr}
	defer env.CloseFiles() // what the program left open; nothing written is buffered
	for _, m := range stdlib.All(env) {
		if err := s.Register(m); err != nil {
			return fail(exitInternal, "%v", err)
		}
	}
	var places map[string]string
	if target.mapFile != "" {
		if places, err = imports.ReadMap(target.mapFile); err != nil {
			return fail(exitData, "%v", err)
		}
	}
	loading := map[string]bool{}
	// load gives the loaded module's name; code is the exit code on failure
	var load func(stem string) (string, int)
	load = func(stem string) (string, int) {
		symb, err := os.ReadFile(stem + ".symb")
		if err != nil {
			return "", fail(exitNoInput, "%v (compile it first)", err)
		}
		wasm, err := os.ReadFile(stem + ".wasm")
		if err != nil {
			return "", fail(exitNoInput, "%v (compile it first)", err)
		}
		form, err := imports.ParseForm(symb)
		if err != nil {
			return "", fail(exitData, "%s.symb: %v", stem, err)
		}
		if loading[form.Name] {
			return "", fail(exitData, "%s imports itself through a cycle", form.Name)
		}
		loading[form.Name] = true
		defer delete(loading, form.Name)
		for _, im := range form.Imports {
			if s.Provides(im.Name) || slices.Contains(s.Loaded(), im.Name) {
				continue
			}
			where, ok := places[im.Name]
			if !ok {
				return "", fail(exitData, "%s imports %s, which is not in %s", form.Name, im.Name, imports.MapFile)
			}
			if _, code := load(filepath.Join(where, im.Name)); code != exitOK {
				return "", code
			}
		}
		if _, err := s.Load(symb, wasm); err != nil {
			var trap *host.TrapError
			if env.Exited {
				return "", exited // Os.exit while the module started
			}
			if errors.As(err, &trap) && trap.Reported {
				return "", exitTrapped
			}
			if trap != nil && trap.Message != "" {
				return "", fail(exitTrapped, "%s: %s", stem, trapText(trap))
			}
			return "", fail(exitData, "%s: %v", stem, err)
		}
		return form.Name, exitOK
	}
	module, code := load(base)
	if env.Exited {
		return env.Code
	}
	if code != exitOK {
		return code
	}
	err = s.RunMain(module)
	var trap *host.TrapError
	switch {
	case env.Exited:
		return env.Code
	case err == nil:
		return exitOK
	case errors.As(err, &trap):
		if !trap.Reported {
			return fail(exitTrapped, "%s: %s", name, trapText(trap))
		}
		return exitTrapped
	}
	return fail(exitData, "%s: %v", name, err)
}
