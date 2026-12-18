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
}

/** Session is one runtime with modules loaded into it, one after another
 * (DS-0001). Sessions are not safe for use from several goroutines.
 *
 * Example:
 *   s, err := NewSession(ctx, nil, os.Stdout, os.Stderr)
 *   defer s.Close()
 */
type Session struct {
	ctx     context.Context
	rt      wazero.Runtime
	runtime api.Module
	loaded  map[string]*loadedModule
	gens    map[string]int // loads of each name so far
	count   int
}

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
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfig().
		WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesTailCall))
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
		loaded: map[string]*loadedModule{}, gens: map[string]int{}}
	if _, err := s.call("rt_init"); err != nil {
		rt.Close(ctx)
		return nil, err
	}
	return s, nil
}

/** Close ends the session. Loaded modules go with it.
 *
 * Example:
 *   defer s.Close()
 */
func (s *Session) Close() { s.rt.Close(s.ctx) }

// call runs an export of the runtime.
func (s *Session) call(name string, args ...uint64) (uint64, error) {
	r, err := s.runtime.ExportedFunction(name).Call(s.ctx, args...)
	if err != nil || len(r) == 0 {
		return 0, err
	}
	return r[0], nil
}

// guarded runs f and, after a trap, puts the stack back to its depth before
// the call (DS-0001), so loaded modules keep their roots.
func (s *Session) guarded(f func() error) error {
	depth, err := s.call("stack_depth")
	if err != nil {
		return err
	}
	if err := f(); err != nil {
		s.call("stack_reset", depth)
		code, cerr := s.call("err_code")
		return &TrapError{Reported: cerr == nil && code != 0, Err: err}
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
	held := map[string]int{}
	for _, im := range form.Imports {
		have, ok := s.loaded[im.Name]
		switch {
		case !ok:
			return nil, fmt.Errorf("%s imports %s, which is not loaded", form.Name, im.Name)
		case have.form.Key != im.Key:
			return nil, fmt.Errorf("%s was compiled against another %s (key %d, loaded key %d): compile %s again",
				form.Name, im.Name, im.Key, have.form.Key, form.Name)
		}
		held[im.Name] = have.gen
	}
	s.count++
	mod, err := s.rt.InstantiateWithConfig(s.ctx, module, wazero.NewModuleConfig().
		WithName("module-"+strconv.Itoa(s.count)).WithStartFunctions())
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", form.Name, err)
	}
	if g := mod.ExportedGlobal("_key"); g == nil || int32(g.Get()) != form.Key {
		mod.Close(s.ctx)
		return nil, fmt.Errorf("%s: the .wasm file and the .symb file are out of step (the key differs)", form.Name)
	}
	if err := s.guarded(func() error {
		_, err := mod.ExportedFunction("_init").Call(s.ctx)
		return err
	}); err != nil {
		mod.Close(s.ctx)
		return nil, fmt.Errorf("loading %s: %w", form.Name, err)
	}
	s.gens[form.Name]++
	s.loaded[form.Name] = &loadedModule{form: form, mod: mod, gen: s.gens[form.Name], held: held}
	var stale []Stale
	for _, other := range s.Loaded() {
		o := s.loaded[other]
		for _, im := range o.form.Imports {
			if im.Name == form.Name && o.held[im.Name] != s.gens[form.Name] {
				stale = append(stale, Stale{Module: other, Import: form.Name, KeyChanged: im.Key != form.Key})
			}
		}
	}
	return stale, nil
}

/** Unload takes a module's exports out of the global environment (DR-0034).
 * Its cells, constants and code stay, so what already holds them keeps
 * working. Importers are not unloaded.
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
	m, ok := s.loaded[name]
	if !ok {
		return nil, fmt.Errorf("%s is not loaded", name)
	}
	for _, export := range m.form.Exports {
		full := name + "." + export
		if !s.runtime.Memory().WriteString(inbuf, full) {
			return nil, fmt.Errorf("the name %s is too long", full)
		}
		sym, err := s.call("intern", inbuf, uint64(len(full)))
		if err != nil {
			return nil, err
		}
		if _, err := s.call("global_unbind", sym); err != nil {
			return nil, err
		}
	}
	delete(s.loaded, name)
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
