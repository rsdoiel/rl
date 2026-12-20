package host

import (
	"testing"

	"github.com/rsdoiel/rl/internal/stdlib"
)

// Strings (DR-0052): byte offsets, and rune functions that say so.
func TestStringsModule(t *testing.T) {
	s := newRegistered(t, nil, stdlib.Modules()...)
	before, _ := s.call("stack_depth")
	for _, c := range []struct{ source, want string }{
		// byte offsets: é is two bytes
		{`(Strings.sub "héllo" 0 1)`, `"h"`},
		{`(Strings.sub "héllo" 1 3)`, `"é"`},
		{`(Strings.sub "héllo" 3 6)`, `"llo"`},
		{`(Strings.sub "héllo" 3 3)`, `""`},
		{`(Strings.sub "" 0 0)`, `""`},
		{`(Strings.index "héllo" "l")`, `3`},
		{`(Strings.index "héllo" "z")`, `#f`},
		{`(Strings.index "abc" "")`, `0`},
		{`(Strings.last-index "hello" "l")`, `3`},
		{`(Strings.last-index "hello" "z")`, `#f`},
		{`(Strings.contains "hello" "ell")`, `#t`},
		{`(Strings.contains "hello" "x")`, `#f`},
		{`(Strings.has-prefix "hello" "he")`, `#t`},
		{`(Strings.has-suffix "hello" "he")`, `#f`},
		{`(Strings.equal "é" "é")`, `#t`},
		{`(Strings.equal "a" "b")`, `#f`},
		{`(Strings.compare "a" "b")`, `-1`},
		{`(Strings.compare "b" "a")`, `1`},
		{`(Strings.compare "a" "a")`, `0`},
		{`(Strings.split "a,b,,c" ",")`, `("a" "b" "" "c")`},
		{`(Strings.split "héy" "")`, `("h" "é" "y")`},
		{`(Strings.split "" ",")`, `("")`},
		{`(Strings.join (list "a" "b" "c") "-")`, `"a-b-c"`},
		{`(Strings.join (list) "-")`, `""`},
		{`(Strings.fields "  a  b\tc\n")`, `("a" "b" "c")`},
		{`(Strings.trim-space "  hi \n")`, `"hi"`},
		{`(Strings.trim "xxhixx" "x")`, `"hi"`},
		{`(Strings.replace "aaaa" "a" "b" 2)`, `"bbaa"`},
		{`(Strings.replace "aaaa" "a" "b" -1)`, `"bbbb"`},
		{`(Strings.replace "abc" "" "-" -1)`, `"-a-b-c-"`},
		{`(Strings.repeat "ab" 3)`, `"ababab"`},
		{`(Strings.repeat "ab" 0)`, `""`},
		{`(Strings.repeat "" 1000000)`, `""`},
		{`(Strings.to-upper "héllo")`, `"HÉLLO"`},
		{`(Strings.to-lower "HÉLLO")`, `"héllo"`},
		// runes
		{`(Strings.rune-count "héllo")`, `5`},
		{`(string-length "héllo")`, `6`},
		{`(Strings.runes "hé")`, `(104 233)`},
		{`(Strings.runes "")`, `()`},
		{`(Strings.rune-at "héllo" 1)`, `233`},
		{`(Strings.rune-at "héllo" 3)`, `108`},
		{`(Strings.rune-width 104)`, `1`},
		{`(Strings.rune-width 233)`, `2`},
		{`(Strings.rune-width 8364)`, `3`},
		{`(Strings.rune-width 128512)`, `4`},
		{`(Strings.from-runes (list 104 233))`, `"hé"`},
		{`(Strings.from-runes (list))`, `""`},
		{`(Strings.from-rune 8364)`, `"€"`},
		// conversions
		{`(Strings.from-symbol (quote hello))`, `"hello"`},
		{`(Strings.from-int 42)`, `"42"`},
		{`(Strings.from-int -7)`, `"-7"`},
		{`(Strings.parse-int "42")`, `42`},
		{`(Strings.parse-int "-7")`, `-7`},
		{`(Strings.parse-int "+7")`, `7`},
		{`(Strings.parse-int "4x")`, `#f`},
		{`(Strings.parse-int "")`, `#f`},
		{`(Strings.parse-int "0x10")`, `#f`},
		{`(Strings.parse-int "9223372036854775807")`, `#f`},
		{`(Strings.parse-int "4611686018427387903")`, `4611686018427387903`},
		{`(Strings.parse-int "4611686018427387904")`, `#f`},
	} {
		evalIs(t, s, c.source, c.source, c.want)
	}
	if after, _ := s.call("stack_depth"); after != before {
		t.Errorf("the stack is %d words deep after the calls, was %d", after, before)
	}
}

func TestStringsErrors(t *testing.T) {
	s := newRegistered(t, nil, stdlib.Modules()...)
	for _, c := range []struct {
		source string
		want   int
	}{
		// a cut inside a rune, outside the string, or backwards (DR-0052 item 2)
		{`(Strings.sub "héllo" 2 3)`, 12},
		{`(Strings.sub "héllo" 0 2)`, 12},
		{`(Strings.sub "héllo" 0 7)`, 12},
		{`(Strings.sub "héllo" -1 2)`, 12},
		{`(Strings.sub "héllo" 3 1)`, 12},
		{`(Strings.rune-at "héllo" 2)`, 12},
		{`(Strings.rune-at "héllo" 6)`, 12},
		{`(Strings.rune-at "héllo" -1)`, 12},
		{`(Strings.rune-at "" 0)`, 12},
		{`(Strings.repeat "a" -1)`, 12},
		{`(Strings.repeat "abc" 10000000)`, 12},
		{`(Strings.replace "a" "a" "b" -2)`, 12},
		{`(Strings.rune-width 55296)`, 12},
		{`(Strings.rune-width 1114112)`, 12},
		{`(Strings.rune-width -1)`, 12},
		{`(Strings.from-rune 55296)`, 12},
		{`(Strings.from-runes (list 104 1114112))`, 12},
		// types
		{`(Strings.sub 5 0 1)`, 11},
		{`(Strings.sub "a" "0" 1)`, 11},
		{`(Strings.index "a" 5)`, 11},
		{`(Strings.split "a" (quote x))`, 11},
		{`(Strings.join (list "a" 5) ",")`, 11},
		{`(Strings.join "a" ",")`, 10},
		{`(Strings.from-runes (list "a"))`, 11},
		{`(Strings.from-symbol "a")`, 11},
		{`(Strings.from-int "1")`, 11},
		{`(Strings.parse-int 5)`, 11},
		{`(Strings.contains)`, 7},
	} {
		wantTrap(t, s, c.source, c.want)
	}
	evalIs(t, s, "after errors", `(Strings.sub "héllo" 1 3)`, `"é"`)
}

// A long string goes through the output buffer in chunks.
func TestStringsLong(t *testing.T) {
	s := newRegistered(t, nil, stdlib.Modules()...)
	evalIs(t, s, "repeat", `(string-length (Strings.repeat "é" 20000))`, `40000`)
	evalIs(t, s, "rune count", `(Strings.rune-count (Strings.repeat "é" 20000))`, `20000`)
	evalIs(t, s, "split and join", `(string-length (Strings.join (Strings.split (Strings.repeat "ab," 6000) ",") ";"))`, `18000`)
	evalIs(t, s, "to-upper", `(string-length (Strings.to-upper (Strings.repeat "é" 20000)))`, `40000`)
}

// A program imports Strings and uses it with the string primitives.
func TestStringsFromProgram(t *testing.T) {
	std := stdlib.Modules()
	s := newRegistered(t, nil, std...)
	app := virtualCompiled(t, `(module App (import Strings) (export shout first-rune)
  (define (shout s) (Strings.to-upper (Strings.trim-space s)))
  (define (first-rune s) (Strings.rune-at s 0)))`, std...)
	mustLoad(t, s, app)
	evalIs(t, s, "shout", `(App.shout "  héllo ")`, `"HÉLLO"`)
	evalIs(t, s, "first rune", `(App.first-rune "éa")`, `233`)
}
