// Package stdlib is the standard set of virtual modules (DR-0050): Os, Io, Path
// and Strings now, Fmt as it is decided. The rl command registers all of
// them; an embedder picks.
package stdlib

import (
	"io"

	"github.com/rsdoiel/rl/internal/modules"
)

/** Env is the per-run state of the Os module (DR-0050): what rl run gives a
 * program. An embedder makes its own, or leaves Os out.
 *
 * Fields:
 *   Args — what Os.args gives
 *   Dir — the application directory, "" if the program is not in one
 *   Code, Exited — set by Os.exit: the exit code the host should use
 *   Stdin, Stdout, Stderr — the streams of Io
 */
type Env struct {
	Args   []string
	Dir    string
	Code   int
	Exited bool

	// Stdin, Stdout and Stderr are the streams of Io. A nil reader is empty
	// and a nil writer discards; the host gives the same ones to the session,
	// so Io and the primitives write to one stream in order.
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

/** All gives the standard modules, those that need state working on env.
 *
 * Parameters:
 *   env (*Env) — the state of Os; nil means an empty one
 *
 * Example:
 *   for _, m := range stdlib.All(&stdlib.Env{Args: os.Args[2:]}) { err := s.Register(m) }
 */
func All(env *Env) []modules.Module {
	if env == nil {
		env = &Env{}
	}
	return []modules.Module{osModule(env), ioModule(env), pathModule(), stringsModule()}
}

/** Modules gives the standard modules with an empty Env: what rl compile and
 * imports.Standard need, and enough to register in a test.
 *
 * Example:
 *   names := stdlib.Modules()
 */
func Modules() []modules.Module { return All(nil) }

/** Registry gives a registry of the standard modules, for rl compile.
 *
 * Example:
 *   form, ok := stdlib.Registry().Lookup("Path")
 */
func Registry() *modules.Registry {
	r := modules.NewRegistry()
	for _, m := range Modules() {
		if err := r.Add(m); err != nil {
			panic(err) // a standard module that is not valid is a bug in rl
		}
	}
	return r
}

// stringArg checks that a function was given one string and gives its text.
func stringArg(args []modules.Value, i int) (string, error) {
	return args[i].String()
}

// text makes a function of one string that gives a string.
func text(f func(string) string) modules.Func {
	return func(c *modules.Call, args []modules.Value) (modules.Value, error) {
		s, err := stringArg(args, 0)
		if err != nil {
			return modules.Value{}, err
		}
		return c.String(f(s))
	}
}
