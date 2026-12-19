;; Unit 042: strings (DR-0049). See contract/CONTRACT.md "Heap objects" and
;; "Unit 042". A string is a header word (length << 8 | 4) followed by the
;; bytes, which are well-formed UTF-8. Nothing writes into one once made.

;; is_cont(src, i, len) -> 1 if i < len and the byte at src + i is a UTF-8
;; continuation byte (10xxxxxx)
(func $is_cont (param $src i32) (param $i i32) (param $len i32) (result i32)
  (if (result i32) (i32.lt_u (local.get $i) (local.get $len))
    (then
      (i32.eq
        (i32.and (i32.load8_u (i32.add (local.get $src) (local.get $i))) (i32.const 0xC0))
        (i32.const 0x80)))
    (else (i32.const 0))))

;; utf8_valid(src, len) -> 1 if the len bytes at src are well-formed UTF-8:
;; no overlong form, no surrogate (U+D800 to U+DFFF), nothing above U+10FFFF
(func $utf8_valid (export "utf8_valid") (param $src i32) (param $len i32) (result i32)
  (local $i i32)
  (local $b i32)
  (local $b1 i32)
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (local.set $b (i32.load8_u (i32.add (local.get $src) (local.get $i))))
      ;; one byte
      (if (i32.lt_u (local.get $b) (i32.const 0x80))
        (then
          (local.set $i (i32.add (local.get $i) (i32.const 1)))
          (br $next)))
      ;; two bytes: C2 to DF, one continuation
      (if (i32.and (i32.ge_u (local.get $b) (i32.const 0xC2)) (i32.le_u (local.get $b) (i32.const 0xDF)))
        (then
          (if (i32.eqz (call $is_cont (local.get $src) (i32.add (local.get $i) (i32.const 1)) (local.get $len)))
            (then (return (i32.const 0))))
          (local.set $i (i32.add (local.get $i) (i32.const 2)))
          (br $next)))
      ;; three bytes: E0 to EF, two continuations
      (if (i32.and (i32.ge_u (local.get $b) (i32.const 0xE0)) (i32.le_u (local.get $b) (i32.const 0xEF)))
        (then
          (if (i32.eqz (call $is_cont (local.get $src) (i32.add (local.get $i) (i32.const 1)) (local.get $len)))
            (then (return (i32.const 0))))
          (if (i32.eqz (call $is_cont (local.get $src) (i32.add (local.get $i) (i32.const 2)) (local.get $len)))
            (then (return (i32.const 0))))
          (local.set $b1 (i32.load8_u (i32.add (i32.add (local.get $src) (local.get $i)) (i32.const 1))))
          ;; E0 needs A0 to BF (not overlong); ED needs 80 to 9F (not a surrogate)
          (if (i32.and (i32.eq (local.get $b) (i32.const 0xE0)) (i32.lt_u (local.get $b1) (i32.const 0xA0)))
            (then (return (i32.const 0))))
          (if (i32.and (i32.eq (local.get $b) (i32.const 0xED)) (i32.gt_u (local.get $b1) (i32.const 0x9F)))
            (then (return (i32.const 0))))
          (local.set $i (i32.add (local.get $i) (i32.const 3)))
          (br $next)))
      ;; four bytes: F0 to F4, three continuations
      (if (i32.and (i32.ge_u (local.get $b) (i32.const 0xF0)) (i32.le_u (local.get $b) (i32.const 0xF4)))
        (then
          (if (i32.eqz (call $is_cont (local.get $src) (i32.add (local.get $i) (i32.const 1)) (local.get $len)))
            (then (return (i32.const 0))))
          (if (i32.eqz (call $is_cont (local.get $src) (i32.add (local.get $i) (i32.const 2)) (local.get $len)))
            (then (return (i32.const 0))))
          (if (i32.eqz (call $is_cont (local.get $src) (i32.add (local.get $i) (i32.const 3)) (local.get $len)))
            (then (return (i32.const 0))))
          (local.set $b1 (i32.load8_u (i32.add (i32.add (local.get $src) (local.get $i)) (i32.const 1))))
          ;; F0 needs 90 to BF (not overlong); F4 needs 80 to 8F (not above 10FFFF)
          (if (i32.and (i32.eq (local.get $b) (i32.const 0xF0)) (i32.lt_u (local.get $b1) (i32.const 0x90)))
            (then (return (i32.const 0))))
          (if (i32.and (i32.eq (local.get $b) (i32.const 0xF4)) (i32.gt_u (local.get $b1) (i32.const 0x8F)))
            (then (return (i32.const 0))))
          (local.set $i (i32.add (local.get $i) (i32.const 4)))
          (br $next)))
      ;; 80 to C1, F5 to FF: never a lead byte
      (return (i32.const 0))))
  (i32.const 1))

;; is_string(v) -> 1 if v is a heap object of type 4, else 0
(func $is_string (export "is_string") (param $v i64) (result i32)
  (if (result i32) (call $is_obj (local.get $v))
    (then (i32.eq (call $obj_type (local.get $v)) (i32.const 4)))
    (else (i32.const 0))))

;; check_string(v) -> the address of v; traps with error 11 unless a string
(func $check_string (param $v i64) (result i32)
  (if (i32.eqz (call $is_string (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (i32.wrap_i64 (local.get $v)))

;; make_string(src, len) -> a new string holding a copy of the len bytes at src.
;; Traps with error 12 if len > 0xFFFFFF, with error 13 unless the bytes are UTF-8.
(func $make_string (export "make_string") (param $src i32) (param $len i32) (result i64)
  (local $s i32)
  (if (i32.gt_u (local.get $len) (i32.const 0xFFFFFF))
    (then (call $fail (i32.const 12) (i64.const 34))))
  (if (i32.eqz (call $utf8_valid (local.get $src) (local.get $len)))
    (then (call $fail (i32.const 13) (i64.const 34))))
  (local.set $s (call $alloc (i32.add (i32.const 4) (local.get $len))))
  (i32.store (local.get $s)
    (i32.or (i32.shl (local.get $len) (i32.const 8)) (i32.const 4)))
  (memory.copy (i32.add (local.get $s) (i32.const 4)) (local.get $src) (local.get $len))
  (i64.extend_i32_u (local.get $s)))

;; str_len(s) -> the byte count, raw; traps with error 11 unless a string
(func $str_len (param $s i64) (result i32)
  (i32.shr_u (i32.load (call $check_string (local.get $s))) (i32.const 8)))

;; string_length(s) -> the byte count, as a fixnum; error 11 unless a string
(func $string_length (export "string_length") (param $s i64) (result i64)
  (call $tag (i64.extend_i32_u (call $str_len (local.get $s)))))

;; string_ref(s, i) -> the byte at the fixnum i, as a fixnum. Error 11 unless a
;; string, error 2 unless i is a fixnum, error 12 unless 0 <= i < length.
(func $string_ref (export "string_ref") (param $s i64) (param $i i64) (result i64)
  (local $a i32)
  (local $n i64)
  (local.set $a (call $check_string (local.get $s)))
  (if (i32.eqz (call $is_fix (local.get $i)))
    (then (call $fail (i32.const 2) (local.get $i))))
  (local.set $n (call $unfix (local.get $i)))
  (if (i64.ge_u (local.get $n)
                (i64.extend_i32_u (i32.shr_u (i32.load (local.get $a)) (i32.const 8))))
    (then (call $fail (i32.const 12) (local.get $i))))
  (call $tag (i64.load8_u
    (i32.add (i32.add (local.get $a) (i32.const 4)) (i32.wrap_i64 (local.get $n))))))

;; string_copy(s, dst) -> len; copies the bytes to dst. Traps unless s is a string.
(func $string_copy (export "string_copy") (param $s i64) (param $dst i32) (result i32)
  (local $a i32)
  (local $len i32)
  (local.set $a (call $check_string (local.get $s)))
  (local.set $len (i32.shr_u (i32.load (local.get $a)) (i32.const 8)))
  (memory.copy (local.get $dst) (i32.add (local.get $a) (i32.const 4)) (local.get $len))
  (local.get $len))

;; string_append(args) -> a new string of the strings in the list args, in order.
;; Error 10 unless args is a proper list, 11 on a non-string, 12 over 0xFFFFFF bytes.
(func $string_append (export "string_append") (param $args i64) (result i64)
  (local $list i64)
  (local $e i64)
  (local $total i32)
  (local $s i32)
  (local $at i32)
  (local $len i32)
  ;; pass 1: check every element and add the lengths
  (local.set $list (local.get $args))
  (block $counted
    (loop $count
      (br_if $counted (call $is_nil (local.get $list)))
      (if (i32.eqz (call $is_pair (local.get $list)))
        (then (call $fail (i32.const 10) (local.get $args))))
      (local.set $e (call $car (local.get $list)))
      (local.set $total
        (i32.add (local.get $total) (call $str_len (local.get $e))))
      (if (i32.gt_u (local.get $total) (i32.const 0xFFFFFF))
        (then (call $fail (i32.const 12) (i64.const 34))))
      (local.set $list (call $cdr (local.get $list)))
      (br $count)))
  ;; pass 2: copy
  (local.set $s (call $alloc (i32.add (i32.const 4) (local.get $total))))
  (i32.store (local.get $s)
    (i32.or (i32.shl (local.get $total) (i32.const 8)) (i32.const 4)))
  (local.set $at (i32.add (local.get $s) (i32.const 4)))
  (local.set $list (local.get $args))
  (block $copied
    (loop $copy
      (br_if $copied (call $is_nil (local.get $list)))
      (local.set $len (call $string_copy (call $car (local.get $list)) (local.get $at)))
      (local.set $at (i32.add (local.get $at) (local.get $len)))
      (local.set $list (call $cdr (local.get $list)))
      (br $copy)))
  (i64.extend_i32_u (local.get $s)))

;; string_to_bytevector(s) -> a new bytevector (type 2) with the same bytes
(func $string_to_bytevector (export "string_to_bytevector") (param $s i64) (result i64)
  (local $a i32)
  (local $len i32)
  (local $bv i32)
  (local.set $a (call $check_string (local.get $s)))
  (local.set $len (i32.shr_u (i32.load (local.get $a)) (i32.const 8)))
  (local.set $bv (call $alloc (i32.add (i32.const 4) (local.get $len))))
  (i32.store (local.get $bv)
    (i32.or (i32.shl (local.get $len) (i32.const 8)) (i32.const 2)))
  (memory.copy (i32.add (local.get $bv) (i32.const 4)) (i32.add (local.get $a) (i32.const 4)) (local.get $len))
  (i64.extend_i32_u (local.get $bv)))

;; bytevector_to_string(bv) -> a new string with the same bytes. Error 11 unless
;; a bytevector, error 13 unless the bytes are UTF-8.
(func $bytevector_to_string (export "bytevector_to_string") (param $v i64) (result i64)
  (local $a i32)
  (if (i32.eqz (if (result i32) (call $is_obj (local.get $v))
                 (then (i32.eq (call $obj_type (local.get $v)) (i32.const 2)))
                 (else (i32.const 0))))
    (then (call $fail (i32.const 11) (local.get $v))))
  (local.set $a (i32.wrap_i64 (local.get $v)))
  (call $make_string
    (i32.add (local.get $a) (i32.const 4))
    (i32.shr_u (i32.load (local.get $a)) (i32.const 8))))
