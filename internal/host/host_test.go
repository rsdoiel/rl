package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/internal/wat"
)

// compileAndRun compiles source and runs the module with input on standard
// input.
func compileAndRun(t *testing.T, source, input string) (string, string, error) {
	t.Helper()
	ctx := context.Background()
	module, err := Compile(ctx, []byte(source))
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	var stdout, stderr bytes.Buffer
	err = Run(ctx, module, strings.NewReader(input), &stdout, &stderr)
	return stdout.String(), stderr.String(), err
}

func TestCompileAndRun(t *testing.T) {
	stdout, stderr, err := compileAndRun(t,
		`(write (+ 40 2)) (write-bytevector (symbol->bytevector (quote hello))) (write (read))`, "(a b)")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "42hello(a b)" || stderr != "" {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
}

func TestCompileError(t *testing.T) {
	_, err := Compile(context.Background(), []byte("(if)"))
	var e *CompileError
	if !errors.As(err, &e) || !strings.Contains(e.Error(), "rl error") {
		t.Fatalf("got %v, want a CompileError naming the rl error", err)
	}
}

// A trap the runtime reported is already on standard error.
func TestProgramTrap(t *testing.T) {
	_, stderr, err := compileAndRun(t, `(car 5)`, "")
	var e *TrapError
	if !errors.As(err, &e) || !e.Reported || !strings.HasPrefix(stderr, "rl error 1: 5") {
		t.Fatalf("err %#v, stderr %q", err, stderr)
	}
}

// A trap that is not rl's writes nothing, so the caller has to say something.
func TestUnreportedTrap(t *testing.T) {
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	module, err := wat.Assemble(`(module (func (export "_start") unreachable))`)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = Run(context.Background(), module, strings.NewReader(""), &out, &out)
	var e *TrapError
	if !errors.As(err, &e) || e.Reported || out.Len() != 0 {
		t.Fatalf("err %#v, output %q", err, out.String())
	}
}

// The long sources tools/fixpoint compiles under wasmtime.
func TestLongSources(t *testing.T) {
	many := func(s string) string { return strings.Repeat(s+" ", 5000) }
	numbered := func(format string) string {
		var b strings.Builder
		for i := 1; i <= 5000; i++ {
			fmt.Fprintf(&b, format+" ", slices.Repeat([]any{i}, strings.Count(format, "%d"))...)
		}
		return b.String()
	}
	for name, src := range map[string]string{
		"forms":       many("(write 1)"),
		"body":        "(define (f) " + many("(write 1)") + ") (f)",
		"begin":       "(begin " + many("(write 1)") + ")",
		"quoted list": "(write (quote (" + many("1") + ")))",
		"list call":   "(write (list " + many("1") + "))",
		"let":         "(define (f) (let (" + numbered("(v%d %d)") + ") v1)) (f)",
		"parameters":  "(define (f " + numbered("v%d") + ") v1)",
	} {
		t.Run(name, func(t *testing.T) {
			if _, stderr, err := compileAndRun(t, src, ""); err != nil {
				t.Fatalf("%v (%.200s)", err, stderr)
			}
		})
	}
}

// The embedded compiler, run here, compiles its own source to itself (DR-0022).
func TestCompilerFixpoint(t *testing.T) {
	files, err := filepath.Glob("../../compiler/*.rl")
	if err != nil || len(files) == 0 {
		t.Fatalf("no compiler source: %v", err)
	}
	var src bytes.Buffer
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
		src.WriteString("\n")
	}
	got, err := Compile(context.Background(), src.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, compilerWasm) {
		t.Errorf("%d bytes, the embedded compiler is %d", len(got), len(compilerWasm))
	}
}

// countedReader counts how often it is read.
type countedReader struct {
	r     io.Reader
	reads int
}

func (c *countedReader) Read(p []byte) (int, error) {
	c.reads++
	return c.r.Read(p)
}

// A program that never calls read does not touch standard input, so at a
// terminal it does not wait for end of file.
func TestInputIsReadOnlyWhenAsked(t *testing.T) {
	for name, c := range map[string]struct {
		source, want string
		reads        bool
	}{
		"no read":       {"(write 1)", "1", false},
		"read":          {"(write (read)) (write (read)) (write (eof-object? (read)))", "ab#t", true},
		"read by eval":  {"(write (eval (quote (read))))", "a", true},
		"read by apply": {"(write (apply read (list)))", "a", true},
	} {
		t.Run(name, func(t *testing.T) {
			module, err := Compile(context.Background(), []byte(c.source))
			if err != nil {
				t.Fatal(err)
			}
			in := &countedReader{r: strings.NewReader("a b")}
			var out bytes.Buffer
			if err := Run(context.Background(), module, in, &out, &out); err != nil {
				t.Fatalf("%v (%s)", err, out.String())
			}
			if out.String() != c.want || (in.reads > 0) != c.reads {
				t.Errorf("output %q, %d reads", out.String(), in.reads)
			}
		})
	}
}

// write prints to standard output and write-error to standard error (DR-0038),
// called directly, through eval and through apply.
func TestWriteStreams(t *testing.T) {
	stdout, stderr, err := compileAndRun(t, `
(write 1) (write-error 2)
(write (eval (quote 3))) (eval (quote (write-error 4)))
(apply write (list 5)) (apply write-error (list 6))
(define w write-error) (w 7)`, "")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "135" || stderr != "2467" {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}
}
