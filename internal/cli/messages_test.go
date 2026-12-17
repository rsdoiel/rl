package cli

import (
	"strings"
	"testing"
)

// What rl says when the compiler refuses a source.
func TestCompileMessages(t *testing.T) {
	for _, c := range []struct{ source, want string }{
		{"(write (quote a)", "the ( on line 1 is never closed"},
		{"(define (f)\n  1\n\n(f)", "the ( on line 1 is never closed"},
		{"; a ) here\n(write 1))", "the ) on line 2 closes nothing"},
		{"(write 1)\n)", "the ) on line 2 closes nothing"},
		{"(write (quote (. a)))", "bad input text"},
		{"(write 5000000000000000000)", "number out of range"},
		{"(if)", "bad form: (if)"},
		{"(define (f) (define y 1) y)", "define below top level: "},
		{"(define-macro (m) (car 5)) (m)", "not a pair: 5"},
		{"(define-macro (m) (nope)) (m)", "unbound symbol: nope"},
	} {
		code, _, stderr := run(t, c.source, "")
		if code != 65 || !strings.Contains(stderr, ".rl: "+c.want) || strings.Contains(stderr, "rl error") {
			t.Errorf("%q: code %d, stderr %q, want %q", c.source, code, stderr, c.want)
		}
	}
}
