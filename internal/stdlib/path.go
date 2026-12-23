package stdlib

import (
	"path"

	"github.com/rsdoiel/wil/internal/modules"
)

// pathModule is Path, after Go's path package: slash-separated names, whatever
// the machine. Every function takes and gives strings.
func pathModule() modules.Module {
	return modules.Module{Name: "Path", Exports: []modules.Export{
		{Name: "base", Argc: 1, Fn: text(path.Base)},
		{Name: "dir", Argc: 1, Fn: text(path.Dir)},
		{Name: "ext", Argc: 1, Fn: text(path.Ext)},
		{Name: "clean", Argc: 1, Fn: text(path.Clean)},
		{Name: "is-abs", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			s, err := stringArg(args, 0)
			if err != nil {
				return modules.Value{}, err
			}
			return c.Bool(path.IsAbs(s)), nil
		}},
		{Name: "join", Argc: 0, Rest: true, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			parts := make([]string, len(args))
			for i := range args {
				s, err := stringArg(args, i)
				if err != nil {
					return modules.Value{}, err
				}
				parts[i] = s
			}
			return c.String(path.Join(parts...))
		}},
	}}
}
