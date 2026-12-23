package imports

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/modules"
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNames(t *testing.T) {
	for _, c := range []struct {
		source string
		want   []string
	}{
		{"(module A (import B C) (export f))", []string{"B", "C"}},
		{"; note\n(module A (import B) (import B C))", []string{"B", "C"}},
		{"(module A (export f))", nil},
		{"(write 1)", nil},
		{"", nil},
	} {
		got, err := Names([]byte(c.source))
		if err != nil || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%q gave %v, %v; want %v", c.source, got, err, c.want)
		}
	}
	if _, err := Names([]byte("(module A")); err == nil {
		t.Error("an open list was accepted")
	}
}

func TestFindAndReadMap(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "wil.imports"), "; libs\n(imports (Text \"lib/Text\") (Calc \"/abs/Calc\"))")
	write(t, filepath.Join(root, "a", "b", "x.wil"), "")
	if got := Find(filepath.Join(root, "a", "b")); got != filepath.Join(root, "wil.imports") {
		t.Errorf("Find gave %q", got)
	}
	// the nearest map wins
	write(t, filepath.Join(root, "a", "wil.imports"), "(imports)")
	if got := Find(filepath.Join(root, "a", "b")); got != filepath.Join(root, "a", "wil.imports") {
		t.Errorf("Find gave %q", got)
	}
	m, err := ReadMap(filepath.Join(root, "wil.imports"))
	want := map[string]string{"Text": filepath.Join(root, "lib/Text"), "Calc": "/abs/Calc"}
	if err != nil || !reflect.DeepEqual(m, want) {
		t.Errorf("ReadMap gave %v, %v", m, err)
	}
}

func TestReadMapErrors(t *testing.T) {
	Standard["Std"] = true
	defer delete(Standard, "Std")
	for text, want := range map[string]string{
		`(imports (A "x") (A "y"))`: "twice",
		`(imports (Std "x"))`:       "standard module",
		`(imports (A x))`:           "an entry is",
		`(other)`:                   "want one",
		`(imports) (imports)`:       "want one",
		`(app (entry A))`:           "want one",
		`(imports`:                  "not closed",
	} {
		path := filepath.Join(t.TempDir(), "wil.imports")
		write(t, path, text)
		if _, err := ReadMap(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
}

func TestSymbols(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "wil.imports"), `(imports (B "lib/B") (C "lib/C"))`)
	write(t, filepath.Join(root, "lib/B/B.symb"), "(symbols B (key 1))\n")
	write(t, filepath.Join(root, "lib/C/C.symb"), "(symbols C (key 2))")
	src := filepath.Join(root, "app")
	got, err := Symbols([]byte("(module A (import B C))"), src)
	if want := "(symbols B (key 1))\n(symbols C (key 2))\n"; err != nil || string(got) != want {
		t.Errorf("gave %q, %v", got, err)
	}
	for source, want := range map[string]string{
		"(module A (import D))": "D is not in",
		"(module A)":            "",
	} {
		got, err := Symbols([]byte(source), src)
		if want == "" && (err != nil || len(got) != 0) || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%s: %q, %v", source, got, err)
		}
	}
	// a map entry whose files are missing
	write(t, filepath.Join(root, "wil.imports"), `(imports (E "nowhere"))`)
	if _, err := Symbols([]byte("(module A (import E))"), src); err == nil || !strings.Contains(err.Error(), "compile it first") {
		t.Errorf("missing file: %v", err)
	}
	// no map at all
	if _, err := Symbols([]byte("(module A (import B))"), t.TempDir()); err == nil && Find(os.TempDir()) == "" {
		t.Error("no map was accepted")
	}
}

func TestReadApp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wil.imports")
	write(t, path, `(imports (B "lib/B"))
; the application
(app
  (entry myapp)
  (wil-version "0.0.33")
  (git-dirty true)
  (future-key "kept"))`)
	app, err := ReadApp(path)
	want := map[string]string{"entry": "myapp", "wil-version": "0.0.33", "git-dirty": "true", "future-key": "kept"}
	if err != nil || app == nil || app.Entry != "myapp" || !reflect.DeepEqual(app.Fields, want) {
		t.Fatalf("ReadApp gave %+v, %v", app, err)
	}
	if m, err := ReadMap(path); err != nil || len(m) != 1 {
		t.Errorf("ReadMap with an app form gave %v, %v", m, err)
	}
	// no app form
	write(t, path, `(imports)`)
	if app, err := ReadApp(path); app != nil || err != nil {
		t.Errorf("no app form gave %+v, %v", app, err)
	}
	// an app form with no entry is a hand-written tree's
	write(t, path, `(imports) (app (wil-version "1"))`)
	if app, err := ReadApp(path); err != nil || app == nil || app.Entry != "" {
		t.Errorf("no entry gave %+v, %v", app, err)
	}
	for text, want := range map[string]string{
		`(imports) (app (entry A) (entry B))`: "twice",
		`(imports) (app (entry "A"))`:         "module name",
		`(imports) (app entry)`:               "(key value)",
		`(imports) (app (entry))`:             "(key value)",
		`(imports) (app (entry (A)))`:         "(key value)",
		`(imports) (app) (app)`:               "want one",
	} {
		write(t, path, text)
		if _, err := ReadApp(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", text, err, want)
		}
	}
}

// A standard module needs no map: its symbol form comes from the registry. A
// map entry for a name the host registers is the shadowing error.
func TestSymbolsOfStandardModule(t *testing.T) {
	dir := t.TempDir()
	src := []byte("(module App (import Path) (export f) (define (f) 1))")
	got, err := Symbols(src, dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(got), "(symbols Path (key ") || !strings.Contains(string(got), "(join 0 rest)") {
		t.Errorf("Symbols gave %q", got)
	}
	reg := modules.NewRegistry()
	reg.Add(modules.Module{Name: "Find", Exports: []modules.Export{{Name: "page", Argc: 1}}})
	got, err = SymbolsWith([]byte("(module App (import Find) (export f) (define (f) 1))"), dir, reg)
	if err != nil || !strings.Contains(string(got), "(page 1)") {
		t.Errorf("SymbolsWith gave %q, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, MapFile), []byte(`(imports (Find "x"))`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := SymbolsWith([]byte("(module App (import Find) (export f) (define (f) 1))"), dir, reg); err == nil ||
		!strings.Contains(err.Error(), "cannot be shadowed") {
		t.Errorf("a map entry for a registered module gave %v", err)
	}
}
