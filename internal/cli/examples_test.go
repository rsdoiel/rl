package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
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
	lib := filepath.Join(dir, "lib", "Greet.rl")
	hello := filepath.Join(dir, "hello", "Hello.rl")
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
		{"run the program", []string{"run", strings.TrimSuffix(hello, ".rl")}, "Hello, world!\n"},
		{"run with arguments", []string{"run", strings.TrimSuffix(hello, ".rl"), "Ada", "Grace"}, "Hello, Ada!\nHello, Grace!\n"},
		{"build", []string{"build", "-o", app, hello}, ""},
		{"run the build", []string{"run", app, "rl"}, "Hello, rl!\n"},
	}
	for _, step := range steps {
		var stdout, stderr bytes.Buffer
		code := Run("rl", step.args, strings.NewReader(""), &stdout, &stderr)
		if code != 0 || !strings.Contains(stdout.String(), step.stdout) || stderr.Len() != 0 {
			t.Fatalf("%s: exit %d, stdout %q, stderr %q", step.name, code, stdout.String(), stderr.String())
		}
		if step.name == "fmt" && stdout.Len() != 0 {
			t.Fatalf("fmt: these examples are not laid out as rl fmt writes them: %s", stdout.String())
		}
	}
	for _, f := range []string{"Greet.wasm", "Greet.symb", "Hello.wasm", "Hello.symb", "rl.imports"} {
		if _, err := os.Stat(filepath.Join(app, f)); err != nil {
			t.Errorf("the application directory lacks %s", f)
		}
	}
}
