// Package harness runs data-driven test cases against a WebAssembly module
// with wazero. A case file is plain text so that a small language model can
// write one without writing Go; the harness is written once, by a person.
//
// Case file grammar (one directive per line, # starts a comment):
//
//	== NAME                       start a case; it gets a fresh instance
//	call FN ARG... => RESULT...    call export FN, compare its results
//	text FN "input" => "output"    copy input to the input buffer, call
//	                               FN(len), read the returned number of bytes
//	                               from the output buffer
//	put ADDR "bytes"               write bytes into linear memory at ADDR
//	get ADDR LEN => "bytes"        read LEN bytes at ADDR and compare
//	stdin "bytes"                  add to standard input; each line is returned
//	                               by its own read
//	stdout => "bytes"              compare what was written to standard output
//	                               since the last such line
//	stderr => "bytes"              the same for standard error
//
// A module may import WASI (wasi_snapshot_preview1). _start is not run when the
// case's instance is made; a case calls it.
//
// A call with nothing after => expects a function that returns no values.
//
// Values are read and compared at the width of the export's parameter or result,
// i32 or i64: decimal (-5), 0xHEX, fix(N) (a tagged fixnum), nil, true, false,
// $name (bound by the first use as a result, compared afterwards), _ (any),
// and on the result side trap (the call must trap).
package harness

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

/** ErrCases is wrapped by every error that says a case file is malformed.
 * It is data the tool reads, so a command line maps it to exit 65.
 *
 * Example:
 *   if errors.Is(err, harness.ErrCases) { os.Exit(65) }
 */
var ErrCases = errors.New("malformed case file")

/** Options names the places in linear memory the text directive uses and the
 * constants that the named values stand for. They come from the contract
 * (contract/CONTRACT.md); the harness knows nothing else about the Lisp.
 *
 * Example:
 *   opts := harness.DefaultOptions()
 *   opts.InBuf = 0x200
 */
type Options struct {
	InBuf  uint32 // address where the text directive writes its input
	OutBuf uint32 // address where the text directive reads its output
	Nil    uint32 // the value written as nil
	False  uint32 // the value written as false
	True   uint32 // the value written as true
}

/** DefaultOptions returns the options for the wil contract.
 *
 * Returns:
 *   Options — InBuf 0x100, OutBuf 0x4100, nil 2, false 10, true 18
 *
 * Example:
 *   opts := harness.DefaultOptions()
 */
func DefaultOptions() Options {
	return Options{InBuf: 0x100, OutBuf: 0x4100, Nil: 2, False: 10, True: 18}
}

/** Failure describes one assertion that did not hold.
 *
 * Example:
 *   fmt.Printf("%s:%d: %s\n", f.Case, f.Line, f.Message)
 */
type Failure struct {
	Case    string // case name from its == line
	Line    int    // 1-based line in the case file
	Message string // what was wanted and what happened
}

/** Result summarises a run: assertions that held, cases run, and failures.
 *
 * Example:
 *   if len(res.Failures) > 0 { os.Exit(1) }
 */
type Result struct {
	Cases    int
	Passed   int
	Failures []Failure
}

type directive struct {
	line int
	kind string   // "call", "text", "put", "get", "stdin", "stdout" or "stderr"
	fn   string   //
	args []string // call: argument tokens; text: one quoted string
	want []string // result tokens
}

type testCase struct {
	name string
	line int
	ops  []directive
}

/** Run executes the cases in src against the module wasm.
 *
 * Parameters:
 *   ctx (context.Context) — cancels the run
 *   wasm ([]byte) — a binary module exporting the functions the cases call
 *   src (io.Reader) — the case file
 *   opts (Options) — buffer addresses and constants, normally DefaultOptions()
 *
 * Returns:
 *   Result — counts and failures; a trap, a wrong value or a missing export is
 *     a Failure, not an error
 *   error — wraps ErrCases when src is malformed (nothing is run then), or the
 *     wazero error when wasm cannot be compiled
 *
 * Example:
 *   res, err := harness.Run(ctx, wasm, strings.NewReader("== a\ncall add 1 2 => 3\n"), harness.DefaultOptions())
 */
func Run(ctx context.Context, wasm []byte, src io.Reader, opts Options) (Result, error) {
	cases, err := parse(src)
	if err != nil {
		return Result{}, err
	}
	rt := wazero.NewRuntime(ctx)
	defer rt.Close(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		return Result{}, fmt.Errorf("instantiate WASI: %w", err)
	}
	compiled, err := rt.CompileModule(ctx, wasm)
	if err != nil {
		return Result{}, fmt.Errorf("compile module: %w", err)
	}
	var res Result
	for _, c := range cases {
		res.Cases++
		runCase(ctx, rt, compiled, c, opts, &res)
	}
	return res, nil
}

func runCase(ctx context.Context, rt wazero.Runtime, compiled wazero.CompiledModule, c testCase, opts Options, res *Result) {
	fail := func(line int, format string, a ...any) {
		res.Failures = append(res.Failures, Failure{Case: c.name, Line: line, Message: fmt.Sprintf(format, a...)})
	}
	var stdin chunks
	var stdout, stderr bytes.Buffer
	config := wazero.NewModuleConfig().WithName("").WithStartFunctions().
		WithStdin(&stdin).WithStdout(&stdout).WithStderr(&stderr)
	mod, err := rt.InstantiateModule(ctx, compiled, config)
	if err != nil {
		fail(c.line, "instantiate: %v", err)
		return
	}
	defer mod.Close(ctx)
	vars := map[string]uint64{}
	for _, d := range c.ops {
		switch d.kind {
		case "stdin":
			text, _ := unquote(d.args[0])
			stdin = append(stdin, []byte(text))
			res.Passed++
			continue
		case "stdout", "stderr":
			out := &stdout
			if d.kind == "stderr" {
				out = &stderr
			}
			want, _ := unquote(d.want[0])
			if got := out.String(); got != want {
				fail(d.line, "%s: want %q, got %q", d.kind, want, got)
			} else {
				res.Passed++
			}
			out.Reset()
			continue
		}
		if d.kind == "put" || d.kind == "get" {
			memoryDirective(mod, d, opts, vars, fail, res)
			continue
		}
		fn := mod.ExportedFunction(d.fn)
		if fn == nil {
			fail(d.line, "no export named %q", d.fn)
			continue
		}
		var args []uint64
		var textLen int
		params := fn.Definition().ParamTypes()
		if d.kind == "text" {
			in, _ := unquote(d.args[0])
			if !mod.Memory().Write(opts.InBuf, []byte(in)) {
				fail(d.line, "input of %d bytes does not fit at %#x", len(in), opts.InBuf)
				continue
			}
			textLen = len(in)
			args = []uint64{uint64(textLen)}
		} else {
			bad := false
			if len(d.args) != len(params) {
				fail(d.line, "%s takes %d values, got %d", d.fn, len(params), len(d.args))
				continue
			}
			for i, tok := range d.args {
				v, err := value(tok, opts, vars, false)
				if err != nil {
					fail(d.line, "argument %q: %v", tok, err)
					bad = true
					break
				}
				args = append(args, narrow(v, params[i]))
			}
			if bad {
				continue
			}
		}
		got, callErr := fn.Call(ctx, args...)
		wantTrap := len(d.want) == 1 && d.want[0] == "trap"
		switch {
		case callErr != nil && wantTrap:
			res.Passed++
			continue
		case callErr != nil:
			fail(d.line, "%s trapped: %v", d.fn, firstLine(callErr.Error()))
			continue
		case wantTrap:
			fail(d.line, "%s should have trapped, returned %v", d.fn, got)
			continue
		}
		if d.kind == "text" {
			compareText(mod, d, got, opts, fail, res)
			continue
		}
		if len(got) != len(d.want) {
			fail(d.line, "%s returned %d values, want %d", d.fn, len(got), len(d.want))
			continue
		}
		ok := true
		results := fn.Definition().ResultTypes()
		for i, tok := range d.want {
			g := narrow(got[i], results[i])
			if tok == "_" {
				continue
			}
			if strings.HasPrefix(tok, "$") {
				if prev, bound := vars[tok]; bound {
					if prev != g {
						fail(d.line, "result %d: %s is %d, got %d", i, tok, signed(prev, results[i]), signed(g, results[i]))
						ok = false
					}
				} else {
					vars[tok] = g
				}
				continue
			}
			w, err := value(tok, opts, vars, true)
			if err != nil {
				fail(d.line, "result %q: %v", tok, err)
				ok = false
				continue
			}
			w = narrow(w, results[i])
			if w != g {
				fail(d.line, "result %d: want %d, got %d", i, signed(w, results[i]), signed(g, results[i]))
				ok = false
			}
		}
		if ok {
			res.Passed++
		}
	}
}

// chunks is standard input in pieces: a Read returns bytes from one piece only,
// so a module sees the short reads it must cope with.
type chunks [][]byte

func (c *chunks) Read(p []byte) (int, error) {
	if len(*c) == 0 {
		return 0, io.EOF
	}
	n := copy(p, (*c)[0])
	(*c)[0] = (*c)[0][n:]
	if len((*c)[0]) == 0 {
		*c = (*c)[1:]
	}
	return n, nil
}

func memoryDirective(mod api.Module, d directive, opts Options, vars map[string]uint64, fail func(int, string, ...any), res *Result) {
	addr, err := value(d.args[0], opts, vars, false)
	if err != nil {
		fail(d.line, "address %q: %v", d.args[0], err)
		return
	}
	if d.kind == "put" {
		text, _ := unquote(d.args[1])
		if !mod.Memory().Write(uint32(addr), []byte(text)) {
			fail(d.line, "put of %d bytes at %#x runs past memory", len(text), addr)
			return
		}
		res.Passed++
		return
	}
	n, err := value(d.args[1], opts, vars, false)
	if err != nil {
		fail(d.line, "length %q: %v", d.args[1], err)
		return
	}
	got, ok := mod.Memory().Read(uint32(addr), uint32(n))
	if !ok {
		fail(d.line, "get of %d bytes at %#x runs past memory", n, addr)
		return
	}
	want, _ := unquote(d.want[0])
	if string(got) != want {
		fail(d.line, "want %q, got %q", want, string(got))
		return
	}
	res.Passed++
}

func compareText(mod api.Module, d directive, got []uint64, opts Options, fail func(int, string, ...any), res *Result) {
	if len(got) != 1 {
		fail(d.line, "%s returned %d values, want 1 (the output length)", d.fn, len(got))
		return
	}
	n := uint32(got[0])
	out, ok := mod.Memory().Read(opts.OutBuf, n)
	if !ok {
		fail(d.line, "output length %d runs past memory", n)
		return
	}
	want, _ := unquote(d.want[0])
	if string(out) != want {
		fail(d.line, "want %q, got %q", want, string(out))
		return
	}
	res.Passed++
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// narrow keeps the bits of v that a value of type t holds.
func narrow(v uint64, t api.ValueType) uint64 {
	if t == api.ValueTypeI32 {
		return uint64(uint32(v))
	}
	return v
}

// signed reads the bits of a value of type t as a signed number.
func signed(v uint64, t api.ValueType) int64 {
	if t == api.ValueTypeI32 {
		return int64(int32(v))
	}
	return int64(v)
}

// value turns a token into a 64-bit value, which narrow cuts to the width it is used at. Variables must be bound on the
// argument side (bindOK false) and are resolved on the result side by the caller.
func value(tok string, o Options, vars map[string]uint64, resultSide bool) (uint64, error) {
	switch tok {
	case "nil":
		return uint64(o.Nil), nil
	case "true":
		return uint64(o.True), nil
	case "false":
		return uint64(o.False), nil
	}
	if strings.HasPrefix(tok, "$") {
		v, ok := vars[tok]
		if !ok {
			return 0, fmt.Errorf("%s is not bound yet", tok)
		}
		return v, nil
	}
	if strings.HasPrefix(tok, "fix(") && strings.HasSuffix(tok, ")") {
		n, err := strconv.ParseInt(tok[4:len(tok)-1], 0, 64)
		if err != nil || n < -1<<62 || n >= 1<<62 {
			return 0, fmt.Errorf("bad fixnum %q", tok)
		}
		return uint64(n)<<1 | 1, nil
	}
	if n, err := strconv.ParseInt(tok, 0, 64); err == nil {
		return uint64(n), nil
	}
	if n, err := strconv.ParseUint(tok, 0, 64); err == nil {
		return n, nil
	}
	return 0, fmt.Errorf("not a value")
}

func parse(src io.Reader) ([]testCase, error) {
	var cases []testCase
	sc := bufio.NewScanner(src)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for ln := 1; sc.Scan(); ln++ {
		toks, err := tokenize(sc.Text())
		if err != nil {
			return nil, fmt.Errorf("%w: line %d: %v", ErrCases, ln, err)
		}
		if len(toks) == 0 {
			continue
		}
		bad := func(format string, a ...any) error {
			return fmt.Errorf("%w: line %d: %s", ErrCases, ln, fmt.Sprintf(format, a...))
		}
		if toks[0] == "==" {
			if len(toks) < 2 {
				return nil, bad("== needs a case name")
			}
			cases = append(cases, testCase{name: strings.Join(toks[1:], " "), line: ln})
			continue
		}
		if len(cases) == 0 {
			return nil, bad("directive before the first == line")
		}
		if toks[0] == "stdin" {
			if len(toks) != 2 {
				return nil, bad(`stdin wants: stdin "bytes"`)
			}
			if _, ok := unquote(toks[1]); !ok {
				return nil, bad("stdin bytes must be a double-quoted string")
			}
			c := &cases[len(cases)-1]
			c.ops = append(c.ops, directive{line: ln, kind: "stdin", args: toks[1:]})
			continue
		}
		if toks[0] == "stdout" || toks[0] == "stderr" {
			if len(toks) != 3 || toks[1] != "=>" {
				return nil, bad(`%s wants: %s => "bytes"`, toks[0], toks[0])
			}
			if _, ok := unquote(toks[2]); !ok {
				return nil, bad("%s bytes must be a double-quoted string", toks[0])
			}
			c := &cases[len(cases)-1]
			c.ops = append(c.ops, directive{line: ln, kind: toks[0], want: toks[2:]})
			continue
		}
		if toks[0] == "put" {
			if len(toks) != 3 {
				return nil, bad(`put wants: put ADDR "bytes"`)
			}
			if _, ok := unquote(toks[2]); !ok {
				return nil, bad("put bytes must be a double-quoted string")
			}
			if _, err := value(toks[1], DefaultOptions(), nil, false); err != nil && !strings.HasPrefix(toks[1], "$") {
				return nil, bad("address %q: %v", toks[1], err)
			}
			c := &cases[len(cases)-1]
			c.ops = append(c.ops, directive{line: ln, kind: "put", args: toks[1:]})
			continue
		}
		if toks[0] == "get" {
			if len(toks) != 5 || toks[3] != "=>" {
				return nil, bad(`get wants: get ADDR LEN => "bytes"`)
			}
			if _, ok := unquote(toks[4]); !ok {
				return nil, bad("get bytes must be a double-quoted string")
			}
			c := &cases[len(cases)-1]
			c.ops = append(c.ops, directive{line: ln, kind: "get", args: toks[1:3], want: toks[4:]})
			continue
		}
		if toks[0] != "call" && toks[0] != "text" {
			return nil, bad("unknown directive %q", toks[0])
		}
		arrow := -1
		for i, t := range toks {
			if t == "=>" {
				arrow = i
				break
			}
		}
		if arrow < 2 {
			return nil, bad("%s needs a function name and =>", toks[0])
		}
		d := directive{line: ln, kind: toks[0], fn: toks[1], args: toks[2:arrow], want: toks[arrow+1:]}
		if len(d.want) == 0 && d.kind == "text" {
			return nil, bad("nothing after =>")
		}
		o := DefaultOptions()
		if d.kind == "text" {
			if len(d.args) != 1 || len(d.want) != 1 {
				return nil, bad(`text wants: text FN "input" => "output"`)
			}
			if _, ok := unquote(d.args[0]); !ok {
				return nil, bad("text input must be a double-quoted string")
			}
			if d.want[0] != "trap" {
				if _, ok := unquote(d.want[0]); !ok {
					return nil, bad("text output must be a double-quoted string or trap")
				}
			}
		} else {
			for _, a := range d.args {
				if strings.HasPrefix(a, "$") {
					continue
				}
				if _, err := value(a, o, nil, false); err != nil {
					return nil, bad("argument %q: %v", a, err)
				}
			}
			for _, w := range d.want {
				if w == "trap" || w == "_" || strings.HasPrefix(w, "$") {
					continue
				}
				if _, err := value(w, o, nil, true); err != nil {
					return nil, bad("result %q: %v", w, err)
				}
			}
		}
		c := &cases[len(cases)-1]
		c.ops = append(c.ops, d)
	}
	return cases, sc.Err()
}

// tokenize splits a line on spaces, keeping "quoted strings" whole (with their
// quotes) and dropping a # comment that starts outside a string.
func tokenize(line string) ([]string, error) {
	var toks []string
	i := 0
	for i < len(line) {
		switch c := line[i]; {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '#':
			return toks, nil
		case c == '"':
			j := i + 1
			for j < len(line) && line[j] != '"' {
				if line[j] == '\\' {
					j++
				}
				j++
			}
			if j >= len(line) {
				return nil, errors.New("unterminated string")
			}
			toks = append(toks, line[i:j+1])
			i = j + 1
		default:
			j := i
			for j < len(line) && line[j] != ' ' && line[j] != '\t' && line[j] != '\r' {
				j++
			}
			toks = append(toks, line[i:j])
			i = j
		}
	}
	return toks, nil
}

// unquote reads a "double-quoted" token, handling \n \t \r \\ \" and \xHH.
func unquote(tok string) (string, bool) {
	if len(tok) < 2 || tok[0] != '"' || tok[len(tok)-1] != '"' {
		return "", false
	}
	s := tok[1 : len(tok)-1]
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		i++
		if i >= len(s) {
			return "", false
		}
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case 'r':
			b.WriteByte('\r')
		case '\\', '"':
			b.WriteByte(s[i])
		case 'x':
			if i+2 >= len(s)+0 && i+2 > len(s)-0 {
				return "", false
			}
			n, err := strconv.ParseUint(s[i+1:min(i+3, len(s))], 16, 8)
			if err != nil || i+3 > len(s) {
				return "", false
			}
			b.WriteByte(byte(n))
			i += 2
		default:
			return "", false
		}
	}
	return b.String(), true
}
