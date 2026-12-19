package host

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// compiled is a module compiled against the symbol forms of its imports.
type compiled struct{ name, symb, wasm string }

func compileFor(t *testing.T, source string, with ...compiled) compiled {
	t.Helper()
	var ahead strings.Builder
	for _, w := range with {
		ahead.WriteString(w.symb + "\n")
	}
	name, symb, wasm, err := CompileModule(context.Background(), []byte(ahead.String()), []byte(source))
	if err != nil {
		t.Fatalf("compiling: %v", err)
	}
	return compiled{name, string(symb), string(wasm)}
}

func mustLoad(t *testing.T, s *Session, c compiled) []Stale {
	t.Helper()
	stale, err := s.Load([]byte(c.symb), []byte(c.wasm))
	if err != nil {
		t.Fatalf("loading %s: %v", c.name, err)
	}
	return stale
}

func evalIs(t *testing.T, s *Session, step, source, want string) {
	t.Helper()
	got, err := s.Eval(source)
	var trap *TrapError
	if errors.As(err, &trap) {
		got = "trap"
	} else if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("%s: %s gave %q, want %q", step, source, got, want)
	}
}

// The loader refuses what is out of step, unloads by the symbol file, and
// reports importers that keep the old code after a reload (DR-0044).
func TestSessionLoadUnloadReload(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files := compileFor(t, `(module Files (export read) (define (read n) (+ n 1)))`)
	text := compileFor(t, `(module Text (import Files) (export count total)
  (define total 0)
  (define (count n) (Files.read (Files.read n))))`, files)

	// an import must be loaded first
	if _, err := s.Load([]byte(text.symb), []byte(text.wasm)); err == nil ||
		!strings.Contains(err.Error(), "Files, which is not loaded") {
		t.Errorf("loading Text first gave %v", err)
	}
	mustLoad(t, s, files)
	if stale := mustLoad(t, s, text); len(stale) != 0 {
		t.Errorf("a first load reported %v", stale)
	}
	evalIs(t, s, "loaded", "(Text.count 5)", "7")
	if _, err := s.Load([]byte(files.symb), []byte(files.wasm)); err == nil ||
		!strings.Contains(err.Error(), "unload it first") {
		t.Errorf("loading Files twice gave %v", err)
	}
	// a .symb and a .wasm of different modules
	if _, err := s.Load([]byte(files.symb), []byte(text.wasm)); err == nil {
		t.Error("Files.symb with Text.wasm loaded")
	}

	importers, err := s.Unload("Files")
	if err != nil || len(importers) != 1 || importers[0] != "Text" {
		t.Fatalf("Unload(Files) = %v, %v", importers, err)
	}
	evalIs(t, s, "unloaded", "(Files.read 1)", "trap")
	evalIs(t, s, "importer keeps old cell", "(Text.count 5)", "7")
	if _, err := s.Unload("Files"); err == nil {
		t.Error("a second unload was accepted")
	}

	// same interface, new code: the importer is stale but its key is fine
	same := compileFor(t, `(module Files (export read) (define (read n) (* n 10)))`)
	stale := mustLoad(t, s, same)
	if len(stale) != 1 || stale[0] != (Stale{"Text", "Files", false}) {
		t.Errorf("same-key reload reported %v", stale)
	}
	evalIs(t, s, "reloaded", "(Files.read 1)", "10")
	evalIs(t, s, "importer still old", "(Text.count 5)", "7")

	// a changed interface: the importer's record no longer matches
	s.Unload("Files")
	changed := compileFor(t, `(module Files (export read write) (define (read n) (* n 100)) (define (write n) n))`)
	stale = mustLoad(t, s, changed)
	if len(stale) != 1 || stale[0] != (Stale{"Text", "Files", true}) {
		t.Errorf("changed-key reload reported %v", stale)
	}
	s.Unload("Text")
	if _, err := s.Load([]byte(text.symb), []byte(text.wasm)); err == nil ||
		!strings.Contains(err.Error(), "compile Text again") {
		t.Errorf("loading Text against another Files gave %v", err)
	}
	text2 := compileFor(t, `(module Text (import Files) (export count) (define (count n) (Files.read n)))`, changed)
	if stale := mustLoad(t, s, text2); len(stale) != 0 {
		t.Errorf("loading the importer again reported %v", stale)
	}
	evalIs(t, s, "importer loaded again", "(Text.count 5)", "500")
	if got := strings.Join(s.Loaded(), " "); got != "Files Text" {
		t.Errorf("Loaded() = %q", got)
	}
}

// A module with main runs as a program through the session.
func TestSessionRunMain(t *testing.T) {
	var out strings.Builder
	s, err := NewSession(context.Background(), nil, &out, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hello := compileFor(t, `(module Hello (export f) (define (f) 1) (define (main) (write 42)))`)
	plain := compileFor(t, `(module Plain (export f) (define (f) 1))`)
	mustLoad(t, s, hello)
	mustLoad(t, s, plain)
	if err := s.RunMain("Hello"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "42" {
		t.Errorf("main wrote %q", out.String())
	}
	if err := s.RunMain("Plain"); err == nil || !strings.Contains(err.Error(), "no main") {
		t.Errorf("RunMain(Plain) = %v", err)
	}
	if err := s.RunMain("Nope"); err == nil {
		t.Error("RunMain of an unloaded module succeeded")
	}
}

// Reload checks everything before it unloads (DR-0045).
func TestSessionReload(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	files := compileFor(t, `(module Files (export read) (define (read n) (+ n 1)))`)
	text := compileFor(t, `(module Text (import Files) (export count) (define (count n) (Files.read n)))`, files)
	mustLoad(t, s, files)
	mustLoad(t, s, text)
	reload := func(name string, c compiled) ([]Stale, error) {
		return s.Reload(name, []byte(c.symb), []byte(c.wasm))
	}

	if _, err := reload("Nope", files); err == nil || !strings.Contains(err.Error(), "not loaded") {
		t.Errorf("reloading an unloaded module gave %v", err)
	}
	if _, err := reload("Files", text); err == nil || !strings.Contains(err.Error(), "for Text") {
		t.Errorf("reloading Files with Text's files gave %v", err)
	}
	// the .symb and .wasm of different versions: refused, Files unchanged
	other := compileFor(t, `(module Files (export read write) (define (read n) (* n 10)) (define (write n) n))`)
	if _, err := s.Reload("Files", []byte(other.symb), []byte(files.wasm)); err == nil ||
		!strings.Contains(err.Error(), "out of step") {
		t.Errorf("mismatched files gave %v", err)
	}
	evalIs(t, s, "after a refused reload", "(Files.read 1)", "2")
	// an import loaded with another key: refused, Text unchanged
	text2 := compileFor(t, `(module Text (import Files) (export count) (define (count n) (Files.read n)))`, other)
	if _, err := reload("Text", text2); err == nil || !strings.Contains(err.Error(), "compile Text again") {
		t.Errorf("Text against another Files gave %v", err)
	}
	evalIs(t, s, "Text after a refused reload", "(Text.count 1)", "2")

	// same interface, new code
	same := compileFor(t, `(module Files (export read) (define (read n) (* n 10)))`)
	stale, err := reload("Files", same)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0] != (Stale{"Text", "Files", false}) {
		t.Errorf("Reload reported %v", stale)
	}
	evalIs(t, s, "reloaded", "(Files.read 1)", "10")
	evalIs(t, s, "importer still old", "(Text.count 1)", "2")

	// a trap in _init leaves the module unloaded
	good := compileFor(t, `(module Bad (export x) (define x 1))`)
	bad := compileFor(t, `(module Bad (export x) (define x 2) (begin (car 1)))`)
	mustLoad(t, s, good)
	if _, err := reload("Bad", bad); err == nil || !strings.Contains(err.Error(), "Bad is now unloaded") {
		t.Errorf("a trapping reload gave %v", err)
	}
	if got := strings.Join(s.Loaded(), " "); got != "Files Text" {
		t.Errorf("Loaded() = %q", got)
	}
	evalIs(t, s, "after a trap", "Bad.x", "trap")
}

// ReloadStale loads importers again in dependency order and cascades (DR-0045).
func TestSessionReloadStale(t *testing.T) {
	files := compileFor(t, `(module Files (export read) (define (read n) (+ n 1)))`)
	text := compileFor(t, `(module Text (import Files) (export count) (define (count n) (Files.read n)))`, files)
	top := compileFor(t, `(module Top (import Text) (export go) (define (go n) (Text.count n)))`, text)
	other := compileFor(t, `(module Other (import Files) (export go) (define (go n) (Files.read n)))`, files)
	all := map[string]compiled{"Text": text, "Top": top, "Other": other}

	// setup loads the four modules, then loads a new Files (reload by Reload)
	setup := func(t *testing.T, newFiles compiled) *Session {
		t.Helper()
		s, err := NewSession(context.Background(), nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		for _, c := range []compiled{files, text, top, other} {
			mustLoad(t, s, c)
		}
		if _, err := s.Reload("Files", []byte(newFiles.symb), []byte(newFiles.wasm)); err != nil {
			t.Fatal(err)
		}
		return s
	}
	var asked []string
	source := func(missing string) func(string) ([]byte, []byte, error) {
		return func(m string) ([]byte, []byte, error) {
			asked = append(asked, m)
			if m == missing {
				return nil, nil, errors.New("no such file")
			}
			return []byte(all[m].symb), []byte(all[m].wasm), nil
		}
	}
	names := func(sk []Skipped) string {
		var p []string
		for _, k := range sk {
			p = append(p, k.Module+":"+k.Reason.String())
		}
		return strings.Join(p, " ")
	}

	t.Run("same key cascades", func(t *testing.T) {
		s := setup(t, compileFor(t, `(module Files (export read) (define (read n) (* n 10)))`))
		evalIs(t, s, "importers are old", "(Top.go 3)", "4")
		asked = nil
		res, err := s.ReloadStale("Files", source(""))
		if err != nil {
			t.Fatal(err)
		}
		// Text before Top; Other is independent
		if got := strings.Join(res.Reloaded, " "); got != "Other Text Top" || len(res.Skipped) != 0 {
			t.Errorf("Reloaded = %q, Skipped = %v", got, res.Skipped)
		}
		evalIs(t, s, "Top", "(Top.go 3)", "30")
		evalIs(t, s, "Other", "(Other.go 3)", "30")
		// nothing is stale now
		asked = nil
		res, _ = s.ReloadStale("Files", source(""))
		if len(res.Reloaded) != 0 || len(res.Skipped) != 0 || len(asked) != 0 {
			t.Errorf("a second ReloadStale did %v, asked %v", res, asked)
		}
	})

	t.Run("changed key is compile again, its importers wait", func(t *testing.T) {
		s := setup(t, compileFor(t, `(module Files (export read write) (define (read n) (* n 10)) (define (write n) n))`))
		asked = nil
		res, err := s.ReloadStale("Files", source(""))
		if err != nil {
			t.Fatal(err)
		}
		if got := names(res.Skipped); got != "Other:compile again Text:compile again Top:waiting on a skipped import" ||
			len(res.Reloaded) != 0 || len(asked) != 0 {
			t.Errorf("Skipped = %q, Reloaded = %v, asked %v", got, res.Reloaded, asked)
		}
		evalIs(t, s, "Top keeps old code", "(Top.go 3)", "4")
	})

	t.Run("a source error skips that module only", func(t *testing.T) {
		s := setup(t, compileFor(t, `(module Files (export read) (define (read n) (* n 10)))`))
		res, err := s.ReloadStale("Files", source("Text"))
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(res.Reloaded, " "); got != "Other" {
			t.Errorf("Reloaded = %q", got)
		}
		if got := names(res.Skipped); got != "Text:source failed Top:waiting on a skipped import" {
			t.Errorf("Skipped = %q", got)
		}
		if res.Skipped[0].Err == nil || !strings.Contains(res.Skipped[0].Err.Error(), "no such file") {
			t.Errorf("Err = %v", res.Skipped[0].Err)
		}
		evalIs(t, s, "Other is new", "(Other.go 3)", "30")
		evalIs(t, s, "Top is old", "(Top.go 3)", "4")
	})

	t.Run("a failed load is skipped", func(t *testing.T) {
		s := setup(t, compileFor(t, `(module Files (export read) (define (read n) (* n 10)))`))
		wrong := func(m string) ([]byte, []byte, error) { // Text's .symb with Other's .wasm
			if m == "Text" {
				return []byte(text.symb), []byte(other.wasm), nil
			}
			return []byte(all[m].symb), []byte(all[m].wasm), nil
		}
		res, err := s.ReloadStale("Files", wrong)
		if err != nil {
			t.Fatal(err)
		}
		if got := names(res.Skipped); got != "Text:load failed Top:waiting on a skipped import" {
			t.Errorf("Skipped = %q", got)
		}
		evalIs(t, s, "Text still loaded, old", "(Text.count 3)", "4")
	})

	t.Run("errors", func(t *testing.T) {
		s := setup(t, files2(t))
		if _, err := s.ReloadStale("Nope", source("")); err == nil {
			t.Error("an unloaded name was accepted")
		}
		if _, err := s.ReloadStale("Files", nil); err == nil {
			t.Error("a nil source was accepted")
		}
	})
}

func files2(t *testing.T) compiled {
	return compileFor(t, `(module Files (export read) (define (read n) (* n 10)))`)
}

// A record is made, read and written by the procedures its module defines, and a
// record of another type is refused (DR-0051).
func TestSessionRecords(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	geo := compileFor(t, `(module Geo (export make-Point Point? Point-x Point-y set-Point-x!)
  (record Point x y))`)
	box := compileFor(t, `(module Box (export make-Box) (record Box item))`)
	mustLoad(t, s, geo)
	mustLoad(t, s, box)
	evalIs(t, s, "make", "(Geo.make-Point 1 2)", "#<Geo.Point 1 2>")
	evalIs(t, s, "type test", "(Geo.Point? (Geo.make-Point 1 2))", "#t")
	evalIs(t, s, "other value", "(Geo.Point? 5)", "#f")
	evalIs(t, s, "other record", "(Geo.Point? (Box.make-Box 1))", "#f")
	evalIs(t, s, "field", "(Geo.Point-y (Geo.make-Point 3 4))", "4")
	evalIs(t, s, "define", "(define p (Geo.make-Point 5 6))", "")
	evalIs(t, s, "set", "(Geo.set-Point-x! p 9)", "")
	evalIs(t, s, "set sticks", "(Geo.Point-x p)", "9")
	evalIs(t, s, "not a record", "(Geo.Point-x 5)", "trap")
	evalIs(t, s, "other type", "(Geo.Point-x (Box.make-Box 1))", "trap")
	evalIs(t, s, "arity", "(Geo.make-Point 1)", "trap")
}

// A generic procedure finds the method of its receiver's type, which the type's
// own module installed when it loaded (DR-0051).
func TestSessionMethods(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	io := compileFor(t, `(module Io (export write close Writer?) (interface Writer (write 2) (close 1)))`)
	geo := compileFor(t, `(module Geo (import Io) (export make-Buf contents)
  (record Buf data)
  (define (contents b) (Buf-data b))
  (method Buf (Io.write b s) (set-Buf-data! b (cons s (Buf-data b))))
  (method Buf (Io.close b) 7))`, io)
	half := compileFor(t, `(module Half (import Io) (export make-Half)
  (record Half n)
  (method Half (Io.write h s) s))`, io)
	box := compileFor(t, `(module Box (export make-Box) (record Box item))`)
	mustLoad(t, s, io)
	mustLoad(t, s, geo)
	mustLoad(t, s, half)
	mustLoad(t, s, box)
	evalIs(t, s, "define", "(define b (Geo.make-Buf (quote ())))", "")
	evalIs(t, s, "write", "(Io.write b 1)", "")
	evalIs(t, s, "write again", "(Io.write b 2)", "")
	evalIs(t, s, "state", "(Geo.contents b)", "(2 1)")
	evalIs(t, s, "close", "(Io.close b)", "7")
	evalIs(t, s, "interface test", "(Io.Writer? b)", "#t")
	evalIs(t, s, "half an interface", "(Io.Writer? (Half.make-Half 1))", "#f")
	evalIs(t, s, "half a method", "(Io.write (Half.make-Half 1) 5)", "5")
	evalIs(t, s, "its missing method", "(Io.close (Half.make-Half 1))", "trap")
	evalIs(t, s, "not a writer", "(Io.Writer? (Box.make-Box 1))", "#f")
	evalIs(t, s, "no method", "(Io.write (Box.make-Box 1) 5)", "trap")
	evalIs(t, s, "not a record", "(Io.write 5 5)", "trap")
	evalIs(t, s, "arity", "(Io.write b)", "trap")
}

// Unloading a type's module takes its methods out of the table; loading it again
// puts them back, and a reload that drops a method drops it (DR-0051).
func TestSessionUnloadRemovesMethods(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	io := compileFor(t, `(module Io (export write close Writer?) (interface Writer (write 2) (close 1)))`)
	both := `(module Geo (import Io) (export make-Buf)
  (record Buf data)
  (method Buf (Io.write b s) s)
  (method Buf (Io.close b) 7))`
	geo := compileFor(t, both, io)
	mustLoad(t, s, io)
	mustLoad(t, s, geo)
	evalIs(t, s, "define", "(define b (Geo.make-Buf 0))", "")
	evalIs(t, s, "has both", "(Io.Writer? b)", "#t")
	if _, err := s.Unload("Geo"); err != nil {
		t.Fatal(err)
	}
	evalIs(t, s, "gone", "(Io.Writer? b)", "#f")
	evalIs(t, s, "write is gone", "(Io.write b 1)", "trap")
	mustLoad(t, s, geo)
	evalIs(t, s, "back, for the old record too", "(Io.write b 1)", "1")
	evalIs(t, s, "interface test again", "(Io.Writer? b)", "#t")
	// a new version without close
	less := compileFor(t, `(module Geo (import Io) (export make-Buf)
  (record Buf data)
  (method Buf (Io.write b s) s))`, io)
	if _, err := s.Reload("Geo", []byte(less.symb), []byte(less.wasm)); err != nil {
		t.Fatal(err)
	}
	evalIs(t, s, "write stays", "(Io.write b 2)", "2")
	evalIs(t, s, "close is dropped", "(Io.close b)", "trap")
	evalIs(t, s, "no longer a Writer", "(Io.Writer? b)", "#f")
	// unloading the interface's module keeps what others put in its generics
	if _, err := s.Unload("Io"); err != nil {
		t.Fatal(err)
	}
	mustLoad(t, s, io)
	evalIs(t, s, "generic table survives", "(Io.write b 3)", "3")
}

// A changed layout changes the module's key, so importers are reported, and old
// records are no longer of the type (DR-0051).
func TestSessionReloadChangedLayout(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v1 := compileFor(t, `(module Geo (export make-P P? P-x) (record P x y))`)
	same := compileFor(t, `(module Geo (export make-P P? P-x) (record P x y) (define unrelated 1))`)
	wider := compileFor(t, `(module Geo (export make-P P? P-x) (record P x y z))`)
	user := compileFor(t, `(module User (import Geo) (export mk) (define (mk) (Geo.make-P 1 2)))`, v1)
	mustLoad(t, s, v1)
	mustLoad(t, s, user)
	evalIs(t, s, "define", "(define p (Geo.make-P 1 2))", "")
	evalIs(t, s, "of the type", "(Geo.P? p)", "#t")
	// the same layout: the old record is still of the type
	stale, err := s.Reload("Geo", []byte(same.symb), []byte(same.wasm))
	if err != nil {
		t.Fatal(err)
	}
	_ = stale
	evalIs(t, s, "same layout", "(Geo.P? p)", "#t")
	evalIs(t, s, "same layout, field", "(Geo.P-x p)", "1")
	// a wider layout: another key, another type
	stale, err = s.Reload("Geo", []byte(wider.symb), []byte(wider.wasm))
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0].Module != "User" || !stale[0].KeyChanged {
		t.Errorf("stale = %+v, want User with a changed key", stale)
	}
	evalIs(t, s, "old record, type test", "(Geo.P? p)", "#f")
	evalIs(t, s, "old record, field", "(Geo.P-x p)", "trap")
	evalIs(t, s, "new record", "(Geo.P-x (Geo.make-P 5 6 7))", "5")
}

// Reload instantiates the new module before it unloads the old one, and unloading
// interns names; neither may disturb the names the new module is about to intern.
func TestSessionReloadWithPrivateNames(t *testing.T) {
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	plain := compileFor(t, `(module Geo (export f) (define (f a) (list a)))`)
	private := compileFor(t, `(module Geo (export f g) (define x 1) (define (f a) x) (define (g) (f 0)))`)
	mustLoad(t, s, plain)
	if _, err := s.Reload("Geo", []byte(private.symb), []byte(private.wasm)); err != nil {
		t.Fatal(err)
	}
	evalIs(t, s, "first export", "(Geo.f 5)", "1")
	evalIs(t, s, "second export", "(Geo.g)", "1")
}
