package rl_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rsdoiel/rl"
)

func embedSession(t *testing.T, opts ...rl.Option) *rl.Session {
	t.Helper()
	s, err := rl.New(context.Background(), opts...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func TestEmbedLoadSourceRun(t *testing.T) {
	var out bytes.Buffer
	s := embedSession(t, rl.WithStreams(nil, &out, nil))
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
	var ce *rl.CompileError
	if !errors.As(err, &ce) || ce.Name != "Again" {
		t.Errorf("got %v, want a CompileError for Again", err)
	}
}

func TestEmbedCompileErrors(t *testing.T) {
	s := embedSession(t)
	var ce *rl.CompileError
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
	var ce *rl.CompileError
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
	s := embedSession(t, rl.WithStreams(nil, &out, nil), rl.WithOs("a"))
	if err := s.LoadSource("Quit", `(module Quit (import Os) (define (main) (write (Os.args)) (Os.exit 7) (write 2)))`); err != nil {
		t.Fatal(err)
	}
	err := s.Run("Quit", "x", "y")
	var ex *rl.ExitError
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

func pageModule(log *[]string) rl.Module {
	return rl.Module{
		Name: "Page",
		Exports: []rl.Export{
			{Name: "twice", Argc: 1, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
				n, err := a[0].Int()
				if err != nil {
					return rl.Value{}, err
				}
				return c.Int(n * 2)
			}},
			{Name: "join", Argc: 0, Rest: true, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
				var parts []string
				for _, v := range a {
					s, err := v.String()
					if err != nil {
						return rl.Value{}, err
					}
					parts = append(parts, s)
				}
				return c.String(strings.Join(parts, "+"))
			}},
			{Name: "fail", Argc: 1, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
				return rl.Value{}, rl.Errorf(12, "no page %d", 3)
			}},
			{Name: "plain", Argc: 0, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
				return rl.Value{}, errors.New("plain failure")
			}},
			{Name: "make", Argc: 1, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
				return c.MakeRecord("Page.Doc", a[0])
			}},
			{Name: "describe", Argc: 1, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
				name, err := a[0].TypeName()
				if err != nil {
					return rl.Value{}, err
				}
				f, err := a[0].Field(0)
				if err != nil {
					return rl.Value{}, err
				}
				text, err := f.Print()
				if err != nil {
					return rl.Value{}, err
				}
				*log = append(*log, name+" "+text+" "+a[0].Kind().String())
				return c.List(a[0], c.Nil())
			}},
		},
		Types: []rl.Type{{Name: "Doc", Fields: []string{"title"}}},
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
	// an rl program imports it and builds a record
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
	var trap *rl.TrapError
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
	if err := s.Register(rl.Module{Name: "Strings"}); err == nil {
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
	s := embedSession(t, rl.WithStreams(nil, &out, nil))
	m := rl.Module{
		Name: "Shout",
		Exports: []rl.Export{{Name: "to", Argc: 2, Fn: func(c *rl.Call, a []rl.Value) (rl.Value, error) {
			text, err := a[1].String()
			if err != nil {
				return rl.Value{}, err
			}
			s, err := c.String(strings.ToUpper(text))
			if err != nil {
				return rl.Value{}, err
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
	s := embedSession(t, rl.WithStandard())
	if err := s.LoadSource("Cwd", `(module Cwd (import Os) (define x (Os.getwd)))`); err != nil {
		t.Errorf("WithStandard does not give Os: %v", err)
	}
}
