package host

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func newUnloadSession(t *testing.T) *Session {
	t.Helper()
	s, err := NewSession(context.Background(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func global(s *Session, name string) uint64 { return s.runtime.ExportedGlobal(name).Get() }

// DR-0058: unloading frees a module's slots, root and instance once no live
// value reaches it. A churn that takes far more than the 8,192 table slots in
// total still runs, and the heap does not grow with it.
func TestSessionUnloadChurn(t *testing.T) {
	s := newUnloadSession(t)
	var fns, exports strings.Builder
	for i := 0; i < 20; i++ {
		fmt.Fprintf(&exports, " f%d", i)
		fmt.Fprintf(&fns, "(define (f%d n) (+ n %d))\n", i, i)
	}
	var hpMid uint64
	for round := 0; round < 600; round++ {
		c := compileFor(t, fmt.Sprintf("(module Churn (export%s)\n%s)", exports.String(), fns.String()))
		mustLoad(t, s, c)
		evalIs(t, s, "call", "(Churn.f19 1)", "20")
		if _, err := s.Unload("Churn"); err != nil {
			t.Fatal(err)
		}
		if err := s.Collect(); err != nil {
			t.Fatal(err)
		}
		if round == 100 {
			hpMid = global(s, "gc_hp")
		}
	}
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if n := global(s, "slot_next"); n > 100 {
		t.Errorf("slot_next = %d after the churn, want it near code_base", n)
	}
	if r := s.Retired(); len(r) != 0 {
		t.Errorf("still retired: %v", r)
	}
	if hp := global(s, "gc_hp"); hp > hpMid+(256<<10) {
		t.Errorf("heap end grew from %d to %d over the churn", hpMid, hp)
	}
}

// A closure made before an unload still runs the old code and keeps the module
// until it is dropped.
func TestSessionUnloadKeepsHeldClosure(t *testing.T) {
	s := newUnloadSession(t)
	mustLoad(t, s, compileFor(t, `(module Mk (export make) (define (make n) (lambda (m) (+ n m))))`))
	evalIs(t, s, "define", "(define held (Mk.make 5))", "")
	if _, err := s.Unload("Mk"); err != nil {
		t.Fatal(err)
	}
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if got := s.Retired(); len(got) != 1 || got[0] != "Mk" {
		t.Fatalf("Retired() = %v, want [Mk]", got)
	}
	evalIs(t, s, "old code runs", "(held 2)", "7")
	evalIs(t, s, "drop", "(define held 0)", "")
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if got := s.Retired(); len(got) != 0 {
		t.Errorf("Retired() = %v after the closure was dropped", got)
	}
	// the freed slots are reused by the next module
	before := global(s, "slot_next")
	mustLoad(t, s, compileFor(t, `(module Mk (export make) (define (make n) (lambda (m) (* n m))))`))
	if after := global(s, "slot_next"); after > before+2 {
		t.Errorf("slot_next went from %d to %d: the freed slots were not reused", before, after)
	}
	evalIs(t, s, "new code", "((Mk.make 3) 4)", "12")
}

// A stale importer keeps the old version alive; loading it again frees it.
func TestSessionUnloadStaleImporter(t *testing.T) {
	s := newUnloadSession(t)
	files := compileFor(t, `(module Files (export read) (define (read n) (+ n 1)))`)
	text := compileFor(t, `(module Text (import Files) (export count) (define (count n) (Files.read n)))`, files)
	mustLoad(t, s, files)
	mustLoad(t, s, text)
	if _, err := s.Reload("Files", []byte(files.symb), []byte(files.wasm)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Collect(); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Retired(); len(got) != 1 || got[0] != "Files" {
		t.Fatalf("Retired() = %v, want [Files]", got)
	}
	evalIs(t, s, "importer on old code", "(Text.count 1)", "2")
	if _, err := s.Reload("Text", []byte(text.symb), []byte(text.wasm)); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := s.Collect(); err != nil {
			t.Fatal(err)
		}
	}
	// Text's old version is retired now and nothing reaches it; Files is free too
	if got := s.Retired(); len(got) != 0 {
		t.Errorf("Retired() = %v after the importer was loaded again", got)
	}
	evalIs(t, s, "new importer", "(Text.count 1)", "2")
}

// A module is retired by Unload and freed only by a collection that follows.
func TestSessionUnloadStampEdge(t *testing.T) {
	s := newUnloadSession(t)
	mustLoad(t, s, compileFor(t, `(module Edge (export f) (define (f n) n))`))
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Unload("Edge"); err != nil {
		t.Fatal(err)
	}
	// no collection since the unload: it is retired, not freed
	if got := s.Retired(); len(got) != 1 {
		t.Fatalf("Retired() = %v, want [Edge]", got)
	}
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if got := s.Retired(); len(got) != 0 {
		t.Errorf("Retired() = %v after a collection", got)
	}
}
