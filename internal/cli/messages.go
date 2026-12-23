package cli

import (
	"strconv"
	"strings"
)

// errorWords says what each error code of the runtime means (CONTRACT.md,
// Errors).
var errorWords = map[int]string{
	1: "not a pair", 2: "not a number", 3: "number out of range",
	4: "division by zero", 5: "unbound symbol", 6: "not a procedure",
	7: "wrong number of arguments", 8: "wrong number of parts",
	9: "not a name", 10: "not a proper list", 11: "wrong type of object",
	12: "index, byte or length out of range", 13: "bad input text",
	14: "define below top level", 15: "evaluator stack full or empty",
	16: "out of memory", 17: "output buffer full",
	18: "value cannot be printed", 19: "no such primitive",
	20: "internal error: unknown stack frame", 21: "input or output failed",
	22: "no such method", 23: "stale instance",
	24: "a host function failed", 25: "exit requested",
}

// rejections are the reasons the compiler gives when it refuses a form. It has
// no error primitive, so each arrives as "FORMwil error 1: REASON".
var rejections = map[string]bool{
	"bad-form": true, "bad-constant": true, "define-below-top-level": true,
	"macro-name-reused": true, "macro-defined-twice": true,
	"macro-used-above-its-definition": true,
	"macro-named-like-a-primitive":    true, "too-many-symbol-names": true,
	"too-many-procedures": true,
	"main-exported":       true, "bad-main": true, "defined-twice": true,
	"reserved-name": true, "not-a-definition": true, "no-such-record": true,
	"bad-record-name": true, "duplicate-method": true, "no-symbol-file": true,
	"interface-below-top-level": true, "interface-outside-module": true,
	"method-below-top-level": true, "method-outside-module": true,
	"record-below-top-level": true, "record-outside-module": true,
	"unused-import": true, "unknown-name": true, "export-undefined": true,
	"after-module": true, "begin-not-last": true, "dot-in-definition": true,
	"method-arity": true, "method-receiver": true, "named-twice": true,
	"set-of-import": true, "set-of-primitive": true, "unknown-method": true,
	"built-in-macro-name": true, "built-in-procedure-name": true,
}

/** compileMessage words what the compiler wrote when it refused a source.
 *
 * Parameters:
 *   source ([]byte) — what was compiled
 *   message (string) — the compiler's standard error
 *
 * Returns:
 *   string — one line; message itself, on one line, if it is not a wil error
 *
 * Example:
 *   compileMessage([]byte("(if)"), "(if)wil error 1: bad-form\n") // "bad form: (if)"
 */
func compileMessage(source []byte, message string) string {
	message = strings.ReplaceAll(strings.TrimSpace(message), "\n", " ")
	at := strings.LastIndex(message, "wil error ")
	if at < 0 {
		return message
	}
	form := message[:at]
	number, value, _ := strings.Cut(message[at+len("wil error "):], ":")
	value = strings.TrimSpace(value)
	code, err := strconv.Atoi(number)
	words, known := errorWords[code]
	if err != nil || !known {
		return message
	}
	switch {
	case code == 1 && form != "" && rejections[value]:
		return strings.ReplaceAll(value, "-", " ") + ": " + form
	case code == 13:
		if problem := unbalanced(source); problem != "" {
			return problem
		}
	}
	if value != "" {
		words += ": " + value
	}
	if form != "" {
		words += " (after writing " + form + ")"
	}
	return words
}

/** unbalanced finds the parenthesis that has no partner, reading comments as
 * the reader does. wil has no strings or character literals.
 *
 * Parameters:
 *   source ([]byte) — a program
 *
 * Returns:
 *   string — what is wrong and on which line, or "" if they all match
 *
 * Example:
 *   unbalanced([]byte("(a\n(b)")) // "the ( on line 1 is never closed"
 */
func unbalanced(source []byte) string {
	var open []int // the line of each ( still open
	line, comment := 1, false
	for _, b := range source {
		switch {
		case b == '\n':
			line, comment = line+1, false
		case comment:
		case b == ';':
			comment = true
		case b == '(':
			open = append(open, line)
		case b == ')':
			if len(open) == 0 {
				return "the ) on line " + strconv.Itoa(line) + " closes nothing"
			}
			open = open[:len(open)-1]
		}
	}
	if len(open) == 0 {
		return ""
	}
	// the outermost: a missing ) leaves the whole top-level form open
	return "the ( on line " + strconv.Itoa(open[0]) + " is never closed"
}
