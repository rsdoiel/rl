;; Unit 045: compiled procedures (DR-0009). See contract/CONTRACT.md "Heap objects".
;;
;; A heap object of type 3: the header (n << 8 | 3), the index of the code in
;; the function table at address + 4, then n captured values from address + 8.
;; The code index, n and a position are raw i32s; captured values are Lisp values.

;; is_compiled(v) -> 1 if v is a heap object of type 3, else 0
(func $is_compiled (export "is_compiled") (param $v i64) (result i32)
  (if (result i32) (call $is_obj (local.get $v))
    (then (i32.eq (call $obj_type (local.get $v)) (i32.const 3)))
    (else (i32.const 0))))

;; check_compiled(v) -> v; traps unless v is a compiled procedure
(func $check_compiled (param $v i64) (result i32)
  (if (i32.eqz (call $is_compiled (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (i32.wrap_i64 (local.get $v)))

;; make_compiled(code, n) -> a new compiled procedure with n captured values,
;; all unspecified (34) until compiled_set stores them. Traps if n > 0xFFFFFF.
(func $make_compiled (export "make_compiled") (param $code i32) (param $n i32) (result i64)
  (local $f i32)
  (local $p i32)
  (local $end i32)
  (if (i32.gt_u (local.get $n) (i32.const 0xFFFFFF))
    (then (call $fail (i32.const 12) (i64.const 34))))
  (local.set $f (call $alloc (i32.add (i32.const 8) (i32.shl (local.get $n) (i32.const 3)))))
  (i32.store (local.get $f)
    (i32.or (i32.shl (local.get $n) (i32.const 8)) (i32.const 3)))
  (i32.store offset=4 (local.get $f) (local.get $code))
  (local.set $p (i32.add (local.get $f) (i32.const 8)))
  (local.set $end (i32.add (local.get $p) (i32.shl (local.get $n) (i32.const 3))))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $p) (local.get $end)))
      (i64.store (local.get $p) (i64.const 34))
      (local.set $p (i32.add (local.get $p) (i32.const 8)))
      (br $next)))
  (i64.extend_i32_u (local.get $f)))

;; compiled_code(f) -> the function table index of f's code
(func $compiled_code (export "compiled_code") (param $f i64) (result i32)
  (i32.load offset=4 (call $check_compiled (local.get $f))))

;; compiled_slot(f, i) -> the address of captured value i; traps unless i < n
(func $compiled_slot (param $f i64) (param $i i32) (result i32)
  (local $addr i32)
  (local.set $addr (call $check_compiled (local.get $f)))
  (if (i32.ge_u (local.get $i) (call $obj_len (local.get $f)))
    (then (call $fail (i32.const 12) (i64.const 34))))
  (i32.add (i32.add (local.get $addr) (i32.const 8)) (i32.shl (local.get $i) (i32.const 3))))

;; compiled_ref(f, i) -> captured value i; compiled_set(f, i, v) stores it
(func $compiled_ref (export "compiled_ref") (param $f i64) (param $i i32) (result i64)
  (i64.load (call $compiled_slot (local.get $f) (local.get $i))))

(func $compiled_set (export "compiled_set") (param $f i64) (param $i i32) (param $v i64)
  (i64.store (call $compiled_slot (local.get $f) (local.get $i)) (local.get $v)))
