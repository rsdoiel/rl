package host

import (
	"context"
	"testing"

	"github.com/rsdoiel/rl/internal/modules"
)

func gcSession(t *testing.T, limit uint32) *Session {
	t.Helper()
	s, err := NewSessionWith(context.Background(), Config{GC: true, GCLimit: limit})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func heapUsed(t *testing.T, s *Session) uint64 {
	t.Helper()
	n, err := s.call("heap_used")
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// With the collector on, a loop that allocates and drops many pairs runs in
// bounded memory, and what the program keeps survives.
func TestCollectorBoundsAChurningLoop(t *testing.T) {
	s := gcSession(t, 4096)
	for _, src := range []string{
		`(define keep (list 1 2 3))`,
		`(define (churn n) (if (= n 0) 0 (begin (cons n n) (churn (- n 1)))))`,
		`(churn 300000)`,
	} {
		if _, err := s.Eval(src); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
	}
	out, err := s.Eval(`keep`)
	if err != nil || out != "(1 2 3)" {
		t.Fatalf("keep = %q, %v", out, err)
	}
	// 300000 pairs are 4.8 MB; without a collector the heap passes that
	if used := heapUsed(t, s); used > 3<<20 {
		t.Errorf("heap_used = %d after the loop: the collector did not reuse memory", used)
	}
}

// The same loop without the collector grows past the bound: the test above
// would pass for the wrong reason otherwise.
func TestNoCollectorGrows(t *testing.T) {
	s, err := NewSessionWith(context.Background(), Config{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, src := range []string{`(define (churn n) (if (= n 0) 0 (begin (cons n n) (churn (- n 1)))))`, `(churn 300000)`} {
		if _, err := s.Eval(src); err != nil {
			t.Fatal(err)
		}
	}
	if used := heapUsed(t, s); used < 4<<20 {
		t.Errorf("heap_used = %d: the loop did not allocate what the test assumes", used)
	}
}

// A record type's descriptor is held only by the host's table until a record is
// made: it must be a root, or a collection frees it and a new record is of a
// freed type.
func TestCollectorKeepsTypeDescriptors(t *testing.T) {
	s := gcSession(t, 2048)
	// a type with no methods: nothing but the host refers to its descriptor
	bare := modules.Module{
		Name:  "Bare",
		Types: []modules.Type{{Name: "Box", Fields: []string{"v"}}},
		Exports: []modules.Export{
			{Name: "make", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				return c.MakeRecord("Bare.Box", args[0])
			}},
			{Name: "type-name", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
				n, err := args[0].TypeName()
				if err != nil {
					return modules.Value{}, err
				}
				return c.String(n)
			}},
		},
	}
	if err := s.Register(bare); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		`(define (churn n) (if (= n 0) 0 (begin (cons n n) (churn (- n 1)))))`,
		`(churn 50000)`,
		// fill every free block, so a descriptor that was freed is overwritten
		`(define (build n acc) (if (= n 0) acc (build (- n 1) (cons n acc))))`,
		`(define big (build 30000 (quote ())))`,
	} {
		if _, err := s.Eval(src); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
	}
	// the descriptor has had many collections with no record alive
	if _, err := s.Eval(`(define p (Bare.make 3))`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Eval(`(churn 50000)`); err != nil {
		t.Fatal(err)
	}
	out, err := s.Eval(`(Bare.type-name p)`)
	if err != nil || out != `"Bare.Box"` {
		t.Fatalf("got %q, %v", out, err)
	}
}
