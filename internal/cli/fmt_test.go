package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func wilFmt(t *testing.T, dir string, args ...string) (int, string, string) {
	t.Helper()
	t.Chdir(dir)
	var stdout, stderr bytes.Buffer
	code := Run("wil", append([]string{"fmt"}, args...), strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestFmtVerb(t *testing.T) {
	const messy = "(define   (f x)\n  (g x))\n\n\n\n(define (h) 1) ; one\n"
	const tidy = "(define (f x) (g x))\n\n(define (h) 1) ; one\n"
	dir := project(t, map[string]string{
		"Messy.wil":      messy,
		"Tidy.wil":       tidy,
		"Broken.wil":     "(define (f x)\n",
		"sub/Deep.wil":   messy,
		"Messy_test.wil": messy,
	})
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	// -list names what differs and writes nothing
	code, out, _ := wilFmt(t, dir, "-list")
	if code != exitData || out != "Messy.wil\nMessy_test.wil\n" || read("Messy.wil") != messy {
		t.Fatalf("list: %d %q", code, out)
	}
	// --list is the same
	if _, out, _ := wilFmt(t, dir, "--list", "Messy.wil"); out != "Messy.wil\n" {
		t.Fatalf("--list: %q", out)
	}
	// -d shows the difference, writes nothing
	code, out, _ = wilFmt(t, dir, "-d", "Messy.wil")
	want := "--- Messy.wil\n+++ Messy.wil\n@@ -1,6 +1,3 @@\n-(define   (f x)\n-  (g x))\n-\n-\n+(define (f x) (g x))\n \n (define (h) 1) ; one\n"
	if code != 0 || out != want || read("Messy.wil") != messy {
		t.Fatalf("diff: %d\n%s", code, out)
	}
	// by default it rewrites and names; a broken file is 65 and left alone
	code, out, errs := wilFmt(t, dir, "Messy.wil", "Tidy.wil", "Broken.wil")
	if code != exitData || out != "Messy.wil\n" || !strings.Contains(errs, "Broken.wil:") ||
		read("Messy.wil") != tidy || read("Broken.wil") != "(define (f x)\n" {
		t.Fatalf("write: %d %q %q", code, out, errs)
	}
	// nothing more to do: no output, exit 0
	if code, out, _ := wilFmt(t, dir, "Messy.wil"); code != 0 || out != "" {
		t.Fatalf("again: %d %q", code, out)
	}
	// ./... goes below; a _test.wil file is formatted as any other
	code, out, _ = wilFmt(t, dir, "./...", "Messy_test.wil")
	if out != "Messy_test.wil\nsub/Deep.wil\n" {
		t.Fatalf("tree: %d %q", code, out)
	}
	if read("sub/Deep.wil") != tidy || read("Messy_test.wil") != tidy {
		t.Fatal("tree not rewritten")
	}
	if code, _, _ := wilFmt(t, dir, "Missing.wil"); code != exitNoInput {
		t.Fatalf("missing: %d", code)
	}
	if code, _, _ := wilFmt(t, dir, "-nonsense"); code != exitUsage {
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
