package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// run writes source to a file, unless it is empty, and runs the command.
func run(t *testing.T, source, input string, args ...string) (int, string, string) {
	t.Helper()
	if source != "" {
		file := filepath.Join(t.TempDir(), "x.rl")
		if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, file)
	}
	var stdout, stderr bytes.Buffer
	code := Run("rl", args, strings.NewReader(input), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestRun(t *testing.T) {
	for _, c := range []struct {
		name, source, input string
		args                []string
		code                int
		stdout, stderr      string // stderr need only be contained
	}{
		{"a program", "(write (read)) (write-error 8)", "7", nil, 0, "7", "8"},
		{"compile error", "(if)", "", nil, 65, "", "bad form"},
		{"program trap", "(car 5)", "", nil, 1, "", "rl error 1: 5"},
		{"runaway recursion", "(define (f n) (+ 1 (f n))) (f 1)", "", nil, 1, "", "rl error 15"},
		{"no file named", "", "", nil, 2, "", "usage"},
		{"two files", "", "", []string{"a.rl", "b.rl"}, 2, "", "usage"},
		{"unknown option", "", "", []string{"-x"}, 2, "", "rl: "},
		{"missing file", "", "", []string{"no-such.rl"}, 66, "", "no-such.rl"},
		{"version", "", "", []string{"--version"}, 0, "rl ", ""},
		{"license", "", "", []string{"-l"}, 0, "Affero", ""},
		{"help", "", "", []string{"-h"}, 0, "EXIT STATUS", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := run(t, c.source, c.input, c.args...)
			if code != c.code || !strings.Contains(stdout, c.stdout) || !strings.Contains(stderr, c.stderr) {
				t.Errorf("code %d, stdout %q, stderr %.300q", code, stdout, stderr)
			}
		})
	}
}
