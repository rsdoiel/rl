package rl_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// mainFile holds nothing but the call that starts the compiler (DR-0022), so
// the tests load every file but this one.
const mainFile = "900-main.rl"

// compilerSource is the compiler's files joined in the order of their names.
func compilerSource(t *testing.T) string {
	t.Helper()
	files, err := filepath.Glob("compiler/*.rl")
	if err != nil || len(files) == 0 {
		t.Fatalf("no compiler source: %v", err)
	}
	var src strings.Builder
	for _, f := range files {
		if filepath.Base(f) == mainFile {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
		src.WriteString("\n")
	}
	return src.String()
}

// expandCompiler gives the compiler's source with its macro uses expanded, as
// tools/build-compiler does (DR-0028). It is what compiles.
func expandCompiler(t *testing.T, seed []byte) string {
	t.Helper()
	if expandedCompiler == "" {
		expandedCompiler = buildExpanded(t, seed)
	}
	return expandedCompiler
}

// expandedCompiler keeps what buildExpanded gave, which takes several seconds.
var expandedCompiler string

// buildExpanded runs the compiler's pass 1 over its own source.
func buildExpanded(t *testing.T, seed []byte) string {
	t.Helper()
	src := compilerSource(t)
	driver, err := os.ReadFile("tools/expand-driver.rl")
	if err != nil {
		t.Fatal(err)
	}
	// The expansion depends on the seed, the driver and the source and on nothing
	// else, so a copy kept under their hash is the text a run would give. A
	// changed file changes the hash; an old copy is never read.
	sum := sha256.New()
	for _, part := range [][]byte{seed, driver, []byte(src)} {
		fmt.Fprintf(sum, "%d:", len(part))
		sum.Write(part)
	}
	cache := filepath.Join("build", fmt.Sprintf("expanded-%x.rl", sum.Sum(nil)[:8]))
	if b, err := os.ReadFile(cache); err == nil {
		return string(b)
	}
	got, _, err := runSeed(t, seed, src+string(driver)+src)
	if err != nil {
		t.Fatalf("%v (stderr ends %q)", err, got[max(0, len(got)-200):])
	}
	got += "\n"
	saveExpandedCache(cache, got)
	return got
}

// saveExpandedCache writes the cache for the next run and removes the copies of
// older sources. It gives up silently: a cache that cannot be written only costs
// the time it saves. The rename keeps a test run beside this one from reading half
// a file.
func saveExpandedCache(cache, text string) {
	tmp, err := os.CreateTemp(filepath.Dir(cache), "expanded-*.tmp")
	if err != nil {
		return
	}
	_, werr := tmp.WriteString(text)
	if cerr := tmp.Close(); werr != nil || cerr != nil || os.Rename(tmp.Name(), cache) != nil {
		os.Remove(tmp.Name())
		return
	}
	old, _ := filepath.Glob(filepath.Join(filepath.Dir(cache), "expanded-*.rl"))
	for _, f := range old {
		if f != cache {
			os.Remove(f)
		}
	}
}

// The expanded compiler expands the compiler's source to the same text as the
// compiler as written.
func TestCompilerExpandedAgrees(t *testing.T) {
	seed := seedModule(t)
	expanded := expandCompiler(t, seed)
	driver, err := os.ReadFile("tools/expand-driver.rl")
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := runSeed(t, seed, expanded+string(driver)+compilerSource(t))
	if err != nil {
		t.Fatal(err)
	}
	if got+"\n" != expanded {
		t.Errorf("%d bytes, want %d", len(got)+1, len(expanded))
	}
}

// runSeed runs program on the seed and returns what it wrote to standard output
// followed by standard error, the heap bytes used and the error of the run.
func runSeed(t *testing.T, seed []byte, program string) (string, uint64, error) {
	t.Helper()
	stdout, stderr, heap, err := runSeedBytes(t, seed, program)
	return string(stdout) + stderr, heap, err
}

// runSeedBytes is runSeed, giving standard output too.
func runSeedBytes(t *testing.T, seed []byte, program string) ([]byte, string, uint64, error) {
	t.Helper()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx,
		wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2))
	defer rt.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	var stdout, stderr bytes.Buffer
	mod, err := rt.InstantiateWithConfig(ctx, seed, wazero.NewModuleConfig().
		WithStartFunctions().WithStdin(strings.NewReader(program)).WithStdout(&stdout).WithStderr(&stderr))
	if err != nil {
		t.Fatal(err)
	}
	_, runErr := mod.ExportedFunction("_start").Call(ctx)
	heap, err := mod.ExportedFunction("heap_used").Call(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return stdout.Bytes(), stderr.String(), heap[0], runErr
}

type passCase struct{ name, source, want string }

// readPassCases reads "== name", source lines, "--" and one line of expected
// output. Lines before the first case are comments.
func readPassCases(t *testing.T, path string) []passCase {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []passCase
	for i, block := range strings.Split(string(b), "\n== ") {
		if i == 0 {
			continue
		}
		name, rest, _ := strings.Cut(block, "\n")
		source, want, found := strings.Cut("\n"+rest, "\n--\n")
		if !found {
			t.Fatalf("%s: case %q has no -- line", path, name)
		}
		cases = append(cases, passCase{name, source, strings.TrimRight(want, "\n")})
	}
	if len(cases) == 0 {
		t.Fatalf("%s: no cases", path)
	}
	return cases
}

func TestCompilerExpand(t *testing.T) {
	runPassCases(t, "compiler/tests/100-expand.cases",
		"(write (c:expand-program (c:read-all)))")
}

func TestCompilerExpandModule(t *testing.T) {
	runPassCases(t, "compiler/tests/100-expand-module.cases",
		"(write (c:expand-module (c:read-all)))")
}

func TestCompilerAnalyze(t *testing.T) {
	runPassCases(t, "compiler/tests/200-analyze.cases",
		"(write (c:analyze-program (c:expand-program (c:read-all))))")
}

func TestCompilerAnalyzeModule(t *testing.T) {
	runPassCases(t, "compiler/tests/200-analyze-module.cases",
		"(write (c:analyze-module (c:read-all)))")
}

func TestCompilerSymbolForm(t *testing.T) {
	runPassCases(t, "compiler/tests/200-symbol-form.cases",
		"(write (c:symbol-form (c:analyze-module (c:read-all))))")
}

func TestCompilerGenerate(t *testing.T) {
	runPassCases(t, "compiler/tests/300-generate.cases",
		"(write (c:generate (c:analyze-program (c:expand-program (c:read-all)))))")
}

// encodeDriver is the compiler's entry, which compiles what follows it and
// writes the module.
func encodeDriver(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("compiler/" + mainFile)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// checkEncoded compiles source with all four passes and compares the module
// byte for byte with want, which wat2wasm made from pass 3's result.
func checkEncoded(t *testing.T, seed []byte, compiler, source string, want []byte) {
	t.Helper()
	got, stderr, _, err := runSeedBytes(t, seed, compiler+encodeDriver(t)+"build\n"+source+"\n")
	if err != nil {
		t.Fatalf("encoding: %v (stderr ends %q)", err, stderr[max(0, len(stderr)-300):])
	}
	if i := firstDifference(got, want); i >= 0 {
		t.Errorf("module differs at byte %d of %d (want %d): got % x, want % x", i, len(got), len(want),
			got[max(0, i-8):min(len(got), i+8)], want[max(0, i-8):min(len(want), i+8)])
	}
}

// firstDifference is the first index at which a and b differ, or -1.
func firstDifference(a, b []byte) int {
	if bytes.Equal(a, b) {
		return -1
	}
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

func TestCompilerEncode(t *testing.T) {
	runPassCases(t, "compiler/tests/400-encode.cases",
		encodeCaseDriver)
}

// encodeCaseDriver applies the function a case names, to each thing after it.
const encodeCaseDriver = `
(define (c:run-case forms)
  (c:map-case (car forms) (cdr forms)))
(define (c:map-case f args)
  (if (null? args)
      (quote ())
      (cons (f (car args)) (c:map-case f (cdr args)))))
(define (c:map-eval forms)
  (cons (eval (car forms)) (cdr forms)))
(write (c:run-case (c:map-eval (c:read-all))))`

// runPassCases runs driver, which reads and writes what the case file
// describes, on the whole compiler with its macro uses expanded.
func runPassCases(t *testing.T, path, driver string) {
	seed := seedModule(t)
	src := expandCompiler(t, seed)
	for _, c := range readPassCases(t, path) {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, _, err := runSeed(t, seed,
				src+driver+"\n"+c.source+"\n")
			rejected := strings.Contains(c.want, "rl error ")
			if (err != nil) != rejected {
				t.Fatalf("err %v, stderr %q, want %q", err, got, c.want)
			}
			if strings.TrimRight(got, "\n") != c.want {
				t.Errorf("stderr %q, want %q", got, c.want)
			}
		})
	}
}

// TestCompilerCost reports what each pass costs on the seed over the compiler's
// own source (DR-0026). It is a measurement, not a check: see "make measure".
func TestCompilerCost(t *testing.T) {
	if os.Getenv("RL_MEASURE") == "" {
		t.Skip("set RL_MEASURE=1 to measure")
	}
	seed := seedModule(t)
	src := compilerSource(t)
	start := time.Now()
	expanded := buildExpanded(t, seed)
	t.Logf("%-8s %22v", "build", time.Since(start))
	for _, stage := range []struct{ name, driver string }{
		{"read", "(define c:result (c:read-all))"},
		{"expand", "(define c:result (c:expand-program (c:read-all)))"},
		{"analyze", "(define c:result (c:analyze-program (c:expand-program (c:read-all))))"},
		{"generate", "(define c:result (c:generate (c:analyze-program (c:expand-program (c:read-all)))))"},
		{"encode", "(define c:result (c:encode (c:generate (c:analyze-program (c:expand-program (c:read-all))))))"},
		{"emit", encodeDriver(t) + "\nbuild"},
	} {
		start := time.Now()
		got, heap, err := runSeed(t, seed, expanded+stage.driver+"\n"+src)
		if err != nil {
			t.Fatalf("%s: %v (stderr %q)", stage.name, err, got)
		}
		t.Logf("%-8s %8d heap bytes  %v", stage.name, heap, time.Since(start))
	}
	t.Logf("source   %8d bytes", len(src))
}
