package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/wat"
)

func fixture(t *testing.T, cases string) (wasm, casesFile string) {
	t.Helper()
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	bin, err := wat.Assemble(`(module (memory (export "memory") 1)
	  (func (export "add") (param i32 i32) (result i32) local.get 0 local.get 1 i32.add))`)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	wasm = filepath.Join(dir, "m.wasm")
	casesFile = filepath.Join(dir, "m.cases")
	os.WriteFile(wasm, bin, 0o644)
	os.WriteFile(casesFile, []byte(cases), 0o644)
	return
}

func exec1(args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = run(args, &o, &e)
	return code, o.String(), e.String()
}

func TestAllPassExitsZeroAndSummarises(t *testing.T) {
	w, c := fixture(t, "== a\ncall add 1 2 => 3\n")
	code, out, errOut := exec1(w, c)
	if code != 0 || !strings.Contains(out, "1 passed, 0 failed") || errOut != "" {
		t.Fatalf("code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestFailureExitsOneAndErrorLineStartsWithError(t *testing.T) {
	w, c := fixture(t, "== a\ncall add 1 2 => 4\n")
	code, out, errOut := exec1(w, c)
	if code != 1 {
		t.Fatalf("code=%d", code)
	}
	if !strings.HasPrefix(errOut, "error: ") || !strings.Contains(errOut, ":2:") || !strings.Contains(errOut, `"a"`) {
		t.Fatalf("stderr=%q", errOut)
	}
	if !strings.Contains(out, "0 passed, 1 failed") {
		t.Fatalf("stdout=%q", out)
	}
}

func TestUsageErrorsExitTwo(t *testing.T) {
	for _, args := range [][]string{{}, {"only-one.wasm"}, {"-nosuchflag", "a", "b"}} {
		if code, _, errOut := exec1(args...); code != 2 || !strings.HasPrefix(errOut, "error: ") {
			t.Errorf("%v: code=%d err=%q", args, code, errOut)
		}
	}
}

func TestMissingInputExitsSixtySix(t *testing.T) {
	w, c := fixture(t, "== a\n")
	if code, _, _ := exec1("/no/such.wasm", c); code != 66 {
		t.Errorf("missing module: %d", code)
	}
	if code, _, _ := exec1(w, "/no/such.cases"); code != 66 {
		t.Errorf("missing cases: %d", code)
	}
}

func TestMalformedCasesAndModuleExitSixtyFive(t *testing.T) {
	w, c := fixture(t, "call add 1 2 => 3\n")
	if code, _, errOut := exec1(w, c); code != 65 || !strings.Contains(errOut, "line 1") {
		t.Errorf("bad cases: %d %q", code, errOut)
	}
	w2, c2 := fixture(t, "== a\n")
	os.WriteFile(w2, []byte("not wasm"), 0o644)
	if code, _, _ := exec1(w2, c2); code != 65 {
		t.Errorf("bad module: %d", code)
	}
}

func TestSeveralCaseFilesAreRunAndCounted(t *testing.T) {
	w, c := fixture(t, "== a\ncall add 1 2 => 3\n")
	c2 := filepath.Join(filepath.Dir(c), "two.cases")
	os.WriteFile(c2, []byte("== b\ncall add 2 2 => 4\ncall add 0 0 => 0\n"), 0o644)
	code, out, _ := exec1(w, c, c2)
	if code != 0 || !strings.Contains(out, "3 passed, 0 failed") {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestHelpAndVersionExitZero(t *testing.T) {
	for _, a := range []string{"-h", "--help", "-v", "--version", "-l", "--license"} {
		if code, out, _ := exec1(a); code != 0 || out == "" {
			t.Errorf("%s: code=%d", a, code)
		}
	}
}
