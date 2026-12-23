package host

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/modules"
	"github.com/rsdoiel/wil/internal/stdlib"
)

// ioSession starts a session whose standard streams are in memory and that
// the Io module uses too, as wil run does.
func ioSession(t *testing.T, input string, extra ...modules.Module) (*Session, *bytes.Buffer, *bytes.Buffer, []modules.Module) {
	t.Helper()
	var out, errs bytes.Buffer
	in := strings.NewReader(input)
	s, err := NewSession(context.Background(), in, &out, &errs)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	mods := append(stdlib.All(&stdlib.Env{Stdin: in, Stdout: &out, Stderr: &errs}), extra...)
	for _, m := range mods {
		if err := s.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	return s, &out, &errs, mods
}

func TestIoStandardHandles(t *testing.T) {
	s, out, errs, _ := ioSession(t, "hello\nworld\n")
	before, _ := s.call("stack_depth")
	evalIs(t, s, "a handle is a record", `(Io.stdout)`, `#<Io.File 1>`)
	evalIs(t, s, "write a string", `(Io.write (Io.stdout) "hi")`, `2`)
	evalIs(t, s, "write bytes", `(Io.write (Io.stdout) (string->bytevector "é!"))`, `3`)
	evalIs(t, s, "write nothing", `(Io.write (Io.stdout) "")`, `0`)
	if out.String() != "hié!" {
		t.Errorf("standard output is %q", out.String())
	}
	evalIs(t, s, "write-line", `(Io.write-line (Io.stderr) "oops")`, `5`)
	if errs.String() != "oops\n" {
		t.Errorf("standard error is %q", errs.String())
	}
	evalIs(t, s, "read some", `(Io.read (Io.stdin) 5)`, `#u8(104 101 108 108 111)`)
	evalIs(t, s, "read-text takes the rest", `(Io.read-text (Io.stdin))`, `"\nworld\n"`)
	evalIs(t, s, "end of input", `(Io.read (Io.stdin) 10)`, `#u8()`)
	evalIs(t, s, "read-all at the end", `(Io.read-all (Io.stdin))`, `#u8()`)
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after the calls, was %d", after, before)
	}
	// Io and the primitives write one stream, in order
	out.Reset()
	s.Eval(`(write-string "a")`)
	s.Eval(`(Io.write (Io.stdout) "b")`)
	s.Eval(`(write-string "c")`)
	if out.String() != "abc" {
		t.Errorf("Io and write-string gave %q, want abc", out.String())
	}
}

func TestIoReadAll(t *testing.T) {
	s, _, _, _ := ioSession(t, "ab\ncd")
	evalIs(t, s, "bytes", `(Io.read-all (Io.stdin))`, `#u8(97 98 10 99 100)`)
	s, _, _, _ = ioSession(t, "ab\ncd")
	evalIs(t, s, "text", `(Io.read-text (Io.stdin))`, `"ab\ncd"`)
	s, _, _, _ = ioSession(t, "\xff")
	wantTrap(t, s, `(Io.read-text (Io.stdin))`, 13)
	s, _, _, _ = ioSession(t, strings.Repeat("é", 400000)) // 800000 bytes, over the chunk
	evalIs(t, s, "a long input", `(bytevector-length (Io.read-all (Io.stdin)))`, `800000`)
}

func TestIoErrors(t *testing.T) {
	// a record of Io.File that a program could not make: an id outside the table
	fake := modules.Module{Name: "Fake", Exports: []modules.Export{
		{Name: "file", Argc: 1, Fn: func(c *modules.Call, args []modules.Value) (modules.Value, error) {
			return c.MakeRecord("Io.File", args[0])
		}},
	}}
	s, _, _, _ := ioSession(t, "x", fake)
	for _, c := range []struct {
		source string
		want   int
	}{
		{`(Io.write (Io.stdin) "x")`, 21}, // a stream that cannot be written
		{`(Io.read (Io.stdout) 1)`, 21},   // or read
		{`(Io.read-all (Io.stdout))`, 21},
		{`(Io.read (Io.stdin) 0)`, 12}, // a count below 1
		{`(Io.read (Io.stdin) -3)`, 12},
		{`(Io.read (Io.stdin) "a")`, 11},
		{`(Io.write (Io.stdout) 5)`, 11}, // neither a string nor bytes
		{`(Io.write (Io.stdout) (list 1))`, 11},
		{`(Io.write 5 "x")`, 22},             // no method
		{`(Io.write (Fake.file 9) "x")`, 12}, // an id outside the table
		{`(Io.write (Fake.file -1) "x")`, 12},
		{`(Io.write (Fake.file "a") "x")`, 11},
		{`(Io.write-line (Io.stdout) 5)`, 11},
		{`(Io.read-all 5)`, 22},
	} {
		wantTrap(t, s, c.source, c.want)
	}
	evalIs(t, s, "after errors", `(Io.write (Io.stdout) "ok")`, `2`)

	// no streams given: input is empty, output is discarded
	bare := newRegistered(t, nil, stdlib.Modules()...)
	evalIs(t, bare, "empty input", `(Io.read (Io.stdin) 4)`, `#u8()`)
	evalIs(t, bare, "discarded output", `(Io.write (Io.stdout) "gone")`, `4`)
}

// A program's own record with read or write is a reader or a writer: the
// procedures over any reader and writer, and the generics, take it.
func TestIoProgramHandles(t *testing.T) {
	s, _, _, mods := ioSession(t, "")
	app := virtualCompiled(t, `(module App (import Io) (export make-Sink make-Src sink-count)
  (record Sink n)
  (record Src n)
  (method Sink (Io.write s x)
    (begin (set-Sink-n! s (+ (Sink-n s) 1)) 99))
  (method Src (Io.read r count)
    (if (= (Src-n r) 0)
        (begin (set-Src-n! r 1) (string->bytevector "ab"))
        (make-bytevector 0)))
  (define (sink-count s) (Sink-n s)))`, mods...)
	mustLoad(t, s, app)
	evalIs(t, s, "write-line on a program's writer", `(Io.write-line (App.make-Sink 0) "abc")`, `99`)
	evalIs(t, s, "write on it", `(Io.write (App.make-Sink 0) "x")`, `99`)
	evalIs(t, s, "read-all on a program's reader", `(Io.read-all (App.make-Src 0))`, `#u8(97 98)`)
	evalIs(t, s, "read-text on it", `(Io.read-text (App.make-Src 0))`, `"ab"`)
	evalIs(t, s, "read on it", `(Io.read (App.make-Src 0) 10)`, `#u8(97 98)`)
	wantTrap(t, s, `(Io.read-all (App.make-Sink 0))`, 22) // a writer is not a reader
}
