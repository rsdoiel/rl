// Package wat turns WebAssembly text (WAT) into a binary module by running
// wat2wasm from wabt. wabt is a development-time tool only: nothing at run
// time needs it, and the committed seed is the assembled output.
package wat

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

/** ErrNoAssembler is returned by Assemble when wat2wasm is not on PATH.
 *
 * Example:
 *   if errors.Is(err, wat.ErrNoAssembler) { fmt.Println("apt install wabt") }
 */
var ErrNoAssembler = errors.New("wat2wasm not found on PATH (apt install wabt)")

/** ErrSyntax is returned by Assemble when wat2wasm rejects the source. The
 * error text carries wat2wasm's own message, which names the line and column.
 *
 * Example:
 *   if errors.Is(err, wat.ErrSyntax) { fmt.Println(err) }
 */
var ErrSyntax = errors.New("WAT rejected by wat2wasm")

/** Assemble converts WAT source text to a WebAssembly binary.
 *
 * Parameters:
 *   src (string) — a complete (module ...) in the text format
 *   flags (...string) — extra wat2wasm options, e.g. "--enable-tail-call"
 *
 * Returns:
 *   []byte — the binary module
 *   error — ErrNoAssembler when wat2wasm is missing, ErrSyntax (wrapped with
 *     wat2wasm's message) when it rejects src, otherwise the underlying I/O error
 *
 * Example:
 *   bin, err := wat.Assemble(`(module (func (export "f") (result i32) i32.const 1))`)
 */
func Assemble(src string, flags ...string) ([]byte, error) {
	path, err := exec.LookPath("wat2wasm")
	if err != nil {
		return nil, ErrNoAssembler
	}
	in, err := os.CreateTemp("", "wil-*.wat")
	if err != nil {
		return nil, err
	}
	defer os.Remove(in.Name())
	if _, err := in.WriteString(src); err != nil {
		in.Close()
		return nil, err
	}
	if err := in.Close(); err != nil {
		return nil, err
	}
	out := in.Name() + ".wasm"
	defer os.Remove(out)
	var stderr bytes.Buffer
	cmd := exec.Command(path, append([]string{in.Name(), "-o", out}, flags...)...)
	cmd.Stderr = &stderr
	cmd.Stdout = &stderr
	if err := cmd.Run(); err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return nil, fmt.Errorf("%w: %s", ErrSyntax, bytes.TrimSpace(stderr.Bytes()))
		}
		return nil, err
	}
	return os.ReadFile(out)
}
