package wat

import (
	"errors"
	"os"
	"regexp"
	"testing"
)

// TestIdiomSheet checks every example in seed/IDIOMS.md: a "wat" block must
// assemble as the body of a module and a "wat bad" block must be rejected.
func TestIdiomSheet(t *testing.T) {
	needWat2wasm(t)
	src, err := os.ReadFile("../../seed/IDIOMS.md")
	if err != nil {
		t.Fatal(err)
	}
	blocks := regexp.MustCompile("(?ms)^```wat( bad)?\n(.*?)^```$").FindAllStringSubmatch(string(src), -1)
	if len(blocks) == 0 {
		t.Fatal("no wat blocks found in IDIOMS.md")
	}
	for i, b := range blocks {
		_, err := Assemble("(module\n" + b[2] + ")")
		switch {
		case b[1] == "" && err != nil:
			t.Errorf("block %d should assemble: %v\n%s", i+1, err, b[2])
		case b[1] != "" && !errors.Is(err, ErrSyntax):
			t.Errorf("block %d should be rejected, got %v\n%s", i+1, err, b[2])
		}
	}
}
