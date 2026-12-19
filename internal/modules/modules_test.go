package modules

import (
	"strconv"
	"testing"
)

func sample() Module {
	return Module{Name: "Fmt", Exports: []Export{
		{Name: "println", Argc: 0, Rest: true},
		{Name: "sprintf", Argc: 1, Rest: true},
		{Name: "len", Argc: 1},
	}}
}

func TestSymbols(t *testing.T) {
	m := sample()
	want := "(symbols Fmt (key " + itoa(m.Key()) + ") (imports) (exports (println 0 rest) (sprintf 1 rest) (len 1)))"
	if got := string(m.Symbols()); got != want {
		t.Errorf("Symbols() = %s, want %s", got, want)
	}
}

func itoa(k int32) string { return strconv.Itoa(int(k)) }

// The key does not depend on the order of the exports and changes with every
// part of the interface.
func TestKey(t *testing.T) {
	m := sample()
	k := m.Key()
	if k < 0 {
		t.Errorf("the key %d is negative", k)
	}
	rev := Module{Name: m.Name, Exports: []Export{m.Exports[2], m.Exports[1], m.Exports[0]}}
	if rev.Key() != k {
		t.Error("the order of the exports changed the key")
	}
	changes := map[string]Module{
		"name":    {Name: "Fmt2", Exports: m.Exports},
		"removed": {Name: m.Name, Exports: m.Exports[:2]},
		"count":   {Name: m.Name, Exports: []Export{m.Exports[0], m.Exports[1], {Name: "len", Argc: 2}}},
		"rest":    {Name: m.Name, Exports: []Export{{Name: "println", Argc: 0}, m.Exports[1], m.Exports[2]}},
		"added":   {Name: m.Name, Exports: append(append([]Export(nil), m.Exports...), Export{Name: "x"})},
	}
	for what, c := range changes {
		if c.Key() == k {
			t.Errorf("changing the %s did not change the key", what)
		}
	}
}

func TestValidate(t *testing.T) {
	bad := map[string]Module{
		"empty name":       {},
		"lower case":       {Name: "fmt"},
		"a dot":            {Name: "A.B"},
		"export a dot":     {Name: "A", Exports: []Export{{Name: "a.b"}}},
		"export percent":   {Name: "A", Exports: []Export{{Name: "%x"}}},
		"export empty":     {Name: "A", Exports: []Export{{Name: ""}}},
		"export twice":     {Name: "A", Exports: []Export{{Name: "f"}, {Name: "f", Argc: 1}}},
		"negative count":   {Name: "A", Exports: []Export{{Name: "f", Argc: -1}}},
		"export has space": {Name: "A", Exports: []Export{{Name: "a b"}}},
	}
	for what, m := range bad {
		if m.Validate() == nil {
			t.Errorf("%s was accepted", what)
		}
	}
	if err := sample().Validate(); err != nil {
		t.Error(err)
	}
	if err := (Module{Name: "Path", Exports: []Export{{Name: "is-abs", Argc: 1}}}).Validate(); err != nil {
		t.Error(err)
	}
}

func TestRegistry(t *testing.T) {
	r := NewRegistry()
	if err := r.Add(sample()); err != nil {
		t.Fatal(err)
	}
	if err := r.Add(sample()); err == nil {
		t.Error("a module was added twice")
	}
	if err := r.Add(Module{Name: "bad"}); err == nil {
		t.Error("an invalid module was added")
	}
	if m, ok := r.Lookup("Fmt"); !ok || m.Name != "Fmt" {
		t.Error("Lookup did not find Fmt")
	}
	if _, ok := r.Lookup("Os"); ok {
		t.Error("Lookup found Os")
	}
	if got := r.Modules(); len(got) != 1 {
		t.Errorf("Modules() = %v", got)
	}
}

func typedModule() Module {
	return Module{Name: "T",
		Exports:    []Export{{Name: "f", Argc: 1}},
		Types:      []Type{{Name: "Box", Fields: []string{"a", "b"}}},
		Interfaces: []Interface{{Name: "Namer", Methods: []Sig{{Name: "name", Argc: 1}}}},
	}
}

func TestTypedSymbolsAndKey(t *testing.T) {
	m := typedModule()
	want := "(symbols T (key " + strconv.Itoa(int(m.Key())) + ") (imports) (exports (f 1) (name 1)) (types (Box (key " +
		strconv.Itoa(int(m.Types[0].Key())) + ") (fields a b))) (interfaces (Namer (name 1))))"
	if got := string(m.Symbols()); got != want {
		t.Errorf("Symbols:\n got %s\nwant %s", got, want)
	}
	base := m.Key()
	// anything in the interface changes the key
	for name, change := range map[string]func(*Module){
		"a field":         func(m *Module) { m.Types[0].Fields = []string{"a", "c"} },
		"field order":     func(m *Module) { m.Types[0].Fields = []string{"b", "a"} },
		"a type":          func(m *Module) { m.Types = nil },
		"a method":        func(m *Module) { m.Interfaces[0].Methods[0].Argc = 2 },
		"an interface":    func(m *Module) { m.Interfaces = nil },
		"a method's name": func(m *Module) { m.Interfaces[0].Methods[0].Name = "label" },
	} {
		c := typedModule()
		change(&c)
		if c.Key() == base {
			t.Errorf("changing %s does not change the key", name)
		}
	}
	// a Go function is not part of the interface
	c := typedModule()
	c.Types[0].Methods = []Method{{Generic: "name", Fn: func(*Call, []Value) (Value, error) { return Value{}, nil }}}
	if c.Key() != base {
		t.Error("a method's function changes the key")
	}
}

func TestValidateTypes(t *testing.T) {
	if err := typedModule().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Module){
		"lower-case type":      func(m *Module) { m.Types[0].Name = "box" },
		"bad field":            func(m *Module) { m.Types[0].Fields = []string{"a b"} },
		"percent in field":     func(m *Module) { m.Types[0].Fields = []string{"a%"} },
		"duplicate field":      func(m *Module) { m.Types[0].Fields = []string{"a", "a"} },
		"type is interface":    func(m *Module) { m.Types[0].Name = "Namer" },
		"no receiver":          func(m *Module) { m.Interfaces[0].Methods[0].Argc = 0 },
		"method is an export":  func(m *Module) { m.Exports[0].Name = "name" },
		"unknown bare generic": func(m *Module) { m.Types[0].Methods = []Method{{Generic: "other"}} },
		"bad qualified":        func(m *Module) { m.Types[0].Methods = []Method{{Generic: "x.y"}} },
		"generic twice":        func(m *Module) { m.Types[0].Methods = []Method{{Generic: "name"}, {Generic: "name"}} },
	} {
		m := typedModule()
		change(&m)
		if m.Validate() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}
