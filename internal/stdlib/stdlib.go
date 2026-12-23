// Package stdlib is the standard set of virtual modules: Os, Io, Path,
// and Strings and Fmt. The wil command registers all of
// them; an embedder picks.
package stdlib

import (
	"errors"
	"io"
	"strings"

	"github.com/rsdoiel/wil/internal/modules"
)

/** Env is the per-run state of the Os module: what wil run gives a
 * program. An embedder makes its own, or leaves Os out.
 *
 * Fields:
 *   Args — what Os.args gives
 *   Dir — the application directory, "" if the program is not in one
 *   Code, Exited — set by Os.exit: the exit code the host should use
 *   Stdin, Stdout, Stderr — the streams of Io
 *
 * Files the program opens with Os.open or Os.create are kept here too; the
 * host calls CloseFiles when the run ends.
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

	// files is the table an Io.File record's id indexes: 0 standard input,
	// 1 output, 2 error, then each file opened, in order. Made on first use.
	files []ioFile
}

// table gives the file table, making it with the standard streams first.
func (env *Env) table() []ioFile {
	if env.files == nil {
		in, out, errs := env.Stdin, env.Stdout, env.Stderr
		if in == nil {
			in = strings.NewReader("")
		}
		if out == nil {
			out = io.Discard
		}
		if errs == nil {
			errs = io.Discard
		}
		env.files = []ioFile{{r: in, std: true}, {w: out, std: true}, {w: errs, std: true}}
	}
	return env.files
}

// addFile puts an opened file in the table and gives its id.
func (env *Env) addFile(f ioFile) int64 {
	env.files = append(env.table(), f)
	return int64(len(env.files) - 1)
}

/** CloseFiles closes every file the program opened and left open. The host
 * calls it when the run ends; the standard streams are not touched. It gives
 * the errors the closes reported, joined, or nil.
 *
 * Example:
 *   defer env.CloseFiles()
 */
func (env *Env) CloseFiles() error {
	var errs []error
	for i := range env.files {
		f := &env.files[i]
		if f.std || f.closed || f.c == nil {
			continue
		}
		f.closed = true
		errs = append(errs, f.c.Close())
	}
	return errors.Join(errs...)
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
	// Fmt comes before Os: Os.Error has a method for Fmt.string, and a method
	// of another module's generic needs that module registered first.
	return []modules.Module{fmtModule(), ioModule(env), osModule(env), pathModule(), stringsModule()}
}

/** Modules gives the standard modules with an empty Env: what wil compile and
 * imports.Standard need, and enough to register in a test.
 *
 * Example:
 *   names := stdlib.Modules()
 */
func Modules() []modules.Module { return All(nil) }

/** Registry gives a registry of the standard modules, for wil compile.
 *
 * Example:
 *   form, ok := stdlib.Registry().Lookup("Path")
 */
func Registry() *modules.Registry {
	r := modules.NewRegistry()
	for _, m := range Modules() {
		if err := r.Add(m); err != nil {
			panic(err) // a standard module that is not valid is a bug in wil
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
