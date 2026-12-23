package wil_test

import (
	"os"
	"testing"
	"time"

	"github.com/rsdoiel/wil/internal/wat"
)

// TestCompilerSelf compiles the compiler (passes 1 to 3, by way of WAT), runs
// the module on the compiler's source and compares what it gives with what the
// seed gives. It is slow: see "make self".
func TestCompilerSelf(t *testing.T) {
	if os.Getenv("WIL_SELF") == "" {
		t.Skip("set WIL_SELF=1 to compile the compiler with itself")
	}
	seed := seedModule(t)
	runtime := runtimeModule(t)
	compiler := expandCompiler(t, seed)
	src := compilerSource(t)
	start := time.Now()
	// the compiler, as a program that compiles what follows it
	program := src + generateDriver
	text, lists := compileToWat(t, seed, compiler, program)
	t.Logf("compile the compiler on the seed: %v, %d bytes of WAT", time.Since(start), len(text))
	module, err := wat.Assemble(text, "--enable-tail-call")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("module %d bytes", len(module))
	start = time.Now()
	checkEncoded(t, seed, compiler, program, module)
	t.Logf("encode the compiler on the seed: %v", time.Since(start))
	start = time.Now()
	got, _ := runOn(t, runtime, module, src)
	t.Logf("the compiled compiler on the compiler: %v, trapped %v, %d bytes written", time.Since(start), got.trapped, len(got.stdout))
	if got.trapped {
		t.Fatal(got.stderr[max(0, len(got.stderr)-300):])
	}
	want, _, err := runSeed(t, seed, compiler+generateDriver+src)
	if err != nil {
		t.Fatal(err)
	}
	if got.stdout != want {
		i := 0
		for i < len(want) && i < len(got.stdout) && want[i] == got.stdout[i] {
			i++
		}
		t.Fatalf("differ at %d: compiled %q seed %q", i, got.stdout[max(0, i-100):min(len(got.stdout), i+100)], want[max(0, i-100):min(len(want), i+100)])
	}
	t.Logf("same output; the module keeps %d quoted lists", lists)
}
