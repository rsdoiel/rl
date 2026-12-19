;; Unit 095: primitives. See contract/CONTRACT.md "Primitives".
;;
;; A primitive value is an immediate: (id << 8) | 0x42. The id is the position
;; of the primitive's name in the table below, so the order of the names IS the
;; numbering, and call_prim dispatches on that number. The tier 1 set:
;;
;;   0 +   1 -   2 *   3 quotient   4 remainder   5 =   6 <   7 >   8 cons   9 eq?
;;   10 car   11 cdr   12 null?   13 pair?   14 number?   15 symbol?   16 not
;;
;; ids 0 to 9 take two arguments, ids 10 to 16 take one. The tier 2 set:
;;
;;   17 make-bytevector   18 bytevector-length   19 bytevector-u8-ref
;;   20 bytevector-u8-set!   21 bitwise-and   22 bitwise-or   23 bitwise-xor
;;   24 arithmetic-shift   25 list   26 length   27 append   28 apply
;;   29 bytevector?   30 symbol->bytevector   31 read   32 eof-object?
;;   33 write-bytevector   34 write   35 eval   36 write-error
;;
;; The string set (DR-0049):
;;
;;   37 string?   38 string-length   39 string-byte-ref   40 string-append
;;   41 string->bytevector   42 bytevector->string   43 write-string
;;
;; and one more (DR-0051): 44 bytevector->symbol
;;
;; call_prim2 gives each of those its own argument count. apply and eval are not
;; here: they need the evaluator's machine, so unit 100 handles them.
;;
;; Fixnums are tagged (n << 1 | 1), so these functions untag with unfix, compute
;; on i64, check that the answer still fits 63 bits, and tag again
;; with fix. Overflow is a trap, never a silent wrap (contract open question 3).

;; The names, NUL-separated, ended by an empty name (a second NUL). The table
;; takes the 512 bytes below the heap, after the output buffer.
(data (i32.const 0x7F00)
  "+\00-\00*\00quotient\00remainder\00=\00<\00>\00cons\00eq?\00car\00cdr\00null?\00pair?\00number?\00symbol?\00not\00"
  "make-bytevector\00bytevector-length\00bytevector-u8-ref\00bytevector-u8-set!\00"
  "bitwise-and\00bitwise-or\00bitwise-xor\00arithmetic-shift\00list\00length\00append\00apply\00bytevector?\00symbol->bytevector\00read\00eof-object?\00write-bytevector\00write\00eval\00write-error\00"
  "string?\00string-length\00string-byte-ref\00string-append\00string->bytevector\00bytevector->string\00write-string\00bytevector->symbol\00\00")

;; prim_value(id) -> the primitive value with that id
(func $prim_value (export "prim_value") (param $id i32) (result i64)
  (i64.extend_i32_u (i32.or (i32.shl (local.get $id) (i32.const 8)) (i32.const 0x42))))

;; prim_id(v) -> the id of a primitive. Traps unless v is a primitive.
(func $prim_id (export "prim_id") (param $v i64) (result i32)
  (if (i32.eqz (call $is_primitive (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (i32.wrap_i64 (i64.shr_u (local.get $v) (i64.const 8))))

;; make_bool(x) -> true (18) if x is non-zero, else false (10)
(func $make_bool (export "make_bool") (param $x i32) (result i64)
  (select (i64.const 18) (i64.const 10) (local.get $x)))

;; num_add(a, b), num_sub(a, b): fixnum results. Both operands are 63-bit, so
;; the i64 sum or difference cannot itself overflow; only the 63-bit check can fail.
(func $num_add (export "num_add") (param $a i64) (param $b i64) (result i64)
  (call $fix63 (i64.add (call $unfix (call $check_fix (local.get $a)))
                        (call $unfix (call $check_fix (local.get $b))))))

(func $num_sub (export "num_sub") (param $a i64) (param $b i64) (result i64)
  (call $fix63 (i64.sub (call $unfix (call $check_fix (local.get $a)))
                        (call $unfix (call $check_fix (local.get $b))))))

;; num_mul(a, b): the product of two 63-bit numbers can leave i64, which has no
;; wider type here, so the wrapped product is divided back to find that.
(func $num_mul (export "num_mul") (param $a i64) (param $b i64) (result i64)
  (local $x i64)
  (local $y i64)
  (local $p i64)
  (local.set $x (call $unfix (call $check_fix (local.get $a))))
  (local.set $y (call $unfix (call $check_fix (local.get $b))))
  (local.set $p (i64.mul (local.get $x) (local.get $y)))
  ;; a product that left i64 does not divide back. x is not zero here, and the
  ;; one division that would trap needs y = -2^63, which no fixnum is.
  (if (i64.ne (local.get $x) (i64.const 0))
    (then
      (if (i64.ne (i64.div_s (local.get $p) (local.get $x)) (local.get $y))
        (then (call $fail (i32.const 3) (i64.const 34))))))
  (call $fix63 (local.get $p)))

;; num_quotient(a, b): truncated division. Traps on b == 0. The one quotient
;; that overflows 63 bits, -2^62 / -1, is caught by fix63.
(func $num_quotient (export "num_quotient") (param $a i64) (param $b i64) (result i64)
  (local $y i64)
  (local.set $y (call $unfix (call $check_fix (local.get $b))))
  (if (i64.eqz (local.get $y))
    (then (call $fail (i32.const 4) (local.get $a))))
  (call $fix63 (i64.div_s (call $unfix (call $check_fix (local.get $a))) (local.get $y))))

;; num_remainder(a, b): the remainder has the sign of a. Traps on b == 0.
(func $num_remainder (export "num_remainder") (param $a i64) (param $b i64) (result i64)
  (local $y i64)
  (local.set $y (call $unfix (call $check_fix (local.get $b))))
  (if (i64.eqz (local.get $y))
    (then (call $fail (i32.const 4) (local.get $a))))
  (call $fix63 (i64.rem_s (call $unfix (call $check_fix (local.get $a))) (local.get $y))))

;; num_eq, num_lt, num_gt: compare two fixnums, giving true or false. Tagged
;; fixnums keep their order, but untagging first keeps the intent obvious.
(func $num_eq (export "num_eq") (param $a i64) (param $b i64) (result i64)
  (call $make_bool (i64.eq (call $unfix (call $check_fix (local.get $a)))
                           (call $unfix (call $check_fix (local.get $b))))))

(func $num_lt (export "num_lt") (param $a i64) (param $b i64) (result i64)
  (call $make_bool (i64.lt_s (call $unfix (call $check_fix (local.get $a)))
                             (call $unfix (call $check_fix (local.get $b))))))

(func $num_gt (export "num_gt") (param $a i64) (param $b i64) (result i64)
  (call $make_bool (i64.gt_s (call $unfix (call $check_fix (local.get $a)))
                             (call $unfix (call $check_fix (local.get $b))))))

;; arg(args, n) -> element n (from 0) of the argument list
(func $arg (param $args i64) (param $n i32) (result i64)
  (block $done
    (loop $next
      (br_if $done (i32.eqz (local.get $n)))
      (local.set $args (call $cdr (local.get $args)))
      (local.set $n (i32.sub (local.get $n) (i32.const 1)))
      (br $next)))
  (call $car (local.get $args)))

;; call_prim2(id, args) -> the result of a tier 2 primitive, id 17 or higher.
;; Traps on apply (28), eval (35), an unknown id or the wrong number of arguments.
(func $call_prim2 (param $id i32) (param $args i64) (result i64)
  (local $fill i64)
  (if (i32.eq (local.get $id) (i32.const 17))             ;; (n) or (n fill)
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 2))
      (local.set $fill (call $fix (i32.const 0)))
      (if (call $is_pair (call $cdr (local.get $args)))
        (then (local.set $fill (call $arg (local.get $args) (i32.const 1)))))
      (return (call $make_bytevector (call $car (local.get $args)) (local.get $fill)))))
  (if (i32.eq (local.get $id) (i32.const 18))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $bytevector_length (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 19))
    (then
      (call $check_len (local.get $args) (i32.const 2) (i32.const 2))
      (return (call $bytevector_ref (call $car (local.get $args))
                                    (call $arg (local.get $args) (i32.const 1))))))
  (if (i32.eq (local.get $id) (i32.const 20))
    (then
      (call $check_len (local.get $args) (i32.const 3) (i32.const 3))
      (return (call $bytevector_set (call $car (local.get $args))
                                    (call $arg (local.get $args) (i32.const 1))
                                    (call $arg (local.get $args) (i32.const 2))))))
  (if (i32.le_u (local.get $id) (i32.const 24))           ;; 21 to 24: two numbers
    (then
      (call $check_len (local.get $args) (i32.const 2) (i32.const 2))
      (if (i32.eq (local.get $id) (i32.const 21))
        (then (return (call $bit_and (call $car (local.get $args))
                                     (call $arg (local.get $args) (i32.const 1))))))
      (if (i32.eq (local.get $id) (i32.const 22))
        (then (return (call $bit_or (call $car (local.get $args))
                                    (call $arg (local.get $args) (i32.const 1))))))
      (if (i32.eq (local.get $id) (i32.const 23))
        (then (return (call $bit_xor (call $car (local.get $args))
                                     (call $arg (local.get $args) (i32.const 1))))))
      (return (call $arithmetic_shift (call $car (local.get $args))
                                      (call $arg (local.get $args) (i32.const 1))))))
  ;; list: the argument list is already a newly made list
  (if (i32.eq (local.get $id) (i32.const 25))
    (then (return (local.get $args))))
  (if (i32.eq (local.get $id) (i32.const 26))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $fix (call $list_length (call $car (local.get $args)))))))
  (if (i32.eq (local.get $id) (i32.const 27))
    (then (return (call $list_append (local.get $args)))))
  (if (i32.eq (local.get $id) (i32.const 29))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $make_bool (call $is_bytevector (call $car (local.get $args)))))))
  (if (i32.eq (local.get $id) (i32.const 30))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $symbol_bytes (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 31))
    (then
      (call $check_len (local.get $args) (i32.const 0) (i32.const 0))
      (return (call $read_datum))))
  (if (i32.le_u (i32.sub (local.get $id) (i32.const 32)) (i32.const 2))  ;; 32 to 34: one value
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (if (i32.eq (local.get $id) (i32.const 32))
        (then (return (call $make_bool (call $is_eof (call $car (local.get $args)))))))
      (if (i32.eq (local.get $id) (i32.const 33))
        (then (return (call $write_bytes (call $car (local.get $args))))))
      (return (call $write_value (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 36))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $write_error (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 37))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $make_bool (call $is_string (call $car (local.get $args)))))))
  (if (i32.eq (local.get $id) (i32.const 38))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $string_length (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 39))               ;; (s i)
    (then
      (call $check_len (local.get $args) (i32.const 2) (i32.const 2))
      (return (call $string_ref (call $car (local.get $args))
                                (call $arg (local.get $args) (i32.const 1))))))
  (if (i32.eq (local.get $id) (i32.const 40))
    (then (return (call $string_append (local.get $args)))))
  (if (i32.eq (local.get $id) (i32.const 41))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $string_to_bytevector (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 42))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $bytevector_to_string (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 43))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $write_string (call $car (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 44))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (return (call $bytevector_to_symbol (call $car (local.get $args))))))
  (call $fail (i32.const 19) (call $fix (local.get $id))) unreachable)

;; call_prim(id, args) -> the primitive's result. args is the list of already
;; evaluated arguments. Traps on an unknown id or the wrong number of arguments.
;; The if-chain is the switch: the first id that matches returns.
(func $call_prim (export "call_prim") (param $id i32) (param $args i64) (result i64)
  (local $a i64)
  (local $b i64)
  (if (i32.gt_u (local.get $id) (i32.const 16))
    (then (return (call $call_prim2 (local.get $id) (local.get $args)))))
  (if (i32.ge_u (local.get $id) (i32.const 10))
    (then                                                 ;; one argument
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (local.set $a (call $car (local.get $args))))
    (else                                                 ;; two arguments
      (call $check_len (local.get $args) (i32.const 2) (i32.const 2))
      (local.set $a (call $car (local.get $args)))
      (local.set $b (call $car (call $cdr (local.get $args))))))
  (if (i32.eq (local.get $id) (i32.const 0))
    (then (return (call $num_add (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 1))
    (then (return (call $num_sub (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 2))
    (then (return (call $num_mul (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 3))
    (then (return (call $num_quotient (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 4))
    (then (return (call $num_remainder (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 5))
    (then (return (call $num_eq (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 6))
    (then (return (call $num_lt (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 7))
    (then (return (call $num_gt (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 8))
    (then (return (call $cons (local.get $a) (local.get $b)))))
  (if (i32.eq (local.get $id) (i32.const 9))
    (then (return (call $make_bool (call $eq (local.get $a) (local.get $b))))))
  (if (i32.eq (local.get $id) (i32.const 10))
    (then (return (call $car (local.get $a)))))
  (if (i32.eq (local.get $id) (i32.const 11))
    (then (return (call $cdr (local.get $a)))))
  (if (i32.eq (local.get $id) (i32.const 12))
    (then (return (call $make_bool (call $is_nil (local.get $a))))))
  (if (i32.eq (local.get $id) (i32.const 13))
    (then (return (call $make_bool (call $is_pair (local.get $a))))))
  (if (i32.eq (local.get $id) (i32.const 14))
    (then (return (call $make_bool (call $is_fix (local.get $a))))))
  (if (i32.eq (local.get $id) (i32.const 15))
    (then (return (call $make_bool (call $is_symbol (local.get $a))))))
  ;; id 16, not: only false is false
  (call $make_bool (i64.eq (local.get $a) (i64.const 10))))

;; bind_primitives(): define every primitive in $genv, under the names in the
;; table at 0x7F00, numbered by position. Walks the table with one pointer: find
;; the NUL that ends a name, intern the bytes before it, step past the NUL.
(func $bind_primitives (export "bind_primitives")
  (local $p i32)
  (local $start i32)
  (local $id i32)
  (local.set $p (i32.const 0x7F00))
  (block $done
    (loop $next
      (br_if $done (i32.eqz (i32.load8_u (local.get $p))))      ;; empty name: end
      (local.set $start (local.get $p))
      (loop $scan
        (if (i32.load8_u (local.get $p))
          (then
            (local.set $p (i32.add (local.get $p) (i32.const 1)))
            (br $scan))))
      (call $global_define
        (call $intern (local.get $start) (i32.sub (local.get $p) (local.get $start)))
        (call $prim_value (local.get $id)))
      (local.set $id (i32.add (local.get $id) (i32.const 1)))
      (local.set $p (i32.add (local.get $p) (i32.const 1)))     ;; step over the NUL
      (br $next))))
