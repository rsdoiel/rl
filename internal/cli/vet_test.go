package cli

import (
	"bytes"
	"strings"
	"testing"
)

func rlVet(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := Run("rl", append([]string{"vet"}, args...), strings.NewReader(""), &stdout, &stderr)
	return code, stderr.String(), stdout.String() // problems go to stderr, as go vet's do
}

func TestVetVerb(t *testing.T) {
	dir := project(t, map[string]string{
		"Calc.rl":      calcModule,
		"Calc_test.rl": calcTests,
		"Bad.rl":       "(module Bad (import Strings Fmt) (export main)\n  (define (main x) (car x)))\n",
		"sub/Deep.rl":  "(module Deep\n  (define (list x) x))\n",
		"Bare.rl":      "(define (f x) x)\n(f 1)\n",
		"Broken.rl":    "(module Broken (define (f x) x)\n",
	})
	// a clean module and its tests
	if code, out, other := rlVet(t, dir, "Calc.rl", "Calc_test.rl"); code != 0 || out != "" || other != "" {
		t.Fatalf("clean: %d %q %q", code, out, other)
	}
	// problems, in the order read
	code, out, _ := rlVet(t, dir, "Bad.rl")
	want := "Bad.rl:1: Strings is imported and not used\nBad.rl:1: Fmt is imported and not used\nBad.rl:2: main takes 1 arguments; it takes none (the arguments are (Os.args))\nBad.rl:2: main is exported; it is private\n"
	if code != 1 || out != want {
		t.Fatalf("bad: %d\n%s", code, out)
	}
	// a directory is its own files; ./... goes below
	if code, out, _ := rlVet(t, dir, "sub"); code != 1 || out != "sub/Deep.rl:2: list shadows the primitive of that name\n" {
		t.Fatalf("sub: %d %q", code, out)
	}
	// unreadable beats a problem: the highest code, the message on stderr
	code, out, _ = rlVet(t, dir, "Bad.rl", "Broken.rl")
	if code != 65 || !strings.Contains(out, "Broken.rl:") || !strings.Contains(out, "Bad.rl:1:") {
		t.Fatalf("broken: %d %q", code, out)
	}
	// bare forms are not a module: skipped, not an error
	if code, out, _ := rlVet(t, dir, "Bare.rl"); code != 0 || out != "" {
		t.Fatalf("bare: %d %q", code, out)
	}
	if code, _, _ := rlVet(t, dir, "Missing.rl"); code != exitNoInput {
		t.Fatalf("missing: %d", code)
	}
	if code, _, _ := rlVet(t, dir, "-nonsense"); code != exitUsage {
		t.Fatalf("usage: %d", code)
	}
}

func TestVetVerbTree(t *testing.T) {
	dir := project(t, map[string]string{
		"a/One.rl":        "(module One (export f)\n  (define (f x) x))\n",
		"a/b/Two.rl":      "(module Two (export f)\n  (define (test-f t) t))\n",
		"a/b/Two_test.rl": "(module Two\n  (define (test-g t) t))\n",
	})
	code, out, _ := rlVet(t, dir, "./...")
	if code != 1 || out != "a/b/Two.rl:2: test-f is a test name outside a _test.rl file\n" {
		t.Fatalf("tree: %d %q", code, out)
	}
	// with no argument it is the current directory only
	if code, out, _ := rlVet(t, dir); code != 0 || out != "" {
		t.Fatalf("here: %d %q", code, out)
	}
}
