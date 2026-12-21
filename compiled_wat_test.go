package rl_test

// A printer from what pass 3 gives to WAT, so that generated code can be run
// before there is an encoder, and the encoder checked against it later.

import (
	"fmt"
	"strconv"
	"strings"
	"testing"
)

// sexp is an atom or a list.
type sexp struct {
	atom string
	list []sexp
}

// readSexps reads every list in what rl's write printed. A string is read into
// an atom holding its bytes, with the escapes write prints undone (DR-0049).
func readSexps(t *testing.T, text string) []sexp {
	t.Helper()
	stack := [][]sexp{nil}
	for i := 0; i < len(text); {
		top := len(stack) - 1
		switch c := text[i]; {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(':
			stack = append(stack, nil)
			i++
		case c == ')':
			if top == 0 {
				t.Fatalf("unbalanced: %s", text)
			}
			stack[top-1] = append(stack[top-1], sexp{list: stack[top]})
			stack = stack[:top]
			i++
		case c == '"':
			var b []byte
			i++
			for ; i < len(text) && text[i] != '"'; i++ {
				if text[i] != '\\' {
					b = append(b, text[i])
					continue
				}
				i++
				switch e := text[i]; e {
				case 'n':
					b = append(b, '\n')
				case 't':
					b = append(b, '\t')
				case 'r':
					b = append(b, '\r')
				case 'x':
					v, err := strconv.ParseUint(text[i+1:i+3], 16, 8)
					if err != nil {
						t.Fatalf("bad escape in %s", text)
					}
					b = append(b, byte(v))
					i += 2
				default:
					b = append(b, e)
				}
			}
			if i >= len(text) {
				t.Fatalf("unclosed string: %s", text)
			}
			i++
			stack[top] = append(stack[top], sexp{atom: string(b)})
		default:
			j := i
			for j < len(text) && !strings.ContainsRune(" \t\n\r()\"", rune(text[j])) {
				j++
			}
			stack[top] = append(stack[top], sexp{atom: text[i:j]})
			i = j
		}
	}
	if len(stack) != 1 {
		t.Fatalf("unbalanced: %s", text)
	}
	return stack[0]
}

// imports are the functions of CONTRACT.md "What a module may import", each
// with its parameters and results (DR-0025): v is a value (i64), w a raw
// number (i32) and - none (DR-0037).
const imports = `rt_init - -, eval v v, code_of v w, make_compiled ww v, compiled_code v w,
compiled_ref vw v, compiled_set vwv -, arity_error w -, push v -, pop - v, global_cell v v,
global_ref v v, global_set vv v, intern ww v, cons vv v, car v v, cdr v v, set_cdr vv v, fix w v,
num_add vv v, num_sub vv v, num_mul vv v, num_quotient vv v, num_remainder vv v, num_eq vv v,
num_lt vv v, num_gt vv v, bit_and vv v, bit_or vv v, bit_xor vv v, arithmetic_shift vv v, eq vv w,
is_nil v w, is_pair v w, is_fix v w, is_symbol v w, is_bytevector v w, is_eof v w,
make_bool w v, list_length v w, list_append v v, make_bytevector vv v, bytevector_length v v,
bytevector_ref vv v, bytevector_set vvv v, symbol_bytes v v, read_datum - v, write_bytes v v,
write_value v v, write_error v v, global_bind v -, slots_reserve w w, is_string v w,
make_string ww v, string_length v v, string_ref vv v, string_append v v, string_to_bytevector v v,
bytevector_to_string v v, write_string v v, bytevector_to_symbol v v, make_type vv v, make_record vv v,
record_ref vvv v, record_set vvvv v, record_is vv w, method_define vvv v,
method_find vv v, method_has vv w, gc_poll - -, root_add v -`

// watTypes spells out the letters of an entry in imports.
func watTypes(letters string) string {
	var w strings.Builder
	for _, c := range letters {
		switch c {
		case 'v':
			w.WriteString(" i64")
		case 'w':
			w.WriteString(" i32")
		}
	}
	return w.String()
}

func watInstructions(t *testing.T, w *strings.Builder, code []sexp) {
	t.Helper()
	for _, in := range code {
		op := in.list[0].atom
		args := in.list[1:]
		switch op {
		case "call":
			fmt.Fprintf(w, "call $%s\n", args[0].atom)
		case "table.init":
			w.WriteString("table.init 0\n")
		case "call_indirect", "return_call_indirect":
			fmt.Fprintf(w, "%s (type $proc)\n", op)
		case "i64.fix":
			n, err := strconv.ParseInt(args[0].atom, 10, 64)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(w, "i64.const %d\n", 2*n+1)
		case "if":
			result := ""
			if len(args[0].list) != 0 {
				result = "(result i64)"
			}
			fmt.Fprintf(w, "(if %s (then\n", result)
			watInstructions(t, w, args[1].list)
			w.WriteString(") (else\n")
			watInstructions(t, w, args[2].list)
			w.WriteString("))\n")
		case "loop":
			w.WriteString("(loop\n")
			watInstructions(t, w, args[0].list)
			w.WriteString(")\n")
		default:
			w.WriteString(op)
			for _, a := range args {
				w.WriteString(" " + a.atom)
			}
			w.WriteString("\n")
		}
	}
}

// moduleWat prints the parts the test driver writes: (globals n), (names ...),
// then for each function (func nlocals), (start nlocals) or, in a loadable
// module, (init nlocals), its instructions and (end). A loadable module also
// has (key k), and a name of its that is a list is "module.export".
func moduleWat(t *testing.T, parts []sexp) string {
	t.Helper()
	var w strings.Builder
	w.WriteString(`(module
(type $proc (func (param i64 i32) (result i64)))
(import "rl" "memory" (memory 2))
(import "rl" "table" (table 8192 funcref))
(import "rl" "code_base" (global i32))
`)
	for _, f := range strings.Split(imports, ",") {
		field := strings.Fields(f)
		fmt.Fprintf(&w, `(import "rl" "%s" (func $%s (param%s)`, field[0], field[0],
			watTypes(field[1]))
		if field[2] != "-" {
			fmt.Fprintf(&w, " (result%s)", watTypes(field[2]))
		}
		w.WriteString("))\n")
	}
	nprocs, loadable, key := 0, false, ""
	for i := 0; i < len(parts); i++ {
		head := parts[i].list[0].atom
		switch head {
		case "globals":
			n, _ := strconv.Atoi(parts[i].list[1].atom)
			if loadable {
				w.WriteString("(global (mut i32) (i32.const 0))\n")
				n--
			}
			w.WriteString(strings.Repeat("(global (mut i64) (i64.const 0))\n", n))
		case "key":
			loadable = true
			key = parts[i].list[1].atom
		case "names":
			w.WriteString(`(data (i32.const 0x100) "`)
			for _, s := range parts[i].list[1:] {
				name := s.atom
				if s.list != nil {
					name = s.list[0].atom + "." + s.list[1].atom
				}
				for _, b := range []byte(name) {
					fmt.Fprintf(&w, `\%02x`, b)
				}
			}
			w.WriteString("\")\n")
		case "func", "start", "init", "main":
			if head == "func" {
				fmt.Fprintf(&w, "(func $p%d (type $proc)\n", nprocs)
				nprocs++
			} else if head == "init" {
				w.WriteString("(func (export \"_init\")\n")
			} else if head == "main" {
				w.WriteString("(func (export \"_main\")\n")
			} else {
				w.WriteString("(func (export \"_start\")\n")
			}
			n, _ := strconv.Atoi(parts[i].list[1].atom)
			w.WriteString("(local" + strings.Repeat(" i64", n) + ")\n")
			var code []sexp
			for i++; parts[i].list[0].atom != "end"; i++ {
				code = append(code, parts[i])
			}
			watInstructions(t, &w, code)
			w.WriteString(")\n")
		default:
			t.Fatalf("unknown part %q", head)
		}
	}
	// after the others, so that theirs keep their indexes
	if loadable {
		fmt.Fprintf(&w, "(global (export \"_key\") i32 (i32.const %s))\n", key)
	}
	if nprocs > 0 {
		if loadable {
			w.WriteString("(elem func")
		} else {
			w.WriteString("(elem (offset (global.get 0))")
		}
		for i := range nprocs {
			fmt.Fprintf(&w, " $p%d", i)
		}
		w.WriteString(")\n")
	}
	w.WriteString(")\n")
	return w.String()
}
