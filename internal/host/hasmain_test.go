package host

import (
	"context"
	"testing"
)

// HasMain reads modules whose code makes tail calls: wil build refused every
// program with a tail call ("tail-call is disabled") until HasMain used the
// same features as the other runtimes.
func TestHasMainReadsTailCalls(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, source string
		want         bool
	}{
		{"tail call", "(module Loop (define (count n) (if (= n 0) 0 (count (- n 1)))) (define (main) (count 3)))", true},
		{"no main", "(module Lib (export count) (define (count n) (if (= n 0) 0 (count (- n 1)))))", false},
	} {
		_, _, wasm, err := CompileModule(ctx, nil, []byte(c.source))
		if err != nil {
			t.Fatalf("%s: compile: %v", c.name, err)
		}
		got, err := HasMain(ctx, wasm)
		if err != nil || got != c.want {
			t.Errorf("%s: HasMain = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}
