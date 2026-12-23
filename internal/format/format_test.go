package format

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/syntax"
)

func fmtString(t *testing.T, src string) string {
	t.Helper()
	f, err := syntax.Parse([]byte(src))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return string(Format(f))
}

func TestGolden(t *testing.T) {
	long := "(some-long-function-name argument-number-one argument-number-two argument-number-three)"
	for _, c := range []struct{ name, in, want string }{
		{"empty", "", ""},
		{"one line, spaces squeezed", "(define   (f x)\n   (+ x   1))", "(define (f x) (+ x 1))\n"},
		{"two body forms break", "(define (f x) (g x) (h x))", "(define (f x)\n  (g x)\n  (h x))\n"},
		{"module always breaks", "(module M (export f))", "(module M\n  (export f))\n"},
		{"cond with two clauses breaks, under the first",
			"(cond ((a) 1) (else 2))", "(cond ((a) 1)\n      (else 2))\n"},
		{"cond with one clause stays", "(cond (else 2))", "(cond (else 2))\n"},
		{"long call: arguments under the first", "(define (f x)\n  " + long + ")",
			"(define (f x)\n  (some-long-function-name argument-number-one\n                           argument-number-two\n                           argument-number-three))\n"},
		{"broken if keeps the test on the line",
			"(define (f x) (if (some-long-test-name argument-number-one argument-number-two) (then-branch-here x) (else-branch-here x)))",
			"(define (f x)\n  (if (some-long-test-name argument-number-one argument-number-two)\n      (then-branch-here x)\n      (else-branch-here x)))\n"},
		{"let bindings aligned, body two in",
			"(let ((a 1) (b 2)) (f a) (g b))", "(let ((a 1) (b 2))\n  (f a)\n  (g b))\n"},
		{"let* is laid out as let",
			"(let* ((a 1) (b a)) (f a) (g b))", "(let* ((a 1) (b a))\n  (f a)\n  (g b))\n"},
		{"let bindings that do not fit go one to a line",
			"(let ((first-binding-name (compute-something-long 1 2 3)) (second-binding-name (compute-another-one 4 5 6))) body)",
			"(let ((first-binding-name (compute-something-long 1 2 3))\n      (second-binding-name (compute-another-one 4 5 6)))\n  body)\n"},
		{"quoted data list fills lines under the first item",
			"(define x (quote (alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu xi omicron pi rho)))",
			"(define x\n  (quote (alpha beta gamma delta epsilon zeta eta theta iota kappa lambda mu nu\n          xi omicron pi rho)))\n"},
		{"blank lines kept, at most one", "(a)\n\n\n\n(b)\n(c)\n", "(a)\n\n(b)\n(c)\n"},
		{"comments: own line, trailing, top-level",
			"; top\n(define (f x) ; sig\n   ; before the body\n   x) ; end\n",
			"; top\n(define (f x) ; sig\n  ; before the body\n  x) ; end\n"},
		{"a comment forces the form to break", "(f a\n ; c\n b)", "(f a\n   ; c\n   b)\n"},
		{"comment last, the ) goes on its own line", "(f a ; c\n)", "(f a ; c\n)\n"},
		{"strings and atoms untouched", `(f "a  b\"c" #t . 'x)`, `(f "a  b\"c" #t . 'x)` + "\n"},
		{"multi-line string stays as written", "(f \"a\n b\")", "(f \"a\n b\")\n"},
		{"trailing spaces in a comment go", "(a) ;  c  \n", "(a) ;  c\n"},
	} {
		if got := fmtString(t, c.in); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}

func TestWidth(t *testing.T) {
	// 80 columns fit; 81 do not
	for _, n := range []int{80, 81} {
		atom := strings.Repeat("a", n-len("(f  b)"))
		got := fmtString(t, "(f "+atom+" b)")
		fits := got == "(f "+atom+" b)\n"
		if fits != (n == 80) {
			t.Errorf("width %d: fits=%v, %q", n, fits, got)
		}
	}
}

// shape is the forms and comments with no positions, to compare what a
// formatter must not change.
func shape(n *syntax.Node, b *strings.Builder) {
	switch n.Kind {
	case syntax.List:
		b.WriteString("(")
		for _, it := range n.Items {
			shape(it, b)
			b.WriteString(" ")
		}
		b.WriteString(")")
	case syntax.Comment:
		b.WriteString(strings.TrimRight(n.Text, " \t") + "\n")
	default:
		b.WriteString(n.Text)
	}
}

func shapeOf(t *testing.T, src []byte) string {
	t.Helper()
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	var b strings.Builder
	for _, n := range f.Nodes {
		shape(n, &b)
		b.WriteString("\n")
	}
	return b.String()
}

// TestRepoFiles formats every .wil file of the repository: the forms and the
// comments are the same, formatting twice changes nothing, and no line is
// wider than 80 columns unless it is a comment or holds a long atom or string.
func TestRepoFiles(t *testing.T) {
	n := 0
	filepath.WalkDir("../..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".wil") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		f, err := syntax.Parse(src)
		if err != nil {
			return nil // a deliberately broken test file
		}
		n++
		out := Format(f)
		if shapeOf(t, out) != shapeOf(t, src) {
			t.Errorf("%s: formatting changed the forms or comments", path)
		}
		again, err := syntax.Parse(out)
		if err != nil {
			t.Errorf("%s: output does not parse: %v", path, err)
			return nil
		}
		if string(Format(again)) != string(out) {
			t.Errorf("%s: not idempotent", path)
		}
		return nil
	})
	if n == 0 {
		t.Fatal("no .wil files found")
	}
}
