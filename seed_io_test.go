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
	bin, err := wat.Assemble(src.String())
	if err != nil {
		t.Fatal(err)
	}
	return bin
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
stderr => "firstlast"
`
	res, err := harness.Run(context.Background(), seedModule(t), strings.NewReader(cases), harness.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Failures) != 0 {
		t.Fatalf("%+v", res.Failures)
	}
}
