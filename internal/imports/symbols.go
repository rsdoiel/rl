package imports

import (
	"fmt"
	"strconv"
)

// Form is what a symbol form says about a module (DS-0001, DR-0041).
type Form struct {
	Name       string
	Key        int32
	Imports    []Import    // the key each import had when this module was compiled
	Exports    []string    // names, without the module prefix
	Types      []Type      // the record types the module declares (DR-0051)
	Interfaces []Interface // the interfaces it declares
}

// Type is a record type of a module: its name without the module prefix, the
// layout key and the field names in order.
type Type struct {
	Name   string
	Key    int32
	Fields []string
}

// Interface is a set of generic procedures a module declares, each with its
// argument count, the receiver counted.
type Interface struct {
	Name    string
	Methods []Method
}

// Method is one generic procedure of an interface.
type Method struct {
	Name string
	Argc int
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
		case isHead(clause, "types"):
			for _, e := range clause.list[1:] {
				t, err := parseType(f.Name, e)
				if err != nil {
					return f, err
				}
				f.Types = append(f.Types, t)
			}
		case isHead(clause, "interfaces"):
			for _, e := range clause.list[1:] {
				i, err := parseInterface(f.Name, e)
				if err != nil {
					return f, err
				}
				f.Interfaces = append(f.Interfaces, i)
			}
		}
	}
	if f.Name == "" || !hasKey {
		return f, fmt.Errorf("a symbol form needs a name and a key")
	}
	return f, nil
}

// parseType reads (Name (key k) (fields f ...)).
func parseType(module string, e datum) (Type, error) {
	bad := fmt.Errorf("%s: a type is (Name (key k) (fields f ...))", module)
	if !e.isList || len(e.list) != 3 || e.list[0].isList || !isHead(e.list[1], "key") ||
		len(e.list[1].list) != 2 || !isHead(e.list[2], "fields") {
		return Type{}, bad
	}
	k, err := strconv.ParseInt(e.list[1].list[1].atom, 10, 32)
	if err != nil {
		return Type{}, fmt.Errorf("%s: the key of type %s is not a 32-bit number", module, e.list[0].atom)
	}
	t := Type{Name: e.list[0].atom, Key: int32(k)}
	for _, f := range e.list[2].list[1:] {
		if f.isList {
			return Type{}, bad
		}
		t.Fields = append(t.Fields, f.atom)
	}
	return t, nil
}

// parseInterface reads (Name (method argc) ...).
func parseInterface(module string, e datum) (Interface, error) {
	bad := fmt.Errorf("%s: an interface is (Name (method argc) ...)", module)
	if !e.isList || len(e.list) < 2 || e.list[0].isList {
		return Interface{}, bad
	}
	i := Interface{Name: e.list[0].atom}
	for _, m := range e.list[1:] {
		if !m.isList || len(m.list) != 2 || m.list[0].isList || m.list[1].isList {
			return Interface{}, bad
		}
		n, err := strconv.Atoi(m.list[1].atom)
		if err != nil {
			return Interface{}, bad
		}
		i.Methods = append(i.Methods, Method{m.list[0].atom, n})
	}
	return i, nil
}
