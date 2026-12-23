package wil_test

import (
	"bytes"
	"context"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rsdoiel/wil"
	"github.com/rsdoiel/wil/internal/host"
)

func embedSession(t *testing.T, opts ...wil.Option) *wil.Session {
	t.Helper()
	s, err := wil.New(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestEmbedLoadSourceRun(t *testing.T) {
	var out bytes.Buffer
	s := embedSession(t, wil.WithStreams(nil, &out, nil))
	if err := s.LoadSource("Hello", `(module Hello (import Strings) (define (main) (write-string (Strings.to-upper "hi\n"))))`); err != nil {
		t.Fatal(err)
	}
	if err := s.Run("Hello"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "HI\n" {
		t.Errorf("output %q", out.String())
	}
	if got := s.Loaded(); len(got) != 1 || got[0] != "Hello" {
		t.Errorf("loaded %v", got)
	}
}

func TestEmbedImportsLoadedModule(t *testing.T) {
	s := embedSession(t)
	if err := s.LoadSource("Base", `(module Base (export twice) (define (twice n) (* 2 n)))`); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadSource("Top", `(module Top (import Base) (export run) (define (run) (Base.twice 4)))`); err != nil {
		t.Fatal(err)
	}
	got, err := s.Eval("(Top.run)")
	if err != nil || got != "8" {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := s.Unload("Base"); err != nil {
		t.Fatal(err)
	}
	err = s.LoadSource("Again", `(module Again (import Base) (define x 1))`)
	var ce *wil.CompileError
	if !errors.As(err, &ce) || ce.Name != "Again" {
		t.Errorf("got %v, want a CompileError for Again", err)
	}
}

func TestEmbedCompileErrors(t *testing.T) {
	s := embedSession(t)
	var ce *wil.CompileError
	if err := s.LoadSource("A", `(module A (export f) (define (f) (`); !errors.As(err, &ce) {
		t.Errorf("bad source gave %v", err)
	}
	err := s.LoadSource("B", `(module A (export f) (define (f) 1))`)
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "module A, not B") {
		t.Errorf("wrong name gave %v", err)
	}
	if len(s.Loaded()) != 0 {
		t.Errorf("loaded %v", s.Loaded())
	}
}

func TestEmbedDefaultDeny(t *testing.T) {
	s := embedSession(t)
	var ce *wil.CompileError
	err := s.LoadSource("Quit", `(module Quit (import Os) (define (main) (Os.exit 3)))`)
	if !errors.As(err, &ce) {
		t.Fatalf("Os without WithOs gave %v", err)
	}
	for m, use := range map[string]string{
		"Strings": `(Strings.to-upper "a")`, "Path": `(Path.base "a/b")`,
		"Fmt": `(Fmt.sprint 1)`, "Io": `(Io.stdout)`,
	} {
		if err := s.LoadSource("T"+m, "(module T"+m+" (import "+m+") (define x "+use+"))"); err != nil {
			t.Errorf("%s: %v", m, err)
		}
	}
}

func TestEmbedOsExitAndArgs(t *testing.T) {
	var out bytes.Buffer
	s := embedSession(t, wil.WithStreams(nil, &out, nil), wil.WithOs("a"))
	if err := s.LoadSource("Quit", `(module Quit (import Os) (define (main) (write (Os.args)) (Os.exit 7) (write 2)))`); err != nil {
		t.Fatal(err)
	}
	err := s.Run("Quit", "x", "y")
	var ex *wil.ExitError
	if !errors.As(err, &ex) || ex.Code != 7 {
		t.Fatalf("got %v, want exit 7", err)
	}
	if out.String() != `("x" "y")` {
		t.Errorf("output %q", out.String())
	}
	// a second run starts clean
	if err := s.Run("Quit"); !errors.As(err, &ex) || ex.Code != 7 {
		t.Errorf("second run gave %v", err)
	}
}

func pageModule(log *[]string) wil.Module {
	return wil.Module{
		Name: "Page",
		Exports: []wil.Export{
			{Name: "twice", Argc: 1, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
				n, err := a[0].Int()
				if err != nil {
					return wil.Value{}, err
				}
				return c.Int(n * 2)
			}},
			{Name: "join", Argc: 0, Rest: true, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
				var parts []string
				for _, v := range a {
					s, err := v.String()
					if err != nil {
						return wil.Value{}, err
					}
					parts = append(parts, s)
				}
				return c.String(strings.Join(parts, "+"))
			}},
			{Name: "fail", Argc: 1, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
				return wil.Value{}, wil.Errorf(12, "no page %d", 3)
			}},
			{Name: "plain", Argc: 0, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
				return wil.Value{}, errors.New("plain failure")
			}},
			{Name: "make", Argc: 1, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
				return c.MakeRecord("Page.Doc", a[0])
			}},
			{Name: "describe", Argc: 1, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
				name, err := a[0].TypeName()
				if err != nil {
					return wil.Value{}, err
				}
				f, err := a[0].Field(0)
				if err != nil {
					return wil.Value{}, err
				}
				text, err := f.Print()
				if err != nil {
					return wil.Value{}, err
				}
				*log = append(*log, name+" "+text+" "+a[0].Kind().String())
				return c.List(a[0], c.Nil())
			}},
		},
		Types: []wil.Type{{Name: "Doc", Fields: []string{"title"}}},
	}
}

func TestEmbedRegisterGoModule(t *testing.T) {
	var log []string
	s := embedSession(t)
	if err := s.Register(pageModule(&log)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ src, want string }{
		{`(Page.twice 21)`, "42"},
		{`(Page.join "a" "b" "c")`, `"a+b+c"`},
		{`(Page.join)`, `""`},
	} {
		if got, err := s.Eval(c.src); err != nil || got != c.want {
			t.Errorf("%s: got %q, %v want %q", c.src, got, err, c.want)
		}
	}
	// a wil program imports it and builds a record
	if err := s.LoadSource("Use", `(module Use (import Page) (export run) (define (run) (Page.describe (Page.make "hello"))))`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Eval("(Use.run)"); err != nil {
		t.Fatal(err)
	}
	if len(log) != 1 || log[0] != `Page.Doc "hello" record` {
		t.Errorf("log %q", log)
	}
}

func TestEmbedErrors(t *testing.T) {
	var log []string
	s := embedSession(t)
	if err := s.Register(pageModule(&log)); err != nil {
		t.Fatal(err)
	}
	var trap *wil.TrapError
	for _, c := range []struct {
		src  string
		code int
		msg  string
	}{
		{`(Page.twice "x")`, 11, ""},
		{`(Page.fail 1)`, 12, ""},
		{`(Page.plain)`, 24, "plain failure"},
		{`(Page.twice 1 2)`, 7, ""},
	} {
		_, err := s.Eval(c.src)
		if !errors.As(err, &trap) {
			t.Errorf("%s gave %v", c.src, err)
			continue
		}
		if trap.Code != c.code || (c.msg != "" && trap.Message != c.msg) {
			t.Errorf("%s: code %d message %q, want %d %q", c.src, trap.Code, trap.Message, c.code, c.msg)
		}
	}
	// the session still works after the traps
	if got, err := s.Eval(`(Page.twice 2)`); err != nil || got != "4" {
		t.Errorf("after traps: %q, %v", got, err)
	}
}

func TestEmbedRegisterRefusals(t *testing.T) {
	var log []string
	s := embedSession(t)
	if err := s.Register(wil.Module{Name: "Strings"}); err == nil {
		t.Error("a standard name was registered")
	}
	if err := s.LoadSource("A", `(module A (export f) (define (f) 1))`); err != nil {
		t.Fatal(err)
	}
	if err := s.Register(pageModule(&log)); err == nil {
		t.Error("Register after a load was accepted")
	}
}

func TestEmbedCallGenericFromGo(t *testing.T) {
	var out bytes.Buffer
	s := embedSession(t, wil.WithStreams(nil, &out, nil))
	m := wil.Module{
		Name: "Shout",
		Exports: []wil.Export{{Name: "to", Argc: 2, Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) {
			text, err := a[1].String()
			if err != nil {
				return wil.Value{}, err
			}
			s, err := c.String(strings.ToUpper(text))
			if err != nil {
				return wil.Value{}, err
			}
			return c.CallGeneric("Io.write", a[0], s)
		}}},
	}
	if err := s.Register(m); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadSource("Go", `(module Go (import Io Shout) (define (main) (Shout.to (Io.stdout) "quiet\n")))`); err != nil {
		t.Fatal(err)
	}
	if err := s.Run("Go"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "QUIET\n" {
		t.Errorf("output %q", out.String())
	}
}

func TestEmbedStandardPreset(t *testing.T) {
	s := embedSession(t, wil.WithStandard())
	if err := s.LoadSource("Cwd", `(module Cwd (import Os) (define x (Os.getwd)))`); err != nil {
		t.Errorf("WithStandard does not give Os: %v", err)
	}
}

func TestEmbedMemoryLimit(t *testing.T) {
	s := embedSession(t, wil.WithMemoryLimit(64))
	_, err := s.Eval(`(Strings.repeat "0123456789abcdef" 1000000)`)
	var trap *wil.TrapError
	if !errors.As(err, &trap) || trap.Code != 16 {
		t.Fatalf("a 16 MB string under a 4 MiB limit gave %v, want wil error 16", err)
	}
	if got, err := s.Eval(`(+ 1 2)`); err != nil || got != "3" {
		t.Errorf("after the trap: %q, %v", got, err)
	}
	if _, err := wil.New(context.Background(), wil.WithMemoryLimit(1)); err == nil {
		t.Error("a one-page limit started a session")
	}
}

func TestEmbedContextCancel(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	s, err := wil.New(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	start := time.Now()
	_, err = s.Eval(`(define (spin) (spin)) (spin)`)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("an endless loop gave %v, want the deadline", err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("stopped after %v", d)
	}
}

func TestEmbedSessionCall(t *testing.T) {
	var log []string
	s := embedSession(t)
	if err := s.Register(pageModule(&log)); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadSource("Top", `(module Top (import Page) (export run echo pair same)
  (define (run) (Page.twice 4))
  (define (echo x) x)
  (define (same x) (eq? x (quote render)))
  (define (pair a b) (list a b (list 1 2))))`); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		args []any
		want any
	}{
		{"Page.twice", []any{21}, int64(42)},
		{"Top.run", nil, int64(8)},
		{"Top.echo", []any{"héllo"}, "héllo"},
		{"Top.echo", []any{true}, true},
		{"Top.echo", []any{[]byte{1, 2}}, []byte{1, 2}},
		{"Top.echo", []any{wil.Symbol("render")}, wil.Symbol("render")},
		{"Top.same", []any{wil.Symbol("render")}, true},
		{"Top.echo", []any{[]any{}}, []any{}},
		{"Top.echo", []any{nil}, nil},
		{"Top.pair", []any{"a", int64(2)}, []any{"a", int64(2), []any{int64(1), int64(2)}}},
		{"Top.echo", []any{wil.Record{Type: "Page.Doc", Fields: []any{"t"}}}, wil.Record{Type: "Page.Doc", Fields: []any{"t"}}},
	} {
		got, err := s.Call(c.name, c.args...)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %v: got %#v, want %#v", c.name, c.args, got, c.want)
		}
	}
	// a generic dispatcher: Io.write on a Go-built receiver is not possible, but
	// an error in the called code comes back as a trap with its code
	var trap *wil.TrapError
	if _, err := s.Call("Page.twice", "x"); !errors.As(err, &trap) || trap.Code != 11 {
		t.Errorf("a wrong argument gave %v", err)
	}
	if _, err := s.Call("Page.nothing"); !errors.As(err, &trap) || trap.Code != 5 {
		t.Errorf("an unbound name gave %v", err)
	}
	var rle *wil.WILError
	if _, err := s.Call("Top.echo", wil.Symbol("")); !errors.As(err, &rle) || rle.Code != 12 {
		t.Errorf("an empty Symbol gave %v", err)
	}
	if _, err := s.Call("Top.echo", struct{}{}); !errors.As(err, &rle) || rle.Code != 11 {
		t.Errorf("an unsupported Go value gave %v", err)
	}
	if _, err := s.Call("Top.echo", func() {}); !errors.As(err, &rle) {
		t.Errorf("a func gave %v", err)
	}
	// the session still works, and the stack came back
	if got, err := s.Call("Top.run"); err != nil || got != int64(8) {
		t.Errorf("after the errors: %v, %v", got, err)
	}
}

func TestEmbedSessionCallGeneric(t *testing.T) {
	s := embedSession(t)
	if err := s.LoadSource("Sink", `(module Sink (import Io) (export made)
  (record Box n)
  (method Box (Io.write w data) (+ (Box-n w) 100))
  (define (made) (make-Box 5)))`); err != nil {
		t.Fatal(err)
	}
	box, err := s.Call("Sink.made")
	if err != nil {
		t.Fatal(err)
	}
	rec, ok := box.(wil.Record)
	if !ok || rec.Type != "Sink.Box" {
		t.Fatalf("got %#v", box)
	}
	got, err := s.Call("Io.write", rec, "x")
	if err != nil || got != int64(105) {
		t.Errorf("Io.write on the copy: %v, %v", got, err)
	}
	var trap *wil.TrapError
	if _, err := s.Call("Io.write", int64(3), "x"); !errors.As(err, &trap) || trap.Code != 22 {
		t.Errorf("a receiver with no method gave %v", err)
	}
}

// The collector keeps at most 640 permanent blocks (seed/units/020-alloc.wat).
// Loading, unloading and evaluating must not take one each time, or a long
// session would trap with wil error 34.
func TestEmbedReloadKeepsPermanentBlocks(t *testing.T) {
	s := embedSession(t)
	const rounds = 1500 // more than twice the 640 blocks
	for i := 0; i < rounds; i++ {
		src := `(module Churn (export f) (define (f) ` + strconv.Itoa(i) + `))`
		if err := s.LoadSource("Churn", src); err != nil {
			t.Fatalf("round %d: load: %v", i, err)
		}
		got, err := s.Eval("(Churn.f)")
		if err != nil || got != strconv.Itoa(i) {
			t.Fatalf("round %d: eval gave %q, %v", i, got, err)
		}
		if _, err := s.Unload("Churn"); err != nil {
			t.Fatalf("round %d: unload: %v", i, err)
		}
	}
}

// Reload takes the same path as a load: repeated reloads must not use up the
// permanent blocks either.
func TestEmbedReloadPathKeepsPermanentBlocks(t *testing.T) {
	s := embedSession(t)
	ctx := context.Background()
	const rounds = 1500
	for i := 0; i < rounds; i++ {
		src := `(module Churn (export f) (define (f) ` + strconv.Itoa(i) + `))`
		_, symbols, wasm, err := host.CompileModule(ctx, nil, []byte(src))
		if err != nil {
			t.Fatalf("round %d: compile: %v", i, err)
		}
		if i == 0 {
			err = s.Load(symbols, wasm)
		} else {
			_, err = s.Reload("Churn", symbols, wasm)
		}
		if err != nil {
			t.Fatalf("round %d: load: %v", i, err)
		}
		got, err := s.Eval("(Churn.f)")
		if err != nil || got != strconv.Itoa(i) {
			t.Fatalf("round %d: eval gave %q, %v", i, got, err)
		}
	}
}

// Collect frees an unloaded module, and Retired says so.
func TestEmbedCollectRetired(t *testing.T) {
	s := embedSession(t)
	if err := s.LoadSource("Gone", `(module Gone (export f) (define (f) 1))`); err != nil {
		t.Fatal(err)
	}
	if got := s.Retired(); len(got) != 0 {
		t.Fatalf("Retired before an unload: %v", got)
	}
	if _, err := s.Unload("Gone"); err != nil {
		t.Fatal(err)
	}
	if got := s.Retired(); !reflect.DeepEqual(got, []string{"Gone"}) {
		t.Fatalf("Retired after Unload: %v", got)
	}
	if err := s.Collect(); err != nil {
		t.Fatal(err)
	}
	if got := s.Retired(); len(got) != 0 {
		t.Errorf("Retired after Collect: %v", got)
	}
}

// Reload and Collect together must hold memory steady: more rounds than the
// 64 KiB pages a small limit allows, if retired modules were never freed.
func TestEmbedReloadCollectChurn(t *testing.T) {
	s := embedSession(t, wil.WithMemoryLimit(64))
	ctx := context.Background()
	const rounds = 1500
	for i := 0; i < rounds; i++ {
		src := `(module Churn (export f) (define (f) ` + strconv.Itoa(i) + `))`
		_, symbols, wasm, err := host.CompileModule(ctx, nil, []byte(src))
		if err != nil {
			t.Fatalf("round %d: compile: %v", i, err)
		}
		if i == 0 {
			err = s.Load(symbols, wasm)
		} else {
			_, err = s.Reload("Churn", symbols, wasm)
		}
		if err != nil {
			t.Fatalf("round %d: load: %v", i, err)
		}
		if i%50 == 49 {
			if err := s.Collect(); err != nil {
				t.Fatalf("round %d: collect: %v", i, err)
			}
			if n := len(s.Retired()); n > 1 {
				t.Fatalf("round %d: %d modules still retired after Collect", i, n)
			}
		}
		got, err := s.Eval("(Churn.f)")
		if err != nil || got != strconv.Itoa(i) {
			t.Fatalf("round %d: eval gave %q, %v", i, got, err)
		}
	}
}

// A TrapError carries the value of the wil error (the 5 of "not a pair: 5").
func TestEmbedTrapErrorValue(t *testing.T) {
	s := embedSession(t)
	src := `(module Trap (export pair num lst proc)
  (define (pair) (car 5))
  (define (num) (+ 1 (quote a)))
  (define (lst) (car (quote ())))
  (define (proc) (car (lambda (x) x))))`
	if err := s.LoadSource("Trap", src); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		proc string
		code int
		want any
	}{
		{"Trap.pair", 1, int64(5)},
		{"Trap.num", 2, wil.Symbol("a")},
		{"Trap.lst", 1, []any{}},
		{"Trap.proc", 1, nil}, // a closure cannot leave wil
	} {
		_, err := s.Call(c.proc)
		var trap *wil.TrapError
		if !errors.As(err, &trap) {
			t.Errorf("%s: %v", c.proc, err)
			continue
		}
		if trap.Code != c.code || !reflect.DeepEqual(trap.Value, c.want) {
			t.Errorf("%s: code %d value %#v, want %d %#v", c.proc, trap.Code, trap.Value, c.code, c.want)
		}
	}
	// a Go function's failure is error 24: the text is in Message and Value is nil
	s2 := embedSession(t)
	if err := s2.Register(wil.Module{Name: "Boom", Exports: []wil.Export{{Name: "go", Argc: 0,
		Fn: func(c *wil.Call, a []wil.Value) (wil.Value, error) { return wil.Value{}, errors.New("it broke") }}}}); err != nil {
		t.Fatal(err)
	}
	_, err := s2.Eval("(Boom.go)")
	var trap *wil.TrapError
	if !errors.As(err, &trap) || trap.Code != 24 || trap.Message != "it broke" || trap.Value != nil {
		t.Errorf("a Go failure: %#v", err)
	}
}
