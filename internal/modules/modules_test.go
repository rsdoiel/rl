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
