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

// callsModule assembles testdata/calls.wat.
func callsModule(t *testing.T) []byte {
	t.Helper()
	src, err := os.ReadFile("testdata/calls.wat")
	if err != nil {
		t.Fatal(err)
	}
	bin, err := wat.Assemble(string(src), "--enable-tail-call")
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

// quotedLists is the number of quoted lists in testdata/calls.wat. Each stays
// on the stack for good (DR-0017).
const quotedLists = 2

// runCalls loads the runtime as "rl", runs testdata/calls.wat against it with
// program on standard input, and returns what it wrote on both streams, the
// evaluator stack depth afterwards and the error of the run.
func runCalls(t *testing.T, program string) (string, uint64, error) {
	t.Helper()
	seed := runtimeModule(t) // skips without wat2wasm
	calls := callsModule(t)
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	t.Cleanup(func() { rt.Close(ctx) })
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	// the seed does the reading and writing, so the streams are its own
	var stderr bytes.Buffer // standard output too
	runtime, err := rt.InstantiateWithConfig(ctx, seed, wazero.NewModuleConfig().
		WithName("rl").WithStartFunctions().
		WithStdin(strings.NewReader(program)).WithStdout(&stderr).WithStderr(&stderr))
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
		{"a quoted constant", "(write (konst))", "(1 2 3)"},
		{"the same constant each time", "(write (eq? (konst) (konst)))", "#t"},
		{"a global defined later", "(define later 5) (write (peek))", "5"},
		{"set! on a global", "(define counter 1) (bump) (bump) (write counter)", "3"},
		{"a boxed variable", "(define c (make-counter)) (c) (write (list (c) (c)))", "(2 3)"},
		{"a macro the module installed", "(write (seven))", "7"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, depth, err := runCalls(t, c.program)
			if err != nil {
				t.Fatalf("%v (stderr %q)", err, got)
			}
			if got != c.want {
				t.Errorf("stderr %q, want %q", got, c.want)
			}
			if depth != quotedLists {
				t.Errorf("%d words on the stack, want %d", depth, quotedLists)
			}
		})
	}
}

func TestCompiledErrors(t *testing.T) {
	for _, c := range []struct{ name, program, want string }{
		{"calling a non-procedure", "(call1 5 1)", "rl error 6: 5\n"},
		{"reading an unbound global", "(peek)", "rl error 5: later\n"},
		{"set! of an unbound global", "(bump)", "rl error 5: counter\n"},
		{"too few arguments", "(add1)", "rl error 7: ()\n"},
		{"too many arguments", "(add1 1 2)", "rl error 7: (1 2)\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, _, err := runCalls(t, c.program)
			if err == nil || got != c.want {
				t.Errorf("stderr %q, err %v, want %q", got, err, c.want)
			}
		})
	}
}
