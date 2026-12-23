package harness

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/wat"
)

// A tiny module: arithmetic, a trap, state across calls, and a text function
// that copies its input to the output buffer upper-cased... no: reversed.
const testModule = `(module
  (memory (export "memory") 2)
  (global $n (mut i32) (i32.const 0))
  (func (export "add") (param i32 i32) (result i32) local.get 0 local.get 1 i32.add)
  (func (export "two") (result i32 i32) i32.const 7 i32.const 9)
  (func (export "nop"))
  (func (export "boom") (result i32) unreachable)
  (func (export "bump") (result i32) global.get $n i32.const 1 i32.add global.set $n global.get $n)
  (func (export "fix") (param i32) (result i32) local.get 0 i32.const 1 i32.shl i32.const 1 i32.or)
  ;; text function: reverse len bytes from 0x100 into 0x4100, return len
  (func (export "rev") (param $len i32) (result i32) (local $i i32)
    (block $done (loop $l
      local.get $i local.get $len i32.ge_u br_if $done
      (i32.store8 (i32.add (i32.const 0x4100) (local.get $i))
        (i32.load8_u (i32.add (i32.const 0x100) (i32.sub (i32.sub (local.get $len) (i32.const 1)) (local.get $i)))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      br $l))
    local.get $len))`

func module(t *testing.T) []byte {
	t.Helper()
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	b, err := wat.Assemble(testModule)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func run(t *testing.T, cases string) Result {
	t.Helper()
	res, err := Run(context.Background(), module(t), strings.NewReader(cases), DefaultOptions())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func TestPassingCasesAreCounted(t *testing.T) {
	r := run(t, "== add\ncall add 2 3 => 5\ncall add -1 1 => 0\n== multi\ncall two => 7 9\n")
	if r.Passed != 3 || len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestWrongResultIsAFailureNamingCaseAndLine(t *testing.T) {
	r := run(t, "== add\ncall add 2 3 => 6\n")
	if len(r.Failures) != 1 {
		t.Fatalf("%+v", r)
	}
	f := r.Failures[0]
	if f.Case != "add" || f.Line != 2 || !strings.Contains(f.Message, "want 6") || !strings.Contains(f.Message, "got 5") {
		t.Fatalf("%+v", f)
	}
}

func TestTrapExpectedAndTrapUnexpected(t *testing.T) {
	if r := run(t, "== t\ncall boom => trap\n"); len(r.Failures) != 0 {
		t.Fatalf("expected trap should pass: %+v", r)
	}
	if r := run(t, "== t\ncall boom => 1\n"); len(r.Failures) != 1 {
		t.Fatalf("unexpected trap should fail: %+v", r)
	}
	if r := run(t, "== t\ncall add 1 1 => trap\n"); len(r.Failures) != 1 {
		t.Fatalf("missing trap should fail: %+v", r)
	}
}

func TestEachCaseGetsAFreshInstanceAndCallsShareStateWithinOne(t *testing.T) {
	r := run(t, "== a\ncall bump => 1\ncall bump => 2\n== b\ncall bump => 1\n")
	if len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestVariablesBindOnFirstUseAndCompareAfter(t *testing.T) {
	r := run(t, "== v\ncall add 1 2 => $x\ncall add 2 1 => $x\ncall add 5 5 => $x\n")
	if len(r.Failures) != 1 || r.Failures[0].Line != 4 {
		t.Fatalf("%+v", r)
	}
	r = run(t, "== v\ncall add 20 22 => $x\ncall add $x 0 => 42\ncall two => _ 9\n")
	if len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestNamedValues(t *testing.T) {
	r := run(t, "== n\ncall fix 5 => fix(5)\ncall add nil 0 => nil\ncall add false 0 => false\ncall add true 0 => true\ncall add 0x10 0 => 16\n")
	if len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestTextDirectiveRoundTripsThroughMemory(t *testing.T) {
	r := run(t, "== rev\ntext rev \"abc\" => \"cba\"\n== esc\ntext rev \"a\\nb\" => \"b\\na\"\n")
	if len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
	r = run(t, "== rev\ntext rev \"abc\" => \"abc\"\n")
	if len(r.Failures) != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestMissingExportIsAFailureNotAnError(t *testing.T) {
	r := run(t, "== m\ncall nosuch 1 => 1\n")
	if len(r.Failures) != 1 || !strings.Contains(r.Failures[0].Message, "no export") {
		t.Fatalf("%+v", r)
	}
}

func TestMalformedCasesAreADataError(t *testing.T) {
	for _, bad := range []string{
		"call add 1 2 => 3\n",          // before any == header
		"== x\ncall add 1 2\n",         // no =>
		"== x\nfrobnicate\n",           // unknown directive
		"== x\ncall add zz => 1\n",     // bad value
		"== x\ntext rev abc => \"\"\n", // unquoted text
	} {
		_, err := Run(context.Background(), module(t), strings.NewReader(bad), DefaultOptions())
		if !errors.Is(err, ErrCases) {
			t.Errorf("%q: want ErrCases, got %v", bad, err)
		}
	}
}

func TestCommentsAndBlankLinesAreIgnored(t *testing.T) {
	r := run(t, "# top\n\n== a   # trailing\n# inside\ncall add 1 1 => 2\n")
	if r.Passed != 1 || len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestVoidCallsExpectNoResults(t *testing.T) {
	if r := run(t, "== v\ncall nop =>\n"); r.Passed != 1 || len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
	if r := run(t, "== v\ncall add 1 2 =>\n"); len(r.Failures) != 1 {
		t.Fatalf("a call that returns a value should fail a void expectation: %+v", r)
	}
}

func TestPutAndGetReachLinearMemory(t *testing.T) {
	r := run(t, "== m\nput 0x100 \"ab\"\ncall rev 2 => 2\nget 0x4100 2 => \"ba\"\n")
	if r.Passed != 3 || len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
	r = run(t, "== m\nput 0x100 \"ab\"\ncall rev 2 => 2\nget 0x4100 2 => \"ab\"\n")
	if len(r.Failures) != 1 || r.Failures[0].Line != 4 {
		t.Fatalf("%+v", r)
	}
	r = run(t, "== m\nput 0x7fffffff \"ab\"\n")
	if len(r.Failures) != 1 {
		t.Fatalf("a put past the end of memory should fail: %+v", r)
	}
}

func TestMalformedPutAndGet(t *testing.T) {
	for _, bad := range []string{
		"== x\nput 0x100 ab\n",
		"== x\nput 0x100\n",
		"== x\nget 0x100 3 => ab\n",
		"== x\nget 0x100 => \"ab\"\n",
	} {
		_, err := Run(context.Background(), module(t), strings.NewReader(bad), DefaultOptions())
		if !errors.Is(err, ErrCases) {
			t.Errorf("%q: want ErrCases, got %v", bad, err)
		}
	}
}
