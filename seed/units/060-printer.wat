;; Unit 060: the printer. See contract/CONTRACT.md "Unit 060". Writes to $op
;; (OUTBUF = 0x4100, 16 KiB). print and print_list recurse on the call stack.

;; out_reset(): start writing at the beginning of OUTBUF
(func $out_reset (export "out_reset")
  (global.set $op (i32.const 0x4100)))

;; out_len() -> bytes written since out_reset
(func $out_len (export "out_len") (result i32)
  (i32.sub (global.get $op) (i32.const 0x4100)))

;; out_byte(c): append one byte. Traps if the buffer is full.
(func $out_byte (export "out_byte") (param $c i32)
  (if (i32.ge_u (global.get $op) (i32.const 0x8100))
    (then unreachable))
  (i32.store8 (global.get $op) (local.get $c))
  (global.set $op (i32.add (global.get $op) (i32.const 1))))

;; print_uint(m): decimal digits of m, treated as unsigned
(func $print_uint (param $m i32)
  (if (i32.ge_u (local.get $m) (i32.const 10))
    (then (call $print_uint (i32.div_u (local.get $m) (i32.const 10)))))
  (call $out_byte
    (i32.add (i32.const 48) (i32.rem_u (local.get $m) (i32.const 10)))))

;; print_int(n): decimal, with '-' for negative numbers
(func $print_int (export "print_int") (param $n i32)
  (if (i32.lt_s (local.get $n) (i32.const 0))
    (then
      (call $out_byte (i32.const 45))
      (local.set $n (i32.sub (i32.const 0) (local.get $n)))))
  (call $print_uint (local.get $n)))

;; print_symbol(s): the symbol's name bytes
(func $print_symbol (param $s i32)
  (local $i i32)
  (local $len i32)
  (local.set $len (call $obj_len (local.get $s)))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (call $out_byte
        (i32.load8_u (i32.add (i32.add (local.get $s) (i32.const 4)) (local.get $i))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next))))

;; print_list(p): "(a b c)", or "(a b . c)" when the last cdr is not nil
(func $print_list (param $p i32)
  (local $tail i32)
  (call $out_byte (i32.const 40))
  (call $print (call $car (local.get $p)))
  (local.set $tail (call $cdr (local.get $p)))
  (loop $next
    (if (call $is_nil (local.get $tail))
      (then
        (call $out_byte (i32.const 41))
        (return)))
    (if (call $is_pair (local.get $tail))
      (then
        (call $out_byte (i32.const 32))
        (call $print (call $car (local.get $tail)))
        (local.set $tail (call $cdr (local.get $tail)))
        (br $next)))
    (call $out_byte (i32.const 32))
    (call $out_byte (i32.const 46))
    (call $out_byte (i32.const 32))
    (call $print (local.get $tail))
    (call $out_byte (i32.const 41))))

;; print(v): fixnum, symbol, list, (), #t or #f. Traps on anything else.
(func $print (export "print") (param $v i32)
  (if (call $is_fix (local.get $v))
    (then (call $print_int (call $unfix (local.get $v))) (return)))
  (if (call $is_nil (local.get $v))
    (then (call $out_byte (i32.const 40)) (call $out_byte (i32.const 41)) (return)))
  (if (i32.eq (local.get $v) (i32.const 18))
    (then (call $out_byte (i32.const 35)) (call $out_byte (i32.const 116)) (return)))
  (if (i32.eq (local.get $v) (i32.const 10))
    (then (call $out_byte (i32.const 35)) (call $out_byte (i32.const 102)) (return)))
  (if (call $is_pair (local.get $v))
    (then (call $print_list (local.get $v)) (return)))
  (if (call $is_symbol (local.get $v))
    (then (call $print_symbol (local.get $v)) (return)))
  unreachable)
