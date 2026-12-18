package rl_test

// Modules compiled by all four passes and loaded into one session, as the
// loader will do (DS-0001). The bytes are checked against what wat2wasm makes
// of pass 3's result.

import (
	"bytes"
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/internal/wat"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// moduleDriver writes pass 3's result for a module in parts.
const moduleDriver = `
(define (c:write-each l) (if (null? l) #t (begin (write (car l)) (c:write-each (cdr l)))))
(define (c:write-func kind f)
  (write (list kind (car f))) (c:write-each (cdr f)) (write (quote (end))))
(define (c:write-funcs l)
  (if (null? l) #t (begin (c:write-func (quote func) (car l)) (c:write-funcs (cdr l)))))
(define (c:write-loadable m)
  (write (list (quote key) (car (cdr (cdr (cdr m))))))
  (write (list (quote globals) (car (cdr m))))
  (write (cons (quote names) (car (cdr (cdr m)))))
  (c:write-funcs (car (cdr (cdr (cdr (cdr (cdr m)))))))
  (c:write-func (quote init) (car (cdr (cdr (cdr (cdr (cdr (cdr m))))))))
  (if (car (cdr (cdr (cdr (cdr (cdr (cdr (cdr m))))))))
      (c:write-func (quote main) (car (cdr (cdr (cdr (cdr (cdr (cdr (cdr m)))))))))
      #f))
(c:write-loadable (c:generate-module (c:analyze-module (c:read-all))))
`

// encodeModuleDriver compiles the module that follows it and writes the bytes.
const encodeModuleDriver = `
(c:emit (c:encode (c:generate-module (c:analyze-module (c:read-all)))))
`

// session is a runtime with modules loaded on it.
type session struct {
	t       *testing.T
	ctx     context.Context
	rt      wazero.Runtime
	runtime api.Module
	stdout  bytes.Buffer
	seed    []byte
	source  string // the expanded compiler
	loads   int
}

func newSession(t *testing.T) *session {
	t.Helper()
	s := &session{t: t, ctx: context.Background(), seed: seedModule(t)}
	s.source = expandCompiler(t, s.seed)
	s.rt = wazero.NewRuntimeWithConfig(s.ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	t.Cleanup(func() { s.rt.Close(s.ctx) })
	wasi_snapshot_preview1.MustInstantiate(s.ctx, s.rt)
	var err error
	s.runtime, err = s.rt.InstantiateWithConfig(s.ctx, runtimeModule(t),
		wazero.NewModuleConfig().WithName("rl").WithStartFunctions().WithStdout(&s.stdout))
	if err != nil {
		t.Fatal(err)
	}
	s.call("rt_init")
	return s
}

func (s *session) call(name string, args ...uint64) uint64 {
	s.t.Helper()
	r, err := s.runtime.ExportedFunction(name).Call(s.ctx, args...)
	if err != nil {
		s.t.Fatalf("%s: %v", name, err)
	}
	if len(r) == 0 {
		return 0
	}
	return r[0]
}

// load compiles source, instantiates it and runs its _init. A trap in _init is
// returned, after the stack is put back.
func (s *session) load(source string) (api.Module, error) {
	s.t.Helper()
	got, _, err := runSeed(s.t, s.seed, s.source+moduleDriver+source+"\n")
	if err != nil {
		s.t.Fatalf("compiling: %v (stderr ends %q)", err, got[max(0, len(got)-300):])
	}
	text := moduleWat(s.t, readSexps(s.t, got))
	bin, err := wat.Assemble(text, "--enable-tail-call")
	if err != nil {
		s.t.Fatalf("%v\n%s", err, text)
	}
	checkImports(s.t, bin)
	encoded, stderr, _, err := runSeedBytes(s.t, s.seed, s.source+encodeModuleDriver+source+"\n")
	if err != nil {
		s.t.Fatalf("encoding: %v (stderr ends %q)", err, stderr[max(0, len(stderr)-300):])
	}
	if i := firstDifference(encoded, bin); i >= 0 {
		s.t.Fatalf("module differs at byte %d of %d (want %d): got % x, want % x\n%s", i,
			len(encoded), len(bin), encoded[max(0, i-8):min(len(encoded), i+8)],
			bin[max(0, i-8):min(len(bin), i+8)], text)
	}
	s.loads++
	mod, err := s.rt.InstantiateWithConfig(s.ctx, encoded, wazero.NewModuleConfig().
		WithName("m"+strconv.Itoa(s.loads)).WithStartFunctions())
	if err != nil {
		s.t.Fatal(err)
	}
	depth := s.call("stack_depth")
	if _, err := mod.ExportedFunction("_init").Call(s.ctx); err != nil {
		s.call("stack_reset", depth)
		return mod, err
	}
	return mod, nil
}

// eval evaluates source in the session and gives what it prints, or "trap".
func (s *session) eval(source string) string {
	s.t.Helper()
	depth := s.call("stack_depth")
	if !s.runtime.Memory().WriteString(0x100, source) {
		s.t.Fatal("source does not fit")
	}
	r, err := s.runtime.ExportedFunction("eval_print").Call(s.ctx, uint64(len(source)))
	if err != nil {
		s.call("stack_reset", depth)
		return "trap"
	}
	out, _ := s.runtime.Memory().Read(0x4100, uint32(r[0]))
	return string(out)
}

// unload removes a module's exports from the global environment (DR-0034). The
// cells, constants and code stay. The loader will take the names from the
// module's symbol file.
func (s *session) unload(names ...string) {
	s.t.Helper()
	for _, name := range names {
		if !s.runtime.Memory().WriteString(0x100, name) {
			s.t.Fatal("name does not fit")
		}
		sym := s.call("intern", 0x100, uint64(len(name)))
		s.call("global_unbind", sym)
	}
}

const filesModule = `(module Files (export read) (define (read n) (+ n 1)))`

const textModule = `(symbols Files (key 1) (imports) (exports (read 1)))
(module Text
  (import Files)
  (export count bump total adder words)
  (define total 0)
  (define (helper n) (Files.read n))
  (define (count n) (helper (Files.read n)))
  (define (bump) (set! total (+ total 1)) total)
  (define (adder n) (lambda (m) (+ n m)))
  (define (words) (quote (a b)))
  (begin (set! total 10) (write (quote loaded))))`

func TestCompiledModules(t *testing.T) {
	s := newSession(t)
	if _, err := s.load(filesModule); err != nil {
		t.Fatal(err)
	}
	text, err := s.load(textModule)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.stdout.String(); got != "loaded" {
		t.Errorf("the begin body wrote %q", got)
	}
	for _, c := range []struct{ source, want string }{
		{"(Files.read 1)", "2"},
		{"(Text.count 5)", "7"},
		{"(Text.bump)", "11"},
		{"Text.total", "11"},
		{"((Text.adder 2) 3)", "5"},
		{"(Text.words)", "(a b)"},
		{"count", "trap"},
		{"Text.helper", "trap"},
		{"(Text.count 5)", "7"},
	} {
		if got := s.eval(c.source); got != c.want {
			t.Errorf("%s gave %q, want %q", c.source, got, c.want)
		}
	}
	if text.ExportedGlobal("_key") == nil || text.ExportedGlobal("_key").Get() == 0 {
		t.Error("no interface key")
	}
}

func TestFailedModulePublishesNothing(t *testing.T) {
	s := newSession(t)
	depth := s.call("stack_depth")
	_, err := s.load(`(module M (export x) (define x 1) (begin (car 1)))`)
	if err == nil {
		t.Fatal("the load did not fail")
	}
	if got := s.eval("M.x"); got != "trap" {
		t.Errorf("M.x gave %q", got)
	}
	if got := s.call("stack_depth"); got != depth {
		t.Errorf("depth %d, want %d", got, depth)
	}
}

func TestEmptyModule(t *testing.T) {
	s := newSession(t)
	if _, err := s.load(`(module Empty)`); err != nil {
		t.Fatal(err)
	}
}

// A module's main is private: _main calls it, and no export or global of the
// session shows it (DR-0042).
func TestModuleMain(t *testing.T) {
	s := newSession(t)
	mod, err := s.load(`(module Hello (export greet)
  (define (greet) 1)
  (define (main) (write (quote ran)) (greet)))`)
	if err != nil {
		t.Fatal(err)
	}
	if got := s.stdout.String(); got != "" {
		t.Errorf("loading ran main: %q", got)
	}
	if got := s.eval("Hello.main"); got != "trap" {
		t.Errorf("Hello.main gave %q, but main is private", got)
	}
	f := mod.ExportedFunction("_main")
	if f == nil {
		t.Fatal("no _main")
	}
	if _, err := f.Call(s.ctx); err != nil {
		t.Fatal(err)
	}
	if got := s.stdout.String(); got != "ran" {
		t.Errorf("main wrote %q", got)
	}
	if got := s.eval("(Hello.greet)"); got != "1" {
		t.Errorf("(Hello.greet) gave %q", got)
	}
}

func TestModuleWithoutMainHasNoEntry(t *testing.T) {
	s := newSession(t)
	mod, err := s.load(`(module Lib (export f) (define (f) 1))`)
	if err != nil {
		t.Fatal(err)
	}
	if mod.ExportedFunction("_main") != nil {
		t.Error("a library exports _main")
	}
}

// The compiler's entry takes its mode from the first datum (DR-0042): build
// writes a Wasm module, compile writes the symbol form and then the module
// (DR-0040).
func TestCompilerModes(t *testing.T) {
	seed := seedModule(t)
	compiler := expandCompiler(t, seed)
	entry := encodeDriver(t)
	const module = `(module App (export run) (define (run) 1) (define (main) (run)))`

	got, _, _, err := runSeedBytes(t, seed, compiler+entry+"compile\n"+module+"\n")
	if err != nil {
		t.Fatal(err)
	}
	form, wasm, found := bytes.Cut(got, []byte("\x00asm"))
	if !found {
		t.Fatalf("no module in the output: %q", got)
	}
	if want := "(symbols App (key 1492570408) (imports) (exports (run 0)))"; string(form) != want {
		t.Errorf("symbol form %q, want %q", form, want)
	}
	// the module is what the separate passes give
	only, _, _, err := runSeedBytes(t, seed, compiler+encodeModuleDriver+module+"\n")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(append([]byte("\x00asm"), wasm...), only) {
		t.Error("the module differs from the passes run one by one")
	}

	// a program in build mode, and a mode that is neither
	if out, _, _, err := runSeedBytes(t, seed, compiler+entry+"build\n(write 1)\n"); err != nil ||
		!bytes.HasPrefix(out, []byte("\x00asm")) {
		t.Errorf("build gave %q, %v", out, err)
	}
	if _, stderr, _, err := runSeedBytes(t, seed, compiler+entry+"run\n(write 1)\n"); err == nil ||
		!strings.Contains(stderr, "bad-mode") {
		t.Errorf("an unknown mode gave %q, %v", stderr, err)
	}
}

// Unloading takes a module's names out of the session and leaves what already
// holds its code working; loading again binds new cells (DS-0001, step 4).
func TestUnloadAndReload(t *testing.T) {
	s := newSession(t)
	for _, src := range []string{filesModule, textModule} {
		if _, err := s.load(src); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, cases ...[2]string) {
		t.Helper()
		for _, c := range cases {
			if got := s.eval(c[0]); got != c[1] {
				t.Errorf("%s: %s gave %q, want %q", step, c[0], got, c[1])
			}
		}
	}
	check("loaded", [2]string{"(Text.count 5)", "7"}, [2]string{"(Text.bump)", "11"})
	// a closure made by the module, kept in a global of the session
	check("closure", [2]string{"(define k (Text.adder 2))", ""}, [2]string{"(k 3)", "5"})

	s.unload("Text.count", "Text.bump", "Text.total", "Text.adder", "Text.words")
	check("unloaded", [2]string{"(Text.count 5)", "trap"}, [2]string{"Text.total", "trap"},
		[2]string{"(Files.read 1)", "2"}, // an unrelated module stays
		[2]string{"(k 3)", "5"})          // retired code stays callable (DR-0034)

	// a new Text, with its own cells: total starts again, count differs
	const textV2 = `(symbols Files (key 1) (imports) (exports (read 1)))
(module Text (import Files) (export count total)
  (define total 100)
  (define (count n) (+ 1000 (Files.read n))))`
	if _, err := s.load(textV2); err != nil {
		t.Fatal(err)
	}
	check("reloaded", [2]string{"(Text.count 5)", "1006"}, [2]string{"Text.total", "100"},
		[2]string{"(Text.bump)", "trap"}, // not exported by version 2
		[2]string{"(k 3)", "5"})

	// reloading an import: the importer keeps the cell it got at load, so it
	// sees the old code until it is loaded again
	s.unload("Files.read")
	check("import unloaded", [2]string{"(Files.read 1)", "trap"}, [2]string{"(Text.count 5)", "1006"})
	if _, err := s.load(`(module Files (export read) (define (read n) (* n 10)))`); err != nil {
		t.Fatal(err)
	}
	check("import reloaded", [2]string{"(Files.read 1)", "10"}, [2]string{"(Text.count 5)", "1006"})
	s.unload("Text.count", "Text.total")
	if _, err := s.load(textV2); err != nil {
		t.Fatal(err)
	}
	check("importer reloaded", [2]string{"(Text.count 5)", "1050"})
}
