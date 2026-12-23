package testmod

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/host"
	"github.com/rsdoiel/wil/internal/modules"
)

const source = `(module M (import Test)
  (export test-ok test-error test-fatal test-log test-fail test-failnow test-skip test-trap test-failed)
  (define n 0)
  (define (test-ok t) 1)
  (define (test-error t) (Test.error t "e1") (Test.error t "e2") (set! n (+ n 1)))
  (define (test-fatal t) (Test.fatal t "boom") (set! n 1000))
  (define (test-log t) (Test.log t "note"))
  (define (test-fail t) (Test.fail t) (set! n (+ n 1)))
  (define (test-failnow t) (Test.fail-now t) (set! n 1000))
  (define (test-skip t) (Test.skip t "not here") (set! n 1000))
  (define (test-trap t) (car 5))
  (define (test-failed t) (Test.error t (if (Test.failed? t) "yes" "no")) (Test.fail t) (Test.error t (if (Test.failed? t) "yes" "no"))))`

func session(t *testing.T) (*host.Session, *State) {
	t.Helper()
	ctx := context.Background()
	s, err := host.NewSession(ctx, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	st := New()
	m := st.Module()
	if err := s.Register(m); err != nil {
		t.Fatal(err)
	}
	_, symbols, wasm, err := host.CompileModule(ctx, append(m.Symbols(), '\n'), []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Load(symbols, wasm); err != nil {
		t.Fatal(err)
	}
	return s, st
}

// run calls one test with a fresh record.
func run(s *host.Session, st *State, name string) (*Result, error) {
	id, r := st.Begin()
	err := s.Apply("M."+name, func(c *modules.Call) ([]modules.Value, error) {
		n, err := c.Int(id)
		if err != nil {
			return nil, err
		}
		rec, err := c.MakeRecord("Test.T", n)
		return []modules.Value{rec}, err
	}, func(*modules.Call, modules.Value) error { return nil })
	return r, err
}

func TestProcedures(t *testing.T) {
	s, st := session(t)
	for _, c := range []struct {
		name                     string
		failed, skipped, stopped bool
		lines                    string
		trapped                  bool
	}{
		{"test-ok", false, false, false, "[]", false},
		{"test-error", true, false, false, "[e1 e2]", false},
		{"test-fatal", true, false, true, "[boom]", true},
		{"test-log", false, false, false, "[note]", false},
		{"test-fail", true, false, false, "[]", false},
		{"test-failnow", true, false, true, "[]", true},
		{"test-skip", false, true, true, "[not here]", true},
		{"test-trap", false, false, false, "[]", true},
		{"test-failed", true, false, false, "[no yes]", false},
	} {
		r, err := run(s, st, c.name)
		if (err != nil) != c.trapped {
			t.Errorf("%s: error %v, want trapped %v", c.name, err, c.trapped)
		}
		if r.Failed != c.failed || r.Skipped != c.skipped || r.Stopped != c.stopped || fmt.Sprint(r.Lines) != c.lines {
			t.Errorf("%s: got %+v, want failed %v skipped %v stopped %v lines %s", c.name, *r, c.failed, c.skipped, c.stopped, c.lines)
		}
	}
	// the session still works after the stops and the traps
	r, err := run(s, st, "test-ok")
	if err != nil || r.Failed {
		t.Fatalf("a test after the stops: %v %+v", err, r)
	}
}

// A record the program made up, with an id the runner never gave, is a wil
// error and not a Go panic.
func TestBadRecord(t *testing.T) {
	s, st := session(t)
	st.Begin()
	err := s.Apply("M.test-ok", func(c *modules.Call) ([]modules.Value, error) {
		n, _ := c.Int(99)
		rec, err := c.MakeRecord("Test.T", n)
		return []modules.Value{rec}, err
	}, func(*modules.Call, modules.Value) error { return nil })
	if err != nil {
		t.Fatalf("test-ok never reads the record: %v", err)
	}
	for _, name := range []string{"test-error", "test-fail"} {
		err = s.Apply("M."+name, func(c *modules.Call) ([]modules.Value, error) {
			n, _ := c.Int(99)
			rec, err := c.MakeRecord("Test.T", n)
			return []modules.Value{rec}, err
		}, func(*modules.Call, modules.Value) error { return nil })
		if err == nil || !strings.Contains(err.Error(), "12") {
			t.Errorf("%s with a bad id: %v", name, err)
		}
	}
}

// Many stopped tests in one session leave it working.
func TestManyStops(t *testing.T) {
	s, st := session(t)
	for i := 0; i < 2000; i++ {
		for _, name := range []string{"test-fatal", "test-trap", "test-skip", "test-error"} {
			if _, err := run(s, st, name); (err != nil) == (name == "test-error") {
				t.Fatalf("round %d %s: %v", i, name, err)
			}
		}
	}
	if r, err := run(s, st, "test-ok"); err != nil || r.Failed {
		t.Fatalf("after 8000 calls: %v %+v", err, r)
	}
}
