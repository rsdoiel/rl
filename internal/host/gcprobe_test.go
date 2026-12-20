package host

// The rooting test (DR-0006, DR-0016, TODO "a test of rooting"): before any
// collector exists, find what one would free by mistake. At the entry of every
// alloc the probe marks from the roots a collector would use (every word of the
// explicit stack, the exported globals), then overwrites each object allocated
// earlier that the mark did not reach with a poison pattern. Memory is never
// reused, so an object held only in a Wasm local, which a collector could not
// see, turns into garbage the program soon trips over: a wrong answer, a trap,
// or a dangling pointer found by a later mark. The probe is O(heap) per
// allocation and runs small programs only.

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

const heapStart = 0x29408

var poisonWord = binary.LittleEndian.Uint64([]byte{0xEF, 0xBE, 0xAD, 0xDE, 0xEF, 0xBE, 0xAD, 0xDE})

type probe struct {
	mod      api.Module
	on       bool
	starts   map[uint32]uint32 // every object since boot: address -> size
	tracked  map[uint32]bool   // objects allocated while on: poisoned when unreachable
	poisoned map[uint32]string // address -> the chain of the allocation that poisoned it
	dangling map[string]int    // chain -> times a mark reached a poisoned object
	pending  uint32
	pendingC string
	madeBy   map[uint32]string // address -> the chain that allocated it
	events   int
	// compare also runs the seed's gc_mark at each collection and records every
	// object it marks differently from this Go marker
	compare   bool
	mismatch  []string
	comparing int
	// every collects at every N-th event, to keep a long program affordable
	every int
	// at names the seed functions whose entry is a collection point; empty
	// means the entry of alloc, where no code is safe
	at []string
	// sweep makes each collection real: gc_collect runs at the collection
	// points and freed memory is reused, so a missed root shows as a wrong
	// answer instead of a poisoned word
	sweep bool
	swept int
	freed uint64
}

// isAt says whether a function is a collection point (mod is nil when the
// listener is being made, before the module has a name).
func (p *probe) isAt(def api.FunctionDefinition, mod api.Module) bool {
	name := strings.TrimPrefix(def.DebugName(), "rl.")
	name = strings.TrimPrefix(name, ".")
	for _, a := range p.at {
		if name == a {
			return true
		}
		// "compiled" is every function with no name of its own: the compiled
		// program's, since the runtime is assembled with debug names
		if a == "compiled" && (mod == nil || mod.Name() == "program") && strings.HasPrefix(name, "$") {
			return true
		}
	}
	return false
}

func (p *probe) NewFunctionListener(def api.FunctionDefinition) experimental.FunctionListener {
	for _, n := range def.ExportNames() {
		if n == "alloc" {
			return p
		}
	}
	if p.isAt(def, nil) {
		return p
	}
	return nil
}

func chainOf(it experimental.StackIterator, depth int) string {
	var names []string
	for i := 0; i < depth && it.Next(); i++ {
		n := it.Function().Definition().DebugName()
		n = strings.TrimPrefix(n, "rl.")
		names = append(names, n)
	}
	return strings.Join(names, " < ")
}

func (p *probe) Before(ctx context.Context, mod api.Module, def api.FunctionDefinition, params []uint64, it experimental.StackIterator) {
	if p.mod == nil {
		p.mod = mod
	}
	isAlloc := len(def.ExportNames()) > 0 && def.ExportNames()[0] == "alloc"
	if isAlloc {
		p.pending = (uint32(params[0]) + 7) &^ 7
		p.pendingC = chainOf(it, 4)
	}
	if p.on && ((isAlloc && len(p.at) == 0) || (!isAlloc && p.isAt(def, mod))) {
		p.events++
		if p.every <= 1 || p.events%p.every == 0 {
			if p.sweep {
				p.collectForReal(p.mod)
			} else {
				p.collect(chainOf(it, 4))
			}
		}
	}
}

func (p *probe) After(ctx context.Context, mod api.Module, def api.FunctionDefinition, results []uint64) {
	if len(def.ExportNames()) == 0 || def.ExportNames()[0] != "alloc" {
		return
	}
	addr := uint32(results[0])
	p.starts[addr] = p.pending
	p.madeBy[addr] = p.pendingC
	// the explicit stack is memory the runtime allocates, not a Lisp object
	if p.on && !strings.Contains(p.pendingC, "stack_alloc") {
		p.tracked[addr] = true
	}
}

func (p *probe) Abort(ctx context.Context, mod api.Module, def api.FunctionDefinition, err error) {}

func (p *probe) u64(addr uint32) uint64 {
	v, _ := p.mod.Memory().ReadUint64Le(addr)
	return v
}

func (p *probe) global(name string) uint64 { return p.mod.ExportedGlobal(name).Get() }

// collect marks from the roots and poisons what was allocated and not reached.
func (p *probe) collect(chain string) {
	marked := map[uint32]bool{}
	var work []uint64
	push := func(w uint64) { work = append(work, w) }
	for _, g := range []string{"gc_symtab", "gc_genv", "gc_methods", "gc_ex", "gc_env", "gc_val", "gc_err_value", "gc_roots"} {
		push(p.global(g))
	}
	for a := uint32(p.global("gc_stack_base")); a < uint32(p.global("gc_sp")); a += 8 {
		push(p.u64(a))
	}
	for len(work) > 0 {
		w := work[len(work)-1]
		work = work[:len(work)-1]
		if w&1 == 1 {
			continue
		}
		var addr uint32
		switch w & 7 {
		case 0:
			if w == 0 {
				continue
			}
			addr = uint32(w)
		case 4, 6:
			addr = uint32(w) &^ 7
		default:
			continue
		}
		if addr < heapStart || marked[addr] {
			continue
		}
		if _, ok := p.starts[addr]; !ok {
			continue // not the start of an object: a word that only looks like a pointer
		}
		if _, dead := p.poisoned[addr]; dead {
			p.dangling[chain]++
			continue
		}
		marked[addr] = true
		switch w & 7 {
		case 4:
			push(p.u64(addr))
			push(p.u64(addr + 8))
		case 6:
			push(p.u64(addr))
			push(p.u64(addr + 8))
			push(p.u64(addr + 16))
		case 0:
			h, _ := p.mod.Memory().ReadUint32Le(addr)
			n := h >> 8
			switch h & 0xFF {
			case 3: // compiled procedure: captured values from address+8
				for i := uint32(0); i < n; i++ {
					push(p.u64(addr + 8 + 8*i))
				}
			case 5: // record: descriptor at +8, fields from +16
				push(p.u64(addr + 8))
				for i := uint32(0); i < n; i++ {
					push(p.u64(addr + 16 + 8*i))
				}
			}
		}
	}
	if p.compare {
		p.compareMarks(marked, chain)
	}
	for addr := range p.tracked {
		if marked[addr] {
			continue
		}
		if _, dead := p.poisoned[addr]; dead {
			continue
		}
		p.poisoned[addr] = chain
		for off := uint32(0); off < p.starts[addr]; off += 8 {
			p.mod.Memory().WriteUint64Le(addr+off, poisonWord)
		}
	}
}

// collectForReal runs the seed's own collection: mark, then sweep.
func (p *probe) collectForReal(mod api.Module) {
	r, err := mod.ExportedFunction("gc_collect").Call(context.Background())
	if err != nil || r[0] != 1 {
		p.mismatch = append(p.mismatch, fmt.Sprintf("gc_collect failed: %v %v", r, err))
		return
	}
	p.swept++
	p.freed += uint64(uint32(mod.ExportedGlobal("gc_freed").Get()))
}

// compareMarks runs the seed's mark phase and checks that it marks exactly the
// objects the Go marker reached.
func (p *probe) compareMarks(marked map[uint32]bool, chain string) {
	r, err := p.mod.ExportedFunction("gc_mark").Call(context.Background())
	if err != nil || r[0] != 1 {
		p.mismatch = append(p.mismatch, fmt.Sprintf("gc_mark failed at %s: %v %v", chain, r, err))
		return
	}
	is := p.mod.ExportedFunction("gc_is_marked")
	p.comparing++
	for addr := range p.starts {
		if _, dead := p.poisoned[addr]; dead {
			continue
		}
		r, err := is.Call(context.Background(), uint64(addr))
		if err != nil {
			p.mismatch = append(p.mismatch, fmt.Sprintf("gc_is_marked: %v", err))
			return
		}
		if (r[0] == 1) != marked[addr] && len(p.mismatch) < 20 {
			p.mismatch = append(p.mismatch, fmt.Sprintf("%#x at %s: seed marked %v, Go marked %v", addr, chain, r[0] == 1, marked[addr]))
		}
	}
}

// namedRuntime assembles build/runtime.wat with debug names, so a hazard is
// reported by the seed function that allocated.
func namedRuntime(t *testing.T) []byte {
	t.Helper()
	wat := filepath.Join("..", "..", "build", "runtime.wat")
	if _, err := os.Stat(wat); err != nil {
		t.Skip("build/runtime.wat is missing (run make seed)")
	}
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm is not installed")
	}
	out := filepath.Join(t.TempDir(), "runtime.wasm")
	if b, err := exec.Command("wat2wasm", "--debug-names", wat, "-o", out).CombinedOutput(); err != nil {
		t.Fatalf("wat2wasm: %v\n%s", err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type probeCase struct{ src, want string }

// runProbe evaluates each program on a fresh runtime with the probe on, and
// reports a wrong answer, a trap, and every chain that left a dangling pointer.
func runProbe(t *testing.T, every int, at []string, cases []probeCase) (*probe, []string) {
	return runProbeWith(t, every, at, true, cases)
}

func runProbeWith(t *testing.T, every int, at []string, compare bool, cases []probeCase) (*probe, []string) {
	t.Helper()
	wasm := namedRuntime(t)
	p := &probe{starts: map[uint32]uint32{}, tracked: map[uint32]bool{}, poisoned: map[uint32]string{}, madeBy: map[uint32]string{}, dangling: map[string]int{}, every: every, at: at, compare: compare && len(at) > 0}
	ctx := experimental.WithFunctionListenerFactory(context.Background(), p)
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	defer rt.Close(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	m, err := rt.InstantiateWithConfig(ctx, wasm, wazero.NewModuleConfig().WithName("rl").WithStartFunctions().WithStdout(&out).WithStderr(&out))
	if err != nil {
		t.Fatal(err)
	}
	p.mod = m
	if _, err := m.ExportedFunction("rt_init").Call(ctx); err != nil {
		t.Fatal(err)
	}
	p.on = true
	var failures []string
	for _, c := range cases {
		m.Memory().WriteString(0x100, c.src)
		r, err := m.ExportedFunction("eval_print").Call(ctx, uint64(len(c.src)))
		if err != nil {
			first, _, _ := strings.Cut(err.Error(), "\n")
			errcode, _ := m.ExportedFunction("err_code").Call(ctx)
			failures = append(failures, fmt.Sprintf("%s: trapped (rl error %d): %s %s", c.src, errcode[0], first, strings.Join(trace(err), " | ")))
			m.ExportedFunction("stack_reset").Call(ctx, 0)
			continue
		}
		got, _ := m.Memory().Read(0x4100, uint32(r[0]))
		if string(got) != c.want {
			failures = append(failures, fmt.Sprintf("%s: got %q, want %q", c.src, got, c.want))
		}
	}
	return p, append(failures, p.hazards()...)
}

func c0(src string) string {
	if len(src) > 30 {
		return src[:30]
	}
	return src
}

func trace(err error) []string {
	var out []string
	for _, l := range strings.Split(err.Error(), "\n") {
		if strings.Contains(l, "$") {
			out = append(out, "   "+strings.TrimSpace(l))
		}
	}
	if len(out) > 8 {
		out = out[:8]
	}
	return out
}

// hazards lists the chains from which a mark reached a poisoned object.
func (p *probe) hazards() []string {
	var out []string
	for c, n := range p.dangling {
		out = append(out, fmt.Sprintf("a mark in %s reached %d poisoned objects", c, n))
	}
	sort.Strings(out)
	return out
}

var evalPrograms = []probeCase{
	{`(list 1 2 3)`, `(1 2 3)`},
	{`(define (f x) (cons x (cons x x))) (f 1)`, `(1 1 . 1)`},
	{`(define l (list 1 2 3)) (append l l)`, `(1 2 3 1 2 3)`},
	{`(length (append l (list 4 5)))`, `5`},
	{`(string-append "ab" "cd" "ef")`, `"abcdef"`},
	{`(define (build n) (if (= n 0) (quote ()) (cons n (build (- n 1))))) (build 20)`, `(20 19 18 17 16 15 14 13 12 11 10 9 8 7 6 5 4 3 2 1)`},
	{`(define (adder n) (lambda (x) (+ x n))) ((adder 3) 4)`, `7`},
	{`(let ((a (list 1 2)) (b (list 3 4))) (append a b))`, `(1 2 3 4)`},
	{`(define-macro (twice e) (list (quote begin) e e)) (twice (cons 1 2))`, `(1 . 2)`},
	{`(define (loop n acc) (if (= n 0) acc (loop (- n 1) (cons n acc)))) (length (loop 50 (quote ())))`, `50`},
	{`(define s (string-append "x" "y")) (list s (quote sym) (string-append s s))`, `("xy" sym "xyxy")`},
	{`(define (map1 f l) (if (null? l) l (cons (f (car l)) (map1 f (cdr l))))) (map1 (lambda (x) (* x x)) (list 1 2 3 4))`, `(1 4 9 16)`},
}

// The collection points are the evaluator's machine steps: between two steps
// every live value is in $ex, $env, $val or on the explicit stack.
func TestRootingEvaluatorSteps(t *testing.T) {
	p, failures := runProbe(t, 1, []string{"step_eval", "step_return"}, evalPrograms)
	if p.comparing == 0 {
		t.Error("the seed's mark phase was never compared")
	}
	for _, m := range p.mismatch {
		t.Error(m)
	}
	t.Logf("collections %d, objects tracked %d, poisoned %d", p.events, len(p.tracked), len(p.poisoned))
	for _, f := range failures {
		t.Error(f)
	}
}

// The control: collecting at every allocation breaks the seed, because the
// reader, intern, cons and the evaluator hold values in Wasm locals across an
// allocation. This documents it and shows the probe poisons what it should: it
// fails if nothing breaks.
func TestRootingEveryAllocationIsUnsafe(t *testing.T) {
	_, failures := runProbe(t, 1, nil, evalPrograms)
	if len(failures) == 0 {
		t.Fatal("collecting at every allocation broke nothing: the probe is not poisoning")
	}
	chains := map[string]bool{}
	for _, f := range failures {
		if strings.HasPrefix(f, "a mark in ") {
			chains[f[:strings.Index(f, " reached")]] = true
		}
	}
	t.Logf("%d programs or chains failed; the chains that left a dangling pointer:", len(failures))
	var cs []string
	for c := range chains {
		cs = append(cs, c)
	}
	sort.Strings(cs)
	for _, c := range cs {
		t.Log("  " + c)
	}
}

// runCompiled compiles each program, runs it on the probe runtime and compares
// what it writes. The collection points are the entry of every function of the
// compiled module (a call is where compiled code may allocate).
func runCompiled(t *testing.T, every int, at []string, sweep bool, cases []probeCase) (collections, poisoned int, failures []string) {
	var compared int
	defer func() {
		if len(at) > 0 && compared == 0 && !sweep {
			t.Error("the seed's mark phase was never compared")
		}
	}()
	t.Helper()
	wasm := namedRuntime(t)
	for _, c := range cases {
		module, err := Compile(context.Background(), []byte(c.src))
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		p := &probe{starts: map[uint32]uint32{}, tracked: map[uint32]bool{}, poisoned: map[uint32]string{}, madeBy: map[uint32]string{}, dangling: map[string]int{}, every: every, at: at, compare: len(at) > 0 && !sweep, sweep: sweep}
		ctx := experimental.WithFunctionListenerFactory(context.Background(), p)
		rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
		wasi_snapshot_preview1.Instantiate(ctx, rt)
		var out bytes.Buffer
		m, err := rt.InstantiateWithConfig(ctx, wasm, wazero.NewModuleConfig().WithName("rl").WithStartFunctions().WithStdout(&out).WithStderr(&out))
		if err != nil {
			t.Fatal(err)
		}
		p.mod = m
		prog, err := rt.InstantiateWithConfig(ctx, module, wazero.NewModuleConfig().WithName("program").WithStartFunctions())
		if err != nil {
			t.Fatalf("%s: %v", c.src, err)
		}
		p.on = true
		failed := false
		if _, err := prog.ExportedFunction("_start").Call(ctx); err != nil {
			failed = true
			first, _, _ := strings.Cut(err.Error(), "\n")
			code, _ := m.ExportedFunction("err_code").Call(ctx)
			failures = append(failures, fmt.Sprintf("%s: trapped (rl error %d): %s %s", c.src, code[0], first, strings.Join(trace(err), " | ")))
		} else if out.String() != c.want {
			failed = true
			failures = append(failures, fmt.Sprintf("%s: got %q, want %q", c.src, out.String(), c.want))
		}
		for a, at := range p.poisoned {
			if !failed {
				break
			}
			failures = append(failures, fmt.Sprintf("   [%s] poisoned object %#x made by %s, freed at %s", c0(c.src), a, p.madeBy[a], at))
		}
		failures = append(failures, p.mismatch...)
		failures = append(failures, p.hazards()...)
		compared += p.comparing
		collections += p.events
		poisoned += len(p.poisoned)
		rt.Close(ctx)
	}
	return collections, poisoned, failures
}

var compiledPrograms = []probeCase{
	{`(write (list 1 2 3))`, `(1 2 3)`},
	{`(define (build n) (if (= n 0) (quote ()) (cons n (build (- n 1))))) (write (build 12))`, `(12 11 10 9 8 7 6 5 4 3 2 1)`},
	{`(define (rev l acc) (if (null? l) acc (rev (cdr l) (cons (car l) acc)))) (define (iota n) (if (= n 0) (quote ()) (cons n (iota (- n 1))))) (write (rev (iota 30) (quote ())))`, `(1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20 21 22 23 24 25 26 27 28 29 30)`},
	{`(define (cat n acc) (if (= n 0) acc (cat (- n 1) (string-append acc "ab")))) (write (cat 6 ""))`, `"abababababab"`},
	{`(define (adder n) (lambda (x) (+ x n))) (write ((adder 3) 4))`, `7`},
	{`(define (map1 f l) (if (null? l) l (cons (f (car l)) (map1 f (cdr l))))) (write (map1 (lambda (x) (* x x)) (list 1 2 3 4)))`, `(1 4 9 16)`},
	{`(write (string-append "ab" (string-append "cd" "ef")))`, `"abcdef"`},
}

func TestRootingCompiledCalls(t *testing.T) {
	collections, poisoned, failures := runCompiled(t, 1, []string{"compiled"}, false, compiledPrograms)
	t.Logf("collections %d, objects poisoned %d", collections, poisoned)
	if collections == 0 || poisoned == 0 {
		t.Fatal("the probe never collected: the collection points did not match")
	}
	for _, f := range failures {
		t.Error(f)
	}
}

// Collecting at every allocation under compiled code: what breaks says which
// runtime functions a collector must not interrupt (they hold their arguments
// in Wasm locals), unless they root them first.
func TestRootingCompiledEveryAllocation(t *testing.T) {
	_, _, failures := runCompiled(t, 1, nil, false, compiledPrograms)
	chains := map[string]bool{}
	var bad int
	for _, f := range failures {
		if strings.HasPrefix(f, "a mark in ") {
			chains[f[:strings.Index(f, " reached")]] = true
		} else if !strings.HasPrefix(f, "   [") {
			bad++
		}
	}
	var cs []string
	for c := range chains {
		cs = append(cs, c)
	}
	sort.Strings(cs)
	t.Logf("%d programs gave a wrong answer or trapped; chains that left a dangling pointer:", bad)
	for _, c := range cs {
		t.Log("  " + c)
	}
}

// With the sweep real, memory is reused. Each program must give the same answer
// as without a collector, and the sweep must have freed something.
func TestSweepEvaluatorSteps(t *testing.T) {
	wasm := namedRuntime(t)
	// one runtime for all the programs: earlier definitions stay live
	p := &probe{starts: map[uint32]uint32{}, tracked: map[uint32]bool{}, poisoned: map[uint32]string{}, madeBy: map[uint32]string{}, dangling: map[string]int{}, every: 1, at: []string{"step_eval", "step_return"}, sweep: true}
	ctx := experimental.WithFunctionListenerFactory(context.Background(), p)
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
	defer rt.Close(ctx)
	wasi_snapshot_preview1.Instantiate(ctx, rt)
	var out bytes.Buffer
	m, err := rt.InstantiateWithConfig(ctx, wasm, wazero.NewModuleConfig().WithName("rl").WithStartFunctions().WithStdout(&out).WithStderr(&out))
	if err != nil {
		t.Fatal(err)
	}
	p.mod = m
	if _, err := m.ExportedFunction("rt_init").Call(ctx); err != nil {
		t.Fatal(err)
	}
	p.on = true
	for _, c := range evalPrograms {
		m.Memory().WriteString(0x100, c.src)
		r, err := m.ExportedFunction("eval_print").Call(ctx, uint64(len(c.src)))
		if err != nil {
			first, _, _ := strings.Cut(err.Error(), "\n")
			t.Errorf("%s: trapped: %s %s", c.src, first, strings.Join(trace(err), " | "))
			m.ExportedFunction("stack_reset").Call(ctx, 0)
			continue
		}
		got, _ := m.Memory().Read(0x4100, uint32(r[0]))
		if string(got) != c.want {
			t.Errorf("%s: got %q, want %q", c.src, got, c.want)
		}
	}
	for _, m := range p.mismatch {
		t.Error(m)
	}
	t.Logf("collections %d, bytes freed %d", p.swept, p.freed)
	if p.swept == 0 || p.freed == 0 {
		t.Fatal("no collection freed anything")
	}
}

// The same with real collections under compiled code: a collection at the entry
// of every compiled function, and the memory it frees reused.
func TestSweepCompiledCalls(t *testing.T) {
	collections, _, failures := runCompiled(t, 1, []string{"compiled"}, true, compiledPrograms)
	t.Logf("collections %d", collections)
	if collections == 0 {
		t.Fatal("the probe never collected")
	}
	for _, f := range failures {
		t.Error(f)
	}
}
