// Package host compiles and runs rl programs with wazero (DR-0031). It embeds
// the runtime and the compiler, which "make" builds into wasm/ first
// (DS-0001, step 0).
package host

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

//go:embed wasm/runtime.wasm
var runtimeWasm []byte

//go:embed wasm/compiler.wasm
var compilerWasm []byte

/** CompileError says the compiler refused a source.
 *
 * Parameters:
 *   Message (string) — what the compiler wrote to standard error
 *
 * Returns:
 *   Error() gives Message on one line
 *
 * Example:
 *   var e *CompileError
 *   if errors.As(err, &e) { fmt.Println(e) }
 */
type CompileError struct{ Message string }

/** Error gives the compiler's message on one line.
 *
 * Returns:
 *   string — the message
 *
 * Example:
 *   s := (&CompileError{Message: "rl error 1: 5"}).Error()
 */
func (e *CompileError) Error() string {
	return strings.ReplaceAll(strings.TrimSpace(e.Message), "\n", " ")
}

/** TrapError says a running program trapped.
 *
 * Parameters:
 *   Reported (bool) — the runtime already wrote an "rl error" line
 *   Err (error) — what wazero gave
 *   Code (int) — the rl error code the runtime recorded, 0 if none (CONTRACT.md, errors)
 *   Message (string) — the text a virtual module's Go function failed with (error 24)
 *   Value (any) — the value of the error, converted by the session's Converter, or nil
 *
 * Example:
 *   var e *TrapError
 *   if errors.As(err, &e) && !e.Reported { fmt.Println(e) }
 */
type TrapError struct {
	Reported bool
	Err      error
	Code     int
	Message  string
	// Value is what the error carried, as the Converter gives it, nil when the
	// session has none, the code is 24 (Message has the text) or the value
	// cannot be converted.
	Value any
}

/** Error gives the first line of wazero's error, without its stack trace.
 *
 * Returns:
 *   string — the message
 *
 * Example:
 *   s := (&TrapError{Err: errors.New("stack overflow")}).Error()
 */
func (e *TrapError) Error() string {
	line, _, _ := strings.Cut(e.Err.Error(), "\n")
	return line
}

/** Unwrap gives wazero's error.
 *
 * Returns:
 *   error — the cause
 *
 * Example:
 *   cause := errors.Unwrap(trap)
 */
func (e *TrapError) Unwrap() error { return e.Err }

/** Compile compiles rl source to a WebAssembly module.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the run
 *   source ([]byte) — the whole program
 *
 * Returns:
 *   []byte — the module
 *   error — a *CompileError if the compiler refused the source
 *
 * Example:
 *   module, err := Compile(ctx, []byte("(write 42)"))
 */
func Compile(ctx context.Context, source []byte) ([]byte, error) {
	return compileIn(ctx, "build", source)
}

/** CompileModule compiles rl source holding one module (DR-0042). The
 * compiler writes the symbol form and then the Wasm module (DR-0040).
 *
 * Parameters:
 *   ctx (context.Context) — cancels the run
 *   imports ([]byte) — the symbol forms of the module's imports, or nil
 *   source ([]byte) — the whole module
 *
 * Returns:
 *   name (string) — the module's name, from the symbol form
 *   symbols ([]byte) — the symbol form, without a trailing newline
 *   module ([]byte) — the Wasm module
 *   error — a *CompileError if the compiler refused the source
 *
 * Example:
 *   name, symbols, module, err := CompileModule(ctx, nil, []byte("(module A (export f) (define (f) 1))"))
 */
func CompileModule(ctx context.Context, imports, source []byte) (name string, symbols, module []byte, err error) {
	out, err := compileIn(ctx, "compile", append(append([]byte{}, imports...), source...))
	if err != nil {
		return "", nil, nil, err
	}
	form, wasm, found := bytes.Cut(out, wasmMagic)
	if !found {
		return "", nil, nil, &CompileError{Message: "the compiler wrote no module"}
	}
	symbols = bytes.TrimSpace(form)
	rest, ok := bytes.CutPrefix(symbols, []byte("(symbols "))
	if !ok {
		return "", nil, nil, &CompileError{Message: "the compiler wrote no symbol form"}
	}
	end := bytes.IndexAny(rest, " \t\r\n()")
	if end <= 0 {
		return "", nil, nil, &CompileError{Message: "the symbol form has no module name"}
	}
	return string(rest[:end]), symbols, append(append([]byte{}, wasmMagic...), wasm...), nil
}

// wasmMagic begins every Wasm module, so it ends the symbol form.
var wasmMagic = []byte("\x00asm")

// compileIn runs the compiler in a mode; the first datum says what the source
// is (DR-0042).
func compileIn(ctx context.Context, mode string, source []byte) ([]byte, error) {
	retain(compilerWasm)
	var stdout, stderr bytes.Buffer
	err := Run(ctx, compilerWasm, io.MultiReader(strings.NewReader(mode+"\n"), bytes.NewReader(source)), &stdout, &stderr)
	if err != nil {
		if stderr.Len() == 0 {
			return nil, &CompileError{Message: err.Error()}
		}
		return nil, &CompileError{Message: stderr.String()}
	}
	return stdout.Bytes(), nil
}

/** Run loads the runtime as "rl" and runs a compiled module's _start on it.
 * The program's first read takes all of stdin.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the run
 *   module ([]byte) — a module Compile gave
 *   stdin (io.Reader) — the program's input
 *   stdout, stderr (io.Writer) — the program's output
 *
 * Returns:
 *   error — a *TrapError if the program trapped, another if it did not load
 *
 * Example:
 *   err := Run(ctx, module, os.Stdin, os.Stdout, os.Stderr)
 */
func Run(ctx context.Context, module []byte, stdin io.Reader, stdout, stderr io.Writer) error {
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall).
		WithCompilationCache(cache))
	defer rt.Close(ctx)
	retain(runtimeWasm)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return fmt.Errorf("loading WASI: %w", err)
	}
	// the runtime does the reading and writing, so the streams are its own
	runtime, err := rt.InstantiateWithConfig(ctx, runtimeWasm, wazero.NewModuleConfig().
		WithName("rl").WithStartFunctions().
		WithStdin(stdin).WithStdout(stdout).WithStderr(stderr))
	if err != nil {
		return fmt.Errorf("loading the runtime: %w", err)
	}
	program, err := rt.InstantiateWithConfig(ctx, module,
		wazero.NewModuleConfig().WithName("program").WithStartFunctions())
	if err != nil {
		return fmt.Errorf("loading the program: %w", err)
	}
	if _, err := program.ExportedFunction("_start").Call(ctx); err != nil {
		code, codeErr := runtime.ExportedFunction("err_code").Call(ctx)
		return &TrapError{Reported: codeErr == nil && code[0] != 0, Err: err}
	}
	return nil
}

/** HasMain says whether a compiled module exports a main (DR-0042).
 *
 * Parameters:
 *   ctx (context.Context) — cancels the compile
 *   wasm ([]byte) — a module from CompileModule
 *
 * Returns:
 *   bool — the module exports _main
 *   error — wazero could not read the module
 *
 * Example:
 *   ok, err := HasMain(ctx, wasm)
 */
func HasMain(ctx context.Context, wasm []byte) (bool, error) {
	// The same features as every other runtime here: compiled code makes tail
	// calls (return_call_indirect), which a default runtime refuses.
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall).
		WithCompilationCache(cache))
	defer rt.Close(ctx)
	compiled, err := rt.CompileModule(ctx, wasm)
	if err != nil {
		return false, err
	}
	_, ok := compiled.ExportedFunctions()["_main"]
	return ok, nil
}

// cache keeps what wazero compiled to native code, for the whole process. The
// compiler module takes about 1.3 s to compile on a Pi 5 and about 3 ms to find
// again here. A runtime that instantiates a module straight from bytes drops
// the entry when it closes, so keep holds one compiled copy of each embedded
// module on a runtime that stays open: every later runtime finds it.
var cache = wazero.NewCompilationCache()

var (
	keepMu sync.Mutex
	keep   wazero.Runtime
	kept   = map[*byte]bool{}
)

// retain compiles an embedded module once for the process and holds it, so the
// next session or compile does not compile it again. An error is ignored: the
// caller compiles the module itself and reports what is wrong.
func retain(wasm []byte) {
	keepMu.Lock()
	defer keepMu.Unlock()
	if len(wasm) == 0 || kept[&wasm[0]] {
		return
	}
	kept[&wasm[0]] = true
	ctx := context.Background()
	if keep == nil {
		keep = wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall).
			WithCompilationCache(cache))
	}
	keep.CompileModule(ctx, wasm)
}
