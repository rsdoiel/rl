package rl

// The spike for DR-0058 step 1: can a module whose functions sit in the
// runtime's shared function table be closed, can its slots be given to another
// module, and what does a call through a freed slot do? A failing probe is a
// finding that changes the plan, not a bug.

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/internal/wat"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const spikeRuntime = `(module
  (type $t (func (result i32)))
  (table (export "table") 16 funcref)
  (func (export "callslot") (param i32) (result i32)
    local.get 0 call_indirect (type $t))
  (func (export "clear") (param i32)
    local.get 0 ref.null func table.set))`

// a module that imports the table and puts one function in slot 3 when it is
// instantiated; the function returns v
func spikeModule(v string) string {
	return `(module
  (import "rl" "table" (table 16 funcref))
  (func $f (result i32) i32.const ` + v + `)
  (elem (i32.const 3) $f))`
}

func TestWazeroClosedModuleSlotsCanBeReused(t *testing.T) {
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	asm := func(src string) []byte {
		b, err := wat.Assemble(src)
		if err != nil {
			t.Fatalf("assemble: %v", err)
		}
		return b
	}
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	rtm, err := rt.InstantiateWithConfig(ctx, asm(spikeRuntime), wazero.NewModuleConfig().WithName("rl"))
	if err != nil {
		t.Fatal(err)
	}
	callslot := func(i uint64) (uint64, error) {
		r, err := rtm.ExportedFunction("callslot").Call(ctx, i)
		if err != nil {
			return 0, err
		}
		return r[0], nil
	}
	inst := func(name, v string) api.Module {
		m, err := rt.InstantiateWithConfig(ctx, asm(spikeModule(v)), wazero.NewModuleConfig().WithName(name))
		if err != nil {
			t.Fatalf("instantiate %s: %v", name, err)
		}
		return m
	}

	a := inst("a", "11")
	if got, err := callslot(3); err != nil || got != 11 {
		t.Fatalf("module a: slot 3 gave %d, %v", got, err)
	}

	// 1. closing a module that has functions in the shared table is allowed
	if err := a.Close(ctx); err != nil {
		t.Fatalf("close a: %v", err)
	}

	// 2. what the closed module's slot does, if nobody clears it (reported)
	got, err := callslot(3)
	t.Logf("after Close, slot 3 not cleared: value %d, error %v", got, err)

	// 3. a null slot is a trap, not a crash
	if _, err := rtm.ExportedFunction("clear").Call(ctx, 3); err != nil {
		t.Fatalf("clear: %v", err)
	}
	_, err = callslot(3)
	if err == nil {
		t.Fatal("a call through a null slot did not trap")
	}
	t.Logf("null slot: %v", err)
	if !strings.Contains(err.Error(), "invalid table access") {
		t.Errorf("the trap is not wazero's invalid table access: %v", err)
	}

	// 4. a later module can take the slot, and the runtime goes on working
	b := inst("b", "22")
	if got, err := callslot(3); err != nil || got != 22 {
		t.Fatalf("module b: slot 3 gave %d, %v", got, err)
	}

	// 5. the name of a closed instance can be used again
	if err := b.Close(ctx); err != nil {
		t.Fatal(err)
	}
	inst("b", "33")
	if got, err := callslot(3); err != nil || got != 33 {
		t.Fatalf("module b again: slot 3 gave %d, %v", got, err)
	}
}

// What a function of a closed module does when it uses its own global. This
// only reports: the design never calls one, because a module is freed only
// when nothing reaches its procedures (DR-0058).
func TestWazeroClosedModuleGlobalAfterClose(t *testing.T) {
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	ctx := context.Background()
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	rtm, err := rt.InstantiateWithConfig(ctx, mustAsm(t, spikeRuntime), wazero.NewModuleConfig().WithName("rl"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := rt.InstantiateWithConfig(ctx, mustAsm(t, `(module
  (import "rl" "table" (table 16 funcref))
  (global $g (mut i32) (i32.const 7))
  (func $f (result i32) global.get $g)
  (elem (i32.const 3) $f))`), wazero.NewModuleConfig().WithName("g"))
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Close(ctx); err != nil {
		t.Fatal(err)
	}
	r, err := rtm.ExportedFunction("callslot").Call(ctx, 3)
	t.Logf("a closed module's function reading its global: %v, %v", r, err)
}

func mustAsm(t *testing.T, src string) []byte {
	t.Helper()
	b, err := wat.Assemble(src)
	if err != nil {
		t.Fatalf("assemble: %v", err)
	}
	return b
}
