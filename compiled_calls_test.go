package rl_test

import (
	"bytes"
	"context"
	"os"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/internal/wat"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// runtimeModule is the seed without its _start export, as tools/build-seed
// writes build/runtime.wasm (DR-0013).
func runtimeModule(t *testing.T) []byte {
	t.Helper()
	src := seedSource(t)
	const export = ` (export "_start")`
	if !strings.Contains(src, export) {
		t.Fatal("the seed has no _start export to remove")
	}
	bin, err := wat.Assemble(strings.Replace(src, export, "", 1))
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

// runCalls loads the runtime as "rl", runs testdata/calls.wat against it with
// program on standard input, and returns what went to standard error, the
// evaluator stack depth afterwards and the error of the run.
func runCalls(t *testing.T, program string) (string, uint64, error) {
	t.Helper()
	seed := runtimeModule(t) // skips without wat2wasm
	src, err := os.ReadFile("testdata/calls.wat")
	if err != nil {
		t.Fatal(err)
	}
	calls, err := wat.Assemble(string(src), "--enable-tail-call")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	t.Cleanup(func() { rt.Close(ctx) })
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	// the seed does the reading and writing, so the streams are its own
	var stderr bytes.Buffer
	runtime, err := rt.InstantiateWithConfig(ctx, seed, wazero.NewModuleConfig().
		WithName("rl").WithStartFunctions().
		WithStdin(strings.NewReader(program)).WithStderr(&stderr))
	if err != nil {
		t.Fatal(err)
	}
	_, runErr := rt.InstantiateWithConfig(ctx, calls,
		wazero.NewModuleConfig().WithName("calls"))
	depth, err := runtime.ExportedFunction("stack_depth").Call(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return stderr.String(), depth[0], runErr
}

func TestCompiledCalls(t *testing.T) {
	for _, c := range []struct{ name, program, want string }{
		{"evaluator calls compiled", "(write (add1 41))", "42"},
		{"a captured value", "(write (add10 5))", "15"},
		{"compiled calls compiled", "(write (call1 add1 1))", "2"},
		{"compiled calls a closure", "(write (call1 (lambda (a) (* a a)) 7))", "49"},
		{"compiled calls a primitive", "(write (call1 car (list 8 9)))", "8"},
		{"compiled, evaluated, compiled", "(write (call1 (lambda (f) (f 1)) add1))", "2"},
		{"compiled calls eval", "(write (call1 eval (quote (+ 2 3))))", "5"},
		{"compiled calls apply", "(write (call2 apply add1 (list 1)))", "2"},
		{"compiled calls apply on a closure", "(write (call2 apply - (list 9 4)))", "5"},
		{"apply on compiled", "(write (apply add1 (list 1)))", "2"},
		{"arguments in order", "(write (gather 1 2 3))", "(1 2 3)"},
		{"no arguments", "(write (gather))", "()"},
		{"a compiled tail call", "(write (count 100000))", "99"},
		{"tail call to compiled", "(write (tail1 add1 6))", "7"},
		{"tail call to a closure", "(write (tail1 (lambda (a) a) 6))", "6"},
		{"the caller keeps its variables", "(write ((lambda (a) (list (add1 a) a)) 3))", "(4 3)"},
		{"printed", "(write add1)", "#<closure>"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, depth, err := runCalls(t, c.program)
			if err != nil {
				t.Fatalf("%v (stderr %q)", err, got)
			}
			if got != c.want {
				t.Errorf("stderr %q, want %q", got, c.want)
			}
			if depth != 0 {
				t.Errorf("%d words left on the stack", depth)
			}
		})
	}
}

func TestCompiledCallingANonProcedure(t *testing.T) {
	got, _, err := runCalls(t, "(call1 5 1)")
	if err == nil || got != "rl error 6: 5\n" {
		t.Fatalf("stderr %q, err %v", got, err)
	}
}
