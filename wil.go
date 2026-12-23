// Package wil embeds WAT Implemented Lisp in a Go program, as one embeds Lua.
//
// A Session is one runtime with modules loaded into it. A new Session is
// default-deny: it has the modules that reach nothing outside it (Strings,
// Path, Fmt, and Io, whose handles are the streams given to WithStreams) and
// nothing else. The embedder opts in to the rest (WithOs, WithStandard) and
// registers modules of its own.
//
//	s, err := wil.New(ctx, wil.WithStreams(nil, os.Stdout, os.Stderr))
//	if err != nil { ... }
//	defer s.Close()
//	err = s.LoadSource("Hello", `(module Hello (export main) (define (main) (write-string "hi\n")))`)
//	err = s.Run("Hello")
package wil

import (
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/rsdoiel/wil/internal/host"
	"github.com/rsdoiel/wil/internal/imports"
	"github.com/rsdoiel/wil/internal/modules"
	"github.com/rsdoiel/wil/internal/stdlib"
)

// config is what the options set.
type config struct {
	stdin    io.Reader
	stdout   io.Writer
	stderr   io.Writer
	streams  bool
	os       bool
	args     []string
	standard bool
	pages    uint32
}

// Option sets how New makes a Session.
type Option func(*config)

/** WithStreams says where the session's input and output go: the primitives
 * (write-string, print) and Io's standard handles both use them, so they stay
 * in order on one stream. Without it, input is empty and output is discarded.
 *
 * Example:
 *   s, err := wil.New(ctx, wil.WithStreams(os.Stdin, os.Stdout, os.Stderr))
 */
func WithStreams(stdin io.Reader, stdout, stderr io.Writer) Option {
	return func(c *config) { c.stdin, c.stdout, c.stderr, c.streams = stdin, stdout, stderr, true }
}

/** WithOs registers the Os module: the environment, the working directory, the
 * arguments and exit. args is what Os.args gives until Run gives others.
 *
 * Example:
 *   s, err := wil.New(ctx, wil.WithOs("-v", "file.txt"))
 */
func WithOs(args ...string) Option {
	return func(c *config) { c.os, c.args = true, args }
}

/** WithStandard is the full-power preset for an embedder whose program is
 * written in wil: Os with the process's own arguments, and the process's
 * standard streams unless WithStreams says others.
 *
 * Example:
 *   s, err := wil.New(ctx, wil.WithStandard())
 */
func WithStandard() Option {
	return func(c *config) { c.standard = true }
}

/** WithMemoryLimit caps the session's memory at pages of 64 KiB. A program that
 * needs more gets wil error 16 (out of memory). The runtime needs a few pages
 * of its own, so a limit below about 16 pages (1 MiB) may refuse to start.
 *
 * Example:
 *   s, err := wil.New(ctx, wil.WithMemoryLimit(1024)) // 64 MiB
 */
func WithMemoryLimit(pages int) Option {
	return func(c *config) { c.pages = uint32(max(pages, 0)) }
}

/** Stale says a loaded module holds the cells of an import that was loaded
 * again.
 *
 * Fields:
 *   Module — the importer, still running the old code
 *   Import — the module that was loaded again
 *   KeyChanged — the interface changed: compile the importer again
 */
type Stale struct {
	Module     string
	Import     string
	KeyChanged bool
}

func staleOf(in []host.Stale) []Stale {
	var out []Stale
	for _, s := range in {
		out = append(out, Stale{Module: s.Module, Import: s.Import, KeyChanged: s.KeyChanged})
	}
	return out
}

/** Session is one runtime with modules loaded into it. A Session is not safe
 * for use from several goroutines.
 */
type Session struct {
	h       *host.Session
	reg     *modules.Registry
	env     *stdlib.Env
	symbols map[string][]byte // the symbol forms of the modules loaded
}

/** New starts a session. ctx is used for every later call and ends a running
 * program when it is done.
 *
 * Example:
 *   s, err := wil.New(ctx, wil.WithStreams(nil, os.Stdout, os.Stderr))
 *   defer s.Close()
 */
func New(ctx context.Context, opts ...Option) (*Session, error) {
	var cfg config
	for _, o := range opts {
		o(&cfg)
	}
	if cfg.standard {
		cfg.os = true
		if cfg.args == nil && len(os.Args) > 1 {
			cfg.args = os.Args[1:]
		}
		if !cfg.streams {
			cfg.stdin, cfg.stdout, cfg.stderr = os.Stdin, os.Stdout, os.Stderr
		}
	}
	h, err := host.NewSessionWith(ctx, host.Config{Stdin: cfg.stdin, Stdout: cfg.stdout, Stderr: cfg.stderr, MemoryPages: cfg.pages})
	if err != nil {
		return nil, err
	}
	h.SetConverter(func(c *modules.Call, v modules.Value) (any, error) { return fromValue(Value{v}) })
	s := &Session{h: h, reg: modules.NewRegistry(), symbols: map[string][]byte{},
		env: &stdlib.Env{Args: cfg.args, Stdin: cfg.stdin, Stdout: cfg.stdout, Stderr: cfg.stderr}}
	for _, m := range stdlib.All(s.env) {
		if m.Name == "Os" && !cfg.os {
			continue
		}
		if err := s.register(m); err != nil {
			h.Close()
			return nil, err
		}
	}
	return s, nil
}

func (s *Session) register(m modules.Module) error {
	if err := s.h.Register(m); err != nil {
		return err
	}
	return s.reg.Add(m)
}

/** Register adds a module written in Go. It is refused after any module is
 * loaded, and a name that is registered or loaded cannot be used again.
 *
 * Example:
 *   err := s.Register(wil.Module{Name: "Page", Exports: ...})
 */
func (s *Session) Register(m Module) error { return s.register(m.internal()) }

/** Close ends the session. Loaded modules go with it, and so does every
 * file a program opened with Os.open or Os.create and left open.
 *
 * Example:
 *   defer s.Close()
 */
func (s *Session) Close() {
	s.env.CloseFiles()
	s.h.Close()
}

// finish turns an error of the host into the public one; a request to exit
// (Os.exit) is an *ExitError, once.
func (s *Session) finish(err error) error {
	if err != nil && s.h.Context().Err() != nil {
		return fmt.Errorf("%w: the session's context is done and the session is closed", s.h.Context().Err())
	}
	if s.env.Exited {
		s.env.Exited = false
		return &ExitError{Code: s.env.Code}
	}
	return sessionErr(err)
}

/** LoadSource compiles the source of a module and loads it. name must be the
 * module's name, so Run(name) finds it. Imports resolve against the modules
 * the session provides and the modules already loaded. A compile failure is a
 * *CompileError.
 *
 * Example:
 *   err := s.LoadSource("Greet", `(module Greet (export hi) (define (hi) "hi"))`)
 */
func (s *Session) LoadSource(name, src string) error {
	ahead, err := s.symbolsFor([]byte(src))
	if err != nil {
		return &CompileError{Name: name, Message: err.Error()}
	}
	module, symbols, wasm, err := host.CompileModule(s.h.Context(), ahead, []byte(src))
	if err != nil {
		e := sessionErr(err)
		if ce, ok := e.(*CompileError); ok {
			ce.Name = name
		}
		return e
	}
	if module != name {
		return &CompileError{Name: name, Message: fmt.Sprintf("the source is module %s, not %s", module, name)}
	}
	return s.Load(symbols, wasm)
}

// symbolsFor gives the symbol forms of the source's imports.
func (s *Session) symbolsFor(src []byte) ([]byte, error) {
	names, err := imports.Names(src)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, n := range names {
		if m, ok := s.reg.Lookup(n); ok {
			out = append(append(out, m.Symbols()...), '\n')
		} else if sym, ok := s.symbols[n]; ok {
			out = append(append(out, sym...), '\n')
		} else {
			return nil, fmt.Errorf("the module imports %s, which the session does not provide and has not loaded", n)
		}
	}
	return out, nil
}

/** Load loads a compiled module, the pair wil build writes: its imports must be
 * provided or loaded already.
 *
 * Example:
 *   err := s.Load(symb, wasm)
 */
func (s *Session) Load(symbols, wasm []byte) error {
	_, err := s.h.Load(symbols, wasm)
	if err == nil {
		s.remember(symbols)
	}
	return s.finish(err)
}

func (s *Session) remember(symbols []byte) {
	if form, err := imports.ParseForm(symbols); err == nil {
		s.symbols[form.Name] = []byte(strings.TrimSpace(string(symbols)))
	}
}

/** Reload loads a module again from a new compiled pair and says which loaded
 * modules still run the old code.
 *
 * Example:
 *   stale, err := s.Reload("Page", symb, wasm)
 */
func (s *Session) Reload(name string, symbols, wasm []byte) ([]Stale, error) {
	stale, err := s.h.Reload(name, symbols, wasm)
	if err == nil {
		s.remember(symbols)
	}
	return staleOf(stale), s.finish(err)
}

/** Unload takes a module's exports out of the session. It gives the loaded
 * modules that import it, which keep the old code.
 *
 * Example:
 *   importers, err := s.Unload("Page")
 */
func (s *Session) Unload(name string) ([]string, error) {
	importers, err := s.h.Unload(name)
	if err == nil {
		delete(s.symbols, name)
	}
	return importers, sessionErr(err)
}

/** Collect runs a garbage collection now and frees the memory of the modules
 * that were unloaded or replaced and nothing reaches any more. The allocator
 * collects on its own when it needs to, but a retired module is freed only by
 * a collection the host runs, so call Collect after Unload or Reload when the
 * memory matters. Call it between calls, never from a Go function.
 *
 * Example:
 *   _, err := s.Unload("Page")
 *   err = s.Collect()
 */
func (s *Session) Collect() error { return s.finish(s.h.Collect()) }

/** Retired gives the names of the modules that were unloaded or replaced and
 * are still held: by a closure, by an importer that runs the old code, or
 * because no Collect has run since. A name appears once for each old copy.
 *
 * Example:
 *   held := s.Retired()
 */
func (s *Session) Retired() []string { return slices.Clone(s.h.Retired()) }

/** Loaded gives the names of the loaded modules, sorted.
 *
 * Example:
 *   names := s.Loaded()
 */
func (s *Session) Loaded() []string { return slices.Clone(s.h.Loaded()) }

/** Eval evaluates every form of source in the session and gives what the last
 * one prints, empty for an unspecified value. The source is at most 15872
 * bytes.
 *
 * Example:
 *   out, err := s.Eval("(Strings.to-upper \"hi\")")
 */
func (s *Session) Eval(source string) (string, error) {
	out, err := s.h.Eval(source)
	return out, s.finish(err)
}

/** Run runs a loaded module's main. args is what Os.args gives, when the Os
 * module is registered. A program that calls Os.exit ends with an *ExitError.
 *
 * Example:
 *   err := s.Run("Hello", "-v")
 */
func (s *Session) Run(name string, args ...string) error {
	if len(args) > 0 {
		s.env.Args = args
	}
	return s.finish(s.h.RunMain(name))
}
