package rl

import (
	"fmt"

	"github.com/rsdoiel/rl/internal/modules"
)

/** Symbol is an rl symbol as Session.Call takes and gives it. */
type Symbol string

/** Record is an rl record as Session.Call takes and gives it: a copy of its
 * type name and fields. A Record that goes in makes a new record of that type,
 * so what the called code changes in it does not reach the Record the host
 * holds.
 *
 * Fields:
 *   Type — the qualified type name, as Page.Doc
 *   Fields — the fields in order, each a Go value Session.Call understands
 */
type Record struct {
	Type   string
	Fields []any
}

func unsupported(x any) error {
	return &RLError{Code: 11, Message: fmt.Sprintf("the Go value %T cannot go into rl", x)}
}

// toValue builds the rl value of a Go one.
func toValue(c *Call, x any) (Value, error) {
	switch x := x.(type) {
	case nil:
		return c.Unspecified(), nil
	case bool:
		return c.Bool(x), nil
	case int:
		return c.Int(int64(x))
	case int64:
		return c.Int(x)
	case string:
		return c.String(x)
	case Symbol:
		return Value{}, &RLError{Code: 12, Message: "a Symbol cannot be made from Go yet"}
	case []byte:
		return c.Bytes(x)
	case []any:
		vals, err := toValues(c, x)
		if err != nil {
			return Value{}, err
		}
		return c.List(vals...)
	case Record:
		vals, err := toValues(c, x.Fields)
		if err != nil {
			return Value{}, err
		}
		return c.MakeRecord(x.Type, vals...)
	}
	return Value{}, unsupported(x)
}

func toValues(c *Call, xs []any) ([]Value, error) {
	vals := make([]Value, len(xs))
	for i, x := range xs {
		v, err := toValue(c, x)
		if err != nil {
			return nil, err
		}
		vals[i] = v
	}
	return vals, nil
}

// fromValue reads the Go value of an rl one: a procedure, or a pair that does
// not end a list, is error 11.
func fromValue(v Value) (any, error) {
	switch v.Kind() {
	case KindUnspecified:
		return nil, nil
	case KindBool:
		return v.Bool()
	case KindInt:
		return v.Int()
	case KindString:
		return v.String()
	case KindBytes:
		return v.Bytes()
	case KindSymbol:
		name, err := v.SymbolName()
		return Symbol(name), err
	case KindNil:
		return []any{}, nil
	case KindPair:
		items, err := v.List()
		if err != nil {
			return nil, err
		}
		out := make([]any, len(items))
		for i, it := range items {
			if out[i], err = fromValue(it); err != nil {
				return nil, err
			}
		}
		return out, nil
	case KindRecord:
		name, err := v.TypeName()
		if err != nil {
			return nil, err
		}
		n, err := v.NumFields()
		if err != nil {
			return nil, err
		}
		rec := Record{Type: name, Fields: make([]any, n)}
		for i := range rec.Fields {
			f, err := v.Field(i)
			if err != nil {
				return nil, err
			}
			if rec.Fields[i], err = fromValue(f); err != nil {
				return nil, err
			}
		}
		return rec, nil
	}
	return nil, &RLError{Code: 11, Message: "a " + v.Kind().String() + " cannot leave rl"}
}

/** Call calls an exported procedure from outside any rl code, as a host
 * delivers an event: Call("Page.render", doc) or Call("Top.run"). A generic of
 * an interface is an exported dispatcher, so Call("Io.write", w, "text") finds
 * the receiver's method as a call site in rl does.
 *
 * Arguments and the result are Go values: nil (unspecified), bool, int, int64,
 * string, []byte, []any (a list; the empty list is []any{}), Symbol and
 * Record. A procedure cannot leave rl. A Record is a copy (see Record).
 *
 * Returns:
 *   any — the value, as above
 *   error — an *RLError for an argument or result that does not convert, a
 *     *TrapError if the called code trapped
 *
 * Example:
 *   n, err := s.Call("Page.twice", 21) // int64(42)
 */
func (s *Session) Call(name string, args ...any) (any, error) {
	var out any
	var conv error
	err := s.h.Apply(name, func(c *modules.Call) ([]modules.Value, error) {
		vals, err := toValues(&Call{c}, args)
		if err != nil {
			conv = err
			return nil, err
		}
		return unwrapValues(vals), nil
	}, func(c *modules.Call, v modules.Value) error {
		var err error
		if out, err = fromValue(Value{v}); err != nil {
			conv = err
		}
		return err
	})
	if conv != nil {
		return nil, conv
	}
	return out, s.finish(err)
}
