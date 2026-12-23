package testmod

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/host"
	"github.com/rsdoiel/wil/internal/modules"
	"github.com/rsdoiel/wil/internal/stdlib"
)

const moduleSrc = `; the module
(module Calc (import Strings) (export twice)
  ; private
  (define (helper n) (+ n 1))
  (define (twice n) (* 2 (helper n)))
  (define (shout s) (Strings.to-upper s)))
`

const testSrc = `; tests of Calc
(module Calc (import Test)
  (define (test-twice t)
    (if (= (twice 3) 8) 1 (Test.error t "twice 3 is not 8")))
  (define (test-helper t) ; reaches a private definition
    (if (= (helper 1) 2) 1 (Test.error t "helper")))
  (define (test-shout t) (Test.log t (shout "x")))
  (define (not-a-test t) 1))
`

func TestCombine(t *testing.T) {
	src, tests, err := Combine([]byte(moduleSrc), []byte(testSrc))
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(tests) != "[test-twice test-helper test-shout]" {
		t.Errorf("tests: %v", tests)
	}
	for _, want := range []string{"(module Calc", "(import Strings Test)", "(export twice test-twice test-helper test-shout)", "(define (helper n)", "(define (not-a-test t) 1)"} {
		if !strings.Contains(string(src), want) {
			t.Errorf("the combined source lacks %q:\n%s", want, src)
		}
	}
	// the module's body comes before the test file's
	if strings.Index(string(src), "(define (twice n)") > strings.Index(string(src), "(define (test-twice t)") {
		t.Errorf("the module's body should come first:\n%s", src)
	}
}

// The combined module compiles and loads, and its tests reach a private
// definition (helper is not exported).
func TestCombineRuns(t *testing.T) {
	src, tests, err := Combine([]byte(moduleSrc), []byte(testSrc))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := host.NewSession(ctx, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	st := New()
	var ahead []byte
	for _, m := range append(stdlib.Modules(), st.Module()) {
		if err := s.Register(m); err != nil {
			t.Fatal(err)
		}
		if m.Name == "Strings" || m.Name == "Test" {
			ahead = append(append(ahead, m.Symbols()...), '\n')
		}
	}
	_, symbols, wasm, err := host.CompileModule(ctx, ahead, src)
	if err != nil {
		t.Fatalf("the combined module does not compile: %v\n%s", err, src)
	}
	if _, err := s.Load(symbols, wasm); err != nil {
		t.Fatal(err)
	}
	for _, name := range tests {
		id, r := st.Begin()
		err := s.Apply("Calc."+name, func(c *modules.Call) ([]modules.Value, error) {
			n, err := c.Int(id)
			if err != nil {
				return nil, err
			}
			rec, err := c.MakeRecord("Test.T", n)
			return []modules.Value{rec}, err
		}, func(*modules.Call, modules.Value) error { return nil })
		if err != nil || r.Failed {
			t.Errorf("%s: %v %+v", name, err, *r)
		}
		if name == "test-shout" && fmt.Sprint(r.Lines) != "[X]" {
			t.Errorf("test-shout logged %v", r.Lines)
		}
	}
}

func TestCombineErrors(t *testing.T) {
	for _, c := range []struct{ name, module, test, want string }{
		{"other name", moduleSrc, "(module Other (import Test))", "the test file is for module Other, not Calc"},
		{"export clause", moduleSrc, "(module Calc (import Test) (export x) (define x 1))", "a test file has no export clause"},
		{"two arguments", moduleSrc, "(module Calc (import Test)\n(define (test-a t u) 1))", "test-a takes 2 arguments"},
		{"no arguments", moduleSrc, "(module Calc (import Test)\n(define (test-a) 1))", "test-a takes 0 arguments"},
		{"not a module", moduleSrc, "(define x 1)", "a file holds one (module Name ...) form"},
		{"two forms", moduleSrc, "(module Calc) (module Calc)", "a file holds one (module Name ...) form"},
		{"unbalanced", moduleSrc, "(module Calc", "the ( is never closed"},
		{"bad module", "(module", testSrc, "module: 1:1: the ( is never closed"},
		{"module is not a module", "(define x 1)", testSrc, "module: a file holds one"},
	} {
		_, _, err := Combine([]byte(c.module), []byte(c.test))
		var ce *CombineError
		if !errors.As(err, &ce) || !strings.Contains(ce.Error(), c.want) {
			t.Errorf("%s: got %v, want %q", c.name, err, c.want)
		}
	}
}
