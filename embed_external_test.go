package wil_test

import (
	"os/exec"
	"testing"
)

// TestEmbedFromAnotherModule builds and runs testdata/embedder, a separate Go
// module that imports wil through a replace, so the public API is what an
// embedder sees and nothing internal is reachable.
func TestEmbedFromAnotherModule(t *testing.T) {
	cmd := exec.Command("go", "run", ".")
	cmd.Dir = "testdata/embedder"
	cmd.Env = append(cmd.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go run: %v\n%s", err, out)
	}
	if want := "MY PAGE\nEVENT: KEY\n"; string(out) != want {
		t.Errorf("output %q, want %q", out, want)
	}
}
