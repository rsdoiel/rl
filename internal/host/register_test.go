package host

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"syscall"
	"testing"

	"github.com/rsdoiel/wil/internal/modules"
	"github.com/rsdoiel/wil/internal/stdlib"
)

func newRegistered(t *testing.T, stderr *bytes.Buffer, mods ...modules.Module) *Session {
	t.Helper()
	var w *bytes.Buffer = stderr
	if w == nil {
		w = &bytes.Buffer{}
	}
	s, err := NewSession(context.Background(), nil, nil, w)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, m := range mods {
		if err := s.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

// wantTrap evaluates source and expects a trap with the wil error code.
func wantTrap(t *testing.T, s *Session, source string, code int) {
	t.Helper()
	_, err := s.Eval(source)
	var trap *TrapError
	if !errors.As(err, &trap) {
		t.Errorf("%s gave %v, want a trap", source, err)
	} else if trap.Code != code {
		t.Errorf("%s trapped with wil error %d, want %d", source, trap.Code, code)
	}
}

// pathOf finds Path among the standard modules.
func pathOf(mods []modules.Module) modules.Module {
	for _, m := range mods {
		if m.Name == "Path" {
			return m
		}
	}
	panic("no Path")
}

func virtualCompiled(t *testing.T, source string, mods ...modules.Module) compiled {
	t.Helper()
	var with []compiled
	for _, m := range mods {
		with = append(with, compiled{name: m.Name, symb: string(m.Symbols())})
	}
	return compileFor(t, source, with...)
}

// Path is the first virtual module: a program imports it, calls its exports
// and gets strings and booleans back.
func TestRegisterPath(t *testing.T) {
	std := stdlib.Modules()
	s := newRegistered(t, nil, std...)
	app := virtualCompiled(t, `(module App (import Path) (export joined base)
  (define (joined) (Path.join "a" "b/../c" "d"))
  (define (base p) (Path.base p)))`, std...)
	mustLoad(t, s, app)
	evalIs(t, s, "join", `(App.joined)`, `"a/c/d"`)
	evalIs(t, s, "base", `(App.base "/usr/lib/x.txt")`, `"x.txt"`)
	evalIs(t, s, "dir", `(Path.dir "/usr/lib/x.txt")`, `"/usr/lib"`)
	evalIs(t, s, "ext", `(Path.ext "x.tar.gz")`, `".gz"`)
	evalIs(t, s, "clean", `(Path.clean "a//b/./c/..")`, `"a/b"`)
	evalIs(t, s, "abs", `(Path.is-abs "/a")`, `#t`)
	evalIs(t, s, "not abs", `(Path.is-abs "a")`, `#f`)
	evalIs(t, s, "no arguments", `(Path.join)`, `""`)
	evalIs(t, s, "rest", `(Path.join "a")`, `"a"`)
	evalIs(t, s, "through apply", `(apply Path.join (list "x" "y"))`, `"x/y"`)
}

// A call that returns leaves the stack as it found it, whatever the function
// built on the way.
func TestRegisterStackBalanced(t *testing.T) {
	s := newRegistered(t, nil, stdlib.Modules()...)
	before, _ := s.call("stack_depth")
	for i := 0; i < 3; i++ {
		evalIs(t, s, "balanced", `(Path.join "a" "b" "c")`, `"a/b/c"`)
	}
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after the calls, was %d", after, before)
	}
}

// A wrong argument count is error 7 and a wrong type error 11, as for a
// compiled procedure.
func TestRegisterErrors(t *testing.T) {
	s := newRegistered(t, nil, stdlib.Modules()...)
	for _, c := range []struct {
		source string
		want   int
	}{
		{`(Path.base)`, 7},
		{`(Path.base "a" "b")`, 7},
		{`(Path.base 5)`, 11},
		{`(Path.join "a" 5)`, 11},
	} {
		wantTrap(t, s, c.source, c.want)
	}
	// the session goes on, with the stack where it was
	evalIs(t, s, "after errors", `(Path.base "a/b")`, `"b"`)
}

// What a Go function returns becomes the wil error it names.
func TestRegisterGoErrors(t *testing.T) {
	boom := modules.Module{Name: "Boom", Exports: []modules.Export{
		{Name: "range", Argc: 0, Fn: func(*modules.Call, []modules.Value) (modules.Value, error) {
			return modules.Value{}, &modules.WILError{Code: 12}
		}},
		{Name: "plain", Argc: 0, Fn: func(*modules.Call, []modules.Value) (modules.Value, error) {
			return modules.Value{}, errors.New("no")
		}},
		{Name: "io", Argc: 0, Fn: func(*modules.Call, []modules.Value) (modules.Value, error) {
			return modules.Value{}, modules.Errno(syscall.ENOENT)
		}},
		{Name: "badtext", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			return c.String("a\xffb")
		}},
	}}
	s := newRegistered(t, nil, boom)
	for _, c := range []struct {
		source string
		want   int
	}{
		{`(Boom.range)`, 12},
		{`(Boom.plain)`, 24},
		{`(Boom.io)`, 21},
		{`(Boom.badtext)`, 13},
	} {
		wantTrap(t, s, c.source, c.want)
	}
}

// The text of a plain Go error reaches the trap.
func TestRegisterErrorMessage(t *testing.T) {
	s := newRegistered(t, nil, modules.Module{Name: "Boom", Exports: []modules.Export{
		{Name: "plain", Argc: 0, Fn: func(*modules.Call, []modules.Value) (modules.Value, error) {
			return modules.Value{}, errors.New("the disk is full")
		}}}})
	_, err := s.Eval(`(Boom.plain)`)
	var trap *TrapError
	if !errors.As(err, &trap) || trap.Code != 24 || trap.Message != "the disk is full" {
		t.Errorf("got %v, want wil error 24 with the message", err)
	}
}

// Every kind of Value goes both ways, and a string longer than the output
// buffer is built in chunks.
func TestRegisterValues(t *testing.T) {
	echo := modules.Module{Name: "Echo", Exports: []modules.Export{
		{Name: "list", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			items, err := args[0].List()
			if err != nil {
				return modules.Value{}, err
			}
			var out []modules.Value
			for i := len(items) - 1; i >= 0; i-- {
				out = append(out, items[i])
			}
			return c.List(out...)
		}},
		{Name: "kind", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			return c.String(args[0].Kind().String())
		}},
		{Name: "twice", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			n, err := args[0].Int()
			if err != nil {
				return modules.Value{}, err
			}
			return c.Int(n * 2)
		}},
		{Name: "big", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			return c.String(strings.Repeat("é", 20000)) // 40000 bytes
		}},
		{Name: "bytes", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			b, err := args[0].Bytes()
			if err != nil {
				return modules.Value{}, err
			}
			return c.Bytes(append(b, 9))
		}},
		{Name: "nothing", Argc: 0, Fn: func(c *modules.Call, _ []modules.Value) (modules.Value, error) {
			return modules.Value{}, nil
		}},
	}}
	s := newRegistered(t, nil, echo)
	evalIs(t, s, "list", `(Echo.list (list 1 "a" (quote b)))`, `(b "a" 1)`)
	evalIs(t, s, "empty list", `(Echo.list (list))`, `()`)
	evalIs(t, s, "twice", `(Echo.twice 21)`, `42`)
	evalIs(t, s, "negative", `(Echo.twice -3)`, `-6`)
	for kind, source := range map[string]string{"int": `1`, "bool": `#f`, "nil": `(list)`, "string": `"s"`,
		"symbol": `(quote q)`, "pair": `(list 1)`, "procedure": `car`, "bytes": `(make-bytevector 2)`} {
		evalIs(t, s, kind, `(Echo.kind `+source+`)`, `"`+kind+`"`)
	}
	evalIs(t, s, "bytes", `(Echo.bytes (make-bytevector 2 7))`, `#u8(7 7 9)`)
	evalIs(t, s, "unspecified", `(Echo.nothing)`, ``)
	got, err := s.Eval(`(string-length (Echo.big))`)
	if err != nil || got != "40000" {
		t.Errorf("the big string has length %q, %v; want 40000", got, err)
	}
	before, _ := s.call("stack_depth")
	if _, err := s.Eval(`(string-length (Echo.big))`); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after a chunked string, was %d", after, before)
	}
	wantTrap(t, s, `(Echo.list 5)`, 10)
}

// What Register refuses: a module registered twice, one with no function,
// one after a load, an import the host does not provide or provides with
// another key, and unloading or reloading a virtual module.
func TestRegisterRefusals(t *testing.T) {
	std := stdlib.Modules()
	path := pathOf(std)
	s := newRegistered(t, nil, std...)
	if err := s.Register(path); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("registering Path twice gave %v", err)
	}
	if err := s.Register(modules.Module{Name: "Nofn", Exports: []modules.Export{{Name: "f", Argc: 0}}}); err == nil {
		t.Error("an export with no function was registered")
	}
	if err := s.Register(modules.Module{Name: "bad name"}); err == nil {
		t.Error("an invalid module was registered")
	}
	if _, err := s.Unload("Path"); err == nil || !strings.Contains(err.Error(), "virtual") {
		t.Errorf("unloading Path gave %v", err)
	}
	if _, err := s.Reload("Path", nil, nil); err == nil || !strings.Contains(err.Error(), "virtual") {
		t.Errorf("reloading Path gave %v", err)
	}
	if !s.Provides("Path") || !s.Provides("Os") || s.Provides("Nowhere") {
		t.Error("Provides is wrong")
	}

	// after a load
	plain := compileFor(t, `(module Plain (export f) (define (f) 1))`)
	mustLoad(t, s, plain)
	if err := s.Register(modules.Module{Name: "Late"}); err == nil || !strings.Contains(err.Error(), "before") {
		t.Errorf("registering after a load gave %v", err)
	}

	// a host that does not provide what the importer needs
	bare := newRegistered(t, nil)
	app := virtualCompiled(t, `(module App (import Path) (export f) (define (f) (Path.base "a/b")))`, std...)
	_, err := bare.Load([]byte(app.symb), []byte(app.wasm))
	if err == nil || !strings.Contains(err.Error(), "not provided by this host") {
		t.Errorf("loading without Path gave %v", err)
	}

	// a host whose Path has another interface
	other := path
	other.Exports = append(append([]modules.Export(nil), other.Exports...),
		modules.Export{Name: "extra", Argc: 0, Fn: other.Exports[0].Fn})
	changed := newRegistered(t, nil, other)
	_, err = changed.Load([]byte(app.symb), []byte(app.wasm))
	if err == nil || !strings.Contains(err.Error(), "compile App again") {
		t.Errorf("loading against another Path gave %v", err)
	}
}
