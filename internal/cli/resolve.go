package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rsdoiel/rl"
	"github.com/rsdoiel/rl/internal/imports"
)

// runTarget is what rl run found: the stem of the module to load (the path
// without .wasm or .symb) and where its imports are.
type runTarget struct {
	stem    string
	mapFile string // the rl.imports to read; "" if there is none
	appDir  string // the application directory; "" for a bare module
}

// notFound is an argument that names nothing; it exits 66.
type notFound struct{ msg string }

func (e *notFound) Error() string { return e.msg }

// resolveRun turns the argument of rl run into a target (DR-0047, DR-0048).
// An argument with a separator, or . or .., is used as given and never
// searched. A bare name is tried as a compiled module in the current
// directory, then as an application directory there, then in each directory of
// PATH.
func resolveRun(arg string) (runTarget, error) {
	if arg == "." || arg == ".." || strings.ContainsRune(arg, filepath.Separator) || strings.ContainsRune(arg, '/') {
		if info, err := os.Stat(arg); err == nil && info.IsDir() {
			return openApplication(arg)
		}
		return moduleTarget(arg), nil
	}
	stem := strings.TrimSuffix(arg, filepath.Ext(arg))
	// a compiled module in the current directory, as before
	for _, ext := range []string{".wasm", ".symb"} {
		if _, err := os.Stat(stem + ext); err == nil {
			return moduleTarget(arg), nil
		}
	}
	searched := []string{"."}
	if isApplication(arg) {
		return openApplication(arg)
	}
	for _, p := range filepath.SplitList(os.Getenv("PATH")) {
		if p == "" || !filepath.IsAbs(p) {
			continue
		}
		searched = append(searched, p)
		if dir := filepath.Join(p, arg); isApplication(dir) {
			return openApplication(dir)
		}
	}
	return runTarget{}, &notFound{fmt.Sprintf("%s: no compiled module or application directory of that name (compile it first); looked in %s",
		arg, strings.Join(searched, ", "))}
}

func moduleTarget(arg string) runTarget {
	base := strings.TrimSuffix(arg, filepath.Ext(arg))
	t := runTarget{stem: base}
	if path := imports.Find(filepath.Dir(base)); path != "" {
		t.mapFile = path
	}
	return t
}

// entryOf gives the entry module of an application directory and whether the
// directory is one: its map names an entry whose files are in it, or, for a
// hand-written tree, it holds Name.wasm and Name.symb for its own name.
func entryOf(dir string) (string, bool, error) {
	if app, err := imports.ReadApp(filepath.Join(dir, imports.MapFile)); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", false, err
		}
	} else if app != nil && app.Entry != "" {
		return app.Entry, hasModule(dir, app.Entry), nil
	}
	name := filepath.Base(dir)
	return name, hasModule(dir, name), nil
}

func hasModule(dir, name string) bool {
	for _, ext := range []string{".wasm", ".symb"} {
		if info, err := os.Stat(filepath.Join(dir, name+ext)); err != nil || info.IsDir() {
			return false
		}
	}
	return true
}

func isApplication(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	_, ok, err := entryOf(dir)
	return err == nil && ok
}

// openApplication checks a directory named to run and makes its target. The
// version check is here: an rl older than the one that built it is an error.
func openApplication(dir string) (runTarget, error) {
	entry, ok, err := entryOf(dir)
	if err != nil {
		return runTarget{}, err
	}
	if !ok {
		return runTarget{}, &notFound{fmt.Sprintf("%s: the application needs %s.wasm and %s.symb in it", dir, entry, entry)}
	}
	mapFile := filepath.Join(dir, imports.MapFile)
	t := runTarget{stem: filepath.Join(dir, entry), appDir: dir}
	if _, err := os.Stat(mapFile); err == nil {
		t.mapFile = mapFile
		if app, err := imports.ReadApp(mapFile); err == nil && app != nil {
			if want := app.Fields["rl-version"]; want != "" {
				older, err := versionBefore(rl.Version, want)
				if err != nil {
					return runTarget{}, fmt.Errorf("%s: %v", mapFile, err)
				}
				if older {
					return runTarget{}, fmt.Errorf("%s was built by rl %s and this is rl %s; use rl %s or later", dir, want, rl.Version, want)
				}
			}
		}
	}
	return t, nil
}

// versionBefore says whether version a is older than b. Versions are numbers
// separated by dots; anything after a - or + is ignored.
func versionBefore(a, b string) (bool, error) {
	pa, err := versionParts(a)
	if err != nil {
		return false, err
	}
	pb, err := versionParts(b)
	if err != nil {
		return false, err
	}
	for i := 0; i < max(len(pa), len(pb)); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			return x < y, nil
		}
	}
	return false, nil
}

func versionParts(v string) ([]int, error) {
	core := strings.TrimPrefix(v, "v")
	if i := strings.IndexAny(core, "-+"); i >= 0 {
		core = core[:i]
	}
	var out []int
	for _, p := range strings.Split(core, ".") {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("%q is not a version", v)
		}
		out = append(out, n)
	}
	return out, nil
}
