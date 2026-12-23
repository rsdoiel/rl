package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const calcModule = `(module Calc (export twice)
  (define (helper n) (+ n 1))
  (define (twice n) (* 2 (helper n))))
`

const calcTests = `(module Calc (import Test)
  (define (test-twice t)
    (if (= (twice 3) 8) 1 (Test.error t "twice 3 is not 8")))
  (define (test-helper t) (if (= (helper 1) 2) 1 (Test.error t "helper")))
  (define (test-skip t) (Test.skip t "later"))
  (define (test-trap t) (write-error "noise\n") (car 5))
  (define (test-fatal t) (Test.log t "before") (Test.fatal t "stop here") (Test.log t "never"))
  (define (test-quiet t) (Test.log t "quiet")))
`

// project writes files, name to text, under a new directory and gives it.
func project(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func wilTest(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := Run("wil", append([]string{"test"}, args...), strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

// seconds makes the timings of a run the same every time.
var seconds = regexp.MustCompile(`\d+\.\d+s`)

func TestTestVerb(t *testing.T) {
	dir := project(t, map[string]string{"Calc.wil": calcModule, "Calc_test.wil": calcTests})
	for _, c := range []struct {
		name string
		args []string
		code int
		want string
	}{
		{"passing", []string{"-run", "twice|helper"}, 0, "ok  \tCalc\tS\n"},
		{"verbose", []string{"-v", "-run", "twice|skip"},
			0, "=== RUN   test-twice\n--- PASS: test-twice (S)\n=== RUN   test-skip\n--- SKIP: test-skip (S)\n    later\nPASS\nok  \tCalc\tS\n"},
		{"failing", []string{"-run", "trap|fatal"}, 1,
			"--- FAIL: test-trap (S)\n    \"noise\\n\"\n    wil error 1: not a pair\n--- FAIL: test-fatal (S)\n    before\n    stop here\nFAIL\nFAIL\tCalc\tS\n"},
		{"nothing matches", []string{"-run", "zzz"}, 0, "ok  \tCalc\tS [no tests to run]\n"},
		{"module path", []string{"-run", "twice", "Calc_test.wil"}, 0, "ok  \tCalc\tS\n"},
		// the run ends when the time is up before a test has begun
		{"timeout", []string{"-timeout", "1ns"}, 2,
			"FAIL: test timed out after 1ns\nFAIL\tCalc\tS\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := wilTest(t, dir, c.args...)
			got := seconds.ReplaceAllString(stdout, "S")
			if code != c.code || got != c.want {
				t.Errorf("code %d, stdout %q, stderr %q\nwant code %d, stdout %q", code, got, stderr, c.code, c.want)
			}
		})
	}
}

func TestTestVerbFiles(t *testing.T) {
	ok := "(module Ok (import Test)\n  (define (test-a t) (Test.log t \"a\")))\n"
	dir := project(t, map[string]string{
		"Calc.wil": calcModule, "Calc_test.wil": calcTests,
		"Plain.wil":        "(module Plain (export f) (define (f) 1))\n",
		"sub/Ok.wil":       "(module Ok (export f) (define (f) 1))\n",
		"sub/Ok_test.wil":  ok,
		"sub/Bad.wil":      "(module Bad (export f) (define (f) 1))\n",
		"sub/Bad_test.wil": "(module Bad (import Test)\n  (define (test-a t) (if)))\n",
	})
	code, stdout, stderr := wilTest(t, dir, "./...")
	got := seconds.ReplaceAllString(stdout, "S")
	for _, want := range []string{"?   \tPlain\t[no test files]", "ok  \tOk\tS", "FAIL\tBad [build failed]", "FAIL\tCalc\tS"} {
		if !strings.Contains(got, want) {
			t.Errorf("stdout lacks %q:\n%s", want, got)
		}
	}
	if code != 65 || !strings.Contains(stderr, "Bad_test.wil: bad form") {
		t.Errorf("code %d (want the highest, 65), stderr %q", code, stderr)
	}
	// a directory is only its own files
	_, stdout, _ = wilTest(t, dir, "sub")
	if strings.Contains(stdout, "Calc") || !strings.Contains(stdout, "Ok") {
		t.Errorf("sub gave %q", stdout)
	}
}

func TestTestVerbUsage(t *testing.T) {
	dir := project(t, map[string]string{"Calc.wil": calcModule})
	if code, _, stderr := wilTest(t, dir, "-run", "("); code != 2 || !strings.Contains(stderr, "-run") {
		t.Errorf("bad pattern: %d %q", code, stderr)
	}
	if code, _, _ := wilTest(t, dir, "-nonsense"); code != 2 {
		t.Errorf("bad flag: %d", code)
	}
	if code, _, _ := wilTest(t, dir, "nothing-here.wil"); code != 66 {
		t.Errorf("missing file: %d", code)
	}
}

// A module's own imports are found through wil.imports, as for compile.
func TestTestVerbImports(t *testing.T) {
	dir := project(t, map[string]string{
		"wil.imports":  "(imports (Util \"lib\"))\n",
		"lib/Util.wil": "(module Util (export inc) (define (inc n) (+ n 1)))\n",
		"Top.wil":      "(module Top (import Util) (export f) (define (f n) (Util.inc n)))\n",
		"Top_test.wil": "(module Top (import Test)\n  (define (test-f t) (if (= (f 1) 2) 1 (Test.error t \"f\"))))\n",
	})
	if code, _, stderr := wilTest(t, dir); code != 66 && code != 65 {
		t.Fatalf("with Util not compiled: %d %q", code, stderr)
	}
	t.Chdir(dir)
	var out, errs bytes.Buffer
	if code := Run("wil", []string{"compile", "lib/Util.wil"}, strings.NewReader(""), &out, &errs); code != 0 {
		t.Fatalf("compile: %s", errs.String())
	}
	code, stdout, stderr := wilTest(t, dir, "Top.wil")
	if code != 0 || !strings.HasPrefix(stdout, "ok  \tTop") {
		t.Errorf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// A test spinning in a tail call loop is cut off when the time is up.
func TestTestVerbTimeoutRunning(t *testing.T) {
	dir := project(t, map[string]string{
		"Spin.wil":      "(module Spin (export spin) (define (spin) (spin)))\n",
		"Spin_test.wil": "(module Spin (import Test)\n  (define (test-spin t) (spin) (Test.log t \"no\")))\n",
	})
	start := time.Now()
	code, stdout, stderr := wilTest(t, dir, "-timeout", "1s")
	got := seconds.ReplaceAllString(stdout, "S")
	want := "FAIL: test timed out after 1s, running test-spin\nFAIL\tSpin\tS\n"
	if code != 2 || got != want {
		t.Errorf("code %d, stdout %q, stderr %q\nwant code 2, stdout %q", code, got, stderr, want)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Errorf("stopped after %v", d)
	}
}
