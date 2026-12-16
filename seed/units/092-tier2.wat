;; Unit 092: tier 2 primitives. See contract/CONTRACT.md "Unit 092".
;; Bytevectors, bit operations and the list operations behind the primitives
;; with ids 17 and up. Arguments are tagged values; a wrong type is a trap.
;; check_fix and fix31 live here so this unit and unit 095 can both use them.

;; check_fix(v) -> v; traps unless v is a fixnum
(func $check_fix (param $v i32) (result i32)
  (if (i32.eqz (call $is_fix (local.get $v)))
    (then (call $fail (i32.const 2) (local.get $v))))
  (local.get $v))

;; fix31(n) -> the fixnum for n; traps if n does not fit 31 bits. Shifting left
;; one then arithmetic right one gives n back exactly when n fits.
(func $fix31 (param $n i32) (result i32)
  (if (i32.ne (i32.shr_s (i32.shl (local.get $n) (i32.const 1)) (i32.const 1))
              (local.get $n))
    (then (call $fail (i32.const 3) (i32.const 34))))
  (call $fix (local.get $n)))

;; A bytevector is a heap object of type 2: the header (length << 8 | 2) and
;; then the bytes.

;; is_bytevector(v) -> 1 if v is a heap object of type 2, else 0
(func $is_bytevector (export "is_bytevector") (param $v i32) (result i32)
  (if (result i32) (call $is_obj (local.get $v))
    (then (i32.eq (call $obj_type (local.get $v)) (i32.const 2)))
    (else (i32.const 0))))

;; check_byte(v) -> the number 0 to 255 in the fixnum v; traps otherwise. The
;; unsigned compare also rejects negative numbers.
(func $check_byte (param $v i32) (result i32)
  (local $n i32)
  (local.set $n (call $unfix (call $check_fix (local.get $v))))
  (if (i32.gt_u (local.get $n) (i32.const 255))
    (then (call $fail (i32.const 12) (local.get $v))))
  (local.get $n))

;; make_bytevector(length, fill) -> a new bytevector with every byte set to fill.
;; The length must fit the 24 bits of the header.
(func $make_bytevector (export "make_bytevector")
    (param $length i32) (param $fill i32) (result i32)
  (local $n i32)
  (local $byte i32)
  (local $bv i32)
  (local.set $n (call $unfix (call $check_fix (local.get $length))))
  (if (i32.gt_u (local.get $n) (i32.const 0xFFFFFF))
    (then (call $fail (i32.const 12) (local.get $length))))
  (local.set $byte (call $check_byte (local.get $fill)))
  (local.set $bv (call $alloc (i32.add (i32.const 4) (local.get $n))))
  (i32.store (local.get $bv)
    (i32.or (i32.shl (local.get $n) (i32.const 8)) (i32.const 2)))
  (memory.fill (i32.add (local.get $bv) (i32.const 4)) (local.get $byte) (local.get $n))
  (local.get $bv))

;; check_bytevector(v) -> v; traps unless v is a bytevector
(func $check_bytevector (param $v i32) (result i32)
  (if (i32.eqz (call $is_bytevector (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (local.get $v))

;; symbol_bytes(sym) -> a new bytevector holding the symbol's name. A copy, so
;; changing it cannot rename the symbol. symbol_copy traps unless sym is one.
(func $symbol_bytes (export "symbol_bytes") (param $sym i32) (result i32)
  (local $bv i32)
  (if (i32.eqz (call $is_symbol (local.get $sym)))
    (then (call $fail (i32.const 11) (local.get $sym))))
  (local.set $bv
    (call $make_bytevector (call $fix (call $obj_len (local.get $sym))) (call $fix (i32.const 0))))
  (drop (call $symbol_copy (local.get $sym) (i32.add (local.get $bv) (i32.const 4))))
  (local.get $bv))

;; bytevector_length(b) -> the number of bytes, as a fixnum
(func $bytevector_length (export "bytevector_length") (param $b i32) (result i32)
  (call $fix (call $obj_len (call $check_bytevector (local.get $b)))))

;; byte_address(b, index) -> the address of that byte; traps unless b is a
;; bytevector and index is a fixnum below its length
(func $byte_address (param $b i32) (param $index i32) (result i32)
  (local $i i32)
  (drop (call $check_bytevector (local.get $b)))
  (local.set $i (call $unfix (call $check_fix (local.get $index))))
  (if (i32.ge_u (local.get $i) (call $obj_len (local.get $b)))
    (then (call $fail (i32.const 12) (local.get $index))))
  (i32.add (i32.add (local.get $b) (i32.const 4)) (local.get $i)))

;; bytevector_ref(b, index) -> the byte as a fixnum
(func $bytevector_ref (export "bytevector_ref") (param $b i32) (param $index i32) (result i32)
  (call $fix (i32.load8_u (call $byte_address (local.get $b) (local.get $index)))))

;; bytevector_set(b, index, byte) -> unspecified
(func $bytevector_set (export "bytevector_set")
    (param $b i32) (param $index i32) (param $byte i32) (result i32)
  (i32.store8
    (call $byte_address (local.get $b) (local.get $index))
    (call $check_byte (local.get $byte)))
  (i32.const 34))

;; bit_and, bit_or, bit_xor: on the two's complement numbers. Two numbers that
;; fit 31 bits give a result that fits, so there is no overflow to check.
(func $bit_and (export "bit_and") (param $a i32) (param $b i32) (result i32)
  (call $fix (i32.and (call $unfix (call $check_fix (local.get $a)))
                      (call $unfix (call $check_fix (local.get $b))))))

(func $bit_or (export "bit_or") (param $a i32) (param $b i32) (result i32)
  (call $fix (i32.or (call $unfix (call $check_fix (local.get $a)))
                     (call $unfix (call $check_fix (local.get $b))))))

(func $bit_xor (export "bit_xor") (param $a i32) (param $b i32) (result i32)
  (call $fix (i32.xor (call $unfix (call $check_fix (local.get $a)))
                      (call $unfix (call $check_fix (local.get $b))))))

;; arithmetic_shift(a, count): count > 0 shifts left, count < 0 shifts right
;; keeping the sign. A left shift that leaves 31 bits traps. Wasm takes shift
;; counts modulo the width, so large counts are handled here.
(func $arithmetic_shift (export "arithmetic_shift")
    (param $a i32) (param $count i32) (result i32)
  (local $n i32)
  (local $k i32)
  (local $wide i64)
  (local.set $n (call $unfix (call $check_fix (local.get $a))))
  (local.set $k (call $unfix (call $check_fix (local.get $count))))
  (if (i32.le_s (local.get $k) (i32.const 0))
    (then
      (local.set $k (i32.sub (i32.const 0) (local.get $k)))
      (if (i32.gt_s (local.get $k) (i32.const 31))
        (then (local.set $k (i32.const 31))))
      (return (call $fix (i32.shr_s (local.get $n) (local.get $k))))))
  (if (i32.eqz (local.get $n))
    (then (return (call $fix (i32.const 0)))))
  (if (i32.gt_s (local.get $k) (i32.const 30))
    (then (call $fail (i32.const 3) (i32.const 34))))
  (local.set $wide
    (i64.shl (i64.extend_i32_s (local.get $n)) (i64.extend_i32_u (local.get $k))))
  (if (i64.ne (i64.extend_i32_s (i32.wrap_i64 (local.get $wide))) (local.get $wide))
    (then (call $fail (i32.const 3) (i32.const 34))))
  (call $fix31 (i32.wrap_i64 (local.get $wide))))

;; prepend(l, tail) -> the elements of l, newest first, consed onto tail one at
;; a time; so l reversed, followed by tail. l must be a list built by reversing.
(func $prepend (param $l i32) (param $tail i32) (result i32)
  (block $done
    (loop $next
      (br_if $done (call $is_nil (local.get $l)))
      (local.set $tail (call $cons (call $car (local.get $l)) (local.get $tail)))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (local.get $tail))

;; list_append(args) -> the lists in args joined. The last argument is shared,
;; not copied, and may be any value; every other one must be a proper list.
;; No arguments give nil.
(func $list_append (export "list_append") (param $args i32) (result i32)
  (local $rest i32)
  (local $result i32)
  (if (call $is_nil (local.get $args))
    (then (return (i32.const 2))))
  (local.set $rest (call $list_reverse (local.get $args)))
  (local.set $result (call $car (local.get $rest)))
  (local.set $rest (call $cdr (local.get $rest)))
  (block $done
    (loop $next
      (br_if $done (call $is_nil (local.get $rest)))
      (local.set $result
        (call $prepend (call $list_reverse (call $car (local.get $rest))) (local.get $result)))
      (local.set $rest (call $cdr (local.get $rest)))
      (br $next)))
  (local.get $result))

;; apply_spread(args) -> (a b (c d)) becomes (a b c d), all of it newly made, so
;; (apply list l) is never l itself. Traps unless args is non-empty and ends in
;; a proper list.
(func $apply_spread (export "apply_spread") (param $args i32) (result i32)
  (local $rev i32)
  (local.set $rev (call $list_reverse (local.get $args)))
  (call $prepend
    (call $cdr (local.get $rev))
    (call $list_reverse (call $list_reverse (call $car (local.get $rev))))))
