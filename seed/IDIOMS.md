---
title: "WAT idiom sheet for the wil seed"
status: draft
date: 2026-12-16
license: BSD-3-Clause
---

# WAT idiom sheet

The mistakes the calibration rounds recorded, each with the form that works.
The seed uses the folded form throughout: an instruction and its operands are
one parenthesised list. Each entry stands alone, so one can be put in a prompt.

A block marked `wat` must assemble and a block marked `wat bad` must be rejected
by `wat2wasm`; `go test ./internal/wat` checks both.

## 1. Comments take two semicolons

```wat bad
(func $one (result i32)
  ; a single semicolon is a syntax error
  (i32.const 1))
```

```wat
(func $one (result i32)
  ;; two semicolons
  (i32.const 1))
```

## 2. The header declares the result

A body that leaves a value needs `(result i32)` on the header. Without it the
assembler reports a type mismatch at the end of the function.

```wat bad
(func $is_nil (param $v i32)
  (i32.eq (local.get $v) (i32.const 2)))
```

```wat
(func $is_nil (param $v i32) (result i32)
  (i32.eq (local.get $v) (i32.const 2)))
```

## 3. Leave exactly the declared values

At the end of the body the stack holds the result and nothing else. A call whose
result is not wanted is wrapped in `drop`.

```wat bad
(func $two (result i32) (i32.const 2))
(func $leftover (result i32)
  (call $two)
  (call $two))
```

```wat
(func $two (result i32) (i32.const 2))
(func $dropped (result i32)
  (drop (call $two))
  (call $two))
```

## 4. Every instruction takes a fixed number of operands

`i32.or`, `i32.and` and `i32.add` take two. To combine three, nest them.

```wat bad
(func $any (param $a i32) (param $b i32) (param $c i32) (result i32)
  (i32.or (local.get $a) (local.get $b) (local.get $c)))
```

```wat
(func $any (param $a i32) (param $b i32) (param $c i32) (result i32)
  (i32.or (i32.or (local.get $a) (local.get $b)) (local.get $c)))
```

## 5. Use only instructions that exist

There is no `i32.min`, `i32.max`, `i32.abs`, `i32.not` or bare `or`. Use
`select` to choose between two values: `(select A B COND)` is `A` when `COND`
is not zero. Use `i32.eqz` for "not".

```wat bad
(func $min (param $a i32) (param $b i32) (result i32)
  (i32.min (local.get $a) (local.get $b)))
```

```wat
(func $min (param $a i32) (param $b i32) (result i32)
  (select (local.get $a) (local.get $b)
          (i32.lt_s (local.get $a) (local.get $b))))
```

## 6. A range check is one unsigned compare

`lo <= c < lo + count` is `(c - lo) <u count`. A value below `lo` wraps to a
large unsigned number.

```wat
;; is_digit(c) -> 1 for '0'..'9'
(func $is_digit (param $c i32) (result i32)
  (i32.lt_u (i32.sub (local.get $c) (i32.const 48)) (i32.const 10)))
```

## 7. Locals are declared first

All `(local ...)` lines come after the header and before any instruction.
Read with `local.get`, write with `local.set`; both take a name, not a value.

```wat bad
(func $double (param $n i32) (result i32)
  (nop)
  (local $d i32)
  (local.set $d (i32.add (local.get $n) (local.get $n)))
  (local.get $d))
```

```wat
(func $double (param $n i32) (result i32)
  (local $d i32)
  (local.set $d (i32.add (local.get $n) (local.get $n)))
  (local.get $d))
```

## 8. `if` with a value needs a type and both arms

```wat bad
(func $sign (param $n i32) (result i32)
  (if (i32.lt_s (local.get $n) (i32.const 0))
    (then (i32.const -1))))
```

```wat
(func $sign (param $n i32) (result i32)
  (if (result i32) (i32.lt_s (local.get $n) (i32.const 0))
    (then (i32.const -1))
    (else (i32.const 1))))
```

## 9. A loop does not repeat by itself

Falling off the end of a `loop` leaves it. `br` to the loop's label goes round
again, and `br_if` to the label of a `block` around it leaves. A loop with no
way out assembles and then runs for ever.

```wat
;; count_to(n) -> n, by counting
(func $count_to (param $n i32) (result i32)
  (local $i i32)
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $n)))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next)))
  (local.get $i))
```

## 10. Names must be defined

A `$name` must be a parameter, local, label, global or function that exists.
A call passes one operand per parameter.

```wat bad
(func $f (param $v i32) (result i32)
  (local.get $value))
```

```wat
(func $f (param $v i32) (result i32)
  (local.get $v))
```

## 11. Close every parenthesis

A function is one list. Count the closers before answering.

```wat bad
(func $inc (param $n i32) (result i32)
  (i32.add (local.get $n) (i32.const 1))
```

```wat
(func $inc (param $n i32) (result i32)
  (i32.add (local.get $n) (i32.const 1)))
```

## 12. Seed values are tagged

A fixnum holds `n` as `n << 1 | 1`. Check it, untag with `$unfix`, compute, and
tag again with `$fix`. To refuse an argument, call
`(call $fail (i32.const CODE) VALUE)`; the codes are in `CONTRACT.md`.

```wat
(global $err_code (mut i32) (i32.const 0))
(global $err_value (mut i32) (i32.const 0))
(func $fail (param $code i32) (param $value i32)
  (global.set $err_code (local.get $code))
  (global.set $err_value (local.get $value))
  unreachable)
(func $fix (param $n i32) (result i32)
  (i32.or (i32.shl (local.get $n) (i32.const 1)) (i32.const 1)))
(func $unfix (param $v i32) (result i32)
  (i32.shr_s (local.get $v) (i32.const 1)))

;; increment(v) -> v + 1 for a fixnum v (no overflow check here)
(func $increment (param $v i32) (result i32)
  (if (i32.eqz (i32.and (local.get $v) (i32.const 1)))
    (then (call $fail (i32.const 2) (local.get $v))))
  (call $fix (i32.add (call $unfix (local.get $v)) (i32.const 1))))
```
