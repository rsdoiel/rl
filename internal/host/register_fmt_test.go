package host

import (
	"testing"
)

func TestFmtSprintf(t *testing.T) {
	s, _, _, _ := ioSession(t, "")
	for _, c := range []struct{ source, want string }{
		{`(Fmt.sprintf "plain")`, `"plain"`},
		{`(Fmt.sprintf "")`, `""`},
		{`(Fmt.sprintf "100%%")`, `"100%"`},
		{`(Fmt.sprintf "x=%d" 3)`, `"x=3"`},
		{`(Fmt.sprintf "%d %d" -4 5)`, `"-4 5"`},
		{`(Fmt.sprintf "%5d|" 42)`, `"   42|"`},
		{`(Fmt.sprintf "%-5d|" 42)`, `"42   |"`},
		{`(Fmt.sprintf "%05d" 42)`, `"00042"`},
		{`(Fmt.sprintf "%05d" -42)`, `"-0042"`},
		{`(Fmt.sprintf "%-05d|" 42)`, `"42   |"`},
		{`(Fmt.sprintf "%.4d" 42)`, `"0042"`},
		{`(Fmt.sprintf "%x" 255)`, `"ff"`},
		{`(Fmt.sprintf "%x" -255)`, `"-ff"`},
		{`(Fmt.sprintf "%04x" 255)`, `"00ff"`},
		{`(Fmt.sprintf "%s" "héllo")`, `"héllo"`},
		{`(Fmt.sprintf "%8s|" "héllo")`, `"   héllo|"`},
		{`(Fmt.sprintf "%-8s|" "héllo")`, `"héllo   |"`},
		{`(Fmt.sprintf "%.3s" "héllo")`, `"hél"`},
		{`(Fmt.sprintf "%.0s|" "abc")`, `"|"`},
		{`(Fmt.sprintf "%s" (string->bytevector "ab"))`, `"ab"`},
		{`(Fmt.sprintf "%q" "a\"b\n")`, `"\"a\\\"b\\n\""`},
		{`(Fmt.sprintf "%c" 233)`, `"é"`},
		{`(Fmt.sprintf "%3c|" 65)`, `"  A|"`},
		{`(Fmt.sprintf "%t %t" #t #f)`, `"true false"`},
		{`(Fmt.sprintf "%v" "a")`, `"\"a\""`},
		{`(Fmt.sprintf "%v" (list 1 "a" (quote b)))`, `"(1 \"a\" b)"`},
		{`(Fmt.sprintf "%6v|" 12)`, `"    12|"`},
		{`(Fmt.sprintf "%.2v" (quote abcd))`, `"ab"`},
		{`(Fmt.sprintf "%d%%" 50)`, `"50%"`},
		{`(Fmt.sprintf "%s=%d" "n" 1)`, `"n=1"`},
		{`(apply Fmt.sprintf (list "%d-%d" 1 2))`, `"1-2"`},
	} {
		evalIs(t, s, c.source, c.source, c.want)
	}
	for _, c := range []struct {
		source string
		want   int
	}{
		{`(Fmt.sprintf "%d" "a")`, 11},
		{`(Fmt.sprintf "%s" 5)`, 11},
		{`(Fmt.sprintf "%q" 5)`, 11},
		{`(Fmt.sprintf "%t" 1)`, 11},
		{`(Fmt.sprintf "%x" "a")`, 11},
		{`(Fmt.sprintf 5)`, 11},
		{`(Fmt.sprintf (string->bytevector "x"))`, 11},
		{`(Fmt.sprintf "%s" (list 1))`, 11},
		{`(Fmt.sprintf "%s" (bytevector->string (make-bytevector 1 65)))`, 0}, // not a trap, see below
		{`(Fmt.sprintf "%d")`, 12},
		{`(Fmt.sprintf "%d" 1 2)`, 12},
		{`(Fmt.sprintf "x" 1)`, 12},
		{`(Fmt.sprintf "%z" 1)`, 12},
		{`(Fmt.sprintf "100%")`, 12},
		{`(Fmt.sprintf "%c" -1)`, 12},
		{`(Fmt.sprintf "%c" 55296)`, 12},
		{`(Fmt.sprintf)`, 7},
	} {
		if c.want == 0 {
			continue
		}
		wantTrap(t, s, c.source, c.want)
	}
	evalIs(t, s, "after errors", `(Fmt.sprintf "%d" 1)`, `"1"`)
}

func TestFmtSprint(t *testing.T) {
	s, _, _, _ := ioSession(t, "")
	for _, c := range []struct{ source, want string }{
		{`(Fmt.sprint)`, `""`},
		{`(Fmt.sprint "a")`, `"a"`},
		{`(Fmt.sprint "x=" 3)`, `"x=3"`},
		{`(Fmt.sprint 1 2)`, `"1 2"`},
		{`(Fmt.sprint 1 "a" 2)`, `"1a2"`},
		{`(Fmt.sprint "a" "b")`, `"ab"`},
		{`(Fmt.sprint (list 1 "x") #t)`, `"(1 \"x\") #t"`},
		{`(Fmt.sprintln)`, `"\n"`},
		{`(Fmt.sprintln "a" "b" 3)`, `"a b 3\n"`},
	} {
		evalIs(t, s, c.source, c.source, c.want)
	}
}

// %v is what print shows, byte for byte (DR-0055 item 4).
func TestFmtVAgreesWithPrint(t *testing.T) {
	s, out, _, _ := ioSession(t, "", geoModule())
	for _, x := range []string{
		`42`, `-7`, `0`, `#t`, `#f`, `(quote ())`,
		`(list 1 2 3)`, `(cons 1 2)`, `(cons 1 (cons 2 3))`,
		`(list 1 (list 2 "a\nb") "q\"x" (quote s))`,
		`"plain"`, `"é\t\r\x01\x7f\\"`, `""`,
		`(string->bytevector "ab")`, `(make-bytevector 0)`, `(make-bytevector 3 7)`,
		`(quote sym)`, `(quote (quote x))`,
		`car`, `(lambda (x) x)`, `Fmt.sprintf`,
		`(Geo.make 3 4)`, `(list (Geo.make 1 2) (Geo.make 5 6))`, `(Io.stdout)`,
		`(list (list (list)))`, `(Strings.runes "héllo")`,
	} {
		want, err := s.Eval(x)
		if err != nil {
			t.Errorf("%s: %v", x, err)
			continue
		}
		out.Reset()
		if _, err := s.Eval(`(Io.write (Io.stdout) (Fmt.sprintf "%v" ` + x + `))`); err != nil {
			t.Errorf("%%v of %s: %v", x, err)
			continue
		}
		// a record with Fmt.string would differ; none here has it
		if out.String() != want {
			t.Errorf("%%v of %s is %q, print gives %q", x, out.String(), want)
		}
	}
}

// A long list is shown whole, though print's buffer is 15 KB.
func TestFmtLongValue(t *testing.T) {
	s, _, _, _ := ioSession(t, "")
	evalIs(t, s, "long list", `(string-length (Fmt.sprintf "%v" (Strings.runes (Strings.repeat "é" 20000))))`, `80001`)
}

func TestFmtStringer(t *testing.T) {
	s, out, _, mods := ioSession(t, "")
	app := virtualCompiled(t, `(module App (import Fmt) (export make-Box make-Plain make-Bad)
  (record Box n)
  (record Plain n)
  (record Bad n)
  (method Box (Fmt.string b) "BOX")
  (method Bad (Fmt.string b) 5))`, mods...)
	mustLoad(t, s, app)
	evalIs(t, s, "%v uses string", `(Fmt.sprintf "%v" (App.make-Box 1))`, `"BOX"`)
	evalIs(t, s, "%s uses string", `(Fmt.sprintf "[%s]" (App.make-Box 1))`, `"[BOX]"`)
	evalIs(t, s, "width applies", `(Fmt.sprintf "%5v|" (App.make-Box 1))`, `"  BOX|"`)
	evalIs(t, s, "sprint uses string", `(Fmt.sprint "a" (App.make-Box 1))`, `"aBOX"`)
	evalIs(t, s, "no string method: as print", `(Fmt.sprintf "%v" (App.make-Plain 2))`, `"#<App.Plain 2>"`)
	evalIs(t, s, "inside a list: as print", `(Fmt.sprintf "%v" (list (App.make-Box 1)))`, `"(#<App.Box 1>)"`)
	wantTrap(t, s, `(Fmt.sprintf "%s" (App.make-Plain 2))`, 11)
	wantTrap(t, s, `(Fmt.sprintf "%d" (App.make-Box 1))`, 11)
	wantTrap(t, s, `(Fmt.sprintf "%v" (App.make-Bad 1))`, 11)
	evalIs(t, s, "the generic", `(Fmt.string (App.make-Box 1))`, `"BOX"`)
	wantTrap(t, s, `(Fmt.string 5)`, 22)
	_ = out
}

func TestFmtFprint(t *testing.T) {
	s, out, errs, mods := ioSession(t, "")
	evalIs(t, s, "fprintf", `(Fmt.fprintf (Io.stdout) "x=%d\n" 12)`, `5`)
	evalIs(t, s, "fprint", `(Fmt.fprint (Io.stderr) "a" 1 2)`, `4`)
	evalIs(t, s, "fprintln", `(Fmt.fprintln (Io.stdout) "a" "b")`, `4`)
	if out.String() != "x=12\na b\n" || errs.String() != "a1 2" {
		t.Errorf("output %q, error %q", out.String(), errs.String())
	}
	// a bad verb writes nothing
	out.Reset()
	wantTrap(t, s, `(Fmt.fprintf (Io.stdout) "ab%d" "no")`, 11)
	if out.Len() != 0 {
		t.Errorf("a failing verb wrote %q", out.String())
	}
	wantTrap(t, s, `(Fmt.fprintf 5 "x")`, 22) // not a writer
	wantTrap(t, s, `(Fmt.fprintf (Io.stdin) "x")`, 21)
	// a program's own writer
	app := virtualCompiled(t, `(module App (import Io) (export make-Sink)
  (record Sink n)
  (method Sink (Io.write s x) 99))`, mods...)
	mustLoad(t, s, app)
	evalIs(t, s, "own writer", `(Fmt.fprintf (App.make-Sink 0) "%d" 1)`, `99`)
}
