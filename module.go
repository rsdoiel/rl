package rl

import (
	"github.com/rsdoiel/rl/internal/modules"
)

/** Func is the Go function behind an export or a method. The Call and every
 * Value it gives or receives are valid only until the function returns
 * (DR-0056 item 6).
 *
 * Example:
 *   var double rl.Func = func(c *rl.Call, args []rl.Value) (rl.Value, error) {
 *       n, err := args[0].Int()
 *       if err != nil { return rl.Value{}, err }
 *       return c.Int(n * 2)
 *   }
 */
type Func func(c *Call, args []Value) (Value, error)

/** Export is one procedure of a module written in Go.
 *
 * Fields:
 *   Name — the name a program sees, as Module.Name
 *   Argc — the number of required arguments
 *   Rest — any number of arguments from Argc up is accepted
 *   Fn — the function
 */
type Export struct {
	Name string
	Argc int
	Rest bool
	Fn   Func
}

/** Method binds a Go function as a type's implementation of a generic.
 *
 * Fields:
 *   Generic — a bare name for a method of one of this module's interfaces, or
 *     Module.name for another module's
 *   Fn — the function; args[0] is the receiver
 */
type Method struct {
	Generic string
	Fn      Func
}

/** Type is a record type of a module written in Go: a name without the module
 * prefix, the field names in order, and the methods that implement generics
 * for it.
 */
type Type struct {
	Name    string
	Fields  []string
	Methods []Method
}

// Sig is a method of an interface: a name and an argument count with the
// receiver counted, so Io.Writer is (write 2).
type Sig struct {
	Name string
	Argc int
}

// Interface is a set of generic procedures; the session exports each as a
// dispatcher.
type Interface struct {
	Name    string
	Methods []Sig
}

/** Module is a module written in Go. A program imports it by name, as it
 * imports one written in rl.
 *
 * Example:
 *   err := s.Register(rl.Module{Name: "Page", Exports: []rl.Export{{Name: "title", Argc: 0, Fn: title}}})
 */
type Module struct {
	Name       string
	Exports    []Export
	Types      []Type
	Interfaces []Interface
}

// adapt makes the internal function of a public one.
func adapt(f Func) modules.Func {
	if f == nil {
		return nil
	}
	return func(c *modules.Call, args []modules.Value) (modules.Value, error) {
		pub := make([]Value, len(args))
		for i, a := range args {
			pub[i] = Value{a}
		}
		call := &Call{c}
		v, err := f(call, pub)
		if err != nil {
			return modules.Value{}, toInternalErr(err, c)
		}
		return v.v, nil
	}
}

// internal makes the internal module of a public one.
func (m Module) internal() modules.Module {
	out := modules.Module{Name: m.Name}
	for _, e := range m.Exports {
		out.Exports = append(out.Exports, modules.Export{Name: e.Name, Argc: e.Argc, Rest: e.Rest, Fn: adapt(e.Fn)})
	}
	for _, t := range m.Types {
		it := modules.Type{Name: t.Name, Fields: t.Fields}
		for _, me := range t.Methods {
			it.Methods = append(it.Methods, modules.Method{Generic: me.Generic, Fn: adapt(me.Fn)})
		}
		out.Types = append(out.Types, it)
	}
	for _, i := range m.Interfaces {
		ii := modules.Interface{Name: i.Name}
		for _, s := range i.Methods {
			ii.Methods = append(ii.Methods, modules.Sig{Name: s.Name, Argc: s.Argc})
		}
		out.Interfaces = append(out.Interfaces, ii)
	}
	return out
}
