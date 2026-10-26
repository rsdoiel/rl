---
title: "rl seed contract"
status: draft (spike)
date: 2026-10-25
---

# rl seed contract

The seed is one WebAssembly module assembled from `seed/units/NNN-name.wat`.
This file is the only place layouts, tags and signatures are decided. A unit
that disagrees with this file is wrong, not this file. Every function is
exported under the name shown. All values are `i32`. Any violation of a
precondition below is a **trap** (`unreachable`); there is no other error path
in the seed yet.

## Value tags

A Lisp value is an `i32`. The low three bits say what it is.

| low bits | meaning | payload |
|---|---|---|
| `xx1` (bit 0 set) | fixnum | `n << 1 \| 1`; `n` is a signed 31-bit integer, -1073741824 .. 1073741823 |
| `000` | heap object | the address of its header; 8-aligned; never 0 |
| `100` | pair | `address \| 4`; the 8-byte cell at `address` holds car then cdr |
| `010` | immediate | see below |
| `110` | reserved | closures later |

Immediates: `nil` = 2, `false` = 10, `true` = 18, `eof` = 26.

A pair value `p` therefore has `cdr` at address `p` (that is `address + 4`) and
`car` at address `p - 4`.

## Heap objects

Every heap object starts with a 4-byte header: `(length << 8) | type`.
`type` 1 is a symbol. The name bytes follow the header at `address + 4`. The
object's size is `align8(4 + length)`.

## Memory map (bytes)

| range | use |
|---|---|
| `0x0000 - 0x00FF` | reserved; address 0 is never an object |
| `0x0100 - 0x40FF` | input buffer, 16 KiB (`INBUF` = 0x100) |
| `0x4100 - 0x80FF` | output buffer, 16 KiB (`OUTBUF` = 0x4100) |
| `0x8100 -` | heap; `HEAP_START` = 0x8100 |

Memory starts at 2 pages (128 KiB) and grows on demand. It is exported as
`memory`.

## Globals

| name | meaning | initial |
|---|---|---|
| `$hp` | next free heap address (8-aligned) | 0x8100 |
| `$symtab` | list of every interned symbol | nil (2) |
| `$rp` | reader position (address) | 0x100 |
| `$re` | reader end (address, exclusive) | 0x100 |
| `$op` | output position (address) | 0x4100 |

## Functions

Unit 010, tags (no memory access):

| function | signature | meaning |
|---|---|---|
| `fix` | `(n) -> v` | `n << 1 \| 1`; no range check |
| `unfix` | `(v) -> n` | `v >> 1` arithmetic; no tag check |
| `is_fix` | `(v) -> 0/1` | bit 0 set |
| `is_pair` | `(v) -> 0/1` | low three bits are `100` |
| `is_nil` | `(v) -> 0/1` | `v == 2` |
| `is_obj` | `(v) -> 0/1` | low three bits are `000` and `v != 0` |
| `eq` | `(a b) -> 0/1` | identical bits |

Unit 020, heap:

| function | signature | meaning |
|---|---|---|
| `alloc` | `(n) -> addr` | reserve `align8(n)` bytes at `$hp`, advance it, grow memory if needed; trap if `n` > 0x40000000 (as unsigned) or growth fails |
| `heap_used` | `() -> bytes` | `$hp - HEAP_START` |

Unit 030, pairs:

| function | signature | meaning |
|---|---|---|
| `cons` | `(a d) -> pair` | allocate 8 bytes, store, return `addr \| 4` |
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

Unit 050, reader. The reader reads from `$rp` to `$re`:

| function | signature | meaning |
|---|---|---|
| `read_init` | `(len) -> ` | `$rp = INBUF`, `$re = INBUF + len` |
| `peek` | `() -> c` | the next byte, or -1 at the end |
| `skip_ws` | `() -> ` | skip spaces, tabs, CR, LF and `;` comments to end of line |
| `is_delim` | `(c) -> 0/1` | -1, space, tab, CR, LF, `(`, `)` or `;` |
| `is_digit` | `(c) -> 0/1` | `0`-`9` |
| `read_atom` | `() -> v` | an integer (optional `+`/`-` then digits only) or else a symbol; a fixnum outside the 31-bit range traps |
| `read_list` | `() -> v` | after `(` has been consumed; reads to the matching `)`; trap at end of input |
| `read` | `() -> v` | one form; `eof` (26) at end of input; trap on `)` with no `(` |

Unit 060, printer. The printer writes to `$op`:

| function | signature | meaning |
|---|---|---|
| `out_reset` | `() -> ` | `$op = OUTBUF` |
| `out_len` | `() -> n` | `$op - OUTBUF` |
| `out_byte` | `(c) -> ` | append a byte; trap if the buffer is full |
| `print_int` | `(n) -> ` | decimal, `-` for negatives |
| `print` | `(v) -> ` | fixnum, symbol, list `(a b)`, dotted tail `(a . b)`, `()`, `#t`, `#f`; trap on anything else |

Unit 070, entry:

| function | signature | meaning |
|---|---|---|
| `read_print` | `(len) -> outlen` | read the first form from `len` bytes at INBUF and print it; returns the number of bytes in OUTBUF (0 for empty input) |

## Known limits of the spike

- `read` and `print` recurse on the Wasm call stack, so nesting depth is
  limited by the host. The evaluator will not do this (see the design brief).
- `intern` scans a list, which is linear in the number of symbols.
- No garbage collection. `$hp` only grows.
- Errors are traps.
