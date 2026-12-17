;; Unit 040: symbols and interning. See contract/CONTRACT.md "Heap objects".
;; A symbol is a header word (length << 8 | 1) followed by the name bytes.

;; check_obj(v) -> v; traps unless v is a heap object
(func $check_obj (param $v i64) (result i32)
  (if (i32.eqz (call $is_obj (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (i32.wrap_i64 (local.get $v)))

;; obj_type(v) -> the type byte of the header; traps unless v is a heap object
(func $obj_type (export "obj_type") (param $v i64) (result i32)
  (i32.and (i32.load (call $check_obj (local.get $v))) (i32.const 0xFF)))

;; obj_len(v) -> the length field of the header; traps unless v is a heap object
(func $obj_len (export "obj_len") (param $v i64) (result i32)
  (i32.shr_u (i32.load (call $check_obj (local.get $v))) (i32.const 8)))

;; is_symbol(v) -> 1 if v is a heap object of type 1, else 0
(func $is_symbol (export "is_symbol") (param $v i64) (result i32)
  (if (result i32) (call $is_obj (local.get $v))
    (then (i32.eq (call $obj_type (local.get $v)) (i32.const 1)))
    (else (i32.const 0))))

;; make_symbol(src, len) -> a new, uninterned symbol holding a copy of the
;; len bytes at src. Traps if len > 0xFFFFFF.
(func $make_symbol (export "make_symbol") (param $src i32) (param $len i32) (result i64)
  (local $sym i32)
  (if (i32.gt_u (local.get $len) (i32.const 0xFFFFFF))
    (then (call $fail (i32.const 12) (i64.const 34))))
  (local.set $sym (call $alloc (i32.add (i32.const 4) (local.get $len))))
  (i32.store (local.get $sym)
    (i32.or (i32.shl (local.get $len) (i32.const 8)) (i32.const 1)))
  (memory.copy (i32.add (local.get $sym) (i32.const 4)) (local.get $src) (local.get $len))
  (i64.extend_i32_u (local.get $sym)))

;; symbol_copy(sym, dst) -> len; copies the name to dst. Traps unless sym is a symbol.
(func $symbol_copy (export "symbol_copy") (param $sym i64) (param $dst i32) (result i32)
  (local $len i32)
  (if (i32.eqz (call $is_symbol (local.get $sym)))
    (then (call $fail (i32.const 11) (local.get $sym))))
  (local.set $len (call $obj_len (local.get $sym)))
  (memory.copy (local.get $dst)
    (i32.add (i32.wrap_i64 (local.get $sym)) (i32.const 4)) (local.get $len))
  (local.get $len))

;; symbol_eq_bytes(sym, src, len) -> 1 if sym's name is exactly the len bytes at src
(func $symbol_eq_bytes (param $sym i64) (param $src i32) (param $len i32) (result i32)
  (local $i i32)
  (if (i32.ne (call $obj_len (local.get $sym)) (local.get $len))
    (then (return (i32.const 0))))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $i) (local.get $len)))
      (if (i32.ne
            (i32.load8_u
              (i32.add (i32.add (i32.wrap_i64 (local.get $sym)) (i32.const 4)) (local.get $i)))
            (i32.load8_u (i32.add (local.get $src) (local.get $i))))
        (then (return (i32.const 0))))
      (local.set $i (i32.add (local.get $i) (i32.const 1)))
      (br $next)))
  (i32.const 1))

;; intern(src, len) -> the symbol named by those bytes. Scans $symtab; when
;; absent, makes the symbol and conses it onto $symtab.
(func $intern (export "intern") (param $src i32) (param $len i32) (result i64)
  (local $list i64)
  (local $sym i64)
  (local.set $list (global.get $symtab))
  (block $miss
    (loop $next
      (br_if $miss (call $is_nil (local.get $list)))
      (local.set $sym (call $car (local.get $list)))
      (if (call $symbol_eq_bytes (local.get $sym) (local.get $src) (local.get $len))
        (then (return (local.get $sym))))
      (local.set $list (call $cdr (local.get $list)))
      (br $next)))
  (local.set $sym (call $make_symbol (local.get $src) (local.get $len)))
  (global.set $symtab (call $cons (local.get $sym) (global.get $symtab)))
  (local.get $sym))
