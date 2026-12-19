// Package stdlib is the standard set of virtual modules (DR-0050): Path now,
// Os, Io, Strings and Fmt as they are decided. The rl command registers all of
// them; an embedder picks.
package stdlib

import "github.com/rsdoiel/rl/internal/modules"

/** Modules gives the standard modules.
 *
 * Example:
 *   for _, m := range stdlib.Modules() { err := s.Register(m) }
 */
func Modules() []modules.Module {
	return []modules.Module{pathModule()}
}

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
