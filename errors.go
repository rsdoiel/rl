package wil

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/rsdoiel/wil/internal/host"
	"github.com/rsdoiel/wil/internal/modules"
)

/** WILError is an error of the wil runtime: a code (CONTRACT.md, errors) and
 * the value it carries. A Go function that returns one, or an error wrapping
 * one, raises that wil error in the program. A failure of wil code called from
 * Go (Call.CallGeneric, Session.Call) comes back as one.
 *
 * Fields:
 *   Code — the wil error code
 *   Message — text for the Go side; when Value is the zero Value, the program
 *     sees it as a string
 *   Value — what the error carries; the zero Value is unspecified. It is valid
 *     only while the Call that made it is running.
 *   Cause — the trap that raised the error, when it came out of wil code. Leave
 *     it alone: the session raises that trap again, so the error is reported
 *     once and keeps its code.
 */
type WILError struct {
	Code    int
	Message string
	Value   Value
	Cause   error
}

func (e *WILError) Error() string {
	s := "wil error " + strconv.Itoa(e.Code)
	if e.Message != "" {
		s += ": " + e.Message
	}
	return s
}

// Unwrap gives Cause, so errors.As can reach the trap.
func (e *WILError) Unwrap() error { return e.Cause }

/** Errorf makes an WILError with a numbered code, for a Go function to return.
 *
 * Example:
 *   return wil.Value{}, wil.Errorf(12, "no page %d", n)
 */
func Errorf(code int, format string, a ...any) *WILError {
	return &WILError{Code: code, Message: fmt.Sprintf(format, a...)}
}

// toInternalErr turns an error a Go function returned into the one the host
// raises. c makes the value of a message.
func toInternalErr(err error, c *modules.Call) error {
	var pub *WILError
	if !errors.As(err, &pub) {
		return err
	}
	out := &modules.WILError{Code: pub.Code, Value: pub.Value.v, Cause: pub.Cause}
	if pub.Value.v == (modules.Value{}) && pub.Message != "" {
		if v, serr := c.String(pub.Message); serr == nil {
			out.Value = v
		}
	}
	return out
}

// wrapErr makes the public form of an internal error; nil stays nil.
func wrapErr(err error) error {
	if err == nil {
		return nil
	}
	var rle *modules.WILError
	if errors.As(err, &rle) {
		return &WILError{Code: rle.Code, Value: Value{rle.Value}, Cause: rle.Cause}
	}
	return err
}

/** CompileError says the compiler refused a source.
 *
 * Fields:
 *   Name — the module name given to LoadSource
 *   Message — what the compiler wrote, with its position
 */
type CompileError struct {
	Name    string
	Message string
}

func (e *CompileError) Error() string {
	if e.Name == "" {
		return e.Message
	}
	return e.Name + ": " + e.Message
}

/** TrapError says a running program trapped.
 *
 * Fields:
 *   Code — the wil error code the runtime recorded, 0 if none
 *   Message — the text a Go function failed with (wil error 24)
 *   Value — what the error carried, as Session.Call gives a value (the 5 of
 *     "not a pair: 5"); nil when it carried nothing, when the code is 24 (the
 *     text is in Message) and when the value cannot leave wil
 *   Reported — the runtime already wrote an "wil error" line on the session's
 *     standard error
 */
type TrapError struct {
	Code     int
	Message  string
	Value    any
	Reported bool
	err      error
}

func (e *TrapError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("wil error %d: %s", e.Code, e.Message)
	}
	return e.err.Error()
}

// Unwrap gives the engine's error.
func (e *TrapError) Unwrap() error { return e.err }

/** ExitError says the program called Os.exit. It is a request, not a failure:
 * the embedder decides what to do with Code.
 */
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return "exit " + strconv.Itoa(e.Code) }

// sessionErr makes the public form of an error from the host session.
func sessionErr(err error) error {
	if err == nil {
		return nil
	}
	var trap *host.TrapError
	if errors.As(err, &trap) {
		return &TrapError{Code: trap.Code, Message: trap.Message, Value: trap.Value, Reported: trap.Reported, err: trap}
	}
	var ce *host.CompileError
	if errors.As(err, &ce) {
		return &CompileError{Message: ce.Error()}
	}
	return err
}
