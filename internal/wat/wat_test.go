package wat

import (
	"bytes"
	"errors"
	"os/exec"
	"testing"
)

func needWat2wasm(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm (apt install wabt) not on PATH")
	}
}

func TestAssembleProducesWasmBinary(t *testing.T) {
	needWat2wasm(t)
	bin, err := Assemble(`(module (func (export "one") (result i32) i32.const 1))`)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(bin, []byte{0x00, 'a', 's', 'm'}) {
		t.Fatalf("not a wasm binary: % x", bin[:min(len(bin), 8)])
	}
}

func TestAssembleReportsSyntaxErrorWithLocation(t *testing.T) {
	needWat2wasm(t)
	_, err := Assemble(`(module (func (export "bad") (result i32) i32.nope))`)
	if err == nil {
		t.Fatal("expected an error for an unknown instruction")
	}
	if !errors.Is(err, ErrSyntax) {
		t.Fatalf("want ErrSyntax, got %v", err)
	}
}

func TestAssembleMissingToolIsReportedAsMissing(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := Assemble(`(module)`)
	if !errors.Is(err, ErrNoAssembler) {
		t.Fatalf("want ErrNoAssembler, got %v", err)
	}
}

func TestAssemblePassesFlagsToWat2wasm(t *testing.T) {
	needWat2wasm(t)
	src := `(module (func $f (result i32) i32.const 1 return) (func (export "g") (result i32) return_call $f))`
	if _, err := Assemble(src); err == nil {
		t.Fatal("return_call should be rejected without --enable-tail-call")
	}
	if _, err := Assemble(src, "--enable-tail-call"); err != nil {
		t.Fatalf("with the flag: %v", err)
	}
}
