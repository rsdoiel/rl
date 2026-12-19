// Package imports finds the files of a module's imports (DR-0043). A file named
// rl.imports maps a module name to the directory holding Name.wasm and
// Name.symb. rl finds it by walking up from the source, as go.mod is found.
package imports

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rsdoiel/rl/internal/modules"
	"github.com/rsdoiel/rl/internal/stdlib"
)

// MapFile is the name of the import map.
const MapFile = "rl.imports"

// Standard is the set of modules built into rl (DR-0050). They need no entry in
// a map and a map may not shadow them.
var Standard = standardNames()

func standardNames() map[string]bool {
	names := map[string]bool{}
	for _, m := range stdlib.Modules() {
		names[m.Name] = true
	}
	return names
}

/** Find walks up from a directory to the nearest import map.
 *
 * Parameters:
 *   dir (string) — where to start, usually the source file's directory
 *
 * Returns:
 *   string — the path of rl.imports, "" if there is none
 *
 * Example:
 *   path := Find("/home/me/app")
 */
func Find(dir string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		path := filepath.Join(dir, MapFile)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// App is the (app ...) form of an import map (DR-0047, DR-0048): facts about an
// application directory. Every field is one atom or string.
type App struct {
	// Entry is the module that holds main; "" if the form has no (entry Name).
	Entry string
	// Fields holds every field of the form by key, Entry's included. A key this
	// rl does not know is kept, not an error, so an older rl reads a newer map.
	Fields map[string]string
}

/** ReadMap reads an import map.
 *
 * Parameters:
 *   path (string) — an rl.imports file
 *
 * Returns:
 *   map[string]string — each module name to its directory, made absolute
 *     against the directory of the map file
 *   error — the file is unreadable, is not one (imports (Name "dir") ...) form
 *     with at most one (app ...) form, names a module twice, or shadows a
 *     standard module
 *
 * Example:
 *   m, err := ReadMap("/home/me/app/rl.imports")
 */
func ReadMap(path string) (map[string]string, error) {
	m, _, err := ReadFile(path)
	return m, err
}

/** ReadApp reads the (app ...) form of an import map.
 *
 * Parameters:
 *   path (string) — an rl.imports file
 *
 * Returns:
 *   *App — the form's fields; nil if the map has no (app ...) form
 *   error — as ReadMap, or the form has a field that is not (key value), names
 *     a key twice, or its (entry ...) is not a symbol
 *
 * Example:
 *   app, err := ReadApp("/home/me/app/rl.imports")
 */
func ReadApp(path string) (*App, error) {
	_, app, err := ReadFile(path)
	return app, err
}

/** ReadFile reads an import map whole: the modules and the (app ...) form.
 *
 * Parameters:
 *   path (string) — an rl.imports file
 *
 * Returns:
 *   map[string]string — as ReadMap
 *   *App — as ReadApp
 *   error — as ReadMap and ReadApp
 *
 * Example:
 *   m, app, err := ReadFile("/home/me/app/rl.imports")
 */
func ReadFile(path string) (map[string]string, *App, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	forms, err := read(string(text))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	const shape = "%s: want one (imports (Name \"dir\") ...) form and at most one (app ...) form"
	var imp, app *datum
	for i := range forms {
		switch {
		case isHead(forms[i], "imports") && imp == nil:
			imp = &forms[i]
		case isHead(forms[i], "app") && app == nil:
			app = &forms[i]
		default:
			return nil, nil, fmt.Errorf(shape, path)
		}
	}
	if imp == nil {
		return nil, nil, fmt.Errorf(shape, path)
	}
	base := filepath.Dir(path)
	out := map[string]string{}
	for _, entry := range imp.list[1:] {
		if len(entry.list) != 2 || entry.list[0].atom == "" || !entry.list[1].isString {
			return nil, nil, fmt.Errorf("%s: an entry is (Name \"dir\")", path)
		}
		name, dir := entry.list[0].atom, entry.list[1].atom
		switch {
		case Standard[name]:
			return nil, nil, fmt.Errorf("%s: %s is a standard module and cannot be shadowed", path, name)
		case out[name] != "":
			return nil, nil, fmt.Errorf("%s: %s is named twice", path, name)
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(base, dir)
		}
		out[name] = dir
	}
	if app == nil {
		return out, nil, nil
	}
	result := &App{Fields: map[string]string{}}
	for _, field := range app.list[1:] {
		if len(field.list) != 2 || field.list[0].atom == "" || field.list[0].isString ||
			field.list[1].isList || field.list[1].atom == "" && !field.list[1].isString {
			return nil, nil, fmt.Errorf("%s: a field of (app ...) is (key value)", path)
		}
		key := field.list[0].atom
		if _, dup := result.Fields[key]; dup {
			return nil, nil, fmt.Errorf("%s: (app ...) has %s twice", path, key)
		}
		result.Fields[key] = field.list[1].atom
		if key == "entry" {
			if field.list[1].isString {
				return nil, nil, fmt.Errorf("%s: (entry ...) is a module name, not a string", path)
			}
			result.Entry = field.list[1].atom
		}
	}
	return out, result, nil
}

/** Names gives the modules a source imports: the (import ...) clause of its
 * (module Name ...) form.
 *
 * Parameters:
 *   source ([]byte) — a module's source
 *
 * Returns:
 *   []string — the names, in order, without repeats
 *   error — the source is unreadable; a source that is not a module has none
 *
 * Example:
 *   names, err := Names([]byte("(module A (import B C) (export f))"))
 */
func Names(source []byte) ([]string, error) {
	forms, err := read(string(source))
	if err != nil {
		return nil, err
	}
	if len(forms) == 0 || !isHead(forms[0], "module") {
		return nil, nil
	}
	var names []string
	seen := map[string]bool{}
	for _, clause := range forms[0].list[2:] {
		if !isHead(clause, "import") {
			continue
		}
		for _, n := range clause.list[1:] {
			if n.atom != "" && !n.isString && !seen[n.atom] {
				seen[n.atom] = true
				names = append(names, n.atom)
			}
		}
	}
	return names, nil
}

/** Symbols gathers the symbol forms of a module's imports, to go ahead of its
 * source on the compiler's input. A standard module's form comes from the
 * standard registry.
 *
 * Parameters:
 *   source ([]byte) — a module's source
 *   dir (string) — the directory of the source file, where the walk begins
 *
 * Returns:
 *   []byte — each import's Name.symb, one after another; empty if none
 *   error — the map is missing or wrong, a name is not in it, or a file is
 *     missing
 *
 * Example:
 *   ahead, err := Symbols(source, "/home/me/app")
 */
func Symbols(source []byte, dir string) ([]byte, error) {
	return SymbolsWith(source, dir, stdlib.Registry())
}

/** SymbolsWith is Symbols for a program that registers modules of its own
 * (DR-0050): a name in reg takes its form from there, and a map entry for it
 * is the shadowing error.
 *
 * Parameters:
 *   source ([]byte) — a module's source
 *   dir (string) — the directory of the source file, where the walk begins
 *   reg (*modules.Registry) — the modules the host provides; nil for none
 *
 * Returns:
 *   []byte — each import's symbol form, one after another; empty if none
 *   error — as Symbols, or a registered name is also in the map
 *
 * Example:
 *   ahead, err := SymbolsWith(source, dir, reg)
 */
func SymbolsWith(source []byte, dir string, reg *modules.Registry) ([]byte, error) {
	names, err := Names(source)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	var out []byte
	var m map[string]string
	read := func() error {
		path := Find(dir)
		if path == "" {
			return nil
		}
		var err error
		m, err = ReadMap(path)
		return err
	}
	for _, name := range names {
		if reg != nil {
			if mod, ok := reg.Lookup(name); ok {
				if m == nil {
					if err := read(); err != nil {
						return nil, err
					}
				}
				if _, shadow := m[name]; shadow {
					return nil, fmt.Errorf("%s is provided by this host and cannot be shadowed in %s", name, MapFile)
				}
				out = append(append(out, mod.Symbols()...), '\n')
				continue
			}
		}
		if m == nil {
			path := Find(dir)
			if path == "" {
				return nil, fmt.Errorf("the module imports %s but there is no %s above %s", name, MapFile, dir)
			}
			if m, err = ReadMap(path); err != nil {
				return nil, err
			}
		}
		where, ok := m[name]
		if !ok {
			return nil, fmt.Errorf("%s is not in %s", name, MapFile)
		}
		text, err := os.ReadFile(filepath.Join(where, name+".symb"))
		if err != nil {
			return nil, fmt.Errorf("import %s: %w (compile it first)", name, err)
		}
		out = append(append(out, strings.TrimSpace(string(text))...), '\n')
	}
	return out, nil
}
