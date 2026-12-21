---
title: "rl seed contract"
status: current
date: 2026-10-25
---

# rl seed contract

The seed is one WebAssembly module assembled from `seed/units/NNN-name.wat`.
This file is the only place layouts, tags and signatures are decided. A unit
that disagrees with this file is wrong, not this file. Every function is
exported under the name shown. A Lisp value is an `i64` (DR-0037). Addresses,
table indexes, argument counts, predicate results and other raw numbers are
`i32`; in the signatures below `v` and the names of values are `i64`. Any violation of a
precondition below is a **trap** (`unreachable`); there is no other error path.
Before it traps the seed records an error code and value (see Errors).

## Value tags

A Lisp value is an `i64`. The low three bits say what it is. An address held in
a value is its low 32 bits.

| low bits | meaning | payload |
|---|---|---|
| `xx1` (bit 0 set) | fixnum | `n << 1 \| 1`; `n` is a signed 63-bit integer, -4611686018427387904 .. 4611686018427387903 |
| `000` | heap object | the address of its header; 8-aligned; never 0 |
| `100` | pair | `address \| 4`; the 16-byte cell at `address` holds car then cdr |
| `010` | immediate | see below |
| `110` | closure | `address \| 6`; a 32-byte headerless cell holds params, body, env, 0 (evaluator, draft below) |

Immediates: `nil` = 2, `false` = 10, `true` = 18, `eof` = 26. The evaluator adds `unspecified` = 34, `unbound` = 42
and primitives (below).

A pair value `p` is `address + 4`, so `car` is at address `p - 4` and `cdr` at
address `p + 4`.

## Errors

A trap cannot be caught inside the seed. Before it traps, the seed stores a code
and the offending value in two globals, and the host reads them with
`err_code` `() -> code` and `err_value` `() -> v` (unit 010). `eval_print` and
`read_print` set the code back to 0 and the value to `unspecified` when they
start. A trap leaves its frames on the evaluator stack; a host that carries on
takes `stack_depth` before a call and gives it to `stack_reset` after a trap.
A host function of a virtual module (DR-0050) reports an error of its own with `raise` `(code value) ->`,
which sets the code and the value and traps; it never returns. It does not write the error on standard error for code 25.
Definitions made before the error stay.

Under `_start` there is no host that can ask, so the seed also writes one line to
standard error before it traps: `rl error CODE: VALUE`, or `rl error CODE` when
there is no value. If the value is too big to print, the line stops after the
colon; the code still stands. A failure that is not the seed's (such as Wasm call
stack exhaustion) writes nothing.

| code | meaning | value |
|---|---|---|
| 0 | no error from the seed (a host trap, such as Wasm call stack exhaustion, leaves 0) | unspecified |
| 1 | not a pair | the value |
| 2 | not a fixnum | the value |
| 3 | number outside 63 bits | unspecified |
| 4 | division by zero | the dividend |
| 5 | unbound symbol | the symbol |
| 6 | not a procedure (a macro given to `apply` included) | the value |
| 7 | wrong number of arguments to a procedure or macro | the list of arguments |
| 8 | a special form or primitive with the wrong number of parts | the list whose length is wrong |
| 9 | not a name, in a parameter list, `define` or `set!` | the value |
| 10 | not a proper list | the whole list |
| 11 | wrong type of object (symbol, bytevector, string, record, closure, primitive) | the value |
| 12 | index, byte or length out of range | the fixnum, or unspecified |
| 13 | bad input text; a string literal that is not closed, has an unknown escape or is not UTF-8; `make_string` or `bytevector->string` given bytes that are not UTF-8 (DR-0049) | unspecified |
| 14 | `define` or `define-macro` below top level | the form |
| 15 | evaluator stack full or empty | unspecified |
| 16 | out of memory | unspecified |
| 17 | output buffer full | unspecified |
| 18 | value cannot be printed | the value |
| 19 | no such primitive | the id, as a fixnum |
| 20 | internal error: unknown stack frame | unspecified |
| 21 | input or output failed | the errno as a fixnum, or unspecified |
| 22 | no such method: a generic procedure called with a receiver whose type has no method of that name; a receiver that is not a record is this error too (DR-0051) | the list `(generic receiver)`, the generic as a symbol |
| 23 | stale instance: a record whose type has the name of a type that has the method (or is the record accessor's own type) but another layout key, as after a reload that changed the fields (DR-0051) | the record |
| 24 | a host function failed: a Go function of a virtual module returned an error that is not an rl error (DR-0050) | the text of the error, as a string |
| 25 | exit requested: `Os.exit`; the host holds the code and ends the program with it, so this is not a failure | the code, a fixnum |

## Heap objects

Every heap object starts with a 4-byte header: `(length << 8) | type`.
`type` 1 is a symbol; `type` 2 is a bytevector; `type` 3 is a compiled
procedure (DR-0009); `type` 4 is a string (DR-0049); `type` 5 is a record (DR-0051). For a symbol, bytevector or
string the name bytes (or the bytevector's or string's bytes) follow the header at
`address + 4`, and the object's size is `align8(4 + length)`. A string is
immutable and always well-formed UTF-8 (no overlong form, no surrogate, nothing
above U+10FFFF); `length` is its byte count, not its rune count. No function
writes into a string after `make_string` has built it.

A compiled procedure's `length` is the number of values it captured. The index of
its code in the function table is at `address + 4`, and the captured values
follow from `address + 8`, 8 bytes each; its size is `8 + 8 * length`. A captured
variable that is `set!` holds a pair used as a box.

A record's `length` is its field count. Bytes 4 to 7 are unused. The type
descriptor, a value, is at `address + 8` and field `i` (from 0) is at
`address + 16 + 8 * i`, so the size is `8 + 8 * (1 + length)`. A descriptor is a
pair `(name . key)`: `name` is the interned symbol of the qualified type name
(`Geo.Point`) and `key` the layout key, a fixnum (DR-0051 items 5 and 6). Two
descriptors are the same type when their names are `eq` and their keys are `eq`;
they need not be the same pair, so a reloaded module's descriptor equals the old
one when the layout is unchanged. A record is mutable. It is not an environment
value or a procedure; it evaluates to itself.

## Memory map (bytes)

| range | use |
|---|---|
| `0x0000 - 0x00FF` | reserved; address 0 is never an object. Data segments: special form names from 0x10 (`quote` 0x10, `if` 0x18, `begin` 0x20, `lambda` 0x28, `define` 0x30, `set!` 0x38, `let` 0x40, `define-macro` 0x48), and print text at 0xB0 (`#<closure>`, `#<primitive>` at 0xBC, `#<unspecified>` at 0xC8, `#<macro>` at 0xD8, `#<eof>` at 0xE0, `rl error ` at 0x70; the iovec and byte count used by unit 093 are at 0x60 to 0x6B) |
| `0x0100 - 0x40FF` | input buffer, 16 KiB (`INBUF` = 0x100) |
| `0x4100 - 0x7EFF` | output buffer, 15872 bytes (`OUTBUF` = 0x4100) |
| `0x7F00 - 0x80FF` | primitive name table (NUL-separated, ended by an empty name); present from unit 095 |
| `0x8100 - 0x88FF` | the chunk table: 512 words, the address of the start-bit map of each 8 MiB stretch of heap, 0 if none yet (DR-0057) |
| `0x8900 - 0x89FF` | the free list heads (33 words; unused until the sweep) |
| `0x8A00 - 0x9407` | permanent blocks: a count at 0x8A00 and up to 640 start addresses from 0x8A08 |
| `0x9408 - 0x29407` | the start-bit map of stretch 0 (128 KiB) |
| `0x29408 -` | heap; `HEAP_START` = 0x29408 |

Memory starts at 3 pages (192 KiB) and grows on demand. It is exported as
`memory`.

## Globals

| name | meaning | initial |
|---|---|---|
| `$hp` | next free heap address (8-aligned) | 0x29408 |
| `$symtab` | list of every interned symbol | nil (2) |
| `$rp` | reader position (address) | 0x100 |
| `$re` | reader end (address, exclusive) | 0x100 |
| `$op` | output position (address) | 0x4100 |
| `$genv` | global environment, an alist of `(symbol . value)` pairs | nil (2) |
| `$sp` | next free evaluator stack word (address) | 0 |
| `$stack_base` | first stack word (address) | 0 |
| `$stack_limit` | one past the last stack word (address) | 0 |
| `$ex` `$env` `$val` | evaluator registers: form, local environment, value | nil, nil, unspecified (34) |
| `$methods` | the method table: a list of `(generic . entries)` pairs, `generic` a symbol and `entries` a list of `(type . procedure)` pairs, `type` a descriptor and `procedure` a closure or compiled procedure (unit 046) | nil (2) |
| `$gc_since` `$gc_limit` `$gc_due` | bytes `alloc` has handed out since the last collection, the threshold (1 MiB), and the flag `alloc` sets when the first passes the second (DR-0057; `$gc_poll` reads it) | 0, 0x100000, 0 |
| `$gc_roots` | the list `root_add` builds: values the collector treats as roots for good | nil (2) |
| `$s_quote` `$s_if` `$s_begin` `$s_lambda` `$s_define` `$s_set` `$s_let` `$s_define_macro` | the interned special form symbols, set by `eval_init` | 0 |

### Exported roots

The host reads these globals (Wasm exports, mutable, read-only by convention) to find what a collector must trace, and the rooting test in `internal/host` does. Each is the global of the same name in the table above.

| export | global |
|---|---|
| `gc_hp` | `$hp` |
| `gc_symtab` | `$symtab` |
| `gc_genv` | `$genv` |
| `gc_methods` | `$methods` |
| `gc_sp` `gc_stack_base` | `$sp` `$stack_base` (the explicit stack is the words from `gc_stack_base` to `gc_sp`) |
| `gc_ex` `gc_env` `gc_val` | `$ex` `$env` `$val` |
| `gc_err_value` | `$err_value` |

## Functions

Unit 010, tags (no memory access):

| function | signature | meaning |
|---|---|---|
| `fix` | `(n) -> v` | `n << 1 \| 1` of a raw `i32`, sign-extended |
| `unfix` | `(v) -> n` | `v >> 1` arithmetic; no tag check; `n` is `i64` |
| `is_fix` | `(v) -> 0/1` | bit 0 set |
| `is_pair` | `(v) -> 0/1` | low three bits are `100` |
| `is_nil` | `(v) -> 0/1` | `v == 2` |
| `is_obj` | `(v) -> 0/1` | low three bits are `000` and `v != 0` |
| `eq` | `(a b) -> 0/1` | identical bits |
| `is_closure` | `(v) -> 0/1` | low three bits are `110` |
| `is_primitive` | `(v) -> 0/1` | low byte is `0x42` |

Unit 020, heap:

| function | signature | meaning |
|---|---|---|
| `alloc` | `(n) -> addr` | a zeroed object of `align8(n)` bytes, at least 8, from a free list if one has room, else at `$hp` (advance it, grow memory if needed), set the object's start bit and count the bytes toward `$gc_due`; the first allocation to start in a new 8 MiB stretch first takes that stretch's map chunk (128 KiB, permanent) from the heap. Trap if `n` > 0x40000000 (as unsigned) or growth fails |
| `alloc_perm` | `(n) -> addr` | as `alloc`, and the block is recorded as one the collector never frees (the stack, the input buffer); not counted toward `$gc_due`. Error 16 after 640 of them |
| `alloc_cont` | `(n) -> addr` | `n` more bytes continuing the block allocated last, with no start bit of their own; 0 if a map chunk would have to come between |
| `root_add` | `(v) ->` | cons `v` onto `$gc_roots` |
| `root_remove` | `(cell) -> ok` | take `cell`, a pair `root_add` put on `$gc_roots` (`roots_head` returns the latest), off the list; 1 if removed, 0 if absent. Its contents may be freed by the next collection (DR-0058) |
| `roots_head` | `() -> v` | the head of `$gc_roots` |
| `heap_used` | `() -> bytes` | `$hp - HEAP_START` (map chunks after stretch 0 included) |

Unit 030, pairs:

| function | signature | meaning |
|---|---|---|
| `cons` | `(a d) -> pair` | allocate 16 bytes, store, return `addr \| 4` |
| `car` | `(p) -> v` | trap unless `is_pair` |
| `cdr` | `(p) -> v` | trap unless `is_pair` |
| `set_car` | `(p v) -> p` | trap unless `is_pair` |
| `set_cdr` | `(p v) -> p` | trap unless `is_pair` |

Unit 040, symbols:

| function | signature | meaning |
|---|---|---|
| `obj_type` | `(v) -> t` | header & 0xFF; trap unless `is_obj` |
| `obj_len` | `(v) -> n` | header >> 8; trap unless `is_obj` |
| `is_symbol` | `(v) -> 0/1` | `is_obj` and type 1 |
| `make_symbol` | `(src len) -> sym` | copy `len` bytes from `src` into a new symbol (not interned) |
| `symbol_copy` | `(sym dst) -> len` | copy the name to `dst`; trap unless symbol |
| `intern` | `(src len) -> sym` | the symbol with that name, creating and recording it in `$symtab` if absent |

Unit 042, strings (DR-0049; implemented, 148 assertions in `seed/tests/042-strings.cases`).
It sits after the symbols unit and before the reader, which calls `make_string`.
`src` is an address and `len` a raw integer; `string_length` and `string_ref` take and give values:

| function | signature | meaning |
|---|---|---|
| `utf8_valid` | `(src len) -> 0/1` | the `len` bytes at `src` are well-formed UTF-8 |
| `is_string` | `(v) -> 0/1` | heap object of type 4 |
| `make_string` | `(src len) -> s` | copy `len` bytes from `src` into a new string; trap with error 13 unless `utf8_valid`; trap if `len` > 0xFFFFFF |
| `string_length` | `(s) -> v` | the byte count as a fixnum; trap with error 11 unless a string |
| `string_ref` | `(s i) -> v` | the byte at the fixnum `i`, as a fixnum; trap with error 11 unless a string, error 2 unless `i` is a fixnum, error 12 unless `i` is below the length (these two take values, as `bytevector_length` and `bytevector_ref` do, so a compiled module can import them) |
| `string_copy` | `(s dst) -> len` | copy the bytes to `dst`; trap unless a string |
| `string_append` | `(args) -> s` | a new string holding the strings of the list `args` one after another, `""` for `()`; trap with error 10 unless a proper list, error 11 on a non-string, error 12 if the result is longer than 0xFFFFFF |
| `string_to_bytevector` | `(s) -> bv` | a new bytevector with the same bytes; trap unless a string |
| `bytevector_to_string` | `(bv) -> s` | a new string with the same bytes; trap with error 11 unless a bytevector, error 13 unless UTF-8 |

Unit 045, compiled procedures (`seed/tests/045-compiled.cases`). `code`, `n` and
`i` are raw integers, not fixnums:

| function | signature | meaning |
|---|---|---|
| `is_compiled` | `(v) -> 0/1` | heap object of type 3 |
| `make_compiled` | `(code n) -> f` | a new one with `n` captured values, all `unspecified`; trap if `n` > 0xFFFFFF |
| `compiled_code` | `(f) -> code` | the function table index; trap unless compiled |
| `compiled_ref` `compiled_set` | `(f i)` `(f i v)` | captured value `i`; trap unless compiled and `i` < `n` |

Unit 046, records and methods (DR-0051; implemented, `seed/tests/046-records.cases`; the printer's record
case is in `060-printer.cases`). It sits after the compiled procedures and before the reader and
printer, since `print` shows records. Every argument and result is a value, as with the string
functions, so a compiled module can import them; an index or count is a fixnum, and an address
never appears. A descriptor `t` is the pair of the heap section above.

| function | signature | meaning |
|---|---|---|
| `make_type` | `(name key) -> t` | a new descriptor; trap with error 11 unless `name` is a symbol, error 2 unless `key` is a fixnum |
| `type_same` | `(a b) -> 0/1` | the names are `eq` and the keys are `eq`; trap with error 11 unless both are descriptors (a pair with a symbol car and a fixnum cdr) |
| `is_record` | `(v) -> 0/1` | heap object of type 5 |
| `make_record` | `(t n) -> r` | a new record of type `t` with `n` fields, all `unspecified`; trap with error 11 unless `t` is a descriptor, error 2 unless `n` is a fixnum, error 12 unless 0 <= `n` <= 0xFFFFFF |
| `record_type` | `(r) -> t` | the descriptor; trap with error 11 unless a record |
| `record_length` | `(r) -> n` | the field count as a fixnum; error 11 unless a record |
| `record_is` | `(r t) -> 0/1` | `r` is a record whose type is the same as `t`; 0 for any other value, so it never traps on `r` (`Point?`); error 11 unless `t` is a descriptor |
| `record_ref` | `(r t i) -> v` | field `i` of `r`, read as type `t` (`Point-x`): error 11 unless `r` is a record whose type has the name of `t`, error 23 when the name is the same and the key is not, error 2 unless `i` is a fixnum, error 12 unless 0 <= `i` < length |
| `record_set` | `(r t i v) -> unspecified` | the same checks, then stores `v` (`set-Point-x!`) |
| `method_define` | `(g t proc) -> unspecified` | add `(t . proc)` to the entries of the generic `g`, making the entry for `g` if there is none; an entry whose type is the same as `t` is replaced, in place, so a reload keeps the order; error 11 unless `g` is a symbol and `t` a descriptor, error 6 unless `proc` is a closure or compiled procedure |
| `method_find` | `(g r) -> proc` | the procedure of the entry of `g` whose type is the same as the type of `r`; error 22 (value `(g r)`) if there is none, or if `r` is not a record; error 23 (value `r`) if none matches but an entry has a type with the same name as `r`'s and a different key |
| `method_has` | `(g r) -> 0/1` | 1 exactly when `method_find` would return; never traps on `r` (an interface check, `Name?`, is the `and` of this over its methods) |
| `method_remove_type` | `(name) -> n` | remove every entry, of every generic, whose type has the name `name` (a symbol), whatever its key; `n` is the number removed, a fixnum; empty generic entries are dropped. The loader calls it for each type of a module it unloads (DR-0044) |

There are no evaluator primitives for records: `record`, `interface` and `method` are forms of
the compiler (DR-0051), and the seed's 512-byte primitive name table has no room for nine more names.
`print` shows a record as `#<` then its qualified name, then each field as a space and `print` of
the field, then `>`, so `#<Geo.Point 1 2>`; the reader cannot read it back. `eq?` is identity.
A generic procedure is an ordinary compiled procedure that calls `method_find` with its own name
and its first argument, then calls the result with all its arguments, so unit 046 holds no call
path. Nothing here is collected; a collector traces the descriptor and every field (DR-0006).
The names are not importable by compiled modules until the compiler uses them (see "What a module may import").

Unit 050, reader. The reader reads from `$rp` to `$re`:

| function | signature | meaning |
|---|---|---|
| `read_init` | `(len) -> ` | `$rp = INBUF`, `$re = INBUF + len` |
| `peek` | `() -> c` | the next byte, or -1 at the end |
| `skip_ws` | `() -> ` | skip spaces, tabs, CR, LF and `;` comments to end of line |
| `is_delim` | `(c) -> 0/1` | -1, space, tab, CR, LF, `(`, `)`, `;` or `"` (DR-0049: a symbol ends at a quote, so `f"x"` is the symbol `f` and a string) |
| `is_digit` | `(c) -> 0/1` | `0`-`9` |
| `read_string` | `() -> s` | after the opening `"` has been consumed; reads to the closing `"` and gives a string (DR-0049). Escapes: `\"` `\\` `\n` `\t` `\r` `\0`, `\xHH` (two hex digits, a byte below 0x80), `\u{H...}` (1 to 6 hex digits, a code point that is not a surrogate and is at most 10FFFF, written as its UTF-8). A raw newline and any other byte are kept as they are. Trap with error 13 at the end of input before the closing quote, on any other escape, or if the result is not UTF-8 |
| `read_atom` | `() -> v` | an integer (optional `+`/`-` then digits only); `true` or `false` for exactly `#t` or `#f`; else a symbol; a fixnum outside the 63-bit range traps |
| `read_list` | `() -> v` | after `(` has been consumed; reads to the matching `)`; a lone `.` makes the next form the tail, as in `(a . b)`; trap at end of input, or unless the dot has a form before it and exactly one after it |
| `read` | `() -> v` | one form, where a `"` starts a string (`read_string`); `eof` (26) at end of input; trap on `)` with no `(`, or a lone `.` outside a list. `...` and `.a` are symbols |

Unit 060, printer. The printer writes to `$op`:

| function | signature | meaning |
|---|---|---|
| `out_reset` | `() -> ` | `$op = OUTBUF` |
| `out_len` | `() -> n` | `$op - OUTBUF` |
| `out_byte` | `(c) -> ` | append a byte; trap if the buffer is full |
| `print_int` | `(n) -> ` | decimal, `-` for negatives |
| `print` | `(v) -> ` | fixnum, symbol, list `(a b)`, dotted tail `(a . b)`, `()`, `#t`, `#f`, `#u8(1 2 3)` for a bytevector (the reader cannot read it back), a string as `"..."` with `\"` `\\` `\n` `\t` `\r` for those characters, `\xHH` for any other byte below 0x20 and for 0x7F, and every other byte as it is, so the reader reads it back, a record as `#<Geo.Point 1 2>` (DR-0051, unit 046; the name of its type, then each field, the reader cannot read it back), `#<closure>` (a compiled procedure too), `#<macro>`, `#<primitive>`, `#<unspecified>`, `#<eof>`; trap on anything else |
| `is_macro` | `(v) -> 0/1` | a closure whose fourth cell word is 1 |

Unit 070, entry:

| function | signature | meaning |
|---|---|---|
| `read_print` | `(len) -> outlen` | read the first form from `len` bytes at INBUF and print it; returns the number of bytes in OUTBUF (0 for empty input) |

## Evaluator

This section is implemented and tested. The tags above are
unchanged; the evaluator only fills the slots they reserved.

### New values

| value | encoding |
|---|---|
| `unspecified` | immediate 34 (`0x22`); result of `define`, `set!`, a body-less `begin` |
| `unbound` | immediate 42 (`0x2A`); what a global cell holds before the global is defined (DR-0014). No Lisp expression gives it |
| primitive | immediate `(id << 8) \| 0x42`; `id` indexes the primitive table; no allocation |
| closure | tag `110`: `address \| 6`; cell at `address`: `params` (list of symbols), `body` (non-empty list of forms), `env`, `0` |
| macro | a closure cell whose fourth word is `1` |
| bytevector | heap object type 2; header length is the byte count; bytes follow the header (see Primitives) |
| record | heap object type 5 (DR-0051, see Heap objects); evaluates to itself |

### Environments

An environment is an association list of `(symbol . value)` pairs, searched
front to back with `eq`. `nil` is the empty local environment. Globals live in
`$genv`, an alist searched after the local environment is exhausted.

- A binding is a pair, so `set!` is `set_cdr` on it and closures that share a
  binding see each other's changes.
- `define` is allowed at top level only (local environment `nil`). It updates the
  binding in `$genv` if one exists, else conses a new one on the front. Because
  closures never copy `$genv`, a function can refer to a global defined later.
- `lambda` captures the current local environment.
- A call extends the closure's environment with one new pair per parameter. If
  that would leave it `nil` (no parameters, closure made at top level), it gets
  the placeholder binding `(nil . nil)`, so a body is never mistaken for top level.
- Lookup of an unbound symbol traps. `set!` of an unbound symbol traps. A
  global whose binding holds `unbound` is unbound; `define` fills it.

### Special forms

`quote`, `if`, `lambda`, `define`, `define-macro`, `set!`, `let`, `begin`. They are recognised by
`eq` against pre-interned symbols, so a local binding does not shadow them.
`(define (f a b) body...)` is rewritten to `(define f (lambda (a b) body...))`.
`(let ((a x) (b y)) body...)` is rewritten to `((lambda (a b) body...) x y)`, which
allocates. A parameter list is `(a b)`, `(a b . rest)` or a lone symbol; the
rest parameter is bound to a new list of the arguments left over. `lambda` and
`define` trap on anything else. `if` without an else gives `unspecified`. Anything that is not
`#f` is true, including `nil` and `0`.

### Macros

`(define-macro (name p ...) body...)` binds `name` globally to a macro. It is
allowed at top level only, and the parameter list is as for `define`, so
`(name p . rest)` takes a body of any length. It gives `unspecified`.

When the operator of a call turns out to be a macro, the operand forms are not
evaluated. They are bound to the parameters as they are, the body runs, and the
value it returns is evaluated in the environment of the call. A form in tail
position stays in tail position. A macro is expanded every time the call is
evaluated, and expansion is not hygienic: names in the result mean whatever they
mean where the macro was used. `apply` of a macro traps.

Not in this tier: `and`, `or`, `cond`, `letrec`, internal `define`, `call/cc`,
quasiquote.

### Machine

A CEK-style loop over an explicit stack. No evaluator function recurses on the
Wasm call stack, so depth is limited by the stack region, not the host, and a
tail call does not grow the stack.

Registers (globals): `$ex` expression, `$env` local environment, `$val` last
value, `$sp` next free stack word, `$stack_base`, `$stack_limit`, `$genv`.
`eval_init` allocates the stack region from the heap with `alloc` (65536 words
of 8 bytes, 512 KiB), so the existing memory map and the addresses in the tier 1 case files do
not move. Overflow traps.

A frame is a run of words with a raw (untagged) kind on top, pushed as shown
(first listed is deepest):

| kind | value | words (deepest first) | when `$val` returns to it |
|---|---|---|---|
| `K_HALT` | 0 | | stop; the answer is `$val` |
| `K_IF` | 1 | `env then else` | choose `then` or `else`, restore `env`, eval it |
| `K_SEQ` | 2 | `env rest` | `rest` is non-empty: if one form is left, pop the frame and eval it (tail position), else keep the frame with `rest = cdr rest` and eval `car rest` |
| `K_ARGS` | 3 | `env todo done` | `todo` is the forms not yet started and `done` the values so far, newest first. Restore `env`, cons `$val` onto `done`; if `todo` is empty, reverse and apply, else push the frame again with `cdr todo` and eval `car todo` |
| `K_DEF` | 4 | `name` | bind `name` to `$val` in `$genv`; `$val = unspecified` |
| `K_SET` | 5 | `env name` | `set_cdr` the binding of `name`; `$val = unspecified` |
| `K_EXPAND` | 6 | `env` | `$val` is what a macro returned: restore `env` and eval it |

Evaluating `$ex` in `$env`: a fixnum, boolean, `nil`, `eof`, `unspecified`,
closure or primitive is its own value; a symbol is looked up; a pair is a special
form if its head is one, else a call. A call pushes `K_ARGS` with `todo` = the operands
and `done` = `()`, then evaluates the operator; operator and operands go left to right.
If the operator is a macro, the `K_ARGS` step pushes `K_EXPAND` and enters the
macro with `todo` as its arguments.

Apply, with `done` reversed into `f a1 ... an`:

- the primitive `apply`: `f` becomes `a1` and the arguments become `a2 ... an-1`
  followed by the elements of the list `an`; then apply again. It is a loop, so
  `(apply apply ...)` does not recurse, and a tail call through `apply` is still
  a tail call.
- the primitive `eval`: `$ex` becomes `a1`, `$env` becomes empty, and `a1` is
  evaluated. No frame is pushed.
- any other primitive: dispatch on `id`, `$val` = the result.
- closure: the arguments must fit the parameters (trap otherwise); `$env` = the closure's env extended
  with the parameters; evaluate the body as `K_SEQ`.
- anything else, a macro included: trap.

The frame is popped before the body of a call, a `K_IF` branch or the last form of
a `K_SEQ` is evaluated. That is the whole of tail-call elimination.

### Functions

Unit 080, environments (implemented, 110 assertions in `seed/tests/080-env.cases`; `find_binding` is an internal helper):

| function | signature | meaning |
|---|---|---|
| `env_lookup` | `(sym env) -> binding` | the `(sym . value)` pair, searching `env` then `$genv`; trap if unbound |
| `global_cell` | `(sym) -> cell` | the `(sym . value)` pair of the global `sym`, made holding `unbound` if there is none; trap unless symbol |
| `global_ref` | `(cell) -> v` | the cell's value; error 5 if `unbound` |
| `global_set` | `(cell v) -> unspecified` | `set!` of a global: error 5 if `unbound` |
| `env_extend` | `(params args env) -> env` | one pair per parameter, the rest parameter included; trap on too few or too many arguments |
| `check_params` | `(params) -> ` | trap unless `params` is a symbol or a list of symbols ending in nil or a symbol |
| `global_define` | `(sym v) -> ` | update or add the binding in `$genv` |
| `global_bind` | `(cell) -> ` | make `cell`, a `(sym . value)` pair, the binding of `sym`; a name already bound takes the new cell (DR-0039); trap unless a pair with a symbol in its car |
| `global_unbind` | `(sym) -> ` | remove the binding of `sym`; nothing if there is none; trap unless symbol |
| `list_reverse` | `(l) -> l` | new list, order reversed; trap on a non-list |
| `list_length` | `(l) -> n` | trap on an improper list |
| `check_len` | `(form min max) -> ` | trap unless `form` is a proper list of length `min` to `max` |

Unit 090, stack (implemented, 51 assertions in `seed/tests/090-stack.cases`):

| function | signature | meaning |
|---|---|---|
| `stack_alloc` | `(words) -> ` | allocate a region of that many words from the heap and make it empty; trap if `words` is 0 or above 0x1000000 |
| `stack_init` | `() -> ` | `stack_alloc 65536` (512 KiB) |
| `stack_depth` | `() -> n` | words currently on the stack; a word is 8 bytes and holds a value or a raw number |
| `stack_reset` | `(depth) -> ` | clear the error and cut the stack back to `depth` words; trap (error 15) if it holds fewer |
| `push` | `(w) -> ` | store at `$sp`, advance; trap at the limit (and before any `stack_alloc`) |
| `pop` | `() -> w` | retreat and load; trap when empty (and before any `stack_alloc`) |

Unit 092, tier 2 functions (implemented, `seed/tests/092-tier2.cases`). It holds
`check_fix` and `fix63` too, which unit 095 uses:

| function | signature | meaning |
|---|---|---|
| `is_bytevector` | `(v) -> 0/1` | heap object of type 2 |
| `make_bytevector` | `(length fill) -> bv` | arguments are fixnums |
| `bytevector_length` `bytevector_ref` `bytevector_set` | `(bv)` `(bv i)` `(bv i byte)` | as the primitives |
| `bit_and` `bit_or` `bit_xor` `arithmetic_shift` | `(a b) -> v` | the fixnum result |
| `symbol_bytes` | `(sym) -> bv` | a new bytevector of the name; trap unless symbol |
| `bytevector_to_symbol` | `(bv) -> sym` | the interned symbol whose name is the bytes (DR-0051); trap with error 11 unless a bytevector, error 12 if it is empty. Any bytes are a name, as `intern` takes them |
| `list_append` | `(args) -> v` | `args` is the list of lists |
| `apply_spread` | `(args) -> l` | `(a b (c d))` to `(a b c d)`; trap unless non-empty and ending in a proper list |

Unit 093, input and output (implemented, `seed/tests/093-io.cases`; DR-0007). The module
imports only `fd_read` and `fd_write` from `wasi_snapshot_preview1`.

| function | signature | meaning |
|---|---|---|
| `read_datum` | `() -> v` | the next form of the input being read, or the end-of-file object |
| `is_eof` | `(v) -> 0/1` | `v` is the end-of-file object |
| `write_bytes` | `(bv) -> v` | the bytes to standard output (fd 1) |
| `write_value` | `(v) -> v` | `v` as `print` shows it, to standard output (fd 1), with no newline |
| `write_error` | `(v) -> v` | the same to standard error (fd 2) (DR-0038) |
| `write_string` | `(s) -> v` | the string's bytes to standard output (fd 1), no quotes (DR-0049); error 11 unless a string |

The program and its data share one input: `(read)` takes the form that follows the
one being evaluated.

Unit 095, primitives (implemented, `seed/tests/095-prims.cases`). It sits before the
evaluator so that `apply` can call it and every unit gate builds on its own. A primitive
value is `(id << 8) | 0x42`; the id is the position of the name in the table at 0x7F00:

| id | name | args | id | name | args |
|---|---|---|---|---|---|
| 0 | `+` | 2 | 10 | `car` | 1 |
| 1 | `-` | 2 | 11 | `cdr` | 1 |
| 2 | `*` | 2 | 12 | `null?` | 1 |
| 3 | `quotient` | 2 | 13 | `pair?` | 1 |
| 4 | `remainder` | 2 | 14 | `number?` | 1 |
| 5 | `=` | 2 | 15 | `symbol?` | 1 |
| 6 | `<` | 2 | 16 | `not` | 1 |
| 7 | `>` | 2 | | | |
| 8 | `cons` | 2 | | | |
| 9 | `eq?` | 2 | | | |

The string set (DR-0049; implemented, `seed/tests/095-prims.cases`; ids 37 to 43, after `write-error`; the
name table at 0x7F00 holds them too, the whole table staying under its 512 bytes, about 420 used):

| id | name | args | meaning |
|---|---|---|---|
| 37 | `string?` | 1 | `#t` for a string |
| 38 | `string-length` | 1 | the byte count; error 11 unless a string |
| 39 | `string-byte-ref` | 2 | the byte at an index, a fixnum; error 11, error 12 out of range |
| 40 | `string-append` | any | a new string (`string_append`); `(string-append)` is `""` |
| 41 | `string->bytevector` | 1 | a new bytevector with the bytes |
| 42 | `bytevector->string` | 1 | a new string; error 13 unless UTF-8 |
| 43 | `write-string` | 1 | the bytes to standard output, no quotes (`write_bytes` of the bytes); error 11 unless a string |

One more (DR-0051; ids 44, after `write-string`, the name table about 440 of its 512 bytes):

| id | name | args | meaning |
|---|---|---|---|
| 44 | `bytevector->symbol` | 1 | the interned symbol with those bytes (`bytevector_to_symbol`), the mirror of `symbol->bytevector`; error 11 unless a bytevector, error 12 if it is empty |

A string evaluates to itself. `write-bytevector` still takes only a bytevector. `eq?` on
strings is identity.

The tier 2 set:

| id | name | args | id | name | args |
|---|---|---|---|---|---|
| 17 | `make-bytevector` | 1 or 2 | 23 | `bitwise-xor` | 2 |
| 18 | `bytevector-length` | 1 | 24 | `arithmetic-shift` | 2 |
| 19 | `bytevector-u8-ref` | 2 | 25 | `list` | any |
| 20 | `bytevector-u8-set!` | 3 | 26 | `length` | 1 |
| 21 | `bitwise-and` | 2 | 27 | `append` | any |
| 22 | `bitwise-or` | 2 | 28 | `apply` | 2 or more |
| | | | 29 | `bytevector?` | 1 |
| | | | 30 | `symbol->bytevector` | 1 |
| 31 | `read` | 0 | 33 | `write-bytevector` | 1 |
| 32 | `eof-object?` | 1 | 34 | `write` | 1 |
| | | | 35 | `eval` | 1 |
| | | | 36 | `write-error` | 1 |

Arithmetic and comparison take fixnums only and trap otherwise; a result outside the
63-bit range traps (open question 3: trap, not wrap). Division by zero traps.
`quotient` truncates toward zero and `remainder` has the sign of the dividend. The
number of arguments must be as in the table, else trap. The arithmetic and comparison
primitives are not variadic.

- `(make-bytevector n fill)`: `n` from 0 to 0xFFFFFF, `fill` a byte (0 to 255),
  0 when omitted. Bytes and indexes are fixnums; an index must be below the length.
  `bytevector-u8-set!` gives `unspecified`. A bytevector evaluates to itself.
- `bitwise-and`, `-or`, `-xor` work on the two's complement form; they cannot overflow.
- `(arithmetic-shift n count)`: left for a positive `count`, right (keeping the sign)
  for a negative one. A left shift that leaves 63 bits traps.
- `(symbol->bytevector s)` is a new bytevector holding the bytes of the name of `s`.
- `(list ...)` is a new list. `(append l ...)` copies every argument but the last,
  which is shared and may be any value; `(append)` is `()`.
- `(apply f a ... list)`: the last argument must be a proper list; the arguments
  `f` receives are newly made, so `(apply list l)` is not `l`. `call_prim` with id 28
  traps, because only the evaluator can call a procedure.
- `(eval form)` evaluates `form` in the global environment, whatever the local
  environment of the call, so a `define` or `define-macro` given to it is at top
  level (DR-0011). In tail position it adds no frame. `call_prim` with id 35 traps.

| function | signature | meaning |
|---|---|---|
| `prim_value` | `(id) -> v` | `(id << 8) \| 0x42` |
| `prim_id` | `(v) -> id` | trap unless `is_primitive` |
| `make_bool` | `(x) -> v` | `true` if `x` is non-zero, else `false` |
| `num_add` `num_sub` `num_mul` `num_quotient` `num_remainder` | `(a b) -> v` | the fixnum result |
| `num_eq` `num_lt` `num_gt` | `(a b) -> v` | `true` or `false` |
| `call_prim` | `(id args) -> v` | apply primitive `id` to the evaluated argument list; ids 17 and up go to the internal `call_prim2` |
| `bind_primitives` | `() -> ` | `global_define` every name in the table |

Unit 100, evaluator (steps 1 to 3 implemented, `seed/tests/100-eval.cases`
plus the language-level cases in `120-main.cases`, which cover `define`, `set!` and `let`):

| function | signature | meaning |
|---|---|---|
| `eval_init` | `() -> ` | `stack_init`, `$genv = nil`, intern the special form names, `bind_primitives` |
| `make_closure` | `(params body env) -> v` | allocate the 32-byte cell, return `addr \| 6` |
| `closure_params` `closure_body` `closure_env` | `(c) -> v` | the cell's fields; trap unless `c` is a closure |
| `eval` | `(expr) -> v` | run the loop to `K_HALT` and return `$val`; needs `eval_init` first |

`apply(f, args)` and the step functions (`step_eval`, `step_return`, `run_body`,
`eval_call`, `eval_lambda`, ...) are internal. `apply` returns the next machine mode
rather than a value. A call to anything that is not a primitive or a closure traps.

Unit 120, entry (implemented, `seed/tests/120-main.cases`; `eval_print` calls `eval_init` itself when no stack exists):

| function | signature | meaning |
|---|---|---|
| `_start` | `() -> ` | the WASI entry: `eval_init`, read all of standard input into the heap, then evaluate each form in turn; prints nothing of its own |
| `eval_print` | `(len) -> outlen` | read every form in `len` bytes at INBUF, evaluate each in turn, print the last value into OUTBUF (nothing for `unspecified`); returns the byte count. The stack is not emptied: after a trap the host calls `stack_reset` |

`print` is extended: closures print as `#<closure>`, primitives as `#<primitive>`.

### Evaluator limits

- Environment lookup is linear. Interning is already linear.
- Errors are traps; there are no condition values, so a program cannot
  catch its own error.
- GC (when it comes) does not move objects (DR-0006). It scans every word of
  `$stack_base .. $sp` and ignores any that does not point into the heap. The
  raw words there, frame kinds and counts, are below `HEAP_START`, so no frame
  has to be recognised (DR-0016). A count that reaches `HEAP_START` would break
  this.
- `let` allocates a closure cell and an argument list for every evaluation.

### Answered questions

1. Macros. **Answered 2026-12-16:** a closure whose fourth cell word is 1 (it
   is 0 for a procedure); no new tag or heap type. **Built 2026-12-16** with
   `define-macro` as the defining form.
2. Errors. **Answered 2026-12-16:** errors stay traps (no catch frame), but
   before trapping the seed stores an error code and the offending value in two
   globals the host can read. **Built 2026-12-16** (see Errors).
3. Overflow. **Answered 2026-12-16:** overflow traps, as built; the width became
   63 bits on 2026-12-17 (DR-0037).
4. Stack. **Answered 2026-12-16:** it stays allocated from the heap.
5. `define` in a procedure with no parameters. **Answered 2026-12-16:** refused,
   like any other body (built).

## Calling procedures (DR-0008, DR-0010, DR-0012)

The seed exports its function table as `table`, 8192 slots. Slot 0 is the error
reporter, slot 1 runs a closure and slot 2 a primitive. A compiled module puts its
procedures from slot `code_base`, an exported constant global (3), with an element
segment at that imported global. Only one compiled module can be loaded at a time
this way; it does not call `slots_reserve`, so it must not share an instance with
modules that do (DS-0001).

Every procedure in slots 1 and up has the Wasm type `(self argc) -> value`, with
`self` and the value `i64` and `argc` `i32`. The
caller pushes `argc` arguments with `push`, first one deepest, and calls. The
callee removes them before it returns or before it replaces them for a tail call.

A compiled call site calls slot `code_of(f)` with `self` = `f`:

| function | signature | meaning |
|---|---|---|
| `code_of` | `(f) -> slot` | the slot that runs `f`; error 6 unless `f` is a procedure |
| `slots_reserve` | `(n) -> first` | the first run of `n` slots given back by `slots_release`, else the next `n` unused slots counting from `code_base`; error 16 if the table has not that many left (DR-0058) |
| `slots_release` | `(first, n) ->` | give `n` slots back (DR-0058): each table entry becomes null, so a stale call traps with an uninitialised element instead of running old code. The range must lie in `[code_base, slot_next)`, else error 16. Releasing a free slot again is harmless. Free slots are a permanent 1 KiB bitmap (allocated by the first release), so neighbouring ranges coalesce on their own; a run freed at the top lowers `slot_next`. `slot_next` is an exported global. `slot_calls`, `slot_last` and `slot_last_n` (exported globals) count the `slots_reserve` calls and give the latest range, which the host reads around a module's `_init` (the range need not end at `slot_next` once slots are reused) |
| `rt_init` | `() -> ` | what `_start` and a compiled module do first: `eval_init`, errors to standard error. After it, the first `read_datum` reads all of standard input; `_start` reads it at once, since it is the program |

The evaluator's `apply` calls a compiled procedure the same way. A closure or
primitive reached from compiled code runs the evaluator on top of the frames
already on the stack. Compiled and evaluated procedures that keep tail calling
each other, and compiled code that loops through `apply`, grow the Wasm stack.

The build writes two files from the same units (DR-0013). `seed.wasm` has `_start`
and runs a program by itself. `runtime.wasm` is the same without that export, and
is what a compiled module imports, under the name `rl`:

    wasmtime run --preload rl=build/runtime.wasm module.wasm

`compiled_calls_test.go` checks all this with a hand-written module,
`testdata/calls.wat`.

| function | signature | meaning |
|---|---|---|
| `arity_error` | `(argc) ->` | error 7; the value is the list of the `argc` arguments, which are still on the stack. Never returns |

## Collector (DR-0057)

Unit 097 is the mark phase and the sweep. `$gc_poll` starts a collection at a safe point: when `$gc_due` is set, `$gc_on` is 1 and `$gc_hold` is 0. The evaluator's `run` calls it before each step. Every compiled function calls it too, after its live values are pushed (the entry check, DR-0057 step 5), and a loadable module's `_init` ends by giving the collector one list of its cells and constants with `root_add`. `gc_collect` runs one when the host asks.

| function | signature | meaning |
|---|---|---|
| `gc_mark` | `() -> ok` | mark every object reachable from the roots: `$symtab`, `$genv`, `$methods`, `$ex`, `$env`, `$val`, `$err_value`, `$gc_roots`, and every word of the explicit stack that looks like a pointer to an object (conservatively, DR-0016). The mark bitmap (one bit per 8 bytes from `HEAP_START`) and the mark stack are scratch above `$hp`, which is heap again after the collection; the bitmap stays until the next `gc_mark`. Permanent blocks are marked first. Returns 1, or 0 if the scratch memory could not be had (nothing may be freed after a 0). Call it only where the probe says it is safe |
| `gc_is_marked` | `(v) -> 0\|1` | whether the object `v` points to was marked by the last `gc_mark`; 0 before the first |
| `gc_sweep` | `() -> freed` | right after a `gc_mark` that returned 1: free every unmarked object and return the bytes freed (0 if there was no mark). Each run of unmarked objects becomes one block with one start bit, on a free list; a run that reaches `$hp` lowers `$hp` instead. The lists are rebuilt from nothing each time. Memory above `$hp` is zeroed again (the scratch of the mark and the old tail), so it is always zero. Sets `gc_freed`, `gc_live` (marked bytes, permanent blocks not counted), clears `gc_since` and `gc_due`, and sets `gc_limit` to the larger of 1 MiB and `gc_live` |
| `gc_collect` | `() -> ok` | `gc_mark` then `gc_sweep`; 1 if it ran, 0 if the scratch could not be had |

**Slot bitmap (DR-0058).** The first `gc_mark` takes a permanent 1 KiB block, one bit per table slot. Each `gc_mark` clears it and sets the bit of the code slot of every compiled procedure it marks; `slot_marked(slot)` reads it (0 for a slot out of range). The host uses it to see whether any live value still reaches a retired module's procedures. `gc_count` (exported global) counts the collections that have swept; the host stamps a retired module with it.

**Switches.** `gc_on` (exported global, 0 at start) turns collection on; the host sets it at start-up unless `Config.NoGC` says otherwise, so a session collects by default. `gc_hold` (exported, 0 at start) is a count the host raises while a Go function runs: Go holds values the collector cannot see, so there is no collection until the count is back to 0. The host also calls `gc_collect` between calls (`Eval`, `Apply`, `RunMain`) when `gc_due` is set, and calls `root_add` for every record type descriptor it makes.

**Free lists.** 32 lists for exact sizes (8 to 256 bytes in steps of 8) and one for larger blocks, with the heads at `0x8900` (list 0 is the large one). A free block's first word (an `i64`) is `0xFF` in its low byte and the address of the next block on the list (shifted left 8); a block of more than 256 bytes has its size at `+8`. `alloc` takes from the exact list for its size, then splits the smallest larger exact block, then the first large block that fits, then bumps `$hp`; a block taken from a list is zeroed, and a split leaves the rest on its list with a start bit. `alloc_perm` always bumps. `gc_freed`, `gc_live`, `gc_since`, `gc_limit` and `gc_due` are exported globals.

A word is taken for a pointer only when its low three bits are 000, 100 or 110, its high 32 bits are 0, it lies in `[HEAP_START, $hp)`, an object starts at its address (the start bit) and the object has the size its tag or header says (no start bit inside it). A pair needs 16 bytes, a closure 32, a symbol, string or bytevector `align8(4 + length)`, a compiled procedure `8 + 8 * length`, a record `16 + 8 * length`. Anything else (a stale word, a fixnum that looks like an address, a free block) is ignored. Marking a block of more than a few words checks the start bits of every 8 bytes of it, so a 16 MiB string costs about two million checks per collection.

## Compiled modules (DR-0014 to DR-0021)

A module starts with `rt_init`, then runs the source's top-level forms in order.

**Globals.** At start-up the module gets one `global_cell` for each global it
names and keeps it in a Wasm global. It reads with `global_ref` and does `set!`
with `global_set`. A `define` writes the cell with `set_cdr`.

**Primitives.** A call whose operator is the name of a primitive is a direct
runtime call when the name is not bound locally, the source never gives it a
top-level `define` or `set!`, and the number of arguments is one the primitive
takes. `apply` and `eval` are always ordinary calls. Every other use of the name
goes through the global cell.

**The stack.** Compiled code pushes each live value and pops the same number
before it returns; it keeps the working copy in a Wasm local. There is no frame
marker. A local that is `set!`, captured or not, is held in a box (a pair), so
the stack copy never goes stale. `self` is a live value: a procedure that reads
a capture after it may have allocated or called keeps `self` on the stack, since
a tail caller has dropped its frame. A tail call pops the new arguments into locals,
drops the frame and pushes them again.

**Constants.** Each symbol and quoted list is built once, at start-up, and kept
in a Wasm global; each quoted list is also pushed and never popped. The bytes of
symbol names are an active data segment at `0x100`, so together they are at most
16 KiB.

**Errors.** `global_ref` and `global_set` report an unbound global, and a
prologue that sees the wrong `argc` calls `arity_error`.

**Macros.** In the place of each `define-macro` the module calls `eval` on the
quoted form.

### Loadable modules (DS-0001, DR-0040 to DR-0043)

A module compiled in `compile` mode (not `build`) is loaded into a running
session. It does not start the runtime, so it never calls `rt_init`, and it
exports `_init` in place of `_start`. All of these are fixed by the compiler:

| export | meaning |
|---|---|
| `_init` | `() ->`: reserve table slots, make the module's cells, build its constants, run its `begin` body, and last bind its exports as `Module.name` |
| `_main` | `() ->`, only for a module that defines `main`: call `main` and drop the value. The engine calls it to run the module as a program (DR-0042) |
| `_key` | an `i32` global, the interface key (DR-0041) |

The export order is `_init`, `_main` when there is one, `_key`. `main` is
private: it is not exported by name, is not in the symbol form and does not
change the key. Exporting it, or defining it as anything but a procedure of no
arguments, is a compile error (`main-exported`, `bad-main`). A module that
imports the names below is a module in this sense; the table slots it reserves
come from `slots_reserve` and it binds exports with `global_bind`.

The compiler writes to standard output the symbol form and then the Wasm module
(DR-0040). The form is `(symbols name (key k) (imports (name key) ...)
(exports entry ...))`; the Go command splits the stream at the first
`00 61 73 6D`. An importer's compile reads the symbol forms of its imports ahead
of its own module, found through `rl.imports` (DR-0043).

An entry of `exports` is `(name)`, `(name n)` or `(name n rest)` (at least `n`). The module may be virtual
(DR-0050): its form is written by the host's registry, with `(imports)` and a key hashed from its name and its
`name/argc` pairs, and no `.wasm` or `.symb` file exists. A virtual export is a compiled procedure whose slot
holds a host function of the usual `(self argc) -> value` type, so a call site cannot tell it from any other.

### Records, methods and interfaces (DR-0051; built through pass 3)

These are fixed by the compiler when it learns the forms; unit 046 gives the runtime.

- **`(record Name field ...)`** in module `M`: at `_init` the module makes the descriptor
  `(M.Name . key)` with `make_type`, where `key` is a hash of the field names in order, and keeps it
  in a Wasm global. It defines `make-Name` (one argument per field, in order, by `make_record` and
  `record_set`), `Name?` (`record_is`), `Name-f` (`record_ref`) and `set-Name-f!` (`record_set`) for
  each field `f`. They are ordinary definitions, private unless named in `(export ...)`.
- **`(interface Name (method argc) ...)`** in module `M`: each `method` is an exported procedure
  `M.method` of `argc` arguments, which does `method_find` on its first argument, now under the
  symbol `M.method`, and calls the result with all its arguments. `Name?` is defined as the `and` of
  `method_has` for each method.
- **`(method Type (G.m p arg ...) body ...)`** (settled 2026-12-18): `Type` is a record of the same module;
  `G.m` is a generic, an interface method that an imported module exports, or a bare name for a generic of
  the same module; the parameter list is an ordinary one whose first parameter, `p`, is the receiver by
  position. It is a procedure, installed at `_init` in the order the forms appear, by `method_define` with
  the symbol `G.m`, the descriptor of `Type` and the procedure. It is top level only, like `define`, and it
  defines no name: it cannot be exported. Compile errors: `method-receiver` (`Type` is not a record of this
  module), `unknown-method` (`G.m` is not a generic of an import or of this module), `method-arity` (the
  parameter count differs from the interface's argument count, the receiver counted), `duplicate-method`
  (two methods of one generic for one type), and `bad-form` for a rest parameter or no receiver. Pass 1
  writes the install expression as `(%method-define (quote G.m) Type%type (lambda ...))` first in the
  module's `init`; pass 2 qualifies a bare `G` as `Module.G`. `interface` defines each method as a
  procedure of exactly `argc` arguments, `a1` to `an`, and `Name?`; the checks are `unknown-method`
  and `method-arity` in pass 2, and `method-receiver` in pass 1.
- **Unloading** a module calls `method_remove_type` with the qualified name of each of its types (the
  loader reads them from the `types` clause), so a reload that drops a method drops it. The generics of
  its interfaces stay, with what other modules put in them. A reload runs `_init` again, and
  `method_define` replaces the entries whose type is the same. A changed layout changes the module's
  interface key, so `Reload` reports its importers as stale with `KeyChanged`; records made before are no
  longer of the type (`Name?` is false, an accessor is error 23).
- **The symbol form** gains `(types (Name (key k) (fields f ...)) ...)` and
  `(interfaces (Name (method argc) ...) ...)` after `exports`, in module order; the exact written
  form, which the interface key hashes (DR-0041), is as written by `c:symbol-form`: each clause only when
  it has entries, `types` before `interfaces`, a record's `(key k)` the hash of its field names. The methods a
  module defines for its own types are not in the form and do not change the key.

### What a module may import

A compiled module imports from `rl` only the names below (DR-0019). Signatures
are in the tables above.

| use | names |
|---|---|
| shared objects | `memory` `table` `code_base` |
| start-up and `eval` | `rt_init` `eval` |
| procedures and calls | `code_of` `make_compiled` `compiled_code` `compiled_ref` `compiled_set` `arity_error` |
| stack | `push` `pop` |
| globals | `global_cell` `global_ref` `global_set` |
| constants and boxes | `intern` `cons` `car` `cdr` `set_cdr` |
| numbers | `fix` `num_add` `num_sub` `num_mul` `num_quotient` `num_remainder` `num_eq` `num_lt` `num_gt` `bit_and` `bit_or` `bit_xor` `arithmetic_shift` |
| predicates (these give 0 or 1; `make_bool` gives `#t` or `#f`) | `eq` `is_nil` `is_pair` `is_fix` `is_symbol` `is_bytevector` `is_eof` `make_bool` |
| lists | `list_length` (a raw number; `fix` it) `list_append` (takes the list of lists) |
| records and methods (DR-0051) | `make_type` `make_record` `record_ref` `record_set` `record_is` `method_define` `method_find` `method_has` |
| bytes and symbols | `make_bytevector` `bytevector_length` `bytevector_ref` `bytevector_set` `symbol_bytes` `bytevector_to_symbol` |
| strings (DR-0049) | `is_string` `make_string` `string_length` `string_ref` `string_copy` `string_append` `string_to_bytevector` `bytevector_to_string` |
| input and output | `read_datum` `write_bytes` `write_string` `write_value` `write_error` |
| loading a module (DS-0001) | `global_bind` `slots_reserve` |
| the collector (DR-0057) | `gc_poll` `root_add` |

`not` is a comparison with `#f` and `list` is a chain of `cons`, so neither has
an import.

## Known limits

- `read` and `print` recurse on the Wasm call stack, so nesting depth is
  limited by the host. The evaluator will not do this (see the design brief).
- `intern` scans a list, which is linear in the number of symbols.
- No garbage collection. `$hp` only grows.
- Errors are traps.
