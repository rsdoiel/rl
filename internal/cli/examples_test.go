package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// copyExamples copies the repository's examples/ to a new directory, so that
// compiling them writes nothing into the repository.
func copyExamples(t *testing.T) string {
	t.Helper()
	src := filepath.Join("..", "..", "examples")
	dst := t.TempDir()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if ext := filepath.Ext(path); ext == ".wasm" || ext == ".symb" {
			return nil // left by a run by hand
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// TestExamples walks through the README's "A program in modules": test, vet
// and fmt the sources, compile the library and the program, run the program,
// build it, and run the application directory.
func TestExamples(t *testing.T) {
	dir := copyExamples(t)
	lib := filepath.Join(dir, "lib", "Greet.wil")
	hello := filepath.Join(dir, "hello", "Hello.wil")
	app := filepath.Join(dir, "hello-app")
	steps := []struct {
		name   string
		args   []string
		stdout string // must be contained
	}{
		{"test", []string{"test", dir + "/..."}, "ok  \tGreet"},
		{"vet", []string{"vet", dir + "/..."}, ""},
		{"fmt", []string{"fmt", "-list", dir + "/..."}, ""},
		{"compile the library", []string{"compile", lib}, ""},
		{"compile the program", []string{"compile", hello}, ""},
		{"run the program", []string{"run", strings.TrimSuffix(hello, ".wil")}, "Hello, world!\n"},
		{"run with arguments", []string{"run", strings.TrimSuffix(hello, ".wil"), "Ada", "Grace"}, "Hello, Ada!\nHello, Grace!\n"},
		{"build", []string{"build", "-o", app, hello}, ""},
		{"run the build", []string{"run", app, "wil"}, "Hello, wil!\n"},
	}
	for _, step := range steps {
		var stdout, stderr bytes.Buffer
		code := Run("wil", step.args, strings.NewReader(""), &stdout, &stderr)
		if code != 0 || !strings.Contains(stdout.String(), step.stdout) || stderr.Len() != 0 {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", step.name, code, stdout.String(), stderr.String())
		}
		if step.name == "fmt" && stdout.Len() != 0 {
			t.Fatalf("fmt: these examples are not laid out as wil fmt writes them: %s", stdout.String())
		}
	}
	for _, f := range []string{"Greet.wasm", "Greet.symb", "Hello.wasm", "Hello.symb", "wil.imports"} {
		if _, err := os.Stat(filepath.Join(app, f)); err != nil {
			t.Errorf("the application directory lacks %s", f)
		}
	}
}

// runWIL runs the wil command in-process with stdin as standard input.
func runWIL(stdin string, args ...string) (code int, stdout, stderr string) {
	var out, errs bytes.Buffer
	code = Run("wil", args, strings.NewReader(stdin), &out, &errs)
	return code, out.String(), errs.String()
}

// TestTutorial walks through tutorial.md: test and vet the sources, compile
// the library and the program, run the program on the repository's own
// Markdown files and on standard input, write a file, check a missing file and
// a wrong command line, build it, and run the build.
func TestTutorial(t *testing.T) {
	dir := copyExamples(t)
	readmeFile, _ := filepath.Abs(filepath.Join("..", "..", "README.md"))
	manualFile, _ := filepath.Abs(filepath.Join("..", "..", "user_manual.md"))
	changes, err := os.ReadFile(filepath.Join("..", "..", "CHANGES.md"))
	if err != nil {
		t.Fatal(err)
	}
	toc := filepath.Join(dir, "toc", "Toc.wil")
	mdtoc := filepath.Join(dir, "mdtoc", "MdToc.wil")
	prog := strings.TrimSuffix(mdtoc, ".wil")
	app := filepath.Join(dir, "mdtoc-app")
	out := filepath.Join(dir, "toc.md")
	missing := filepath.Join(dir, "missing.md")
	usage := "usage: MdToc [-depth N] [-o FILE] [FILE.md]\n"
	steps := []struct {
		name   string
		stdin  string
		args   []string
		code   int
		stdout string // must be contained
		stderr string // must be contained; "" means none at all
	}{
		{"test", "", []string{"test", "-v", filepath.Join(dir, "toc")}, 0, "--- PASS: test-same-text", ""},
		{"vet", "", []string{"vet", dir + "/..."}, 0, "", ""},
		{"compile the library", "", []string{"compile", toc}, 0, "", ""},
		{"compile the program", "", []string{"compile", mdtoc}, 0, "", ""},
		{"run on the README", "", []string{"run", prog, readmeFile}, 0,
			"- [WAT Implemented Lisp](#wat-implemented-lisp)\n  - [Status: the bootstrap is complete, I have a compilable Lisp](#status-the-bootstrap-is-complete-i-have-a-compilable-lisp)\n  - [Layout](#layout)\n  - [Try it](#try-it)\n  - [A program in modules](#a-program-in-modules)\n", ""},
		{"depth 1", "", []string{"run", prog, "-depth", "1", readmeFile}, 0, "- [WAT Implemented Lisp](#wat-implemented-lisp)\n", ""},
		{"write a file", "", []string{"run", prog, "-depth", "2", "-o", out, manualFile}, 0, "", ""},
		{"a missing file", "", []string{"run", prog, missing}, 66, "", "MdToc: open " + missing + ": no such file or directory\n"},
		{"a file that cannot be created", "", []string{"run", prog, "-o", filepath.Join(dir, "no", "such", "toc.md"), readmeFile}, 73, "", "no such file or directory\n"},
		{"depth 0", "", []string{"run", prog, "-depth", "0", readmeFile}, 2, "", usage},
		{"two files", "", []string{"run", prog, readmeFile, manualFile}, 2, "", usage},
		{"standard input", string(changes), []string{"run", prog, "-depth", "2"}, 0, "- [Changes](#changes)\n  - [v0.", ""},
		{"build", "", []string{"build", "-o", app, mdtoc}, 0, "", ""},
		{"run the build", "", []string{"run", app, "-depth", "2", manualFile}, 0, "  - [Quick Start](#quick-start)\n", ""},
	}
	for _, step := range steps {
		code, stdout, stderr := runWIL(step.stdin, step.args...)
		if code != step.code || !strings.Contains(stdout, step.stdout) ||
			(step.stderr == "" && stderr != "") || !strings.Contains(stderr, step.stderr) {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", step.name, code, stdout, stderr)
		}
	}
	if code, stdout, _ := runWIL("", "run", prog, "-depth", "1", readmeFile); code != 0 || stdout != "- [WAT Implemented Lisp](#wat-implemented-lisp)\n" {
		t.Errorf("depth 1 gives %q, want the title alone", stdout)
	}
	if data, err := os.ReadFile(out); err != nil || !strings.HasPrefix(string(data), "- [wil User Manual](#wil-user-manual)\n  - [Quick Start](#quick-start)\n") {
		t.Errorf("-o wrote %q (%v)", data, err)
	}
	// The page's first example is the whole output for the user manual.
	page, err := os.ReadFile(filepath.Join("..", "..", "tutorial.md"))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile("(?s)~~~markdown\n(.*?)~~~\n").FindSubmatch(page)
	if m == nil {
		t.Fatal("tutorial.md has no ~~~markdown example")
	}
	if code, stdout, _ := runWIL("", "run", prog, manualFile); code != 0 || stdout != string(m[1]) {
		t.Errorf("the page shows\n%s\nbut MdToc writes\n%s", m[1], stdout)
	}
}

// TestTutorialCodeIsInTheExamples checks that every piece of wil code
// tutorial.md shows is in one of the example files, as written there.
func TestTutorialCodeIsInTheExamples(t *testing.T) {
	page, err := os.ReadFile(filepath.Join("..", "..", "tutorial.md"))
	if err != nil {
		t.Fatal(err)
	}
	var sources strings.Builder
	for _, f := range []string{"toc/Toc.wil", "toc/Toc_test.wil", "mdtoc/MdToc.wil", "mdtoc/wil.imports"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "examples", f))
		if err != nil {
			t.Fatal(err)
		}
		sources.Write(data)
	}
	blocks := regexp.MustCompile("(?s)~~~lisp\n(.*?)~~~\n").FindAllSubmatch(page, -1)
	if len(blocks) < 10 {
		t.Fatalf("found %d lisp blocks in tutorial.md, expected more", len(blocks))
	}
	for _, b := range blocks {
		if !strings.Contains(sources.String(), string(b[1])) {
			t.Errorf("tutorial.md shows code that is not in examples/ as written:\n%s", b[1])
		}
	}
	// every link to a file in examples/ leads to one
	links := regexp.MustCompile(`\]\((examples/[^)\s]+)\)`).FindAllSubmatch(page, -1)
	if len(links) == 0 {
		t.Error("tutorial.md links to no file in examples/")
	}
	for _, l := range links {
		if _, err := os.Stat(filepath.Join("..", "..", string(l[1]))); err != nil {
			t.Errorf("tutorial.md links to %s: %v", l[1], err)
		}
	}
}
