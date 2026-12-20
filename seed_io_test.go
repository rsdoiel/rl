package rl_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rsdoiel/rl/harness"
	"github.com/rsdoiel/rl/internal/wat"
)

// seedModule assembles every unit, as tools/build-seed does.
func seedModule(t *testing.T) []byte {
	t.Helper()
	bin, err := wat.Assemble(seedSource(t))
	if err != nil {
		t.Fatal(err)
	}
	return bin
}

// seedSource is the text of the whole seed module; it skips without wat2wasm.
func seedSource(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("wat2wasm"); err != nil {
		t.Skip("wat2wasm not on PATH")
	}
	units, err := filepath.Glob("seed/units/*.wat")
	if err != nil || len(units) == 0 {
		t.Fatalf("no units: %v", err)
	}
	var src strings.Builder
	src.WriteString("(module\n")
	for _, u := range units {
		b, err := os.ReadFile(u)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(b)
		src.WriteString("\n")
	}
	src.WriteString(")")
	return src.String()
}

// Standard input larger than several 64 KiB reads arrives whole, in order.
func TestStartReadsLargeInput(t *testing.T) {
	pad := strings.Repeat(" ", 50000)
	cases := `== large
stdin "(write (read))` + pad + `"
stdin "` + pad + `"
stdin "` + pad + `first (write (read))"
stdin "` + pad + `last"
call _start =>
stdout => "firstlast"
`
	res, err := harness.Run(context.Background(), seedModule(t), strings.NewReader(cases), harness.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failures) != 0 {
		t.Fatalf("%+v", res.Failures)
	}
}

// Standard input that crosses the end of the first 8 MiB stretch of heap: the
// buffer cannot grow in place, because a map chunk comes between, so it moves
// to a larger block (DR-0057). Nothing is lost.
func TestStartReadsInputAcrossAStretch(t *testing.T) {
	pad := strings.Repeat(" ", 60000)
	var cases strings.Builder
	cases.WriteString("== across\nstdin \"(write 1)\"\n")
	for i := 0; i < 150; i++ { // about 9 MiB
		cases.WriteString("stdin \"" + pad + "\"\n")
	}
	cases.WriteString("stdin \"(write 2) (write (read))\"\nstdin \"tail\"\ncall _start =>\nstdout => \"12tail\"\n")
	res, err := harness.Run(context.Background(), seedModule(t), strings.NewReader(cases.String()), harness.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failures) != 0 {
		t.Fatalf("%+v", res.Failures)
	}
}
