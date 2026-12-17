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

// readSexps reads every list in what rl's write printed.
func readSexps(t *testing.T, text string) []sexp {
	t.Helper()
	tokens := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(text))
	stack := [][]sexp{nil}
	for _, tok := range tokens {
		top := len(stack) - 1
		switch tok {
		case "(":
			stack = append(stack, nil)
		case ")":
			if top == 0 {
				t.Fatalf("unbalanced: %s", text)
			}
			stack[top-1] = append(stack[top-1], sexp{list: stack[top]})
			stack = stack[:top]
		default:
			stack[top] = append(stack[top], sexp{atom: tok})
		}
	}
	if len(stack) != 1 {
		t.Fatalf("unbalanced: %s", text)
	}
	return stack[0]
}

// imports are the functions of CONTRACT.md "What a module may import", each
// with its number of parameters and results (DR-0025).
const imports = `rt_init 0 0, eval 1 1, code_of 1 1, make_compiled 2 1, compiled_code 1 1,
compiled_ref 2 1, compiled_set 3 0, arity_error 1 0, push 1 0, pop 0 1, global_cell 1 1,
global_ref 1 1, global_set 2 1, intern 2 1, cons 2 1, car 1 1, cdr 1 1, set_cdr 2 1, fix 1 1,
num_add 2 1, num_sub 2 1, num_mul 2 1, num_quotient 2 1, num_remainder 2 1, num_eq 2 1,
num_lt 2 1, num_gt 2 1, bit_and 2 1, bit_or 2 1, bit_xor 2 1, arithmetic_shift 2 1, eq 2 1,
is_nil 1 1, is_pair 1 1, is_fix 1 1, is_symbol 1 1, is_bytevector 1 1, is_eof 1 1,
make_bool 1 1, list_length 1 1, list_append 1 1, make_bytevector 2 1, bytevector_length 1 1,
bytevector_ref 2 1, bytevector_set 3 1, symbol_bytes 1 1, read_datum 0 1, write_bytes 1 1,
write_value 1 1, write_error 1 1`

func watInstructions(t *testing.T, w *strings.Builder, code []sexp) {
	t.Helper()
	for _, in := range code {
		op := in.list[0].atom
		args := in.list[1:]
		switch op {
		case "call":
			fmt.Fprintf(w, "call $%s\n", args[0].atom)
		case "call_indirect", "return_call_indirect":
			fmt.Fprintf(w, "%s (type $proc)\n", op)
		case "i32.fix":
			n, err := strconv.Atoi(args[0].atom)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(w, "i32.const %d\n", int32(2*int64(n)+1))
		case "if":
			result := ""
			if len(args[0].list) != 0 {
				result = "(result i32)"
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
// then for each function (func nlocals) or (start nlocals), its instructions
// and (end).
func moduleWat(t *testing.T, parts []sexp) string {
	t.Helper()
	var w strings.Builder
	w.WriteString(`(module
(type $proc (func (param i32 i32) (result i32)))
(import "rl" "memory" (memory 2))
(import "rl" "table" (table 8192 funcref))
(import "rl" "code_base" (global i32))
`)
	for _, f := range strings.Split(imports, ",") {
		field := strings.Fields(f)
		params, _ := strconv.Atoi(field[1])
		fmt.Fprintf(&w, `(import "rl" "%s" (func $%s (param%s)`, field[0], field[0],
			strings.Repeat(" i32", params))
		if field[2] == "1" {
			w.WriteString(" (result i32)")
		}
		w.WriteString("))\n")
	}
	nprocs := 0
	for i := 0; i < len(parts); i++ {
		head := parts[i].list[0].atom
		switch head {
		case "globals":
			n, _ := strconv.Atoi(parts[i].list[1].atom)
			w.WriteString(strings.Repeat("(global (mut i32) (i32.const 0))\n", n))
		case "names":
			w.WriteString(`(data (i32.const 0x100) "`)
			for _, s := range parts[i].list[1:] {
				for _, b := range []byte(s.atom) {
					fmt.Fprintf(&w, `\%02x`, b)
				}
			}
			w.WriteString("\")\n")
		case "func", "start":
			if head == "func" {
				fmt.Fprintf(&w, "(func $p%d (type $proc)\n", nprocs)
				nprocs++
			} else {
				w.WriteString("(func (export \"_start\")\n")
			}
			n, _ := strconv.Atoi(parts[i].list[1].atom)
			w.WriteString("(local" + strings.Repeat(" i32", n) + ")\n")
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
	if nprocs > 0 {
		w.WriteString("(elem (offset (global.get 0))")
		for i := range nprocs {
			fmt.Fprintf(&w, " $p%d", i)
		}
		w.WriteString(")\n")
	}
	w.WriteString(")\n")
	return w.String()
}
