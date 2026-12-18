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
