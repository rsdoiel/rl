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

// Module is a virtual module.
type Module struct {
	Name    string
	Exports []Export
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
	pairs := make([]string, len(m.Exports))
	for i, e := range m.Exports {
		pairs[i] = e.Name + "/" + strconv.Itoa(e.Argc)
		if e.Rest {
			pairs[i] += "+"
		}
	}
	sort.Strings(pairs)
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
	for _, e := range m.Exports {
		if e.Rest {
			fmt.Fprintf(&b, " (%s %d rest)", e.Name, e.Argc)
		} else {
			fmt.Fprintf(&b, " (%s %d)", e.Name, e.Argc)
		}
	}
	b.WriteString("))")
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
