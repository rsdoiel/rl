;; Unit 010: tags. Pure functions on values; no memory access.
;; See contract/CONTRACT.md "Value tags".

;; fix(n) -> n << 1 | 1
(func $fix (export "fix") (param $n i32) (result i64)
  (i64.or (i64.shl (i64.extend_i32_s (local.get $n)) (i64.const 1)) (i64.const 1)))

;; tag(n) -> n << 1 | 1 for a number already known to fit 63 bits
(func $tag (param $n i64) (result i64)
  (i64.or (i64.shl (local.get $n) (i64.const 1)) (i64.const 1)))

;; unfix(v) -> v >> 1, arithmetic
(func $unfix (export "unfix") (param $v i64) (result i64)
  (i64.shr_s (local.get $v) (i64.const 1)))

;; is_fix(v) -> 1 if bit 0 is set
(func $is_fix (export "is_fix") (param $v i64) (result i32)
  (i32.and (i32.wrap_i64 (local.get $v)) (i32.const 1)))

;; is_pair(v) -> 1 if the low three bits are 100
(func $is_pair (export "is_pair") (param $v i64) (result i32)
  (i64.eq (i64.and (local.get $v) (i64.const 7)) (i64.const 4)))

;; is_nil(v) -> 1 if v == 2
(func $is_nil (export "is_nil") (param $v i64) (result i32)
  (i64.eq (local.get $v) (i64.const 2)))

;; is_obj(v) -> 1 if the low three bits are 000 and v != 0
(func $is_obj (export "is_obj") (param $v i64) (result i32)
  (i32.and
    (i64.eqz (i64.and (local.get $v) (i64.const 7)))
    (i64.ne (local.get $v) (i64.const 0))))

;; eq(a, b) -> 1 if the bits are identical
(func $eq (export "eq") (param $a i64) (param $b i64) (result i32)
  (i64.eq (local.get $a) (local.get $b)))

;; is_closure(v) -> 1 if the low three bits are 110
(func $is_closure (export "is_closure") (param $v i64) (result i32)
  (i64.eq (i64.and (local.get $v) (i64.const 7)) (i64.const 6)))

;; is_primitive(v) -> 1 if the low byte is 0x42 (an immediate whose id is v >> 8)
(func $is_primitive (export "is_primitive") (param $v i64) (result i32)
  (i64.eq (i64.and (local.get $v) (i64.const 0xFF)) (i64.const 0x42)))

;; Errors are traps. Before trapping, the seed records what went wrong so the
;; host can ask. See contract/CONTRACT.md "Errors" for the codes.

;; fail(code, value): store both, report them if _start asked for that, then
;; trap. Never returns. An error met while reporting (the value may be too big
;; to print) just traps, keeping the first one.
(func $fail (param $code i32) (param $value i64)
  (if (global.get $failing)
    (then unreachable))
  (global.set $err_code (local.get $code))
  (global.set $err_value (local.get $value))
  (if (global.get $report)
    (then
      (global.set $failing (i32.const 1))
      (call_indirect (type $reporter) (i32.const 0))))
  unreachable)

;; raise(code, value): a host function reports an error of its own (DR-0050); it
;; never returns. Code 25 is Os.exit, a request and not a failure, so it is not
;; reported on standard error: the code and value are stored and it traps.
(func $raise (export "raise") (param $code i32) (param $value i64)
  (if (i32.eq (local.get $code) (i32.const 25))
    (then
      (global.set $err_code (local.get $code))
      (global.set $err_value (local.get $value))
      unreachable))
  (call $fail (local.get $code) (local.get $value)))

;; err_clear(): no error
(func $err_clear
  (global.set $failing (i32.const 0))
  (global.set $err_code (i32.const 0))
  (global.set $err_value (i64.const 34)))

;; err_code() -> the code of the last error, or 0; err_value() -> its value
(func $err_code (export "err_code") (result i32)
  (global.get $err_code))

(func $err_value (export "err_value") (result i64)
  (global.get $err_value))
