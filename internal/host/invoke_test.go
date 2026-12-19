package host

import (
	"testing"

	"github.com/rsdoiel/rl/internal/modules"
)

// A Go function that is running under an rl call can call an rl procedure
// (DR-0055 item 2): rl, then Go, then rl, and again to any depth. This is the
// proof that the re-entrant call works before CallGeneric depends on it.
func TestInvokeReentrant(t *testing.T) {
	var s *Session
	re := modules.Module{Name: "Re", Exports: []modules.Export{
		{Name: "apply1", Argc: 2, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			w, err := s.invoke(args[0].Word(), args[1].Word())
			if err != nil {
				return modules.Value{}, err
			}
			if _, err := s.call("push", w); err != nil { // rooted until this call returns
				return modules.Value{}, err
			}
			return c.Arg(w), nil
		}},
	}}
	s = newRegistered(t, nil, re)
	before, _ := s.call("stack_depth")
	evalIs(t, s, "closure", `(Re.apply1 (lambda (x) (* x 2)) 21)`, `42`)
	evalIs(t, s, "primitive", `(Re.apply1 car (list 1 2))`, `1`)
	evalIs(t, s, "nested", `(Re.apply1 (lambda (x) (Re.apply1 (lambda (y) (+ y 1)) x)) 5)`, `6`)
	evalIs(t, s, "deep", `(Re.apply1 (lambda (x) (Re.apply1 (lambda (y) (Re.apply1 (lambda (z) (* z z)) y)) x)) 7)`, `49`)
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after the calls, was %d", after, before)
	}
	// an error in the called code is an rl error, and the session goes on
	wantTrap(t, s, `(Re.apply1 (lambda (x) (car x)) 1)`, 1) // car of a fixnum is error 1, as without Re
	evalIs(t, s, "after error", `(Re.apply1 (lambda (x) (+ x 1)) 1)`, `2`)
}
