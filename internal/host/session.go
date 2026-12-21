package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/rsdoiel/rl/internal/imports"
	"github.com/rsdoiel/rl/internal/modules"
)

// inbuf is where the runtime reads source for eval_print; outbuf is where it
// prints (CONTRACT.md, memory map).
const (
	inbuf  = 0x100
	outbuf = 0x4100
)

// Stale says a loaded module holds the cell of an import that was loaded again
// (DR-0044).
type Stale struct {
	Module     string // the importer, still running the old code
	Import     string // the module that was loaded again
	KeyChanged bool   // the interface changed: compile the importer again
}

// loadedModule is what the session knows of one loaded module.
type loadedModule struct {
	form imports.Form
	mod  api.Module
	gen  int            // which load of its name this is
	held map[string]int // the generation of each import when this module loaded

	slotFirst, slotN int    // the table slots its procedures took (DR-0058)
	rootCell         uint64 // the cell its _init put on gc_roots, 0 if none
}

// retiredModule is a module that Unload or Reload took out of use. It keeps its
// instance, slots and root until a collection finds nothing that reaches one of
// its procedures; then retire frees them (DR-0058).
type retiredModule struct {
	name string
	m    *loadedModule
}

/** Session is one runtime with modules loaded into it, one after another
 * (DS-0001). Sessions are not safe for use from several goroutines.
 *
 * Example:
 *   s, err := NewSession(ctx, nil, os.Stdout, os.Stderr)
 *   defer s.Close()
 */
type Session struct {
	ctx         context.Context
	rt          wazero.Runtime
	runtime     api.Module
	loaded      map[string]*loadedModule
	gens        map[string]int            // loads of each name so far
	virtual     map[string]modules.Module // registered virtual modules (DR-0050)
	types       map[string]typeInfo       // registered record types by qualified name (DR-0053)
	loadedTypes map[string]typeInfo       // descriptors made for the record types of loaded modules
	count       int
	retired     []retiredModule
	convert     Converter
}

// Converter turns a value of the runtime into a Go value, while the Call is
// valid. A session has one only if the embedding API gives it one.
type Converter func(c *modules.Call, v modules.Value) (any, error)

/** SetConverter says how a trap's value becomes a Go value (TrapError.Value).
 *
 * Example:
 *   s.SetConverter(func(c *modules.Call, v modules.Value) (any, error) { ... })
 */
func (s *Session) SetConverter(f Converter) { s.convert = f }

/** NewSession starts a runtime and the rl runtime module on it.
 *
 * Parameters:
 *   ctx (context.Context) — used for every later call
 *   stdin (io.Reader) — what the program's read takes; nil is empty
 *   stdout, stderr (io.Writer) — the program's output; nil discards
 *
 * Returns:
 *   *Session — ready for Load
 *   error — the runtime did not start
 *
 * Example:
 *   s, err := NewSession(ctx, nil, os.Stdout, os.Stderr)
 */
func NewSession(ctx context.Context, stdin io.Reader, stdout, stderr io.Writer) (*Session, error) {
	return NewSessionWith(ctx, Config{Stdin: stdin, Stdout: stdout, Stderr: stderr})
}

/** Config is what NewSessionWith takes.
 *
 * Fields:
 *   Stdin, Stdout, Stderr — the program's streams; nil is empty or discards
 *   MemoryPages — at most this many 64 KiB pages of memory; 0 is no limit
 *     beyond Wasm's own. Growth past it is rl error 16.
 */
type Config struct {
	Stdin       io.Reader
	Stdout      io.Writer
	Stderr      io.Writer
	MemoryPages uint32
	// NoGC turns the collector off. By default the runtime collects at its safe
	// points when the allocator asks, and between calls from the host (DR-0057).
	NoGC bool
	// GCLimit is the bytes allocated between collections; 0 keeps the runtime's
	// 1 MiB (a test sets it small to collect often)
	GCLimit uint32
}

/** NewSessionWith is NewSession with a limit. When ctx can be cancelled, a
 * running program stops when it is done; the runtime is closed then, and the
 * session cannot be used again.
 *
 * Example:
 *   s, err := NewSessionWith(ctx, Config{Stdout: os.Stdout, MemoryPages: 1024})
 */
func NewSessionWith(ctx context.Context, c Config) (*Session, error) {
	stdin, stdout, stderr := c.Stdin, c.Stdout, c.Stderr
	rc := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesTailCall).WithCompilationCache(cache)
	if c.MemoryPages > 0 {
		rc = rc.WithMemoryLimitPages(c.MemoryPages)
	}
	if ctx.Done() != nil {
		rc = rc.WithCloseOnContextDone(true)
	}
	retain(runtimeWasm)
	rt := wazero.NewRuntimeWithConfig(ctx, rc)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		rt.Close(ctx)
		return nil, fmt.Errorf("loading WASI: %w", err)
	}
	cfg := wazero.NewModuleConfig().WithName("rl").WithStartFunctions()
	if stdin != nil {
		cfg = cfg.WithStdin(stdin)
	}
	if stdout != nil {
		cfg = cfg.WithStdout(stdout)
	}
	if stderr != nil {
		cfg = cfg.WithStderr(stderr)
	}
	runtime, err := rt.InstantiateWithConfig(ctx, runtimeWasm, cfg)
	if err != nil {
		rt.Close(ctx)
		return nil, fmt.Errorf("loading the runtime: %w", err)
	}
	s := &Session{ctx: ctx, rt: rt, runtime: runtime,
		loaded: map[string]*loadedModule{}, gens: map[string]int{}, virtual: map[string]modules.Module{}, types: map[string]typeInfo{}, loadedTypes: map[string]typeInfo{}}
	if _, err := s.call("rt_init"); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	if !c.NoGC {
		runtime.ExportedGlobal("gc_on").(api.MutableGlobal).Set(1)
		if c.GCLimit != 0 {
			runtime.ExportedGlobal("gc_limit").(api.MutableGlobal).Set(uint64(c.GCLimit))
		}
	}
	if _, err := rt.InstantiateWithConfig(ctx, invokeModule(), wazero.NewModuleConfig().WithName("invoke").WithStartFunctions()); err != nil {
		rt.Close(ctx)
		return nil, fmt.Errorf("loading the call path: %w", err)
	}
	return s, nil
}

/** Close ends the session. Loaded modules go with it.
 *
 * Example:
 *   defer s.Close()
 */
func (s *Session) Close() { s.rt.Close(s.ctx) }

// Context gives the context the session was made with.
func (s *Session) Context() context.Context { return s.ctx }

// call runs an export of the runtime.
func (s *Session) call(name string, args ...uint64) (uint64, error) {
	r, err := s.runtime.ExportedFunction(name).Call(s.ctx, args...)
	if err != nil || len(r) == 0 {
		return 0, err
	}
	return r[0], nil
}

// invoke applies the rl procedure f to args and returns its value: the
// arguments are pushed, then the table slot of f is called with (f, argc), as
// a compiled call site does. It may be called from inside a Go function that
// is itself running under an rl call (a re-entrant call).
func (s *Session) invoke(f uint64, args ...uint64) (uint64, error) {
	for _, a := range args {
		if _, err := s.call("push", a); err != nil {
			return 0, err
		}
	}
	r, err := s.rt.Module("invoke").ExportedFunction("invoke").Call(s.ctx, f, uint64(len(args)))
	if err != nil {
		// the called code trapped: say what it raised, and leave the stack
		// for the outer guard to cut back
		return 0, s.trapped(err)
	}
	if len(r) == 0 {
		return 0, nil
	}
	return r[0], nil
}

// collect runs a collection if the allocator has asked for one and the
// collector is on. It is a safe point only when no Go function is running (the
// hold) and the caller holds no rl value it has not rooted.
func (s *Session) collect() {
	if s.ctx.Err() != nil {
		return
	}
	if s.runtime.ExportedGlobal("gc_on").Get() == 0 || s.runtime.ExportedGlobal("gc_due").Get() == 0 ||
		s.runtime.ExportedGlobal("gc_hold").Get() != 0 {
		return
	}
	if ok, err := s.collectNow(); err == nil && !ok {
		// no scratch memory: skip this one and wait for another gc_limit bytes
		s.runtime.ExportedGlobal("gc_since").(api.MutableGlobal).Set(0)
		s.runtime.ExportedGlobal("gc_due").(api.MutableGlobal).Set(0)
	}
}

// Retired gives the names of the modules that were unloaded or replaced and
// are still held, by a closure or a stale importer, or because no collection
// has run since (DR-0058).
func (s *Session) Retired() []string {
	var names []string
	for _, r := range s.retired {
		names = append(names, r.name)
	}
	return names
}

// Collect runs a collection now, whatever the allocator has asked for, and
// frees the retired modules nothing reaches. Call it between calls, never from
// a Go function.
func (s *Session) Collect() error {
	if s.ctx.Err() != nil {
		return s.ctx.Err()
	}
	if s.runtime.ExportedGlobal("gc_hold").Get() != 0 {
		return errors.New("Collect called while a Go function is running")
	}
	ok, err := s.collectNow()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no memory for a collection")
	}
	return nil
}

// collectNow runs one collection. With no retired module it is gc_collect. With
// some, their roots are taken off the list first, because a module's own root
// reaches its procedures and would keep every one alive. gc_mark then shows
// which retired modules something else reaches (a closure, a stale importer, or
// another retired module that is itself reached); those get their roots back
// and the mark runs again until no more come back. What is left is
// unreachable: the sweep frees its cells, and its slots and instance are given
// back (DR-0058). It reports false if no memory could be had for the mark.
func (s *Session) collectNow() (bool, error) {
	if len(s.retired) == 0 {
		ok, err := s.call("gc_collect")
		return ok != 0, err
	}
	detached := map[int]bool{}
	reattach := func(i int) error {
		m := s.retired[i].m
		list, err := s.call("car", m.rootCell)
		if err != nil {
			return err
		}
		if _, err := s.call("root_add", list); err != nil {
			return err
		}
		if m.rootCell, err = s.call("roots_head"); err != nil {
			return err
		}
		delete(detached, i)
		return nil
	}
	for i, r := range s.retired {
		if r.m.rootCell == 0 {
			continue
		}
		if _, err := s.call("root_remove", r.m.rootCell); err != nil {
			return false, err
		}
		detached[i] = true
	}
	for {
		ok, err := s.call("gc_mark")
		if err != nil {
			return false, err
		}
		if ok == 0 {
			for i := range s.retired {
				if detached[i] {
					if err := reattach(i); err != nil {
						return false, err
					}
				}
			}
			return false, nil
		}
		changed := false
		for i := range s.retired {
			if detached[i] && s.slotsMarked(s.retired[i].m) {
				if err := reattach(i); err != nil {
					return false, err
				}
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	if _, err := s.call("gc_sweep"); err != nil {
		return false, err
	}
	kept := s.retired[:0]
	for i, r := range s.retired {
		if !detached[i] && r.m.rootCell != 0 {
			kept = append(kept, r)
			continue
		}
		if r.m.rootCell == 0 && s.slotsMarked(r.m) {
			kept = append(kept, r)
			continue
		}
		if r.m.slotN > 0 {
			s.call("slots_release", uint64(r.m.slotFirst), uint64(r.m.slotN))
		}
		r.m.mod.Close(s.ctx)
	}
	for i := len(kept); i < len(s.retired); i++ {
		s.retired[i] = retiredModule{}
	}
	s.retired = kept
	return true, nil
}

// slotsMarked says whether the last mark reached a procedure of m.
func (s *Session) slotsMarked(m *loadedModule) bool {
	for i := 0; i < m.slotN; i++ {
		if v, err := s.call("slot_marked", uint64(m.slotFirst+i)); err != nil || v != 0 {
			return true
		}
	}
	return false
}

// makeType makes a record type descriptor and roots it: nothing in the runtime
// refers to it until a record does (DR-0057, decision 5).
func (s *Session) makeType(name, key uint64) (uint64, error) {
	desc, err := s.call("make_type", name, key)
	if err != nil {
		return 0, err
	}
	if _, err := s.call("root_add", desc); err != nil {
		return 0, err
	}
	return desc, nil
}

// guarded runs f and, after a trap, puts the stack back to its depth before
// the call (DS-0001), so loaded modules keep their roots.
func (s *Session) guarded(f func() error) error {
	depth, err := s.call("stack_depth")
	if err != nil {
		return err
	}
	defer s.collect()
	if err := f(); err != nil {
		was, _ := s.call("err_code") // stack_reset clears it
		var message string
		var value any
		if was == hostErrorCode {
			val, _ := s.call("err_value")
			message, _ = modules.NewCall(runtimeOf{s}).Arg(val).String()
		} else if was != 0 && s.convert != nil {
			// read before stack_reset and before any collection can free it
			val, _ := s.call("err_value")
			c := modules.NewCall(runtimeOf{s})
			if v, cerr := s.convert(c, c.Arg(val)); cerr == nil {
				value = v
			}
		}
		s.call("stack_reset", depth)
		code, cerr := s.call("err_code")
		return &TrapError{Reported: cerr == nil && code != 0, Err: err, Code: int(was), Message: message, Value: value}
	}
	return nil
}

/** Load loads a compiled module: its imports must already be loaded with the
 * keys it was compiled against. A name that is loaded cannot be loaded again;
 * unload it first (DR-0044).
 *
 * Parameters:
 *   symbols ([]byte) — the module's symbol form (Name.symb)
 *   module ([]byte) — the Wasm module (Name.wasm)
 *
 * Returns:
 *   []Stale — loaded modules that import this name and run the old code
 *   error — the files are out of step, an import is missing or has another
 *     key, the name is loaded, or _init trapped (a *TrapError)
 *
 * Example:
 *   stale, err := s.Load(symb, wasm)
 */
func (s *Session) Load(symbols, module []byte) ([]Stale, error) {
	form, err := imports.ParseForm(symbols)
	if err != nil {
		return nil, err
	}
	if _, ok := s.loaded[form.Name]; ok {
		return nil, fmt.Errorf("%s is loaded; unload it first", form.Name)
	}
	held, mod, err := s.prepare(form, module)
	if err != nil {
		return nil, err
	}
	return s.start(form, held, mod)
}

// prepare runs every check of a load that can fail without changing the
// session, and instantiates the module without running its _init. The caller
// closes the instance or hands it to start.
func (s *Session) prepare(form imports.Form, module []byte) (map[string]int, api.Module, error) {
	held := map[string]int{}
	for _, im := range form.Imports {
		if v, ok := s.virtual[im.Name]; ok {
			if v.Key() != im.Key {
				return nil, nil, fmt.Errorf("%s was compiled against another %s (key %d, this host's key %d): compile %s again",
					form.Name, im.Name, im.Key, v.Key(), form.Name)
			}
			continue
		}
		have, ok := s.loaded[im.Name]
		switch {
		case !ok && imports.Standard[im.Name]:
			return nil, nil, fmt.Errorf("%s imports %s, which is not provided by this host", form.Name, im.Name)
		case !ok:
			return nil, nil, fmt.Errorf("%s imports %s, which is not loaded", form.Name, im.Name)
		case have.form.Key != im.Key:
			return nil, nil, fmt.Errorf("%s was compiled against another %s (key %d, loaded key %d): compile %s again",
				form.Name, im.Name, im.Key, have.form.Key, form.Name)
		}
		held[im.Name] = have.gen
	}
	s.count++
	mod, err := s.rt.InstantiateWithConfig(s.ctx, module, wazero.NewModuleConfig().
		WithName("module-"+strconv.Itoa(s.count)).WithStartFunctions())
	if err != nil {
		return nil, nil, fmt.Errorf("loading %s: %w", form.Name, err)
	}
	if g := mod.ExportedGlobal("_key"); g == nil || int32(g.Get()) != form.Key {
		mod.Close(s.ctx)
		return nil, nil, fmt.Errorf("%s: the .wasm file and the .symb file are out of step (the key differs)", form.Name)
	}
	return held, mod, nil
}

// start runs _init of a prepared module and records it as loaded. The slots it
// takes and the root cell it adds are read around _init (DR-0058).
func (s *Session) start(form imports.Form, held map[string]int, mod api.Module) ([]Stale, error) {
	calls := s.runtime.ExportedGlobal("slot_calls").Get()
	head, _ := s.call("roots_head")
	depth, _ := s.call("stack_depth")
	var first, n int
	took := func() bool {
		if s.runtime.ExportedGlobal("slot_calls").Get() == calls {
			return false
		}
		first = int(s.runtime.ExportedGlobal("slot_last").Get())
		n = int(s.runtime.ExportedGlobal("slot_last_n").Get())
		return true
	}
	if err := s.guarded(func() error {
		_, err := mod.ExportedFunction("_init").Call(s.ctx)
		return err
	}); err != nil {
		if took() && n > 0 && s.ctx.Err() == nil {
			s.call("slots_release", uint64(first), uint64(n))
		}
		mod.Close(s.ctx)
		return nil, fmt.Errorf("loading %s: %w", form.Name, err)
	}
	// _init leaves the module's own cells on the stack as roots until it ends;
	// its root list has them now, and a word left here would keep the module's
	// procedures alive for good (DR-0058)
	if _, err := s.call("stack_reset", depth); err != nil {
		mod.Close(s.ctx)
		return nil, fmt.Errorf("loading %s: %w", form.Name, err)
	}
	lm := &loadedModule{form: form, mod: mod, held: held}
	if took() {
		lm.slotFirst, lm.slotN = first, n
	}
	if now, err := s.call("roots_head"); err == nil && now != head {
		lm.rootCell = now
	}
	s.gens[form.Name]++
	lm.gen = s.gens[form.Name]
	s.loaded[form.Name] = lm
	return s.staleOf(form.Name), nil
}

// staleOf lists the loaded modules that import name and hold a cell of an
// older load of it.
func (s *Session) staleOf(name string) []Stale {
	cur, ok := s.loaded[name]
	if !ok {
		return nil
	}
	var stale []Stale
	for _, other := range s.Loaded() {
		o := s.loaded[other]
		for _, im := range o.form.Imports {
			if im.Name == name && o.held[name] != cur.gen {
				stale = append(stale, Stale{Module: other, Import: name, KeyChanged: im.Key != cur.form.Key})
			}
		}
	}
	return stale
}

/** Reload replaces a loaded module with a new version (DR-0045). Every check
 * that can fail runs before anything is unloaded, so a refused reload leaves
 * the session as it was. Only a trap in _init can fail after the unload; the
 * module is then not loaded. Importers keep the old code and are reported as
 * Load reports them.
 *
 * Parameters:
 *   name (string) — the loaded module
 *   symbols ([]byte) — the new Name.symb
 *   module ([]byte) — the new Name.wasm
 *
 * Returns:
 *   []Stale — loaded modules that import the name and run the old code
 *   error — the module is not loaded, the files are for another module or out
 *     of step, an import is missing or has another key, or _init trapped
 *
 * Example:
 *   stale, err := s.Reload("Files", symb, wasm)
 */
func (s *Session) Reload(name string, symbols, module []byte) ([]Stale, error) {
	if s.Provides(name) {
		return nil, fmt.Errorf("%s is a virtual module and cannot be reloaded", name)
	}
	if _, ok := s.loaded[name]; !ok {
		return nil, fmt.Errorf("%s is not loaded", name)
	}
	form, err := imports.ParseForm(symbols)
	if err != nil {
		return nil, err
	}
	if form.Name != name {
		return nil, fmt.Errorf("reloading %s: the .symb file is for %s", name, form.Name)
	}
	held, mod, err := s.prepare(form, module)
	if err != nil {
		return nil, err
	}
	if _, err := s.Unload(name); err != nil {
		mod.Close(s.ctx)
		return nil, err
	}
	stale, err := s.start(form, held, mod)
	if err != nil {
		return nil, fmt.Errorf("%w (%s is now unloaded)", err, name)
	}
	return stale, nil
}

// SkipReason says why ReloadStale did not load a module again.
type SkipReason int

const (
	CompileAgain SkipReason = iota + 1 // the import's key changed (DR-0044)
	SourceFailed                       // source gave an error
	LoadFailed                         // a Reload check failed or _init trapped
	WaitingOn                          // it imports a module that was skipped
)

func (r SkipReason) String() string {
	switch r {
	case CompileAgain:
		return "compile again"
	case SourceFailed:
		return "source failed"
	case LoadFailed:
		return "load failed"
	case WaitingOn:
		return "waiting on a skipped import"
	}
	return "unknown"
}

// Skipped is a module ReloadStale left on its old code.
type Skipped struct {
	Module string
	Reason SkipReason
	Err    error // the detail
}

// Result is what ReloadStale did.
type Result struct {
	Reloaded []string  // in the order they were loaded
	Skipped  []Skipped // in the same order they were met
}

/** ReloadStale loads the stale importers of a reloaded module again, in
 * dependency order, and goes on to their importers (DR-0045). A module whose
 * recorded import key changed is skipped as CompileAgain; one whose source
 * fails or that does not load is skipped; the modules that import a skipped
 * module wait. Nothing prompts.
 *
 * Parameters:
 *   name (string) — the module that was loaded again
 *   source (func) — gives a module's Name.symb and Name.wasm bytes
 *
 * Returns:
 *   Result — what was reloaded and what was skipped
 *   error — the module is not loaded or source is nil
 *
 * Example:
 *   res, err := s.ReloadStale("Files", source)
 */
func (s *Session) ReloadStale(name string, source func(module string) (symbols, wasm []byte, err error)) (Result, error) {
	var res Result
	if s.Provides(name) {
		return res, fmt.Errorf("%s is a virtual module and cannot be reloaded", name)
	}
	if _, ok := s.loaded[name]; !ok {
		return res, fmt.Errorf("%s is not loaded", name)
	}
	if source == nil {
		return res, errors.New("ReloadStale needs a source")
	}
	// the modules that import name, directly or not, in dependency order
	reach := map[string]bool{name: true}
	for grew := true; grew; {
		grew = false
		for _, n := range s.Loaded() {
			if reach[n] {
				continue
			}
			for _, im := range s.loaded[n].form.Imports {
				if reach[im.Name] {
					reach[n], grew = true, true
					break
				}
			}
		}
	}
	var order []string
	seen := map[string]bool{}
	var visit func(n string)
	visit = func(n string) {
		if seen[n] {
			return
		}
		seen[n] = true
		for _, im := range s.loaded[n].form.Imports {
			if reach[im.Name] {
				visit(im.Name)
			}
		}
		order = append(order, n)
	}
	for _, n := range s.Loaded() {
		if reach[n] {
			visit(n)
		}
	}
	skipped := map[string]bool{}
	skip := func(m string, r SkipReason, err error) {
		skipped[m] = true
		res.Skipped = append(res.Skipped, Skipped{m, r, err})
	}
	for _, m := range order {
		if m == name {
			continue
		}
		mm, ok := s.loaded[m]
		if !ok {
			skip(m, WaitingOn, fmt.Errorf("%s is no longer loaded", m))
			continue
		}
		var waiting, changed, stale string
		for _, im := range mm.form.Imports {
			cur, ok := s.loaded[im.Name]
			switch {
			case skipped[im.Name] || !ok:
				waiting = im.Name
			case cur.form.Key != im.Key:
				changed = im.Name
			case mm.held[im.Name] != cur.gen:
				stale = im.Name
			}
		}
		switch {
		case waiting != "":
			skip(m, WaitingOn, fmt.Errorf("%s imports %s, which was skipped", m, waiting))
		case changed != "":
			skip(m, CompileAgain, fmt.Errorf("%s was compiled against another %s: compile %s again", m, changed, m))
		case stale == "":
			// already current
		default:
			symb, wasm, err := source(m)
			if err != nil {
				skip(m, SourceFailed, err)
				continue
			}
			if _, err := s.Reload(m, symb, wasm); err != nil {
				skip(m, LoadFailed, err)
				continue
			}
			res.Reloaded = append(res.Reloaded, m)
		}
	}
	return res, nil
}

// internName interns a name in the runtime. The name is staged in the output
// buffer, not the input buffer: a module that Reload has instantiated but not
// started holds its names in a data segment that fills the input buffer, and
// writing there would change what its _init interns.
func (s *Session) internName(name string) (uint64, error) {
	if len(name) > 15872 || !s.runtime.Memory().WriteString(outbuf, name) {
		return 0, fmt.Errorf("the name %s is too long", name)
	}
	return s.call("intern", outbuf, uint64(len(name)))
}

/** Unload takes a module's exports out of the global environment (DR-0034)
 * and the methods it defined for its record types out of the method table
 * (DR-0051). Its cells, constants and code stay while anything reaches one of
 * its procedures, so what already holds them keeps working; the collector frees
 * them, its table slots and its instance once nothing does (DR-0058). Importers
 * are not unloaded.
 *
 * Parameters:
 *   name (string) — the module
 *
 * Returns:
 *   []string — the loaded modules that import it, which keep the old code
 *   error — the module is not loaded
 *
 * Example:
 *   importers, err := s.Unload("Files")
 */
func (s *Session) Unload(name string) ([]string, error) {
	if s.Provides(name) {
		return nil, fmt.Errorf("%s is a virtual module and cannot be unloaded", name)
	}
	m, ok := s.loaded[name]
	if !ok {
		return nil, fmt.Errorf("%s is not loaded", name)
	}
	for _, export := range m.form.Exports {
		sym, err := s.internName(name + "." + export)
		if err != nil {
			return nil, err
		}
		if _, err := s.call("global_unbind", sym); err != nil {
			return nil, err
		}
	}
	// the methods defined for the module's record types go with it (DR-0051);
	// the generics of its interfaces stay, with what other modules put in them
	for _, t := range m.form.Types {
		sym, err := s.internName(name + "." + t.Name)
		if err != nil {
			return nil, err
		}
		if _, err := s.call("method_remove_type", sym); err != nil {
			return nil, err
		}
	}
	delete(s.loaded, name)
	s.retired = append(s.retired, retiredModule{name: name, m: m})
	var importers []string
	for _, other := range s.Loaded() {
		for _, im := range s.loaded[other].form.Imports {
			if im.Name == name {
				importers = append(importers, other)
			}
		}
	}
	return importers, nil
}

/** Loaded gives the names of the loaded modules, in order.
 *
 * Returns:
 *   []string — sorted names
 *
 * Example:
 *   names := s.Loaded()
 */
func (s *Session) Loaded() []string {
	names := make([]string, 0, len(s.loaded))
	for n := range s.loaded {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

/** Eval evaluates every form of source in the session and gives what the last
 * one prints. After a trap the stack is put back and the error is a
 * *TrapError.
 *
 * Parameters:
 *   source (string) — rl source, at most 15872 bytes
 *
 * Returns:
 *   string — the printed value, empty for an unspecified one
 *   error — a *TrapError, or the source did not fit
 *
 * Example:
 *   out, err := s.Eval("(Text.count 5)")
 */
func (s *Session) Eval(source string) (string, error) {
	if !s.runtime.Memory().WriteString(inbuf, source) {
		return "", errors.New("the source does not fit")
	}
	var n uint64
	err := s.guarded(func() (err error) {
		n, err = s.call("eval_print", uint64(len(source)))
		return err
	})
	if err != nil {
		return "", err
	}
	out, _ := s.runtime.Memory().Read(outbuf, uint32(n))
	return string(out), nil
}

/** RunMain runs a loaded module's main as a program (DR-0042).
 *
 * Parameters:
 *   name (string) — the module
 *
 * Returns:
 *   error — the module is not loaded or has no main, or a *TrapError
 *
 * Example:
 *   err := s.RunMain("Hello")
 */
func (s *Session) RunMain(name string) error {
	m, ok := s.loaded[name]
	if !ok {
		return fmt.Errorf("%s is not loaded", name)
	}
	f := m.mod.ExportedFunction("_main")
	if f == nil {
		return fmt.Errorf("%s has no main", name)
	}
	return s.guarded(func() error { _, err := f.Call(s.ctx); return err })
}

/** Apply calls the procedure bound to a global, from outside any rl code: a
 * host delivering an event. args builds the arguments on the call and result
 * reads the value; both are valid only inside those functions. The stack is
 * cut back afterwards, and after a trap, as for Eval.
 *
 * Parameters:
 *   name (string) — the global, qualified: Page.render
 *   args — makes the arguments; each is rooted by the call
 *   result — reads what the procedure gave
 *
 * Returns:
 *   error — a *TrapError, or what args or result returned (inside a TrapError)
 *
 * Example:
 *   err := s.Apply("Top.run", func(c *modules.Call) ([]modules.Value, error) { return nil, nil },
 *       func(c *modules.Call, v modules.Value) error { return nil })
 */
func (s *Session) Apply(name string, args func(*modules.Call) ([]modules.Value, error), result func(*modules.Call, modules.Value) error) error {
	depth, err := s.call("stack_depth")
	if err != nil {
		return err
	}
	err = s.guarded(func() error {
		c := modules.NewCall(runtimeOf{s})
		vals, err := args(c)
		if err != nil {
			return err
		}
		sym, err := s.internName(name)
		if err != nil {
			return err
		}
		cell, err := s.call("global_cell", sym)
		if err != nil {
			return err
		}
		proc, err := s.call("global_ref", cell)
		if err != nil {
			return err
		}
		words := make([]uint64, len(vals))
		for i, v := range vals {
			words[i] = v.Word()
		}
		w, err := s.invoke(proc, words...)
		if err != nil {
			return err
		}
		v, err := c.Root(w)
		if err != nil {
			return err
		}
		return result(c, v)
	})
	if err == nil {
		_, err = s.call("stack_reset", depth)
	}
	return err
}
