package rl_test

import (
	"bytes"
	"context"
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

// runSeed runs program on the seed and returns standard error, the heap bytes
// used and the error of the run.
func runSeed(t *testing.T, seed []byte, program string) (string, uint64, error) {
	t.Helper()
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx,
		wazero.NewRuntimeConfig().WithCoreFeatures(api.CoreFeaturesV2))
	defer rt.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, rt)
	var stderr bytes.Buffer
	mod, err := rt.InstantiateWithConfig(ctx, seed, wazero.NewModuleConfig().
		WithStartFunctions().WithStdin(strings.NewReader(program)).WithStderr(&stderr))
	if err != nil {
		t.Fatal(err)
	}
	_, runErr := mod.ExportedFunction("_start").Call(ctx)
	heap, err := mod.ExportedFunction("heap_used").Call(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return stderr.String(), heap[0], runErr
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

func TestCompilerAnalyze(t *testing.T) {
	runPassCases(t, "compiler/tests/200-analyze.cases",
		"(write (c:analyze-program (c:expand-program (c:read-all))))")
}

// runPassCases runs driver, which reads and writes what the case file
// describes, on the whole compiler.
func runPassCases(t *testing.T, path, driver string) {
	seed := seedModule(t)
	src := compilerSource(t)
	for _, c := range readPassCases(t, path) {
		t.Run(c.name, func(t *testing.T) {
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
	for _, stage := range []struct{ name, driver string }{
		{"read", "(define c:result (c:read-all))"},
		{"expand", "(define c:result (c:expand-program (c:read-all)))"},
		{"analyze", "(define c:result (c:analyze-program (c:expand-program (c:read-all))))"},
	} {
		start := time.Now()
		got, heap, err := runSeed(t, seed, src+stage.driver+"\n"+src)
		if err != nil {
			t.Fatalf("%s: %v (stderr %q)", stage.name, err, got)
		}
		t.Logf("%-8s %8d heap bytes  %v", stage.name, heap, time.Since(start))
	}
	t.Logf("source   %8d bytes", len(src))
}
