package stdlib

import (
	"os"

	"github.com/rsdoiel/rl/internal/modules"
)

// exitCode is the rl error Os.exit raises. The host reads Env.Code, so the
// error unwinds the program without a seed feature (CONTRACT.md, errors).
const exitCode = 25

// osModule is Os, after Go's os package, working on env.
func osModule(env *Env) modules.Module {
	return modules.Module{Name: "Os", Exports: []modules.Export{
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
		{Name: "exit", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			n, err := args[0].Int()
			if err != nil {
				return modules.Value{}, err
			}
			if n < 0 || n > 255 {
				return modules.Value{}, &modules.RLError{Code: 12, Value: args[0]}
			}
			env.Code, env.Exited = int(n), true
			return modules.Value{}, &modules.RLError{Code: exitCode, Value: args[0]}
		}},
	}}
}
