package host

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/internal/modules"
)

// geoModule is a virtual module with a record type, an interface and a Go
// method (DR-0053).
func geoModule() modules.Module {
	return modules.Module{
		Name: "Geo",
		Types: []modules.Type{{Name: "Point", Fields: []string{"x", "y"}, Methods: []modules.Method{
			{Generic: "name", Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				x, err := args[0].Field(0)
				if err != nil {
					return modules.Value{}, err
				}
				y, err := args[0].Field(1)
				if err != nil {
					return modules.Value{}, err
				}
				xi, _ := x.Int()
				yi, _ := y.Int()
				return c.String(fmt.Sprintf("point %d,%d", xi, yi))
			}},
		}}},
		Interfaces: []modules.Interface{{Name: "Namer", Methods: []modules.Sig{{Name: "name", Argc: 1}}}},
		Exports: []modules.Export{
			{Name: "make", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return c.MakeRecord("Geo.Point", args[0], args[1])
			}},
			{Name: "make1", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return c.MakeRecord("Geo.Point", args[0])
			}},
			{Name: "type-name", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				n, err := args[0].TypeName()
				if err != nil {
					return modules.Value{}, err
				}
				return c.String(n)
			}},
			{Name: "field", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				i, err := args[1].Int()
				if err != nil {
					return modules.Value{}, err
				}
				return args[0].Field(int(i))
			}},
			{Name: "call-name", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return c.CallGeneric("Geo.name", args[0])
			}},
			{Name: "has-name", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				ok, err := c.HasMethod("Geo.name", args[0])
				if err != nil {
					return modules.Value{}, err
				}
				return c.Bool(ok), nil
			}},
			{Name: "kind", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return c.String(args[0].Kind().String())
			}},
		},
	}
}

// shoutModule's type implements Geo's generic from another module.
func shoutModule() modules.Module {
	return modules.Module{
		Name: "Shout",
		Types: []modules.Type{{Name: "Echo", Fields: []string{"id"}, Methods: []modules.Method{
			{Generic: "Geo.name", Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return c.String("echo")
			}},
		}}},
		Exports: []modules.Export{
			{Name: "make", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
				id, _ := c.Int(7)
				return c.MakeRecord("Shout.Echo", id)
			}},
		},
	}
}

func TestVirtualRecordSymbols(t *testing.T) {
	got := string(geoModule().Symbols())
	for _, want := range []string{
		"(exports (make 2) (make1 1) (type-name 1) (field 2) (call-name 1) (has-name 1) (kind 1) (name 1))",
		"(types (Point (key ", "(fields x y)))",
		"(interfaces (Namer (name 1)))",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the symbol form %s lacks %s", got, want)
		}
	}
	plain := modules.Module{Name: "P", Exports: []modules.Export{{Name: "f", Argc: 1}}}
	if strings.Contains(string(plain.Symbols()), "types") {
		t.Errorf("a module without types writes a types clause: %s", plain.Symbols())
	}
}

func TestVirtualRecords(t *testing.T) {
	s := newRegistered(t, nil, geoModule(), shoutModule())
	before, _ := s.call("stack_depth")
	evalIs(t, s, "make and print", `(Geo.make 3 4)`, `#<Geo.Point 3 4>`)
	evalIs(t, s, "a Go method through the generic", `(Geo.name (Geo.make 3 4))`, `"point 3,4"`)
	evalIs(t, s, "type name", `(Geo.type-name (Geo.make 1 2))`, `"Geo.Point"`)
	evalIs(t, s, "field", `(Geo.field (Geo.make 1 2) 1)`, `2`)
	evalIs(t, s, "kind", `(Geo.kind (Geo.make 1 2))`, `"record"`)
	evalIs(t, s, "a method of another module's generic", `(Geo.name (Shout.make))`, `"echo"`)
	evalIs(t, s, "the other type", `(Shout.make)`, `#<Shout.Echo 7>`)
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after the calls, was %d", after, before)
	}
	wantTrap(t, s, `(Geo.name 5)`, 22)                 // not a record
	wantTrap(t, s, `(Geo.make1 1)`, 12)                // the wrong number of fields
	wantTrap(t, s, `(Geo.field (Geo.make 1 2) 2)`, 12) // out of range
	wantTrap(t, s, `(Geo.type-name 5)`, 11)            // not a record
	wantTrap(t, s, `(Geo.name)`, 7)                    // the dispatcher counts its arguments
	evalIs(t, s, "after errors", `(Geo.name (Geo.make 0 0))`, `"point 0,0"`)
}

// A program's own record with a method of a virtual interface is an
// implementation of it, as a virtual record is.
func TestVirtualInterfaceFromProgram(t *testing.T) {
	mods := []modules.Module{geoModule()}
	s := newRegistered(t, nil, mods...)
	app := virtualCompiled(t, `(module App (import Geo) (export make-Box describe)
  (record Box w)
  (method Box (Geo.name b) "a box")
  (define (describe v) (Geo.name v)))`, mods...)
	mustLoad(t, s, app)
	evalIs(t, s, "own record, imported generic", `(App.describe (App.make-Box 3))`, `"a box"`)
	evalIs(t, s, "virtual record through the program", `(App.describe (Geo.make 5 6))`, `"point 5,6"`)
}

func TestRegisterTypeRefusals(t *testing.T) {
	fn := func(c *modules.Call, args []modules.Value) (modules.Value, error) { return c.Unspecified(), nil }
	for _, c := range []struct {
		name string
		m    modules.Module
		want string
	}{
		{"unknown bare generic", modules.Module{Name: "A", Types: []modules.Type{{Name: "T", Fields: []string{"a"},
			Methods: []modules.Method{{Generic: "nope", Fn: fn}}}}}, "not a method of an interface"},
		{"unregistered module", modules.Module{Name: "A", Types: []modules.Type{{Name: "T", Fields: []string{"a"},
			Methods: []modules.Method{{Generic: "Nowhere.g", Fn: fn}}}}}, "not registered"},
		{"no function", modules.Module{Name: "A", Interfaces: []modules.Interface{{Name: "I", Methods: []modules.Sig{{Name: "g", Argc: 1}}}},
			Types: []modules.Type{{Name: "T", Fields: []string{"a"}, Methods: []modules.Method{{Generic: "g"}}}}}, "no function"},
		{"a method name that is also an export", modules.Module{Name: "A",
			Interfaces: []modules.Interface{{Name: "I", Methods: []modules.Sig{{Name: "g", Argc: 1}}}},
			Exports:    []modules.Export{{Name: "g", Argc: 1, Fn: fn}}}, "used twice"},
		{"a method without a receiver", modules.Module{Name: "A",
			Interfaces: []modules.Interface{{Name: "I", Methods: []modules.Sig{{Name: "g", Argc: 0}}}}}, "receiver"},
		{"a field named twice", modules.Module{Name: "A", Types: []modules.Type{{Name: "T", Fields: []string{"a", "a"}}}}, "named twice"},
		{"a type and an interface of one name", modules.Module{Name: "A",
			Interfaces: []modules.Interface{{Name: "T", Methods: []modules.Sig{{Name: "g", Argc: 1}}}},
			Types:      []modules.Type{{Name: "T", Fields: []string{"a"}}}}, "declared twice"},
	} {
		s := newRegistered(t, nil)
		err := s.Register(c.m)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Register gave %v, want it to contain %q", c.name, err, c.want)
		}
	}
}

// A Go function calls a generic by name on any record: a virtual one, a
// program's own, or none (DR-0055 item 2).
func TestCallGeneric(t *testing.T) {
	mods := []modules.Module{geoModule(), shoutModule()}
	s := newRegistered(t, nil, mods...)
	app := virtualCompiled(t, `(module App (import Geo) (export make-Box make-Bad)
  (record Box w)
  (record Bad w)
  (method Box (Geo.name b) "a box")
  (method Bad (Geo.name b) (car 1)))`, mods...)
	mustLoad(t, s, app)
	before, _ := s.call("stack_depth")
	evalIs(t, s, "virtual record", `(Geo.call-name (Geo.make 1 2))`, `"point 1,2"`)
	evalIs(t, s, "another module's type", `(Geo.call-name (Shout.make))`, `"echo"`)
	evalIs(t, s, "a program's record", `(Geo.call-name (App.make-Box 1))`, `"a box"`)
	evalIs(t, s, "has, virtual", `(Geo.has-name (Geo.make 1 2))`, `#t`)
	evalIs(t, s, "has, program", `(Geo.has-name (App.make-Box 1))`, `#t`)
	evalIs(t, s, "has, a number", `(Geo.has-name 5)`, `#f`)
	evalIs(t, s, "has, a list", `(Geo.has-name (list 1 2))`, `#f`)
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after the calls, was %d", after, before)
	}
	wantTrap(t, s, `(Geo.call-name 5)`, 22)               // no method
	wantTrap(t, s, `(Geo.call-name (App.make-Bad 1))`, 1) // the method's own error, with its code
	evalIs(t, s, "after errors", `(Geo.call-name (Geo.make 0 0))`, `"point 0,0"`)
}
