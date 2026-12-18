package imports

import (
	"fmt"
	"strconv"
)

// Form is what a symbol form says about a module (DS-0001, DR-0041).
type Form struct {
	Name    string
	Key     int32
	Imports []Import // the key each import had when this module was compiled
	Exports []string // names, without the module prefix
}

// Import is an import and the interface key it was compiled against.
type Import struct {
	Name string
	Key  int32
}

/** ParseForm reads one symbol form,
 * (symbols Name (key k) (imports (Name k) ...) (exports (name argc) ...)).
 *
 * Parameters:
 *   text ([]byte) — the form, as the compiler wrote it
 *
 * Returns:
 *   Form — the module's name, key, imports and exports
 *   error — the text is not one symbol form
 *
 * Example:
 *   f, err := ParseForm([]byte("(symbols A (key 7) (imports) (exports (f 1)))"))
 */
func ParseForm(text []byte) (Form, error) {
	var f Form
	forms, err := read(string(text))
	if err != nil {
		return f, err
	}
	if len(forms) != 1 || !isHead(forms[0], "symbols") || len(forms[0].list) < 2 {
		return f, fmt.Errorf("not a symbol form")
	}
	f.Name = forms[0].list[1].atom
	hasKey := false
	for _, clause := range forms[0].list[2:] {
		switch {
		case isHead(clause, "key"):
			if len(clause.list) != 2 {
				return f, fmt.Errorf("%s: a key needs one number", f.Name)
			}
			k, err := strconv.ParseInt(clause.list[1].atom, 10, 32)
			if err != nil {
				return f, fmt.Errorf("%s: the key is not a 32-bit number", f.Name)
			}
			f.Key, hasKey = int32(k), true
		case isHead(clause, "imports"):
			for _, e := range clause.list[1:] {
				if !e.isList || len(e.list) != 2 {
					return f, fmt.Errorf("%s: an import is (Name key)", f.Name)
				}
				k, err := strconv.ParseInt(e.list[1].atom, 10, 32)
				if err != nil {
					return f, fmt.Errorf("%s: the key of import %s is not a 32-bit number", f.Name, e.list[0].atom)
				}
				f.Imports = append(f.Imports, Import{e.list[0].atom, int32(k)})
			}
		case isHead(clause, "exports"):
			for _, e := range clause.list[1:] {
				if !e.isList || len(e.list) == 0 {
					return f, fmt.Errorf("%s: an export is (name argc)", f.Name)
				}
				f.Exports = append(f.Exports, e.list[0].atom)
			}
		}
	}
	if f.Name == "" || !hasKey {
		return f, fmt.Errorf("a symbol form needs a name and a key")
	}
	return f, nil
}
