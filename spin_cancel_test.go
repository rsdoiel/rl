package rl_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rsdoiel/rl"
)

// A tail call loop has no wasm loop; the compiler emits an empty one before
// each return_call so wazero's context check runs (DR-0059 timeout gap).
func TestEmbedCancelDuringTailCallLoop(t *testing.T) {
	for name, src := range map[string]string{
		"self":   `(module Top (export go) (define (spin) (spin)) (define (go) (spin)))`,
		"mutual": `(module Top (export go) (define (a) (b)) (define (b) (a)) (define (go) (a)))`,
		"count":  `(module Top (export go) (define (n i) (n (+ i 1))) (define (go) (n 0)))`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s, err := rl.New(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if err := s.LoadSource("Top", src); err != nil {
				t.Fatal(err)
			}
			time.AfterFunc(time.Second, cancel) // after the call has started
			start := time.Now()
			_, err = s.Call("Top.go")
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("got %v, want context.Canceled", err)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Errorf("stopped after %v", d)
			}
		})
	}
}
