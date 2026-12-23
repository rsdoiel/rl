package modules

import (
	"errors"
	"fmt"
	"strconv"
	"syscall"
	"unicode/utf8"

	"github.com/tetratelabs/wazero/api"
)

// Runtime is what a Call needs of the wil runtime: its exports and its memory.
// internal/host's Session provides it.
type Runtime interface {
	// Call runs an export of the runtime module.
	Call(name string, args ...uint64) (uint64, error)
	// Memory is the runtime's linear memory.
	Memory() api.Memory
	// Type gives the descriptor and the field count of a registered record
	// type by its qualified name (Io.File).
	Type(name string) (descriptor uint64, fields int, ok bool)
	// CallGeneric finds the receiver's method of the qualified generic and
	// calls it with the receiver and the rest, giving its value. An error is
	// an *WILError; one from wil code carries the trap (WILError.Cause).
	CallGeneric(generic string, words ...uint64) (uint64, error)
	// HasMethod says whether the receiver has a method of the generic.
	HasMethod(generic string, receiver uint64) (bool, error)
	// Intern gives the interned symbol of a name.
	Intern(name string) (uint64, error)
	// Print gives what the runtime's print writes for a word.
	Print(word uint64) (string, error)
}

// Kind says what a Value is.
type Kind int

// The kinds of a Value.
const (
	Other Kind = iota
	Int
	Bool
	Nil
	Unspecified
	String
	Bytes
	Symbol
	Pair
	Procedure
	Record
)

var kindNames = [...]string{"other", "int", "bool", "nil", "unspecified", "string", "bytes", "symbol", "pair", "procedure", "record"}

func (k Kind) String() string { return kindNames[k] }

// outbuf is the runtime's output buffer, which Call.String and Call.Bytes
// stage text in (CONTRACT.md, memory map).
const (
	outbuf  = 0x4100
	outsize = 15872
	maxLen  = 0xFFFFFF
)

// The immediate values (CONTRACT.md, value tags).
const (
	wNil         = 2
	wFalse       = 10
	wTrue        = 18
	wUnspecified = 34
)

// WILError is an error of the wil runtime: a code and the value it carries
// (CONTRACT.md, errors). A Go function that returns one, or an error wrapping
// one, raises that wil error in the program.
type WILError struct {
	Code  int
	Value Value // the zero Value stands for unspecified
	// Cause is the trap that raised the error when it came out of a call into
	// wil made by a Go function (Call.CallGeneric). The host raises that trap
	// again instead of making a new one, so the error is reported once and
	// keeps its code and value. Go code leaves it alone.
	Cause error
}

func (e *WILError) Error() string { return "wil error " + strconv.Itoa(e.Code) }

// word is the value as a runtime word; the zero Value is unspecified.
func (v Value) word() uint64 {
	if v == (Value{}) {
		return wUnspecified
	}
	return v.w
}

// Word gives a Value's runtime word, which internal/host puts on the stack.
func (v Value) Word() uint64 { return v.word() }

/** Errno makes the wil error 21, input or output failed, from a Go error. The
 * value is the errno when err holds one, unspecified otherwise.
 *
 * Example:
 *   return Value{}, modules.Errno(err)
 */
func Errno(err error) *WILError {
	var en syscall.Errno
	if errors.As(err, &en) {
		return &WILError{Code: 21, Value: Value{w: uint64(en)<<1 | 1}}
	}
	return &WILError{Code: 21}
}

// Value is a wil value as a Go function sees it. It is valid only until the
// function returns: it is rooted by the call that made it, and the call lets
// go of it afterwards. The zero Value is unspecified.
type Value struct {
	w uint64
	c *Call
}

// Call is one call of a virtual module's function.
type Call struct {
	rt  Runtime
	mem api.Memory
}

// NewCall makes the Call of a function being run on rt. internal/host makes
// one for each call; the stack discipline is its job.
func NewCall(rt Runtime) *Call { return &Call{rt: rt, mem: rt.Memory()} }

// Arg makes the Value of an argument word the host function read.
func (c *Call) Arg(w uint64) Value { return Value{w: w, c: c} }

// root keeps a word the call built on the stack until the call returns.
func (c *Call) root(w uint64) (Value, error) {
	if _, err := c.rt.Call("push", w); err != nil {
		return Value{}, err
	}
	return Value{w: w, c: c}, nil
}

func (v Value) heap() (addr uint32, ok bool) {
	return uint32(v.w), v.w&7 == 0 && v.w != 0
}

// header gives the type and length of a heap object.
func (v Value) header() (typ byte, length uint32, addr uint32, ok bool) {
	addr, ok = v.heap()
	if !ok {
		return 0, 0, 0, false
	}
	h, ok := v.c.mem.ReadUint32Le(addr)
	if !ok {
		return 0, 0, 0, false
	}
	return byte(h), h >> 8, addr, true
}

/** Kind says what the value is.
 *
 * Example:
 *   if args[0].Kind() == modules.String { ... }
 */
func (v Value) Kind() Kind {
	w := v.word()
	switch {
	case w&1 == 1:
		return Int
	case w == wNil:
		return Nil
	case w == wFalse || w == wTrue:
		return Bool
	case w == wUnspecified:
		return Unspecified
	case w&7 == 4:
		return Pair
	case w&7 == 6, w&0xFF == 0x42:
		return Procedure
	}
	if typ, _, _, ok := v.header(); ok {
		switch typ {
		case 1:
			return Symbol
		case 2:
			return Bytes
		case 3:
			return Procedure
		case 4:
			return String
		case 5:
			return Record
		}
	}
	return Other
}

func (v Value) wrong() error { return &WILError{Code: 11, Value: v} }

/** Int gives a fixnum.
 *
 * Returns:
 *   int64 — the number
 *   error — an *WILError, code 11, when the value is not a fixnum
 *
 * Example:
 *   n, err := args[0].Int()
 */
func (v Value) Int() (int64, error) {
	if v.Kind() != Int {
		return 0, v.wrong()
	}
	return int64(v.w) >> 1, nil
}

// Bool gives #t or #f; any other value is code 11.
func (v Value) Bool() (bool, error) {
	if v.Kind() != Bool {
		return false, v.wrong()
	}
	return v.w == wTrue, nil
}

// bytes copies the bytes of a string or bytevector.
func (v Value) bytes(kind Kind) ([]byte, error) {
	if v.Kind() != kind {
		return nil, v.wrong()
	}
	_, n, addr, _ := v.header()
	b, ok := v.c.mem.Read(addr+4, n)
	if !ok {
		return nil, fmt.Errorf("a heap object is outside the runtime's memory")
	}
	return append([]byte(nil), b...), nil
}

// String gives the text of a string; any other value is code 11.
func (v Value) String() (string, error) {
	b, err := v.bytes(String)
	return string(b), err
}

// Bytes gives a copy of a bytevector's bytes; any other value is code 11.
func (v Value) Bytes() ([]byte, error) { return v.bytes(Bytes) }

// SymbolName gives the name of a symbol; any other value is code 11.
func (v Value) SymbolName() (string, error) {
	b, err := v.bytes(Symbol)
	return string(b), err
}

/** List gives the elements of a proper list; () is empty.
 *
 * Returns:
 *   []Value — the elements
 *   error — an *WILError, code 10, unless a proper list
 *
 * Example:
 *   items, err := args[0].List()
 */
func (v Value) List() ([]Value, error) {
	var out []Value
	p := v.word()
	for n := 0; p != wNil; n++ {
		if p&7 != 4 || n > maxLen {
			return nil, &WILError{Code: 10, Value: v}
		}
		addr := uint32(p) - 4
		car, ok1 := v.c.mem.ReadUint64Le(addr)
		cdr, ok2 := v.c.mem.ReadUint64Le(addr + 8)
		if !ok1 || !ok2 {
			return nil, fmt.Errorf("a pair is outside the runtime's memory")
		}
		out = append(out, Value{w: car, c: v.c})
		p = cdr
	}
	return out, nil
}

// Int makes a fixnum; a number outside 63 bits is code 3.
func (c *Call) Int(n int64) (Value, error) {
	if n < -1<<62 || n >= 1<<62 {
		return Value{}, &WILError{Code: 3}
	}
	return Value{w: uint64(n)<<1 | 1, c: c}, nil
}

// Root keeps a word a Go function got from the runtime, such as the result of
// a call into wil, on the stack until the call returns, and gives it as a Value.
func (c *Call) Root(w uint64) (Value, error) { return c.root(w) }

// Bool makes #t or #f.
func (c *Call) Bool(b bool) Value {
	if b {
		return Value{w: wTrue, c: c}
	}
	return Value{w: wFalse, c: c}
}

// Nil makes ().
func (c *Call) Nil() Value { return Value{w: wNil, c: c} }

// Unspecified makes the unspecified value.
func (c *Call) Unspecified() Value { return Value{w: wUnspecified, c: c} }

/** String makes a string. A text that is not UTF-8 is code 13, one longer than
 * 16777215 bytes code 12. A text longer than the output buffer is built in
 * chunks and joined with string_append.
 *
 * Example:
 *   v, err := c.String("hello")
 */
func (c *Call) String(s string) (Value, error) {
	if !utf8.ValidString(s) {
		return Value{}, &WILError{Code: 13}
	}
	if len(s) > maxLen {
		return Value{}, &WILError{Code: 12}
	}
	if len(s) <= outsize {
		return c.makeString(s)
	}
	var chunks []Value
	for len(s) > 0 {
		n := min(len(s), outsize)
		for n < len(s) && s[n]&0xC0 == 0x80 { // not in the middle of a rune
			n--
		}
		v, err := c.makeString(s[:n])
		if err != nil {
			return Value{}, err
		}
		chunks = append(chunks, v)
		s = s[n:]
	}
	list, err := c.List(chunks...)
	if err != nil {
		return Value{}, err
	}
	w, err := c.rt.Call("string_append", list.w)
	if err != nil {
		return Value{}, err
	}
	return c.root(w)
}

func (c *Call) makeString(s string) (Value, error) {
	if !c.mem.WriteString(outbuf, s) {
		return Value{}, fmt.Errorf("the output buffer is outside the runtime's memory")
	}
	w, err := c.rt.Call("make_string", outbuf, uint64(len(s)))
	if err != nil {
		return Value{}, err
	}
	return c.root(w)
}

// Bytes makes a bytevector holding a copy of b.
func (c *Call) Bytes(b []byte) (Value, error) {
	if len(b) > maxLen {
		return Value{}, &WILError{Code: 12}
	}
	w, err := c.rt.Call("make_bytevector", uint64(len(b))<<1|1, 1)
	if err != nil {
		return Value{}, err
	}
	if !c.mem.Write(uint32(w)+4, b) {
		return Value{}, fmt.Errorf("a bytevector is outside the runtime's memory")
	}
	return c.root(w)
}

// List makes a proper list of the values.
func (c *Call) List(vals ...Value) (Value, error) {
	acc := Value{w: wNil, c: c}
	for i := len(vals) - 1; i >= 0; i-- {
		w, err := c.rt.Call("cons", vals[i].word(), acc.w)
		if err != nil {
			return Value{}, err
		}
		if acc, err = c.root(w); err != nil {
			return Value{}, err
		}
	}
	return acc, nil
}

// recordFieldsAt is where a record's fields start from its address
// (CONTRACT.md, unit 046: the header, then the descriptor at +8).
const recordFieldsAt = 16

/** TypeName gives the qualified name of a record's type, such as Io.File.
 *
 * Returns:
 *   string — the name
 *   error — an *WILError, code 11, unless the value is a record
 *
 * Example:
 *   name, err := args[0].TypeName()
 */
func (v Value) TypeName() (string, error) {
	if v.Kind() != Record {
		return "", v.wrong()
	}
	_, _, addr, _ := v.header()
	desc, ok := v.c.mem.ReadUint64Le(addr + 8)
	if !ok || desc&7 != 4 {
		return "", fmt.Errorf("a record has no type descriptor")
	}
	name, ok := v.c.mem.ReadUint64Le(uint32(desc) - 4)
	if !ok {
		return "", fmt.Errorf("a type descriptor is outside the runtime's memory")
	}
	return Value{w: name, c: v.c}.SymbolName()
}

/** Field gives field i of a record. The value stays valid as long as the
 * record does.
 *
 * Returns:
 *   Value — the field
 *   error — an *WILError: code 11 unless the value is a record, code 12 for an
 *     index outside the record
 *
 * Example:
 *   id, err := args[0].Field(0)
 */
func (v Value) Field(i int) (Value, error) {
	if v.Kind() != Record {
		return Value{}, v.wrong()
	}
	_, n, addr, _ := v.header()
	if i < 0 || i >= int(n) {
		return Value{}, &WILError{Code: 12, Value: v}
	}
	w, ok := v.c.mem.ReadUint64Le(addr + recordFieldsAt + 8*uint32(i))
	if !ok {
		return Value{}, fmt.Errorf("a record is outside the runtime's memory")
	}
	return Value{w: w, c: v.c}, nil
}

/** MakeRecord makes a record of a type registered with the session, by its
 * qualified name. The count of fields must be the type's.
 *
 * Returns:
 *   Value — the record, rooted until the call returns
 *   error — an *WILError, code 12, when the count is wrong; a plain error for
 *     a type that is not registered
 *
 * Example:
 *   f, err := c.MakeRecord("Io.File", id)
 */
func (c *Call) MakeRecord(typeName string, fields ...Value) (Value, error) {
	desc, n, ok := c.rt.Type(typeName)
	if !ok {
		return Value{}, fmt.Errorf("the record type %s is not registered", typeName)
	}
	if len(fields) != n {
		return Value{}, &WILError{Code: 12}
	}
	w, err := c.rt.Call("make_record", desc, uint64(n)<<1|1)
	if err != nil {
		return Value{}, err
	}
	r, err := c.root(w)
	if err != nil {
		return Value{}, err
	}
	for i, f := range fields {
		if _, err := c.rt.Call("record_set", w, desc, uint64(i)<<1|1, f.word()); err != nil {
			return Value{}, err
		}
	}
	return r, nil
}

/** CallGeneric calls a generic procedure by its qualified name, such as
 * Io.write, on a receiver: the receiver's type is looked up, its method found
 * and called with the receiver and args. This is how a Go function calls back
 * into wil; it can call a program's own record's method as well as a virtual
 * one's. The result is rooted until the call returns.
 *
 * Returns:
 *   Value — what the method gave
 *   error — an *WILError: 22 when the receiver has no method (23 for a stale
 *     record), or whatever the method raised. Return it unchanged.
 *
 * Example:
 *   n, err := c.CallGeneric("Io.write", w, text)
 */
func (c *Call) CallGeneric(name string, receiver Value, args ...Value) (Value, error) {
	words := make([]uint64, 0, len(args)+1)
	words = append(words, receiver.word())
	for _, a := range args {
		words = append(words, a.word())
	}
	w, err := c.rt.CallGeneric(name, words...)
	if err != nil {
		return Value{}, err
	}
	return c.root(w)
}

/** HasMethod says whether the receiver's type has a method of the generic.
 * It never fails for a receiver that is not a record: that is false.
 *
 * Example:
 *   ok, err := c.HasMethod("Fmt.string", args[0])
 */
func (c *Call) HasMethod(name string, receiver Value) (bool, error) {
	return c.rt.HasMethod(name, receiver.word())
}

/** Symbol makes the interned symbol of a name: the same word for the same
 * name, as a symbol read from source is. An empty name is code 12; a name over
 * the 15,872-byte output buffer is too.
 *
 * Example:
 *   v, err := c.Symbol("render")
 */
func (c *Call) Symbol(name string) (Value, error) {
	if name == "" || len(name) > outsize {
		return Value{}, &WILError{Code: 12}
	}
	w, err := c.rt.Intern(name)
	if err != nil {
		return Value{}, err
	}
	return c.root(w)
}

/** Pair gives the car and cdr of a pair; any other value is code 11.
 *
 * Example:
 *   car, cdr, err := v.Pair()
 */
func (v Value) Pair() (car, cdr Value, err error) {
	if v.Kind() != Pair {
		return Value{}, Value{}, v.wrong()
	}
	addr := uint32(v.w) - 4
	a, ok1 := v.c.mem.ReadUint64Le(addr)
	d, ok2 := v.c.mem.ReadUint64Le(addr + 8)
	if !ok1 || !ok2 {
		return Value{}, Value{}, fmt.Errorf("a pair is outside the runtime's memory")
	}
	return Value{w: a, c: v.c}, Value{w: d, c: v.c}, nil
}

/** NumFields gives the number of fields of a record; any other value is code
 * 11.
 *
 * Example:
 *   n, err := v.NumFields()
 */
func (v Value) NumFields() (int, error) {
	if v.Kind() != Record {
		return 0, v.wrong()
	}
	_, n, _, _ := v.header()
	return int(n), nil
}

/** Print gives the text the runtime's print writes for the value, which is
 * limited to the output buffer; Fmt uses it only for values with no parts.
 *
 * Example:
 *   text, err := v.Print()
 */
func (v Value) Print() (string, error) { return v.c.rt.Print(v.word()) }
