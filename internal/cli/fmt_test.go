package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func rlFmt(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := Run("rl", append([]string{"fmt"}, args...), strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestFmtVerb(t *testing.T) {
	const messy = "(define   (f x)\n  (g x))\n\n\n\n(define (h) 1) ; one\n"
	const tidy = "(define (f x) (g x))\n\n(define (h) 1) ; one\n"
	dir := project(t, map[string]string{
		"Messy.rl":      messy,
		"Tidy.rl":       tidy,
		"Broken.rl":     "(define (f x)\n",
		"sub/Deep.rl":   messy,
		"Messy_test.rl": messy,
	})
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// -list names what differs and writes nothing
	code, out, _ := rlFmt(t, dir, "-list")
	if code != exitData || out != "Messy.rl\nMessy_test.rl\n" || read("Messy.rl") != messy {
		t.Fatalf("list: %d %q", code, out)
	}
	// --list is the same
	if _, out, _ := rlFmt(t, dir, "--list", "Messy.rl"); out != "Messy.rl\n" {
		t.Fatalf("--list: %q", out)
	}
	// -d shows the difference, writes nothing
	code, out, _ = rlFmt(t, dir, "-d", "Messy.rl")
	want := "--- Messy.rl\n+++ Messy.rl\n@@ -1,6 +1,3 @@\n-(define   (f x)\n-  (g x))\n-\n-\n+(define (f x) (g x))\n \n (define (h) 1) ; one\n"
	if code != 0 || out != want || read("Messy.rl") != messy {
		t.Fatalf("diff: %d\n%s", code, out)
	}
	// by default it rewrites and names; a broken file is 65 and left alone
	code, out, errs := rlFmt(t, dir, "Messy.rl", "Tidy.rl", "Broken.rl")
	if code != exitData || out != "Messy.rl\n" || !strings.Contains(errs, "Broken.rl:") ||
		read("Messy.rl") != tidy || read("Broken.rl") != "(define (f x)\n" {
		t.Fatalf("write: %d %q %q", code, out, errs)
	}
	// nothing more to do: no output, exit 0
	if code, out, _ := rlFmt(t, dir, "Messy.rl"); code != 0 || out != "" {
		t.Fatalf("again: %d %q", code, out)
	}
	// ./... goes below; a _test.rl file is formatted as any other
	code, out, _ = rlFmt(t, dir, "./...", "Messy_test.rl")
	if out != "Messy_test.rl\nsub/Deep.rl\n" {
		t.Fatalf("tree: %d %q", code, out)
	}
	if read("sub/Deep.rl") != tidy || read("Messy_test.rl") != tidy {
		t.Fatal("tree not rewritten")
	}
	if code, _, _ := rlFmt(t, dir, "Missing.rl"); code != exitNoInput {
		t.Fatalf("missing: %d", code)
	}
	if code, _, _ := rlFmt(t, dir, "-nonsense"); code != exitUsage {
		t.Fatalf("usage: %d", code)
	}
}

func TestUnifiedDiffAgainstDiffU(t *testing.T) {
	a := strings.Repeat("keep\n", 10) + "old one\nold two\n" + strings.Repeat("keep\n", 12) + "tail old\n" + strings.Repeat("keep\n", 4)
	b := strings.Repeat("keep\n", 10) + "new one\n" + strings.Repeat("keep\n", 12) + "tail new\nextra\n" + strings.Repeat("keep\n", 4)
	got := unifiedDiff("f", a, b)
	want := "--- f\n+++ f\n@@ -8,8 +8,7 @@\n keep\n keep\n keep\n-old one\n-old two\n+new one\n keep\n keep\n keep\n@@ -22,7 +21,8 @@\n keep\n keep\n keep\n-tail old\n+tail new\n+extra\n keep\n keep\n keep\n"
	if got != want {
		t.Fatalf("got\n%s\nwant\n%s", got, want)
	}
}
