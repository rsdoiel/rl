package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// runBare writes src as a bare program and runs it with wil FILE.wil.
func runBare(t *testing.T, src string) (int, string, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "p.wil")
	if err := os.WriteFile(file, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return runWIL("", file)
}

// The built-in macros and procedures behave as in Scheme, in bare programs.
func TestBuiltinsInBarePrograms(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"and", `(write (list (and) (and 1 2) (and 1 #f 3) (and #f (car 1))))`, `(#t 2 #f #f)`},
		{"or", `(write (list (or) (or #f 2) (or #f #f) (or 1 (car 1))))`, `(#f 2 #f 1)`},
		{"or evaluates each value once",
			`(define n 0) (define (tick) (set! n (+ n 1)) n) (or (tick) 99) (write n)`, `1`},
		{"cond", `(write (list (cond (#f 1) (else 2)) (cond ((+ 1 2)) (else 0)) (cond (#f 1) (#t 2 3))))`, `(2 3 3)`},
		{"cond with no clause taken", `(write (cond (#f 1)))`, `#<unspecified>`},
		{"let*", `(write (let* ((a 1) (b (+ a 1)) (c (* b 10))) (list a b c)))`, `(1 2 20)`},
		{"map", `(write (list (map (lambda (x) (* x x)) (list 1 2 3)) (map car (quote ()))))`, `((1 4 9) ())`},
		{"map over two lists stops at the shorter", `(write (map + (list 1 2 3) (list 10 20)))`, `(11 22)`},
		{"map is a value", `(write (apply map (list car (list (list 1) (list 2)))))`, `(1 2)`},
		{"for-each", `(for-each write (list 1 2)) (for-each (lambda (a b) (write (+ a b))) (list 1 2) (list 10 20))`, `121122`},
		{"filter and reverse", `(write (list (filter (lambda (x) (> x 1)) (list 1 2 3 1)) (reverse (list 1 2 3)) (reverse (quote ()))))`, `((2 3) (3 2 1) ())`},
		{"<= and >=", `(write (list (<= 1 1) (<= 2 1) (>= 1 1) (>= 1 2)))`, `(#t #f #t #f)`},
		{"equal?", `(write (list (equal? "ab" "ab") (equal? "ab" "ac") (equal? "ab" "abc") (equal? (list 1 "x" (list 2)) (list 1 "x" (list 2))) (equal? 1 "1") (equal? (quote a) (quote a))))`, `(#t #f #f #t #f #t)`},
		{"member", `(write (list (member "b" (list "a" "b" "c")) (member "z" (list "a"))))`, `(("b" "c") #f)`},
		{"assoc", `(write (list (assoc "k" (list (cons "j" 1) (cons "k" 2))) (assoc 3 (quote ()))))`, `(("k" . 2) #f)`},
		{"a local shadows a built-in", `(define (f or map) (or map)) (write (f (lambda (x) (+ x 1)) 1))`, `2`},
		{"long lists loop in constant stack",
			`(define (upto n done) (if (= n 0) done (upto (- n 1) (cons n done))))
			 (define xs (upto 200000 (quote ())))
			 (write (list (length (map (lambda (x) x) xs)) (length (filter (lambda (x) (> x 100000)) xs)) (car (reverse xs)) (car (member 199999 xs)) (equal? xs (map (lambda (x) x) xs))))`,
			`(200000 100000 200000 199999 #t)`},
	}
	for _, c := range cases {
		code, stdout, stderr := runBare(t, c.src)
		if code != 0 || stdout != c.want || stderr != "" {
			t.Errorf("%s: exit %d, stdout %q, stderr %q; want %q", c.name, code, stdout, stderr, c.want)
		}
	}
}

// A program may not define or set! a built-in's name.
func TestBuiltinNamesAreReserved(t *testing.T) {
	cases := []struct{ src, want string }{
		{`(define (cond x) x)`, "built in macro name: (define (cond x) x)"},
		{`(define-macro (or a b) a)`, "built in macro name: (define-macro (or a b) a)"},
		{`(define (map f l) l)`, "built in procedure name: (define (map f l) l)"},
		{`(set! equal? 1)`, "built in procedure name: (set! equal? 1)"},
	}
	for _, c := range cases {
		code, _, stderr := runBare(t, c.src)
		if code != exitData || !strings.Contains(stderr, c.want) {
			t.Errorf("%s: exit %d, stderr %q; want %q", c.src, code, stderr, c.want)
		}
	}
}

// Two modules that both use map each carry their own, and they never meet.
func TestBuiltinsInModules(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("Twice.wil", `(module Twice
  (export twice)
  (define (twice xs) (map (lambda (x) (* 2 x)) xs)))
`)
	write("Main.wil", `(module Main
  (import Twice)
  (define (label n) (cond ((< n 3) "small") ((>= n 6) "big") (else "middle")))
  (define (main)
    (for-each (lambda (n) (write-string (label n)) (write-string " "))
              (map (lambda (x) (+ x 1)) (Twice.twice (list 0 1 2 3))))))
`)
	write("wil.imports", `(imports (Twice "."))`+"\n")
	for _, step := range [][]string{
		{"compile", filepath.Join(dir, "Twice.wil")},
		{"compile", filepath.Join(dir, "Main.wil")},
	} {
		if code, _, stderr := runWIL("", step...); code != 0 {
			t.Fatalf("%v: exit %d, %s", step, code, stderr)
		}
	}
	code, stdout, stderr := runWIL("", "run", filepath.Join(dir, "Main"))
	if code != 0 || stdout != "small middle middle big " || stderr != "" {
		t.Errorf("run: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	symb, err := os.ReadFile(filepath.Join(dir, "Twice.symb"))
	if err != nil || strings.Contains(string(symb), "map") {
		t.Errorf("Twice.symb should not name map: %s (%v)", symb, err)
	}
}
