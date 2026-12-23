package wil

// Probes of what wazero v1.12.0 will run, because the design leans on these.
// A failing probe is a finding, not a bug: see the spike report.

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/rsdoiel/wil/internal/wat"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

func instantiate(t *testing.T, src string) (api.Module, func()) {
	t.Helper()
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	bin, err := wat.Assemble(src)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	mod, err := rt.Instantiate(ctx, bin)
	if err != nil {
		rt.Close(ctx)
		t.Fatalf("instantiate: %v", err)
	}
	return mod, func() { rt.Close(ctx) }
}

func call(t *testing.T, m api.Module, name string, args ...uint64) []uint64 {
	t.Helper()
	r, err := m.ExportedFunction(name).Call(context.Background(), args...)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return r
}

func TestWazeroMultiValueReturn(t *testing.T) {
	m, done := instantiate(t, `(module (func (export "two") (result i32 i32) i32.const 7 i32.const 9))`)
	defer done()
	r := call(t, m, "two")
	if len(r) != 2 || r[0] != 7 || r[1] != 9 {
		t.Fatalf("got %v", r)
	}
}

func TestWazeroMemoryGrow(t *testing.T) {
	m, done := instantiate(t, `(module (memory (export "mem") 1)
	  (func (export "grow") (param i32) (result i32) local.get 0 memory.grow)
	  (func (export "size") (result i32) memory.size))`)
	defer done()
	if r := call(t, m, "grow", 3); int32(r[0]) != 1 {
		t.Fatalf("grow returned %d, want previous size 1", int32(r[0]))
	}
	if r := call(t, m, "size"); r[0] != 4 {
		t.Fatalf("size %d, want 4", r[0])
	}
}

func TestWazeroBulkMemoryCopy(t *testing.T) {
	m, done := instantiate(t, `(module (memory (export "mem") 1)
	  (data (i32.const 0) "abc")
	  (func (export "cp") (memory.copy (i32.const 16) (i32.const 0) (i32.const 3))))`)
	defer done()
	call(t, m, "cp")
	b, _ := m.Memory().Read(16, 3)
	if string(b) != "abc" {
		t.Fatalf("got %q", b)
	}
}

func TestWazeroCallIndirectThroughTable(t *testing.T) {
	m, done := instantiate(t, `(module
	  (type $t (func (param i32) (result i32)))
	  (table 2 funcref)
	  (elem (i32.const 0) $inc $dbl)
	  (func $inc (type $t) local.get 0 i32.const 1 i32.add)
	  (func $dbl (type $t) local.get 0 i32.const 2 i32.mul)
	  (func (export "go") (param i32 i32) (result i32) local.get 1 local.get 0 call_indirect (type $t)))`)
	defer done()
	if r := call(t, m, "go", 1, 10); r[0] != 20 {
		t.Fatalf("got %d", r[0])
	}
}

func tailCallSrc() string {
	return `(module (func $loop (export "loop") (param i32) (result i32)
	  local.get 0 i32.eqz
	  if (result i32) i32.const 42
	  else local.get 0 i32.const 1 i32.sub return_call $loop end))`
}

func TestWazeroTailCallIsOffByDefault(t *testing.T) {
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	bin, err := wat.Assemble(tailCallSrc(), "--enable-tail-call")
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	if _, err := rt.Instantiate(ctx, bin); err == nil || !strings.Contains(err.Error(), "tail-call") {
		t.Fatalf("want a tail-call feature error by default, got %v", err)
	}
}

func TestWazeroTailCallOptInRunsAMillionIterationsInConstantStack(t *testing.T) {
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	bin, err := wat.Assemble(tailCallSrc(), "--enable-tail-call")
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	ctx := context.Background()
	cfg := wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesTailCall)
	rt := wazero.NewRuntimeWithConfig(ctx, cfg)
	defer rt.Close(ctx)
	mod, err := rt.Instantiate(ctx, bin)
	if err != nil {
		t.Fatalf("instantiate with opt-in: %v", err)
	}
	if r := call(t, mod, "loop", 1000000); r[0] != 42 {
		t.Fatalf("got %d", r[0])
	}
}

func TestWazeroDeepRecursionIsATrapNotACrash(t *testing.T) {
	m, done := instantiate(t, `(module (func $r (export "r") (param i32) (result i32)
	  local.get 0 i32.const 1 i32.add call $r))`)
	defer done()
	_, err := m.ExportedFunction("r").Call(context.Background(), 0)
	if err == nil || !strings.Contains(err.Error(), "stack") {
		t.Fatalf("want a stack overflow error, got %v", err)
	}
}
