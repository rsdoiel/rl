package rl_test

import (
	"bytes"
	"context"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/internal/wat"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// generateDriver writes pass 3's result in parts, since write holds at most
// 15872 bytes, and then the number of quoted lists and strings.
const generateDriver = `
(define (c:write-each l) (if (null? l) #t (begin (write (car l)) (c:write-each (cdr l)))))
(define (c:write-func kind f)
  (write (list kind (car f))) (c:write-each (cdr f)) (write (quote (end))))
(define (c:write-funcs l)
  (if (null? l) #t (begin (c:write-func (quote func) (car l)) (c:write-funcs (cdr l)))))
(define (c:pairs l) (if (null? l) 0 (+ (if (pair? (car l)) 1 (if (string? (car l)) 1 0)) (c:pairs (cdr l)))))
(define (c:write-module m)
  (write (list (quote globals) (car (cdr m))))
  (write (cons (quote names) (car (cdr (cdr m)))))
  (c:write-funcs (car (cdr (cdr (cdr m)))))
  (c:write-func (quote start) (car (cdr (cdr (cdr (cdr m))))))
  (write (list (quote lists) (c:pairs c:constants))))
(c:write-module (c:generate (c:analyze-program (c:expand-program (c:read-all)))))
`

type outcome struct {
	stdout, stderr string
	trapped        bool
}

// runOn runs a module's _start with input on standard input, with runtime
// loaded as "rl" first if there is one, and gives the evaluator stack depth.
func runOn(t *testing.T, runtime, module []byte, input string) (outcome, uint64) {
	t.Helper()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	defer rt.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	var stdout, stderr bytes.Buffer
	config := wazero.NewModuleConfig().WithStartFunctions().
		WithStdin(strings.NewReader(input)).WithStdout(&stdout).WithStderr(&stderr)
	first := module
	if runtime != nil {
		first = runtime
	}
	base, err := rt.InstantiateWithConfig(ctx, first, config.WithName("rl"))
	if err != nil {
		t.Fatal(err)
	}
	main := base
	if runtime != nil {
		main, err = rt.InstantiateWithConfig(ctx, module,
			wazero.NewModuleConfig().WithName("program").WithStartFunctions())
		if err != nil {
			t.Fatal(err)
		}
	}
	_, runErr := main.ExportedFunction("_start").Call(ctx)
	depth := uint64(0)
	if f := base.ExportedFunction("stack_depth"); runErr == nil {
		r, err := f.Call(ctx)
		if err != nil {
			t.Fatal(err)
		}
		depth = r[0]
	}
	return outcome{stdout.String(), stderr.String(), runErr != nil}, depth
}

// compileToWat compiles source with passes 1 to 3 and prints the module as
// WAT, giving also the number of quoted lists it keeps on the stack.
func compileToWat(t *testing.T, seed []byte, compiler, source string) (string, uint64) {
	t.Helper()
	got, _, err := runSeed(t, seed, compiler+generateDriver+source+"\n")
	if err != nil {
		t.Fatalf("compiling: %v (stderr ends %q)", err, got[max(0, len(got)-300):])
	}
	parts := readSexps(t, got)
	last := parts[len(parts)-1].list
	lists, err := strconv.ParseUint(last[1].atom, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return moduleWat(t, parts[:len(parts)-1]), lists
}

// Each program behaves compiled as it does on the seed (DR-0027).
func TestCompiledPrograms(t *testing.T) {
	seed := seedModule(t)
	runtime := runtimeModule(t)
	compiler := expandCompiler(t, seed)
	b, err := os.ReadFile("compiler/tests/programs.cases")
	if err != nil {
		t.Fatal(err)
	}
	for i, block := range strings.Split(string(b), "\n== ") {
		if i == 0 {
			continue
		}
		name, rest, _ := strings.Cut(block, "\n")
		source, input, _ := strings.Cut(rest, "\n--\n")
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text, lists := compileToWat(t, seed, compiler, source)
			module, err := wat.Assemble(text, "--enable-tail-call")
			if err != nil {
				t.Fatalf("%v\n%s", err, text)
			}
			checkImports(t, module)
			checkEncoded(t, seed, compiler, source, module)
			want, _ := runOn(t, nil, seed, source+"\n"+input)
			got, depth := runOn(t, runtime, module, input)
			if got != want {
				t.Errorf("compiled %+v\nseed     %+v", got, want)
			}
			if !got.trapped && depth != lists {
				t.Errorf("%d words left on the stack, want %d", depth, lists)
			}
		})
	}
}
