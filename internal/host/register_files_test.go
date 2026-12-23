package host

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/stdlib"
)

// fileSession starts a session with the standard modules on env, as wil run
// does, and gives a function that quotes a path in dir as a wil string.
func fileSession(t *testing.T, env *stdlib.Env) (*Session, func(name string) string, string) {
	t.Helper()
	s, err := NewSession(context.Background(), env.Stdin, env.Stdout, env.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	for _, m := range stdlib.All(env) {
		if err := s.Register(m); err != nil {
			t.Fatal(err)
		}
	}
	dir := t.TempDir()
	path := func(name string) string { return strconv.Quote(filepath.Join(dir, name)) }
	return s, path, dir
}

func newEnv() *stdlib.Env {
	var out, errs bytes.Buffer
	return &stdlib.Env{Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errs}
}

func TestOsCreateWriteOpenRead(t *testing.T) {
	s, path, dir := fileSession(t, newEnv())
	evalIs(t, s, "create gives an Io.File after the standard three",
		`(define out (Os.create `+path("notes.txt")+`))`, ``)
	evalIs(t, s, "the record", `out`, `#<Io.File 3>`)
	evalIs(t, s, "not an error", `(Os.error? out)`, `#f`)
	evalIs(t, s, "write-line", `(Io.write-line out "first")`, `6`)
	evalIs(t, s, "write", `(Io.write out "second\n")`, `7`)
	evalIs(t, s, "fprint", `(Fmt.fprint out "third")`, `5`)
	evalIs(t, s, "close", `(Io.close out)`, `#t`)
	data, err := os.ReadFile(filepath.Join(dir, "notes.txt"))
	if err != nil || string(data) != "first\nsecond\nthird" {
		t.Fatalf("the file holds %q (%v)", data, err)
	}
	evalIs(t, s, "open", `(define in (Os.open `+path("notes.txt")+`))`, ``)
	evalIs(t, s, "read", `(Io.read in 5)`, `#u8(102 105 114 115 116)`)
	evalIs(t, s, "read-text takes the rest", `(Io.read-text in)`, `"\nsecond\nthird"`)
	evalIs(t, s, "end of the file", `(Io.read in 5)`, `#u8()`)
	evalIs(t, s, "close it", `(Io.close in)`, `#t`)
	evalIs(t, s, "create truncates", `(Io.close (Os.create `+path("notes.txt")+`))`, `#t`)
	if data, _ := os.ReadFile(filepath.Join(dir, "notes.txt")); len(data) != 0 {
		t.Errorf("create left %q in the file", data)
	}
}

func TestOsOpenFailsWithAnError(t *testing.T) {
	s, path, dir := fileSession(t, newEnv())
	missing := filepath.Join(dir, "missing.md")
	evalIs(t, s, "a missing file", `(define e (Os.open `+path("missing.md")+`))`, ``)
	evalIs(t, s, "is an Os.Error", `(Os.error? e)`, `#t`)
	evalIs(t, s, "shown as Go's error by sprint", `(Fmt.sprint e)`,
		strconv.Quote("open "+missing+": no such file or directory"))
	evalIs(t, s, "and by %v", `(Fmt.sprintf "[%v]" e)`,
		strconv.Quote("[open "+missing+": no such file or directory]"))
	evalIs(t, s, "create where there is no directory",
		`(Os.error? (Os.create `+path("no/such/dir.txt")+`))`, `#t`)
	evalIs(t, s, "a number is not an error", `(Os.error? 5)`, `#f`)
	evalIs(t, s, "nor a string", `(Os.error? "open x: no such file")`, `#f`)
	evalIs(t, s, "nor a standard handle", `(Os.error? (Io.stdout))`, `#f`)
	wantTrap(t, s, `(Os.open 5)`, 11)
	wantTrap(t, s, `(Os.create (quote name))`, 11)
}

func TestIoCloseMisuse(t *testing.T) {
	s, path, _ := fileSession(t, newEnv())
	evalIs(t, s, "a file", `(define f (Os.create `+path("a.txt")+`))`, ``)
	evalIs(t, s, "closed", `(Io.close f)`, `#t`)
	wantTrap(t, s, `(Io.close f)`, 21)
	wantTrap(t, s, `(Io.write f "late")`, 21)
	wantTrap(t, s, `(Io.read-text f)`, 21)
	wantTrap(t, s, `(Io.close (Io.stdin))`, 21)
	wantTrap(t, s, `(Io.close (Io.stdout))`, 21)
	wantTrap(t, s, `(Io.close (Io.stderr))`, 21)
	evalIs(t, s, "a file for reading", `(define r (Os.open `+path("a.txt")+`))`, ``)
	wantTrap(t, s, `(Io.write r "x")`, 21)
	evalIs(t, s, "a file for writing", `(define w (Os.create `+path("b.txt")+`))`, ``)
	wantTrap(t, s, `(Io.read w 1)`, 21)
	evalIs(t, s, "standard output still works", `(Io.write (Io.stdout) "ok")`, `2`)
}

func TestCloseFilesAtTheEndOfARun(t *testing.T) {
	env := newEnv()
	s, path, dir := fileSession(t, env)
	evalIs(t, s, "left open", `(define f (Os.create `+path("kept.txt")+`))`, ``)
	evalIs(t, s, "written", `(Io.write-line f "kept")`, `5`)
	evalIs(t, s, "another, closed", `(Io.close (Os.create `+path("other.txt")+`))`, `#t`)
	if err := env.CloseFiles(); err != nil {
		t.Fatalf("CloseFiles: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "kept.txt")); err != nil || string(data) != "kept\n" {
		t.Errorf("the file holds %q (%v)", data, err)
	}
	wantTrap(t, s, `(Io.write f "after")`, 21)
	if err := env.CloseFiles(); err != nil {
		t.Errorf("a second CloseFiles: %v", err)
	}
	evalIs(t, s, "the standard streams are untouched", `(Io.write (Io.stdout) "ok")`, `2`)
}
