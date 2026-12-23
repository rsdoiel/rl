package vet

import (
	"os"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/syntax"
)

func parse(t *testing.T, src string) *syntax.File {
	t.Helper()
	f, err := syntax.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		name   string
		src    string
		isTest bool
		other  string
		want   []string
	}{
		{"clean", "(module A (import Strings) (export f)\n  (define (f x) (Strings.length x)))", false, "", nil},
		{"unused import", "(module A (import Strings Fmt) (export f)\n  (define (f x) (Strings.length x)))", false, "", []string{"1 Fmt is imported and not used"}},
		{"twice", "(module A (import Strings Strings) (export f)\n  (define (f x) (Strings.length x)))", false, "", []string{"1 Strings is imported twice"}},
		{"quoted is data", "(module A (import Strings) (export f)\n  (define (f x) (quote (Strings.length))))", false, "", []string{"1 Strings is imported and not used"}},
		{"main with args", "(module A\n  (define (main x) x))", false, "", []string{"2 main takes 1 arguments; it takes none (the arguments are (Os.args))"}},
		{"main exported", "(module A (export main)\n  (define (main) 1))", false, "", []string{"2 main is exported; it is private"}},
		{"main not procedure", "(module A\n  (define main 1))", false, "", []string{"2 main is not a procedure; it is (define (main) ...)"}},
		{"test name in module", "(module A (export test-x)\n  (define (test-x t) t))", false, "", []string{"2 test-x is a test name outside a _test.wil file"}},
		{"test arity", "(module A\n  (define (test-a) 1)\n  (define (test-b t u) 1)\n  (define (test-ok t) 1))", true, "", []string{"2 test-a takes 0 arguments, a test takes one: the test record", "3 test-b takes 2 arguments, a test takes one: the test record"}},
		{"test helper value", "(module A\n  (define test-data 3))", true, "", nil},
		{"shadow", "(module A\n  (define (car x) x)\n  (define list 1))", false, "", []string{"2 car shadows the primitive of that name", "3 list shadows the primitive of that name"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var other *syntax.File
			if c.other != "" {
				other = parse(t, c.other)
			}
			got, bad := Check(parse(t, c.src), c.isTest, other)
			if bad != nil {
				t.Fatalf("unreadable: %v", bad)
			}
			var lines []string
			for _, p := range got {
				lines = append(lines, strings.Join([]string{strconv.Itoa(p.Line), p.Message}, " "))
			}
			if !reflect.DeepEqual(lines, c.want) {
				t.Fatalf("got %q, want %q", lines, c.want)
			}
		})
	}
}

func TestCheckUsedByTests(t *testing.T) {
	mod := parse(t, "(module A (import Strings) (export f)\n  (define (f x) x))")
	tests := parse(t, "(module A (import Test)\n  (define (test-f t) (Test.log t (Strings.upcase \"x\"))))")
	got, bad := Check(mod, false, tests)
	if bad != nil || len(got) != 0 {
		t.Fatalf("an import only the tests use is used: %v %v", got, bad)
	}
	got, _ = Check(mod, false, nil)
	if len(got) != 1 {
		t.Fatalf("with no tests it is unused: %v", got)
	}
	// the test file's own import is its own: Strings is not Test's to use
	got, _ = Check(tests, true, mod)
	if len(got) != 0 {
		t.Fatalf("got %v", got)
	}
}

func TestNotAModule(t *testing.T) {
	_, bad := Check(parse(t, "(define x 1)"), false, nil)
	if bad == nil {
		t.Fatal("a file with no module form is unreadable")
	}
}

// The primitives of the compiler: every name in c:arity, and apply and eval.
func TestPrimitivesMatchCompiler(t *testing.T) {
	src, err := os.ReadFile("../../compiler/200-analyze.wil")
	if err != nil {
		t.Fatal(err)
	}
	i := strings.Index(string(src), "(define c:arity")
	j := strings.Index(string(src)[i:], "\n\n")
	block := string(src)[i : i+j]
	names := regexp.MustCompile(`\(([^\s()]+) -?\d+ -?\d+\)`).FindAllStringSubmatch(block, -1)
	if len(names) < 40 {
		t.Fatalf("found only %d names in c:arity", len(names))
	}
	for _, m := range names {
		if !Primitives[m[1]] {
			t.Errorf("%s is in c:arity and not in Primitives", m[1])
		}
	}
	if len(Primitives) != len(names)+2 {
		t.Errorf("Primitives has %d names, c:arity %d (+ apply, eval)", len(Primitives), len(names))
	}
}
