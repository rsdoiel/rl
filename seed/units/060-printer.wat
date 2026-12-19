;; Unit 060: the printer. See contract/CONTRACT.md "Unit 060". Writes to $op
;; (OUTBUF = 0x4100 to 0x7EFF). print and print_list recurse on the call stack.

;; out_reset(): start writing at the beginning of OUTBUF
(func $out_reset (export "out_reset")
  (global.set $op (i32.const 0x4100)))

;; out_len() -> bytes written since out_reset
(func $out_len (export "out_len") (result i32)
  (i32.sub (global.get $op) (i32.const 0x4100)))

;; out_byte(c): append one byte. Traps if the buffer is full.
(func $out_byte (export "out_byte") (param $c i32)
  (if (i32.ge_u (global.get $op) (i32.const 0x7F00))
    (then (call $fail (i32.const 17) (i64.const 34))))
  (i32.store8 (global.get $op) (local.get $c))
  (global.set $op (i32.add (global.get $op) (i32.const 1))))

;; Text for the values that have no readable form. They sit in the reserved
;; low memory (see the memory map in the contract).
(data (i32.const 0xB0) "#<closure>")
(data (i32.const 0xBC) "#<primitive>")
(data (i32.const 0xC8) "#<unspecified>")
(data (i32.const 0xD8) "#<macro>")
(data (i32.const 0xE0) "#<eof>")

;; is_macro(v) -> 1 if v is a closure whose fourth cell word is 1, else 0
(func $is_macro (export "is_macro") (param $v i64) (result i32)
  (if (result i32) (call $is_closure (local.get $v))
    (then (i64.eq (i64.load offset=24 (i32.sub (i32.wrap_i64 (local.get $v)) (i32.const 6)))
                  (i64.const 1)))
    (else (i32.const 0))))

;; out_data(addr, len): append len bytes from addr
(func $out_data (param $addr i32) (param $len i32)
  (local $i i32)
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (call $out_byte (i32.load8_u (i32.add (local.get $addr) (local.get $i))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next))))

;; print_uint(m): decimal digits of m, treated as unsigned
(func $print_uint (param $m i64)
  (if (i64.ge_u (local.get $m) (i64.const 10))
    (then (call $print_uint (i64.div_u (local.get $m) (i64.const 10)))))
  (call $out_byte
    (i32.add (i32.const 48) (i32.wrap_i64 (i64.rem_u (local.get $m) (i64.const 10))))))

;; print_int(n): decimal, with '-' for negative numbers
(func $print_int (export "print_int") (param $n i64)
  (if (i64.lt_s (local.get $n) (i64.const 0))
    (then
      (call $out_byte (i32.const 45))
      (local.set $n (i64.sub (i64.const 0) (local.get $n)))))
  (call $print_uint (local.get $n)))

;; print_symbol(s): the symbol's name bytes
(func $print_symbol (param $s i64)
  (local $i i32)
  (local $len i32)
  (local.set $len (call $obj_len (local.get $s)))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (call $out_byte
        (i32.load8_u
          (i32.add (i32.add (i32.wrap_i64 (local.get $s)) (i32.const 4)) (local.get $i))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next))))

;; print_list(p): "(a b c)", or "(a b . c)" when the last cdr is not nil
(func $print_list (param $p i64)
  (local $tail i64)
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

;; print_bytevector(b): "#u8(1 2 3)". The reader cannot read this form back.
(func $print_bytevector (param $b i64)
  (local $i i32)
  (local $len i32)
  (local.set $len (call $obj_len (local.get $b)))
  (call $out_byte (i32.const 35))                   ;; #
  (call $out_byte (i32.const 117))                  ;; u
  (call $out_byte (i32.const 56))                   ;; 8
  (call $out_byte (i32.const 40))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (if (local.get $i)
        (then (call $out_byte (i32.const 32))))
      (call $print_uint
        (i64.load8_u
          (i32.add (i32.add (i32.wrap_i64 (local.get $b)) (i32.const 4)) (local.get $i))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next)))
  (call $out_byte (i32.const 41)))

;; out_hex(d): the lowercase hex digit of d (0 to 15)
(func $out_hex (param $d i32)
  (call $out_byte
    (i32.add (local.get $d)
      (select (i32.const 48) (i32.const 87) (i32.lt_u (local.get $d) (i32.const 10))))))

;; print_string(s): "..." with \" \\ \n \t \r for those characters and \xHH
;; for any other byte below 0x20 and for 0x7F; every other byte as it is, so
;; the reader reads the text back (DR-0049)
(func $print_string (param $s i64)
  (local $i i32)
  (local $len i32)
  (local $c i32)
  (local.set $len (call $obj_len (local.get $s)))
  (call $out_byte (i32.const 34))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (local.set $c
        (i32.load8_u
          (i32.add (i32.add (i32.wrap_i64 (local.get $s)) (i32.const 4)) (local.get $i))))
      (if (i32.or (i32.eq (local.get $c) (i32.const 34)) (i32.eq (local.get $c) (i32.const 92)))
        (then
          (call $out_byte (i32.const 92))
          (call $out_byte (local.get $c)))
        (else
          (if (i32.eq (local.get $c) (i32.const 10))
            (then (call $out_byte (i32.const 92)) (call $out_byte (i32.const 110)))
            (else
              (if (i32.eq (local.get $c) (i32.const 9))
                (then (call $out_byte (i32.const 92)) (call $out_byte (i32.const 116)))
                (else
                  (if (i32.eq (local.get $c) (i32.const 13))
                    (then (call $out_byte (i32.const 92)) (call $out_byte (i32.const 114)))
                    (else
                      (if (i32.or (i32.lt_u (local.get $c) (i32.const 32)) (i32.eq (local.get $c) (i32.const 127)))
                        (then
                          (call $out_byte (i32.const 92))
                          (call $out_byte (i32.const 120))
                          (call $out_hex (i32.shr_u (local.get $c) (i32.const 4)))
                          (call $out_hex (i32.and (local.get $c) (i32.const 15))))
                        (else (call $out_byte (local.get $c))))))))))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next)))
  (call $out_byte (i32.const 34)))

;; print_record(r): #<Geo.Point 1 2>, the type's name then each field (DR-0051)
(func $print_record (param $r i64)
  (local $i i32)
  (local $len i32)
  (local.set $len (call $obj_len (local.get $r)))
  (call $out_byte (i32.const 35))
  (call $out_byte (i32.const 60))
  (call $print_symbol (call $car (call $record_type (local.get $r))))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (call $out_byte (i32.const 32))
      (call $print
        (i64.load
          (i32.add (i32.add (i32.wrap_i64 (local.get $r)) (i32.const 16))
            (i32.shl (local.get $i) (i32.const 3)))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next)))
  (call $out_byte (i32.const 62)))

;; print(v): fixnum, symbol, list, bytevector, string, (), #t, #f, #<closure>, #<macro>,
;; #<primitive>, #<unspecified> or #<eof>. Traps on anything else.
(func $print (export "print") (param $v i64)
  (if (call $is_fix (local.get $v))
    (then (call $print_int (call $unfix (local.get $v))) (return)))
  (if (call $is_nil (local.get $v))
    (then (call $out_byte (i32.const 40)) (call $out_byte (i32.const 41)) (return)))
  (if (i64.eq (local.get $v) (i64.const 18))
    (then (call $out_byte (i32.const 35)) (call $out_byte (i32.const 116)) (return)))
  (if (i64.eq (local.get $v) (i64.const 10))
    (then (call $out_byte (i32.const 35)) (call $out_byte (i32.const 102)) (return)))
  (if (call $is_pair (local.get $v))
    (then (call $print_list (local.get $v)) (return)))
  (if (call $is_symbol (local.get $v))
    (then (call $print_symbol (local.get $v)) (return)))
  (if (call $is_obj (local.get $v))
    (then
      (if (i32.eq (call $obj_type (local.get $v)) (i32.const 2))
        (then (call $print_bytevector (local.get $v)) (return)))
      (if (i32.eq (call $obj_type (local.get $v)) (i32.const 4))
        (then (call $print_string (local.get $v)) (return)))
      (if (i32.eq (call $obj_type (local.get $v)) (i32.const 5))
        (then (call $print_record (local.get $v)) (return)))))
  (if (call $is_compiled (local.get $v))
    (then (call $out_data (i32.const 0xB0) (i32.const 10)) (return)))
  (if (i64.eq (local.get $v) (i64.const 26))
    (then (call $out_data (i32.const 0xE0) (i32.const 6)) (return)))
  (if (call $is_macro (local.get $v))
    (then (call $out_data (i32.const 0xD8) (i32.const 8)) (return)))
  (if (call $is_closure (local.get $v))
    (then (call $out_data (i32.const 0xB0) (i32.const 10)) (return)))
  (if (call $is_primitive (local.get $v))
    (then (call $out_data (i32.const 0xBC) (i32.const 12)) (return)))
  (if (i64.eq (local.get $v) (i64.const 34))
    (then (call $out_data (i32.const 0xC8) (i32.const 14)) (return)))
  (call $fail (i32.const 18) (local.get $v)) unreachable)
