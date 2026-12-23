package cli

import (
	"bytes"
	"github.com/rsdoiel/wil"
	"github.com/rsdoiel/wil/internal/imports"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run writes source to a file, unless it is empty, and runs the command.
func run(t *testing.T, source, input string, args ...string) (int, string, string) {
	t.Helper()
	if source != "" {
		file := filepath.Join(t.TempDir(), "x.wil")
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, file)
	}
	var stdout, stderr bytes.Buffer
	code := Run("wil", args, strings.NewReader(input), &stdout, &stderr)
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
		{"program trap", "(car 5)", "", nil, 1, "", "wil error 1: 5"},
		{"runaway recursion", "(define (f n) (+ 1 (f n))) (f 1)", "", nil, 1, "", "wil error 15"},
		{"no file named", "", "", nil, 2, "", "usage"},
		{"two files", "", "", []string{"a.wil", "b.wil"}, 2, "", "usage"},
		{"unknown option", "", "", []string{"-x"}, 2, "", "wil: "},
		{"missing file", "", "", []string{"no-such.wil"}, 66, "", "no-such.wil"},
		{"version", "", "", []string{"--version"}, 0, "wil ", ""},
		{"license", "", "", []string{"-l"}, 0, "expressly reserved by R. S. Doiel", ""},
		{"help", "", "", []string{"-h"}, 0, "EXIT STATUS", ""},
		{"help verb", "", "", []string{"help"}, 0, "EXIT STATUS", ""},
		{"version verb", "", "", []string{"version"}, 0, "wil " + wil.Version, ""},
		{"license verb", "", "", []string{"license"}, 0, "expressly reserved by R. S. Doiel", ""},
		{"version verb with an argument", "", "", []string{"version", "x"}, 2, "", "version takes no arguments"},
		{"license verb with an argument", "", "", []string{"license", "x"}, 2, "", "license takes no arguments"},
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
		return Run("wil", args, strings.NewReader(""), &out, &errs)
	}
	good := write("Hello.wil", "(module Hello (export f) (define (f) 1))")
	if code := do("compile", good); code != 0 {
		t.Fatalf("compile: %d %s", code, errs.String())
	}
	wasm, _ := os.ReadFile(filepath.Join(dir, "Hello.wasm"))
	symb, _ := os.ReadFile(filepath.Join(dir, "Hello.symb"))
	if !bytes.HasPrefix(wasm, []byte("\x00asm")) || !strings.HasPrefix(string(symb), "(symbols Hello ") {
		t.Errorf("wasm %q symb %q", wasm[:min(8, len(wasm))], symb)
	}
	for _, c := range []struct{ file, want string }{
		{"Other.wil", "must be named Hello.wil"},
		{"hello.wil", "only in case"},
	} {
		if code := do("compile", write(c.file, "(module Hello (export f) (define (f) 1))")); code != 65 || !strings.Contains(errs.String(), c.want) {
			t.Errorf("%s: %d %s", c.file, code, errs.String())
		}
	}
	if code := do("compile", write("P.wil", "(write 1)")); code != 65 {
		t.Errorf("a program given to compile: %d %s", code, errs.String())
	}
	if code := do("build"); code != 2 {
		t.Errorf("build with no file: %d", code)
	}
}

func TestBuildApplication(t *testing.T) {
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
	var out, errs bytes.Buffer
	do := func(args ...string) int {
		out.Reset()
		errs.Reset()
		return Run("wil", args, strings.NewReader(""), &out, &errs)
	}
	write(filepath.Join(root, "wil.imports"), `(imports (Lib "lib"))`)
	write(filepath.Join(lib, "Lib.wil"), "(module Lib (export f) (define (f) 41))")
	if code := do("compile", filepath.Join(lib, "Lib.wil")); code != 0 {
		t.Fatalf("compile Lib: %d %s", code, errs.String())
	}
	write(filepath.Join(app, "Hello.wil"), "(module Hello (import Lib) (define (main) (write (+ 1 (Lib.f)))))")
	dest := filepath.Join(root, "dest", "Hello.app")
	if code := do("build", "-o", dest, filepath.Join(app, "Hello.wil")); code != 0 {
		t.Fatalf("build: %d %s", code, errs.String())
	}
	for _, f := range []string{"Hello.wasm", "Hello.symb", "Lib.wasm", "Lib.symb", "wil.imports"} {
		if _, err := os.Stat(filepath.Join(dest, f)); err != nil {
			t.Errorf("missing %s", f)
		}
	}
	mapped, err := imports.ReadMap(filepath.Join(dest, "wil.imports"))
	if err != nil || mapped["Lib"] != dest || len(mapped) != 1 {
		t.Errorf("map %v, %v", mapped, err)
	}
	info, err := imports.ReadApp(filepath.Join(dest, "wil.imports"))
	if err != nil || info == nil || info.Entry != "Hello" || info.Fields["wil-version"] == "" || info.Fields["date-built"] == "" {
		t.Errorf("app %+v, %v", info, err)
	}
	// a second build over its own output is allowed
	if code := do("build", "-o", dest, filepath.Join(app, "Hello.wil")); code != 0 {
		t.Errorf("rebuild: %d %s", code, errs.String())
	}
	// a directory build did not make is refused
	other := filepath.Join(root, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(other, "notes.txt"), "mine")
	if code := do("build", "-o", other, filepath.Join(app, "Hello.wil")); code != 65 || !strings.Contains(errs.String(), "did not make") {
		t.Errorf("foreign directory: %d %s", code, errs.String())
	}
	// no main, a bare program, an import with no compiled files
	write(filepath.Join(app, "Nomain.wil"), "(module Nomain (export f) (define (f) 1))")
	if code := do("build", "-o", filepath.Join(root, "nm"), filepath.Join(app, "Nomain.wil")); code != 65 || !strings.Contains(errs.String(), "has no main") {
		t.Errorf("no main: %d %s", code, errs.String())
	}
	write(filepath.Join(app, "P.wil"), "(write 1)")
	if code := do("build", "-o", filepath.Join(root, "p"), filepath.Join(app, "P.wil")); code != 65 {
		t.Errorf("bare program: %d %s", code, errs.String())
	}
	if code := do("build", "-o", filepath.Join(root, "x")); code != 2 {
		t.Errorf("no source: %d", code)
	}
	// the default directory is named after the stem, in the working directory
	t.Chdir(root)
	if code := do("build", filepath.Join("app", "Hello.wil")); code != 0 {
		t.Fatalf("default dir: %d %s", code, errs.String())
	}
	if _, err := os.Stat(filepath.Join(root, "Hello", "Hello.wasm")); err != nil {
		t.Error("the default directory was not Hello")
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
	write(filepath.Join(root, "wil.imports"), `(imports (Base "lib"))`)
	write(filepath.Join(lib, "Base.wil"), "(module Base (export twice) (define (twice n) (* 2 n)))")
	write(filepath.Join(app, "Top.wil"), "(module Top (import Base) (export run) (define (run) (Base.twice 4)))")
	var out, errs bytes.Buffer
	do := func(file string) int {
		out.Reset()
		errs.Reset()
		return Run("wil", []string{"compile", file}, strings.NewReader(""), &out, &errs)
	}
	// without the import's symbol file the importer cannot compile
	if code := do(filepath.Join(app, "Top.wil")); code != 65 || !strings.Contains(errs.String(), "compile it first") {
		t.Errorf("before: %d %s", code, errs.String())
	}
	if code := do(filepath.Join(lib, "Base.wil")); code != 0 {
		t.Fatalf("Base: %d %s", code, errs.String())
	}
	if code := do(filepath.Join(app, "Top.wil")); code != 0 {
		t.Fatalf("Top: %d %s", code, errs.String())
	}
	symb, _ := os.ReadFile(filepath.Join(app, "Top.symb"))
	if !strings.Contains(string(symb), "(imports (Base ") {
		t.Errorf("Top.symb %q", symb)
	}
	// a name the map lacks
	write(filepath.Join(app, "Lost.wil"), "(module Lost (import Gone) (define x 1))")
	if code := do(filepath.Join(app, "Lost.wil")); code != 65 || !strings.Contains(errs.String(), "Gone is not in") {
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
	write(filepath.Join(root, "wil.imports"), `(imports (Base "lib"))`)
	write(filepath.Join(lib, "Base.wil"), "(module Base (export twice) (define (twice n) (* 2 n)))")
	write(filepath.Join(app, "Top.wil"), "(module Top (import Base) (define (main) (write (Base.twice 4))))")
	write(filepath.Join(app, "Quiet.wil"), "(module Quiet (export f) (define (f) 1))")
	write(filepath.Join(app, "Boom.wil"), "(module Boom (define (main) (car 5)))")
	var out, errs bytes.Buffer
	do := func(verb, file string) int {
		out.Reset()
		errs.Reset()
		return Run("wil", []string{verb, file}, strings.NewReader(""), &out, &errs)
	}
	if code := do("run", filepath.Join(app, "Top")); code != 66 || !strings.Contains(errs.String(), "compile it first") {
		t.Errorf("uncompiled: %d %s", code, errs.String())
	}
	for _, f := range []string{"lib/Base", "app/Top", "app/Quiet", "app/Boom"} {
		if code := do("compile", filepath.Join(root, f+".wil")); code != 0 {
			t.Fatalf("compile %s: %d %s", f, code, errs.String())
		}
	}
	for _, spelling := range []string{"Top", "Top.wil", "Top.wasm"} {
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
	write(filepath.Join(root, "wil.imports"), `(imports)`)
	if code := do("run", filepath.Join(app, "Top")); code != 65 || !strings.Contains(errs.String(), "Base, which is not in") {
		t.Errorf("no map entry: %d %s", code, errs.String())
	}
	if code := do("run", ""); code != 2 && code != 66 {
		t.Errorf("empty: %d", code)
	}
}

func TestRunApplication(t *testing.T) {
	root := t.TempDir()
	src, lib := filepath.Join(root, "src"), filepath.Join(root, "lib")
	for _, d := range []string{src, lib} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	do := func(args ...string) int {
		out.Reset()
		errs.Reset()
		return Run("wil", args, strings.NewReader(""), &out, &errs)
	}
	write(filepath.Join(root, "wil.imports"), `(imports (Lib "lib"))`)
	write(filepath.Join(lib, "Lib.wil"), "(module Lib (export f) (define (f) 41))")
	write(filepath.Join(src, "Hello.wil"), "(module Hello (import Lib) (define (main) (write (+ 1 (Lib.f)))))")
	if code := do("compile", filepath.Join(lib, "Lib.wil")); code != 0 {
		t.Fatal(errs.String())
	}
	apps := filepath.Join(root, "apps")
	dest := filepath.Join(apps, "Hello.app")
	if code := do("build", "-o", dest, filepath.Join(src, "Hello.wil")); code != 0 {
		t.Fatal(errs.String())
	}
	// remove the sources' map and the library: the directory runs alone
	if err := os.RemoveAll(lib); err != nil {
		t.Fatal(err)
	}
	if code := do("run", dest); code != 0 || out.String() != "42" {
		t.Errorf("run by path: %d %q %s", code, out.String(), errs.String())
	}
	// a bare name: in the working directory, then in PATH
	t.Chdir(apps)
	if code := do("run", "Hello.app"); code != 0 || out.String() != "42" {
		t.Errorf("run in cwd: %d %q %s", code, out.String(), errs.String())
	}
	t.Chdir(root)
	t.Setenv("PATH", strings.Join([]string{"", "relative", apps}, string(os.PathListSeparator)))
	if code := do("run", "Hello.app"); code != 0 || out.String() != "42" {
		t.Errorf("run on PATH: %d %q %s", code, out.String(), errs.String())
	}
	t.Setenv("PATH", "relative")
	if code := do("run", "Hello.app"); code != 66 || !strings.Contains(errs.String(), "looked in") {
		t.Errorf("not found: %d %s", code, errs.String())
	}
	// a newer wil-version is refused; the same one runs (an older one is covered by TestVersionBefore)
	mapPath := filepath.Join(dest, "wil.imports")
	text, _ := os.ReadFile(mapPath)
	good := string(text)
	write(mapPath, strings.Replace(good, `(wil-version "`+wil.Version+`")`, `(wil-version "999.0.0")`, 1))
	if code := do("run", dest); code != 65 || !strings.Contains(errs.String(), "999.0.0") {
		t.Errorf("newer app: %d %s", code, errs.String())
	}
	write(mapPath, good)
	if code := do("run", dest); code != 0 {
		t.Errorf("same version: %d %s", code, errs.String())
	}
	// a missing entry file
	if err := os.Remove(filepath.Join(dest, "Hello.wasm")); err != nil {
		t.Fatal(err)
	}
	if code := do("run", dest); code != 66 || !strings.Contains(errs.String(), "Hello.wasm") {
		t.Errorf("missing entry: %d %s", code, errs.String())
	}
}

func TestVersionBefore(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.0.33", "0.0.34", true}, {"0.0.34", "0.0.33", false}, {"0.0.33", "0.0.33", false},
		{"0.1", "0.0.9", false}, {"1.0", "1.0.1", true}, {"0.0.9", "0.0.10", true}, {"v0.0.1-dev", "0.0.1", false},
	} {
		if got, err := versionBefore(c.a, c.b); err != nil || got != c.want {
			t.Errorf("%s < %s: %v, %v", c.a, c.b, got, err)
		}
	}
	if _, err := versionBefore("x", "1"); err == nil {
		t.Error("a bad version was accepted")
	}
}

// A program imports a standard module with no wil.imports at all: compile reads
// its form from the registry, run provides it, and build does not copy it.
func TestStandardModule(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Paths.wil")
	if err := os.WriteFile(src, []byte(`(module Paths (import Path) (define (main) (write (Path.join "a" "b" (Path.base "/x/y.txt")))))`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	do := func(args ...string) int {
		out.Reset()
		errs.Reset()
		return Run("wil", args, strings.NewReader(""), &out, &errs)
	}
	if code := do("compile", src); code != 0 {
		t.Fatalf("compile: %d %s", code, errs.String())
	}
	if code := do("run", filepath.Join(root, "Paths")); code != 0 || out.String() != `"a/b/y.txt"` {
		t.Errorf("run: %d %q %s", code, out.String(), errs.String())
	}
	dest := filepath.Join(root, "dest", "Paths.app")
	if code := do("build", "-o", dest, src); code != 0 {
		t.Fatalf("build: %d %s", code, errs.String())
	}
	if _, err := os.Stat(filepath.Join(dest, "Path.wasm")); err == nil {
		t.Error("build copied the standard module Path")
	}
	if code := do("run", dest); code != 0 || out.String() != `"a/b/y.txt"` {
		t.Errorf("run application: %d %q %s", code, out.String(), errs.String())
	}
}

// Os: the arguments after the name, the exit code, the environment, the
// working directory and the application directory.
func TestOsModule(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) string {
		p := filepath.Join(root, name)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	var out, errs bytes.Buffer
	do := func(args ...string) int {
		out.Reset()
		errs.Reset()
		return Run("wil", args, strings.NewReader(""), &out, &errs)
	}
	compile := func(name, text string) string {
		src := write(name+".wil", text)
		if code := do("compile", src); code != 0 {
			t.Fatalf("compile %s: %d %s", name, code, errs.String())
		}
		return filepath.Join(root, name)
	}
	args := compile("Args", `(module Args (import Os) (define (main) (write (Os.args))))`)
	if code := do("run", args, "a", "b c", "-x"); code != 0 || out.String() != `("a" "b c" "-x")` {
		t.Errorf("args: %d %q %s", code, out.String(), errs.String())
	}
	if code := do("run", args); code != 0 || out.String() != `()` {
		t.Errorf("no args: %d %q %s", code, out.String(), errs.String())
	}
	if code := do("run", args, "a\xffb"); code != 65 || !strings.Contains(errs.String(), "UTF-8") {
		t.Errorf("bad argument: %d %s", code, errs.String())
	}
	exit := compile("Quit", `(module Quit (import Os) (define (main) (write 1) (Os.exit 7) (write 2)))`)
	if code := do("run", exit); code != 7 || out.String() != "1" || errs.String() != "" {
		t.Errorf("exit: %d %q %q", code, out.String(), errs.String())
	}
	zero := compile("Stop", `(module Stop (import Os) (define (main) (Os.exit 0) (write 2)))`)
	if code := do("run", zero); code != 0 || out.String() != "" {
		t.Errorf("exit 0: %d %q", code, out.String())
	}
	early := compile("Early", `(module Early (import Os) (define x (Os.exit 3)) (define (main) (write 2)))`)
	if code := do("run", early); code != 3 || out.String() != "" {
		t.Errorf("exit while loading: %d %q %s", code, out.String(), errs.String())
	}
	big := compile("Big", `(module Big (import Os) (define (main) (Os.exit 300)))`)
	if code := do("run", big); code != 1 {
		t.Errorf("exit 300: %d %s", code, errs.String())
	}
	t.Setenv("WIL_TEST_OS", "yes")
	env := compile("Env", `(module Env (import Os) (define (main) (write (list (Os.getenv "WIL_TEST_OS") (Os.getenv "WIL_TEST_UNSET_OS")))))`)
	if code := do("run", env); code != 0 || out.String() != `("yes" #f)` {
		t.Errorf("getenv: %d %q %s", code, out.String(), errs.String())
	}
	wd, _ := os.Getwd()
	cwd := compile("Cwd", `(module Cwd (import Os) (define (main) (write (Os.getwd))))`)
	if code := do("run", cwd); code != 0 || out.String() != `"`+wd+`"` {
		t.Errorf("getwd: %d %q %s", code, out.String(), errs.String())
	}
	dir := compile("Where", `(module Where (import Os) (define (main) (write (Os.app-dir))))`)
	if code := do("run", dir); code != 0 || out.String() != "#f" {
		t.Errorf("app-dir of a module: %d %q", code, out.String())
	}
	dest := filepath.Join(root, "out", "Where.app")
	if code := do("build", "-o", dest, dir+".wil"); code != 0 {
		t.Fatalf("build: %d %s", code, errs.String())
	}
	if code := do("run", dest); code != 0 || out.String() != `"`+dest+`"` {
		t.Errorf("app-dir of an application: %d %q (want %q) %s", code, out.String(), dest, errs.String())
	}
}

// Io: a program reads standard input and writes standard output and error
// through the handles, in order with write-string.
func TestIoModule(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "Echo.wil")
	text := `(module Echo (import Io)
  (define (main)
    (let ((in (Io.read-text (Io.stdin))))
      (Io.write (Io.stdout) "got: ")
      (write-string "[")
      (Io.write-line (Io.stdout) in)
      (Io.write-line (Io.stderr) "done"))))`
	if err := os.WriteFile(src, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	if code := Run("wil", []string{"compile", src}, strings.NewReader(""), &out, &errs); code != 0 {
		t.Fatalf("compile: %d %s", code, errs.String())
	}
	out.Reset()
	errs.Reset()
	if code := Run("wil", []string{"run", filepath.Join(root, "Echo")}, strings.NewReader("héllo"), &out, &errs); code != 0 {
		t.Fatalf("run: %d %s", code, errs.String())
	}
	if out.String() != "got: [héllo\n" || errs.String() != "done\n" {
		t.Errorf("output %q, error %q", out.String(), errs.String())
	}
}
