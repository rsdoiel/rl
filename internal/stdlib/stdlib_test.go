package stdlib_test

import (
	"testing"

	"github.com/rsdoiel/wil/internal/imports"
	"github.com/rsdoiel/wil/internal/stdlib"
)

// Every standard module's symbol form is one the loader's parser reads, with
// its key and exports, and the registry has them all.
func TestSymbolForms(t *testing.T) {
	reg := stdlib.Registry()
	for _, m := range stdlib.Modules() {
		f, err := imports.ParseForm(m.Symbols())
		if err != nil {
			t.Fatalf("%s: %v", m.Name, err)
		}
		if f.Name != m.Name || f.Key != m.Key() || len(f.Exports) != len(m.AllExports()) || len(f.Types) != len(m.Types) || len(f.Interfaces) != len(m.Interfaces) || len(f.Imports) != 0 {
			t.Errorf("%s: the form reads as %+v", m.Name, f)
		}
		if _, ok := reg.Lookup(m.Name); !ok || !imports.Standard[m.Name] {
			t.Errorf("%s is not in the registry and in imports.Standard", m.Name)
		}
	}
}
