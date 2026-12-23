package harness

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/wat"
)

// echoModule imports fd_read and fd_write and exports _start, which makes one
// read of up to 64 bytes from stdin and writes it to stdout and to stderr.
const echoModule = `(module
  (import "wasi_snapshot_preview1" "fd_read" (func $r (param i32 i32 i32 i32) (result i32)))
  (import "wasi_snapshot_preview1" "fd_write" (func $w (param i32 i32 i32 i32) (result i32)))
  (memory (export "memory") 1)
  (global $n (mut i32) (i32.const 0))
  (func (export "_start")
    (i32.store (i32.const 0) (i32.const 100))
    (i32.store (i32.const 4) (i32.const 64))
    (drop (call $r (i32.const 0) (i32.const 0) (i32.const 1) (i32.const 8)))
    (i32.store (i32.const 4) (i32.load (i32.const 8)))
    (drop (call $w (i32.const 1) (i32.const 0) (i32.const 1) (i32.const 12)))
    (drop (call $w (i32.const 2) (i32.const 0) (i32.const 1) (i32.const 12)))
    (global.set $n (i32.add (global.get $n) (i32.const 1))))
  (func (export "runs") (result i32) (global.get $n)))`

func runEcho(t *testing.T, cases string) Result {
	t.Helper()
	module(t) // skips without wat2wasm
	b, err := wat.Assemble(echoModule)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Run(context.Background(), b, strings.NewReader(cases), DefaultOptions())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

func TestStdinStdoutAndStderr(t *testing.T) {
	r := runEcho(t, `== echo
call runs => 0
stdin "a\x00b"
call _start =>
stdout => "a\x00b"
stderr => "a\x00b"
stdout => ""
`)
	if r.Passed != 6 || len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestEachStdinLineIsItsOwnRead(t *testing.T) {
	r := runEcho(t, "== two\nstdin \"ab\"\nstdin \"cd\"\ncall _start =>\nstdout => \"ab\"\ncall _start =>\nstdout => \"cd\"\ncall _start =>\nstdout => \"\"\n")
	if len(r.Failures) != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestWrongOutputIsAFailureAndCasesDoNotShareStreams(t *testing.T) {
	r := runEcho(t, "== a\nstdin \"x\"\ncall _start =>\nstdout => \"y\"\n== b\nstderr => \"\"\ncall _start =>\nstdout => \"\"\n")
	if len(r.Failures) != 1 || r.Failures[0].Case != "a" {
		t.Fatalf("%+v", r)
	}
}

func TestMalformedStreamDirectives(t *testing.T) {
	for _, src := range []string{"== a\nstdin x\n", "== a\nstdin\n", "== a\nstdout \"x\"\n", "== a\nstderr => x\n"} {
		_, err := Run(context.Background(), nil, strings.NewReader(src), DefaultOptions())
		if !errors.Is(err, ErrCases) {
			t.Errorf("%q: %v", src, err)
		}
	}
}
