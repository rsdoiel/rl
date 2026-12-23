package wil

import (
	"github.com/rsdoiel/wil/internal/modules"
)

// Kind says what a Value is.
type Kind int

// The kinds of a Value.
const (
	KindOther Kind = iota
	KindInt
	KindBool
	KindNil
	KindUnspecified
	KindString
	KindBytes
	KindSymbol
	KindPair
	KindProcedure
	KindRecord
)

var kindNames = [...]string{"other", "int", "bool", "nil", "unspecified", "string", "bytes", "symbol", "pair", "procedure", "record"}

func (k Kind) String() string { return kindNames[k] }

/** Value is a wil value as a Go function sees it. It is valid only until the
 * function that received it returns. The zero Value is unspecified.
 */
type Value struct{ v modules.Value }

// Kind says what the value is.
func (v Value) Kind() Kind { return Kind(v.v.Kind()) }

/** Int gives a fixnum; any other kind is wil error 11. */
func (v Value) Int() (int64, error) { n, err := v.v.Int(); return n, wrapErr(err) }

// Bool gives a boolean.
func (v Value) Bool() (bool, error) { b, err := v.v.Bool(); return b, wrapErr(err) }

// String gives the text of a string.
func (v Value) String() (string, error) { s, err := v.v.String(); return s, wrapErr(err) }

// Bytes gives the bytes of a bytevector.
func (v Value) Bytes() ([]byte, error) { b, err := v.v.Bytes(); return b, wrapErr(err) }

// SymbolName gives the name of a symbol.
func (v Value) SymbolName() (string, error) { s, err := v.v.SymbolName(); return s, wrapErr(err) }

// List gives the elements of a proper list.
func (v Value) List() ([]Value, error) {
	vals, err := v.v.List()
	if err != nil {
		return nil, wrapErr(err)
	}
	return wrapValues(vals), nil
}

// Pair gives the two halves of a pair.
func (v Value) Pair() (car, cdr Value, err error) {
	a, d, err := v.v.Pair()
	return Value{a}, Value{d}, wrapErr(err)
}

// TypeName gives the qualified type name of a record, as Io.File.
func (v Value) TypeName() (string, error) { s, err := v.v.TypeName(); return s, wrapErr(err) }

// NumFields gives the number of fields of a record.
func (v Value) NumFields() (int, error) { n, err := v.v.NumFields(); return n, wrapErr(err) }

// Field gives field i of a record.
func (v Value) Field(i int) (Value, error) { f, err := v.v.Field(i); return Value{f}, wrapErr(err) }

// Print gives the text the runtime's print writes for the value.
func (v Value) Print() (string, error) { s, err := v.v.Print(); return s, wrapErr(err) }

func wrapValues(vals []modules.Value) []Value {
	out := make([]Value, len(vals))
	for i, x := range vals {
		out[i] = Value{x}
	}
	return out
}

func unwrapValues(vals []Value) []modules.Value {
	out := make([]modules.Value, len(vals))
	for i, x := range vals {
		out[i] = x.v
	}
	return out
}

/** Call is one call of a Go function from a program. It builds values; what it
 * builds is kept alive until the function returns.
 */
type Call struct{ c *modules.Call }

// Int makes a fixnum; a number outside 63 bits is wil error 3.
func (c *Call) Int(n int64) (Value, error) { v, err := c.c.Int(n); return Value{v}, wrapErr(err) }

// Bool makes a boolean.
func (c *Call) Bool(b bool) Value { return Value{c.c.Bool(b)} }

// Nil makes the empty list.
func (c *Call) Nil() Value { return Value{c.c.Nil()} }

// Unspecified makes the unspecified value, which is what the zero Value is.
func (c *Call) Unspecified() Value { return Value{c.c.Unspecified()} }

// Symbol makes the interned symbol of a name; an empty name is wil error 12.
func (c *Call) Symbol(name string) (Value, error) {
	v, err := c.c.Symbol(name)
	return Value{v}, wrapErr(err)
}

// String makes a string; its text must be valid UTF-8 and at most 16 MiB.
func (c *Call) String(s string) (Value, error) {
	v, err := c.c.String(s)
	return Value{v}, wrapErr(err)
}

// Bytes makes a bytevector.
func (c *Call) Bytes(b []byte) (Value, error) { v, err := c.c.Bytes(b); return Value{v}, wrapErr(err) }

// List makes a list of the values.
func (c *Call) List(vals ...Value) (Value, error) {
	v, err := c.c.List(unwrapValues(vals)...)
	return Value{v}, wrapErr(err)
}

// MakeRecord makes a record of a registered type, by its qualified name.
func (c *Call) MakeRecord(typeName string, fields ...Value) (Value, error) {
	v, err := c.c.MakeRecord(typeName, unwrapValues(fields)...)
	return Value{v}, wrapErr(err)
}

/** CallGeneric calls the receiver's method of a generic, as a call site in wil
 * would: name is qualified (Io.write) and the receiver is the first argument.
 * A failure of the called code is an *WILError.
 */
func (c *Call) CallGeneric(name string, receiver Value, args ...Value) (Value, error) {
	v, err := c.c.CallGeneric(name, receiver.v, unwrapValues(args)...)
	return Value{v}, wrapErr(err)
}

// HasMethod says whether the receiver has a method of the generic.
func (c *Call) HasMethod(name string, receiver Value) (bool, error) {
	ok, err := c.c.HasMethod(name, receiver.v)
	return ok, wrapErr(err)
}
