// Package modules describes virtual modules (DR-0050): modules built into rl
// or into a program that embeds it, written in Go, with no .wasm file. A Module
// is data (a name and exports) so that rl compile can read its symbol form
// without starting a runtime; the Go function of each export is bound when a
// session registers the module (internal/host).
package modules

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Func is the Go function behind an export. A Value, and the Call, are valid
// only until it returns.
type Func func(c *Call, args []Value) (Value, error)

// Export is one procedure of a virtual module.
type Export struct {
	Name string
	// Argc is the number of required arguments. With Rest set, any number from
	// Argc up is accepted, written (name n rest) in the symbol form.
	Argc int
	Rest bool
	// Fn may be nil in a registry that is only read for symbol forms, such as
	// the one rl compile uses; a session refuses it.
	Fn Func
}

// Type is a record type of a virtual module (DR-0053): a name without the
// module prefix and the field names in order. A program sees an ordinary
// record; the Go state of a type is a fixnum field holding an index into a
// table the module owns.
type Type struct {
	Name   string
	Fields []string
	// Methods are the Go functions that implement generics for the type. The
	// receiver is args[0].
	Methods []Method
}

// Method binds a Go function as a type's implementation of a generic.
// Generic is a bare name for a method of one of this module's interfaces, or
// Module.name for another module's. Fn may be nil in a registry that is only
// read for symbol forms; a session refuses it.
type Method struct {
	Generic string
	Fn      Func
}

// Interface is a set of generic procedures, each with its argument count, the
// receiver counted (Io.Writer is (write 2)). The registration exports each as
// a dispatcher; none is listed in Exports.
type Interface struct {
	Name    string
	Methods []Sig
}

// Sig is a method of an interface: a name and an argument count.
type Sig struct {
	Name string
	Argc int
}

// Module is a virtual module.
type Module struct {
	Name       string
	Exports    []Export
	Types      []Type
	Interfaces []Interface
}

/** AllExports gives the exports the module has as a program sees them: the
 * declared ones, then one for each method of each interface, which the session
 * makes into a dispatcher. Those have no Fn.
 *
 * Example:
 *   for _, e := range m.AllExports() { ... }
 */
func (m Module) AllExports() []Export {
	out := append([]Export(nil), m.Exports...)
	for _, i := range m.Interfaces {
		for _, g := range i.Methods {
			out = append(out, Export{Name: g.Name, Argc: g.Argc})
		}
	}
	return out
}

/** Key is the layout key of a type: FNV-1a of its field names in order,
 * masked to 31 bits. Compiled importers read it from the symbol form and the
 * session gives it to make_type, so the two agree.
 *
 * Example:
 *   k := t.Key()
 */
func (t Type) Key() int32 {
	h := fnv.New32a()
	for _, f := range t.Fields {
		h.Write([]byte(f))
		h.Write([]byte{0})
	}
	return int32(h.Sum32() & 0x7FFFFFFF)
}

// badChars may not be in a module or export name.
const badChars = " \t\r\n()\"';.`,"

func validName(name string) bool {
	return name != "" && utf8.ValidString(name) && !strings.ContainsAny(name, badChars) &&
		name[0] != '%' && !(name[0] >= '0' && name[0] <= '9')
}

/** Validate checks a module.
 *
 * Returns:
 *   error — the name is not a module name (a capital letter, then name
 *     characters), an export name is not an rl name without a . or a leading
 *     %, an export is named twice, or an Argc is negative
 *
 * Example:
 *   err := m.Validate()
 */
func (m Module) Validate() error {
	if !validName(m.Name) || m.Name[0] < 'A' || m.Name[0] > 'Z' {
		return fmt.Errorf("%q is not a module name", m.Name)
	}
	seen := map[string]bool{}
	for _, e := range m.Exports {
		switch {
		case !validName(e.Name):
			return fmt.Errorf("%s: %q is not an export name", m.Name, e.Name)
		case seen[e.Name]:
			return fmt.Errorf("%s: %s is exported twice", m.Name, e.Name)
		case e.Argc < 0:
			return fmt.Errorf("%s.%s: the argument count is %d", m.Name, e.Name, e.Argc)
		}
		seen[e.Name] = true
	}
	return m.validateTypes(seen)
}

func isModuleName(n string) bool { return validName(n) && n[0] >= 'A' && n[0] <= 'Z' }

// validateTypes checks the types and interfaces; names holds the export names.
func (m Module) validateTypes(names map[string]bool) error {
	declared := map[string]bool{}
	for _, i := range m.Interfaces {
		if !isModuleName(i.Name) {
			return fmt.Errorf("%s: %q is not an interface name", m.Name, i.Name)
		}
		if declared[i.Name] || names[i.Name] {
			return fmt.Errorf("%s: %s is declared twice", m.Name, i.Name)
		}
		declared[i.Name] = true
	}
	generics := map[string]bool{} // the methods of the interfaces
	for _, i := range m.Interfaces {
		for _, g := range i.Methods {
			switch {
			case !validName(g.Name):
				return fmt.Errorf("%s.%s: %q is not a method name", m.Name, i.Name, g.Name)
			case g.Argc < 1:
				return fmt.Errorf("%s.%s.%s: the argument count is %d, the receiver counts", m.Name, i.Name, g.Name, g.Argc)
			case generics[g.Name] || names[g.Name]:
				return fmt.Errorf("%s: the name %s is used twice", m.Name, g.Name)
			}
			generics[g.Name] = true
		}
	}
	for _, t := range m.Types {
		if !isModuleName(t.Name) {
			return fmt.Errorf("%s: %q is not a type name", m.Name, t.Name)
		}
		if declared[t.Name] || names[t.Name] {
			return fmt.Errorf("%s: %s is declared twice", m.Name, t.Name)
		}
		declared[t.Name] = true
		fields := map[string]bool{}
		for _, f := range t.Fields {
			if !validName(f) || strings.ContainsAny(f, "%") {
				return fmt.Errorf("%s.%s: %q is not a field name", m.Name, t.Name, f)
			}
			if fields[f] {
				return fmt.Errorf("%s.%s: the field %s is named twice", m.Name, t.Name, f)
			}
			fields[f] = true
		}
		bound := map[string]bool{}
		for _, meth := range t.Methods {
			switch {
			case bound[meth.Generic]:
				return fmt.Errorf("%s.%s: a method for %s is given twice", m.Name, t.Name, meth.Generic)
			case !strings.Contains(meth.Generic, "."):
				if !generics[meth.Generic] {
					return fmt.Errorf("%s.%s: %s is not a method of an interface of %s", m.Name, t.Name, meth.Generic, m.Name)
				}
			default:
				mod, name, _ := strings.Cut(meth.Generic, ".")
				if !isModuleName(mod) || !validName(name) {
					return fmt.Errorf("%s.%s: %q is not Module.name", m.Name, t.Name, meth.Generic)
				}
			}
			bound[meth.Generic] = true
		}
	}
	return nil
}

/** Key is the interface key (DR-0041): FNV-1a of the name and the sorted
 * name/argc pairs, with a rest marker, masked to 31 bits. Adding, removing or
 * recounting an export changes it.
 *
 * Example:
 *   k := m.Key()
 */
func (m Module) Key() int32 {
	all := m.AllExports()
	pairs := make([]string, len(all))
	for i, e := range all {
		pairs[i] = e.Name + "/" + strconv.Itoa(e.Argc)
		if e.Rest {
			pairs[i] += "+"
		}
	}
	sort.Strings(pairs)
	// the types and interfaces, which add nothing for a module without them
	for _, t := range m.Types {
		pairs = append(pairs, "type "+t.Name+"/"+strings.Join(t.Fields, ","))
	}
	for _, i := range m.Interfaces {
		var sigs []string
		for _, g := range i.Methods {
			sigs = append(sigs, g.Name+"/"+strconv.Itoa(g.Argc))
		}
		sort.Strings(sigs)
		pairs = append(pairs, "interface "+i.Name+"/"+strings.Join(sigs, ","))
	}
	sort.Strings(pairs[len(all):])
	h := fnv.New32a()
	h.Write([]byte(m.Name))
	for _, p := range pairs {
		h.Write([]byte{0})
		h.Write([]byte(p))
	}
	return int32(h.Sum32() & 0x7FFFFFFF)
}

/** Symbols writes the symbol form (DR-0041), the only place that does:
 * (symbols Name (key k) (imports) (exports (name n) (name n rest) ...)).
 *
 * Example:
 *   text := m.Symbols()
 */
func (m Module) Symbols() []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "(symbols %s (key %d) (imports) (exports", m.Name, m.Key())
	for _, e := range m.AllExports() {
		if e.Rest {
			fmt.Fprintf(&b, " (%s %d rest)", e.Name, e.Argc)
		} else {
			fmt.Fprintf(&b, " (%s %d)", e.Name, e.Argc)
		}
	}
	b.WriteString(")")
	if len(m.Types) > 0 {
		b.WriteString(" (types")
		for _, t := range m.Types {
			fmt.Fprintf(&b, " (%s (key %d) (fields", t.Name, t.Key())
			for _, f := range t.Fields {
				b.WriteString(" " + f)
			}
			b.WriteString("))")
		}
		b.WriteString(")")
	}
	if len(m.Interfaces) > 0 {
		b.WriteString(" (interfaces")
		for _, i := range m.Interfaces {
			b.WriteString(" (" + i.Name)
			for _, g := range i.Methods {
				fmt.Fprintf(&b, " (%s %d)", g.Name, g.Argc)
			}
			b.WriteString(")")
		}
		b.WriteString(")")
	}
	b.WriteString(")")
	return []byte(b.String())
}

// Registry holds modules by name.
type Registry struct {
	mods  map[string]Module
	order []string
}

// NewRegistry makes an empty registry.
func NewRegistry() *Registry { return &Registry{mods: map[string]Module{}} }

/** Add puts a module in the registry.
 *
 * Returns:
 *   error — the module is not valid or its name is already there
 *
 * Example:
 *   err := r.Add(m)
 */
func (r *Registry) Add(m Module) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if _, ok := r.mods[m.Name]; ok {
		return fmt.Errorf("the module %s is registered twice", m.Name)
	}
	r.mods[m.Name] = m
	r.order = append(r.order, m.Name)
	return nil
}

// Lookup gives the module of a name.
func (r *Registry) Lookup(name string) (Module, bool) {
	m, ok := r.mods[name]
	return m, ok
}

// Modules gives the modules in the order they were added.
func (r *Registry) Modules() []Module {
	out := make([]Module, len(r.order))
	for i, n := range r.order {
		out[i] = r.mods[n]
	}
	return out
}
