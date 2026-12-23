package stdlib

import (
	"os"

	"github.com/rsdoiel/wil/internal/modules"
)

// exitCode is the wil error Os.exit raises. The host reads Env.Code, so the
// error unwinds the program without a seed feature (CONTRACT.md, errors).
const exitCode = 25

// osModule is Os, after Go's os package, working on env. open and create give
// an Io.File in env's file table, or an Os.Error, a record holding Go's error
// text, when the file cannot be opened: the program goes on and decides.
func osModule(env *Env) modules.Module {
	// opened gives an Io.File for f, or an Os.Error for err.
	opened := func(c *modules.Call, err error, f ioFile) (modules.Value, error) {
		if err != nil {
			text, err := c.String(err.Error())
			if err != nil {
				return modules.Value{}, err
			}
			return c.MakeRecord("Os.Error", text)
		}
		id, err := c.Int(env.addFile(f))
		if err != nil {
			f.c.Close()
			return modules.Value{}, err
		}
		return c.MakeRecord("Io.File", id)
	}
	return modules.Module{Name: "Os", Types: []modules.Type{{Name: "Error", Fields: []string{"text"}, Methods: []modules.Method{
		{Generic: "Fmt.string", Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			return args[0].Field(0)
		}},
	}}}, Exports: []modules.Export{
		{Name: "args", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			vals := make([]modules.Value, len(env.Args))
			for i, a := range env.Args {
				v, err := c.String(a)
				if err != nil {
					return modules.Value{}, err
				}
				vals[i] = v
			}
			return c.List(vals...)
		}},
		{Name: "getenv", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			name, err := args[0].String()
			if err != nil {
				return modules.Value{}, err
			}
			value, ok := os.LookupEnv(name)
			if !ok {
				return c.Bool(false), nil
			}
			return c.String(value)
		}},
		{Name: "getwd", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			dir, err := os.Getwd()
			if err != nil {
				return modules.Value{}, modules.Errno(err)
			}
			return c.String(dir)
		}},
		{Name: "app-dir", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			if env.Dir == "" {
				return c.Bool(false), nil
			}
			return c.String(env.Dir)
		}},
		{Name: "open", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			path, err := args[0].String()
			if err != nil {
				return modules.Value{}, err
			}
			f, err := os.Open(path)
			if err != nil {
				return opened(c, err, ioFile{})
			}
			return opened(c, nil, ioFile{r: f, c: f})
		}},
		{Name: "create", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			path, err := args[0].String()
			if err != nil {
				return modules.Value{}, err
			}
			f, err := os.Create(path)
			if err != nil {
				return opened(c, err, ioFile{})
			}
			return opened(c, nil, ioFile{w: f, c: f})
		}},
		{Name: "error?", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			name, err := args[0].TypeName()
			return c.Bool(err == nil && name == "Os.Error"), nil
		}},
		{Name: "exit", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			n, err := args[0].Int()
			if err != nil {
				return modules.Value{}, err
			}
			if n < 0 || n > 255 {
				return modules.Value{}, &modules.WILError{Code: 12, Value: args[0]}
			}
			env.Code, env.Exited = int(n), true
			return modules.Value{}, &modules.WILError{Code: exitCode, Value: args[0]}
		}},
	}}
}
