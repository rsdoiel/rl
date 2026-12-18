package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run writes source to a file, unless it is empty, and runs the command.
func run(t *testing.T, source, input string, args ...string) (int, string, string) {
	t.Helper()
	if source != "" {
		file := filepath.Join(t.TempDir(), "x.rl")
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, file)
	}
	var stdout, stderr bytes.Buffer
	code := Run("rl", args, strings.NewReader(input), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRun(t *testing.T) {
	for _, c := range []struct {
		name, source, input string
		args                []string
		code                int
		stdout, stderr      string // stderr need only be contained
	}{
		{"a program", "(write (read)) (write-error 8)", "7", nil, 0, "7", "8"},
		{"compile error", "(if)", "", nil, 65, "", "bad form"},
		{"program trap", "(car 5)", "", nil, 1, "", "rl error 1: 5"},
		{"runaway recursion", "(define (f n) (+ 1 (f n))) (f 1)", "", nil, 1, "", "rl error 15"},
		{"no file named", "", "", nil, 2, "", "usage"},
		{"two files", "", "", []string{"a.rl", "b.rl"}, 2, "", "usage"},
		{"unknown option", "", "", []string{"-x"}, 2, "", "rl: "},
		{"missing file", "", "", []string{"no-such.rl"}, 66, "", "no-such.rl"},
		{"version", "", "", []string{"--version"}, 0, "rl ", ""},
		{"license", "", "", []string{"-l"}, 0, "Affero", ""},
		{"help", "", "", []string{"-h"}, 0, "EXIT STATUS", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := run(t, c.source, c.input, c.args...)
			if code != c.code || !strings.Contains(stdout, c.stdout) || !strings.Contains(stderr, c.stderr) {
				t.Errorf("code %d, stdout %q, stderr %.300q", code, stdout, stderr)
			}
		})
	}
}

func TestCompileAndBuildVerbs(t *testing.T) {
	dir := t.TempDir()
	write := func(file, text string) string {
		path := filepath.Join(dir, file)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var out, errs bytes.Buffer
	do := func(args ...string) int {
		out.Reset()
		errs.Reset()
		return Run("rl", args, strings.NewReader(""), &out, &errs)
	}
	good := write("Hello.rl", "(module Hello (export f) (define (f) 1))")
	if code := do("compile", good); code != 0 {
		t.Fatalf("compile: %d %s", code, errs.String())
	}
	wasm, _ := os.ReadFile(filepath.Join(dir, "Hello.wasm"))
	symb, _ := os.ReadFile(filepath.Join(dir, "Hello.symb"))
	if !bytes.HasPrefix(wasm, []byte("\x00asm")) || !strings.HasPrefix(string(symb), "(symbols Hello ") {
		t.Errorf("wasm %q symb %q", wasm[:min(8, len(wasm))], symb)
	}
	for _, c := range []struct{ file, want string }{
		{"Other.rl", "must be named Hello.rl"},
		{"hello.rl", "only in case"},
	} {
		if code := do("compile", write(c.file, "(module Hello (export f) (define (f) 1))")); code != 65 || !strings.Contains(errs.String(), c.want) {
			t.Errorf("%s: %d %s", c.file, code, errs.String())
		}
	}
	if code := do("compile", write("P.rl", "(write 1)")); code != 65 {
		t.Errorf("a program given to compile: %d %s", code, errs.String())
	}
	if code := do("build", write("P.rl", "(write 1)")); code != 0 {
		t.Fatalf("build: %d %s", code, errs.String())
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "P.wasm")); !bytes.HasPrefix(b, []byte("\x00asm")) {
		t.Error("build wrote no module")
	}
	if code := do("build"); code != 2 {
		t.Errorf("build with no file: %d", code)
	}
}

func TestCompileWithImports(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "app")
	lib := filepath.Join(root, "lib")
	for _, d := range []string{app, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "rl.imports"), `(imports (Base "lib"))`)
	write(filepath.Join(lib, "Base.rl"), "(module Base (export twice) (define (twice n) (* 2 n)))")
	write(filepath.Join(app, "Top.rl"), "(module Top (import Base) (export run) (define (run) (Base.twice 4)))")
	var out, errs bytes.Buffer
	do := func(file string) int {
		out.Reset()
		errs.Reset()
		return Run("rl", []string{"compile", file}, strings.NewReader(""), &out, &errs)
	}
	// without the import's symbol file the importer cannot compile
	if code := do(filepath.Join(app, "Top.rl")); code != 65 || !strings.Contains(errs.String(), "compile it first") {
		t.Errorf("before: %d %s", code, errs.String())
	}
	if code := do(filepath.Join(lib, "Base.rl")); code != 0 {
		t.Fatalf("Base: %d %s", code, errs.String())
	}
	if code := do(filepath.Join(app, "Top.rl")); code != 0 {
		t.Fatalf("Top: %d %s", code, errs.String())
	}
	symb, _ := os.ReadFile(filepath.Join(app, "Top.symb"))
	if !strings.Contains(string(symb), "(imports (Base ") {
		t.Errorf("Top.symb %q", symb)
	}
	// a name the map lacks
	write(filepath.Join(app, "Lost.rl"), "(module Lost (import Gone) (define x 1))")
	if code := do(filepath.Join(app, "Lost.rl")); code != 65 || !strings.Contains(errs.String(), "Gone is not in") {
		t.Errorf("Lost: %d %s", code, errs.String())
	}
}

func TestRunVerb(t *testing.T) {
	root := t.TempDir()
	app, lib := filepath.Join(root, "app"), filepath.Join(root, "lib")
	for _, d := range []string{app, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "rl.imports"), `(imports (Base "lib"))`)
	write(filepath.Join(lib, "Base.rl"), "(module Base (export twice) (define (twice n) (* 2 n)))")
	write(filepath.Join(app, "Top.rl"), "(module Top (import Base) (define (main) (write (Base.twice 4))))")
	write(filepath.Join(app, "Quiet.rl"), "(module Quiet (export f) (define (f) 1))")
	write(filepath.Join(app, "Boom.rl"), "(module Boom (define (main) (car 5)))")
	var out, errs bytes.Buffer
	do := func(verb, file string) int {
		out.Reset()
		errs.Reset()
		return Run("rl", []string{verb, file}, strings.NewReader(""), &out, &errs)
	}
	if code := do("run", filepath.Join(app, "Top")); code != 66 || !strings.Contains(errs.String(), "compile it first") {
		t.Errorf("uncompiled: %d %s", code, errs.String())
	}
	for _, f := range []string{"lib/Base", "app/Top", "app/Quiet", "app/Boom"} {
		if code := do("compile", filepath.Join(root, f+".rl")); code != 0 {
			t.Fatalf("compile %s: %d %s", f, code, errs.String())
		}
	}
	for _, spelling := range []string{"Top", "Top.rl", "Top.wasm"} {
		if code := do("run", filepath.Join(app, spelling)); code != 0 || out.String() != "8" {
			t.Errorf("run %s: %d %q %s", spelling, code, out.String(), errs.String())
		}
	}
	if code := do("run", filepath.Join(app, "Quiet")); code != 65 || !strings.Contains(errs.String(), "no main") {
		t.Errorf("no main: %d %s", code, errs.String())
	}
	if code := do("run", filepath.Join(app, "Boom")); code != 1 {
		t.Errorf("trap: %d %s", code, errs.String())
	}
	// an import the map lacks
	write(filepath.Join(root, "rl.imports"), `(imports)`)
	if code := do("run", filepath.Join(app, "Top")); code != 65 || !strings.Contains(errs.String(), "Base, which is not in") {
		t.Errorf("no map entry: %d %s", code, errs.String())
	}
	if code := do("run", ""); code != 2 && code != 66 {
		t.Errorf("empty: %d", code)
	}
}
