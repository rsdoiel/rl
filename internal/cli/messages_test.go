package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// What wil says when the compiler refuses a source.
func TestCompileMessages(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"(write (quote a)", "the ( on line 1 is never closed"},
		{"(define (f)\n  1\n\n(f)", "the ( on line 1 is never closed"},
		{"; a ) here\n(write 1))", "the ) on line 2 closes nothing"},
		{"(write 1)\n)", "the ) on line 2 closes nothing"},
		{"(write (quote (. a)))", "bad input text"},
		{"(write 5000000000000000000)", "number out of range"},
		{"(if)", "bad form: (if)"},
		{"(define (f) (define y 1) y)", "define below top level: "},
		{"(define-macro (m) (car 5)) (m)", "not a pair: 5"},
		{"(define-macro (m) (nope)) (m)", "unbound symbol: nope"},
	} {
		code, _, stderr := run(t, c.source, "")
		if code != 65 || !strings.Contains(stderr, ".wil: "+c.want) || strings.Contains(stderr, "wil error") {
			t.Errorf("%q: code %d, stderr %q, want %q", c.source, code, stderr, c.want)
		}
	}
}

// A module's main is private: the compile verb says so in words.
func TestCompileMainMessages(t *testing.T) {
	for _, c := range []struct{ name, source, want string }{
		{"A", "(module A (export main) (define (main) 1))", "main exported: main"},
		{"B", "(module B (define (main x) x))", "bad main: main"},
	} {
		file := filepath.Join(t.TempDir(), c.name+".wil")
		if err := os.WriteFile(file, []byte(c.source), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		code := Run("wil", []string{"compile", file}, strings.NewReader(""), &stdout, &stderr)
		if code != 65 || !strings.Contains(stderr.String(), c.want) || strings.Contains(stderr.String(), "wil error") {
			t.Errorf("%s: code %d, stderr %q, want %q", c.name, code, stderr.String(), c.want)
		}
	}
}

// A _test.wil file beside a module never reaches what wil builds:
// compile and build give the same bytes with and without one.
func TestTestFileNotInBuild(t *testing.T) {
	dir := t.TempDir()
	source := "(module Calc (export twice)\n  (define (twice n) (* 2 n))\n  (define (main) (write (twice 21))))\n"
	if err := os.WriteFile(filepath.Join(dir, "Calc.wil"), []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	build := func() map[string][]byte {
		out := map[string][]byte{}
		var stdout, stderr bytes.Buffer
		if code := Run("wil", []string{"compile", filepath.Join(dir, "Calc.wil")}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("compile: %d %s", code, stderr.String())
		}
		app := filepath.Join(dir, "app")
		os.RemoveAll(app)
		if code := Run("wil", []string{"build", "-o", app, filepath.Join(dir, "Calc.wil")}, strings.NewReader(""), &stdout, &stderr); code != 0 {
			t.Fatalf("build: %d %s", code, stderr.String())
		}
		for _, f := range []string{"Calc.wasm", "Calc.symb", "app/Calc.wasm", "app/Calc.symb", "app/wil.imports"} {
			b, err := os.ReadFile(filepath.Join(dir, f))
			if err != nil {
				t.Fatal(err)
			}
			out[f] = b
		}
		return out
	}
	before := build()
	test := "(module Calc (import Test)\n  (define (test-twice t) (Test.error t \"never\")))\n"
	if err := os.WriteFile(filepath.Join(dir, "Calc_test.wil"), []byte(test), 0o644); err != nil {
		t.Fatal(err)
	}
	after := build()
	// wil.imports records when the directory was built, to the second, so two
	// builds may differ in that one line; the date is not what is tested.
	built := regexp.MustCompile(`\(date-built "[^"]*"\)`)
	same := func(b []byte) []byte { return built.ReplaceAll(b, []byte(`(date-built "")`)) }
	for f, b := range before {
		if !bytes.Equal(same(b), same(after[f])) {
			t.Errorf("%s changed when Calc_test.wil was added", f)
		}
	}
}
