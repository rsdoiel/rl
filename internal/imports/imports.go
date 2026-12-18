// Package imports finds the files of a module's imports (DR-0043). A file named
// rl.imports maps a module name to the directory holding Name.wasm and
// Name.symb. rl finds it by walking up from the source, as go.mod is found.
package imports

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MapFile is the name of the import map.
const MapFile = "rl.imports"

// Standard is the set of modules built into rl. They need no entry in a map and
// a map may not shadow them. None are built yet.
var Standard = map[string]bool{}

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

/** ReadMap reads an import map.
 *
 * Parameters:
 *   path (string) — an rl.imports file
 *
 * Returns:
 *   map[string]string — each module name to its directory, made absolute
 *     against the directory of the map file
 *   error — the file is unreadable, is not (imports (Name "dir") ...), names a
 *     module twice, or shadows a standard module
 *
 * Example:
 *   m, err := ReadMap("/home/me/app/rl.imports")
 */
func ReadMap(path string) (map[string]string, error) {
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	forms, err := read(string(text))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(forms) != 1 || !isHead(forms[0], "imports") {
		return nil, fmt.Errorf("%s: want one (imports (Name \"dir\") ...) form", path)
	}
	base := filepath.Dir(path)
	out := map[string]string{}
	for _, entry := range forms[0].list[1:] {
		if len(entry.list) != 2 || entry.list[0].atom == "" || !entry.list[1].isString {
			return nil, fmt.Errorf("%s: an entry is (Name \"dir\")", path)
		}
		name, dir := entry.list[0].atom, entry.list[1].atom
		switch {
		case Standard[name]:
			return nil, fmt.Errorf("%s: %s is a standard module and cannot be shadowed", path, name)
		case out[name] != "":
			return nil, fmt.Errorf("%s: %s is named twice", path, name)
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(base, dir)
		}
		out[name] = dir
	}
	return out, nil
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
 * source on the compiler's input.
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
	names, err := Names(source)
	if err != nil || len(names) == 0 {
		return nil, err
	}
	var out []byte
	var m map[string]string
	for _, name := range names {
		if Standard[name] {
			return nil, fmt.Errorf("the standard module %s has no symbol file yet", name)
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
