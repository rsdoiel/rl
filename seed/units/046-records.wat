;; Unit 046: records, types and methods (DR-0051). See contract/CONTRACT.md "Heap
;; objects" and "Unit 046".
;;
;; A record is a heap object of type 5: the header (n << 8 | 5), four unused bytes, the
;; type descriptor at address + 8, then n fields from address + 16, 8 bytes each. A
;; descriptor is a pair (name . key): the interned qualified name and a fixnum layout key.
;; Two descriptors are the same type when both parts are eq. Every argument and result
;; is a value, so a compiled module can import these.

;; is_type(v) -> 1 if v is a descriptor: a pair holding a symbol and a fixnum
(func $is_type (param $v i64) (result i32)
  (if (result i32) (call $is_pair (local.get $v))
    (then
      (i32.and
        (call $is_symbol (call $car (local.get $v)))
        (call $is_fix (call $cdr (local.get $v)))))
    (else (i32.const 0))))

;; check_type(t) -> t; error 11 unless t is a descriptor
(func $check_type (param $t i64) (result i64)
  (if (i32.eqz (call $is_type (local.get $t)))
    (then (call $fail (i32.const 11) (local.get $t))))
  (local.get $t))

;; make_type(name, key) -> a new descriptor
(func $make_type (export "make_type") (param $name i64) (param $key i64) (result i64)
  (if (i32.eqz (call $is_symbol (local.get $name)))
    (then (call $fail (i32.const 11) (local.get $name))))
  (if (i32.eqz (call $is_fix (local.get $key)))
    (then (call $fail (i32.const 2) (local.get $key))))
  (call $cons (local.get $name) (local.get $key)))

;; same_type(a, b) -> 1 if the names are eq and the keys are eq (no checks)
(func $same_type (param $a i64) (param $b i64) (result i32)
  (i32.and
    (i64.eq (call $car (local.get $a)) (call $car (local.get $b)))
    (i64.eq (call $cdr (local.get $a)) (call $cdr (local.get $b)))))

;; type_same(a, b) -> 1 if both are descriptors and the same type
(func $type_same (export "type_same") (param $a i64) (param $b i64) (result i32)
  (drop (call $check_type (local.get $a)))
  (drop (call $check_type (local.get $b)))
  (call $same_type (local.get $a) (local.get $b)))

;; is_record(v) -> 1 if v is a heap object of type 5
(func $is_record (export "is_record") (param $v i64) (result i32)
  (if (result i32) (call $is_obj (local.get $v))
    (then (i32.eq (call $obj_type (local.get $v)) (i32.const 5)))
    (else (i32.const 0))))

;; check_record(v) -> the address of v; error 11 unless a record
(func $check_record (param $v i64) (result i32)
  (if (i32.eqz (call $is_record (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (i32.wrap_i64 (local.get $v)))

;; make_record(t, n) -> a record of type t with n fields, all unspecified (34)
(func $make_record (export "make_record") (param $t i64) (param $n i64) (result i64)
  (local $r i32)
  (local $len i32)
  (local $p i32)
  (local $end i32)
  (drop (call $check_type (local.get $t)))
  (if (i32.eqz (call $is_fix (local.get $n)))
    (then (call $fail (i32.const 2) (local.get $n))))
  (if (i64.gt_u (call $unfix (local.get $n)) (i64.const 0xFFFFFF))
    (then (call $fail (i32.const 12) (local.get $n))))
  (local.set $len (i32.wrap_i64 (call $unfix (local.get $n))))
  (local.set $r (call $alloc (i32.add (i32.const 16) (i32.shl (local.get $len) (i32.const 3)))))
  (i32.store (local.get $r)
    (i32.or (i32.shl (local.get $len) (i32.const 8)) (i32.const 5)))
  (i64.store offset=8 (local.get $r) (local.get $t))
  (local.set $p (i32.add (local.get $r) (i32.const 16)))
  (local.set $end (i32.add (local.get $p) (i32.shl (local.get $len) (i32.const 3))))
  (block $done
    (loop $next
      (br_if $done (i32.ge_u (local.get $p) (local.get $end)))
      (i64.store (local.get $p) (i64.const 34))
      (local.set $p (i32.add (local.get $p) (i32.const 8)))
      (br $next)))
  (i64.extend_i32_u (local.get $r)))

;; record_type(r) -> the descriptor
(func $record_type (export "record_type") (param $r i64) (result i64)
  (i64.load offset=8 (call $check_record (local.get $r))))

;; record_length(r) -> the field count, a fixnum
(func $record_length (export "record_length") (param $r i64) (result i64)
  (drop (call $check_record (local.get $r)))
  (call $fix (call $obj_len (local.get $r))))

;; record_is(r, t) -> 1 if r is a record whose type is the same as t
(func $record_is (export "record_is") (param $r i64) (param $t i64) (result i32)
  (drop (call $check_type (local.get $t)))
  (if (result i32) (call $is_record (local.get $r))
    (then (call $same_type (call $record_type (local.get $r)) (local.get $t)))
    (else (i32.const 0))))

;; record_slot(r, t, i) -> the address of field i of r, read as type t. Error 11
;; unless r is a record of the name of t, 23 if the key differs, 2 unless i is a
;; fixnum, 12 unless i is below the length
(func $record_slot (param $r i64) (param $t i64) (param $i i64) (result i32)
  (local $rt i64)
  (local $addr i32)
  (drop (call $check_type (local.get $t)))
  (local.set $addr (call $check_record (local.get $r)))
  (local.set $rt (i64.load offset=8 (local.get $addr)))
  (if (i64.ne (call $car (local.get $rt)) (call $car (local.get $t)))
    (then (call $fail (i32.const 11) (local.get $r))))
  (if (i64.ne (call $cdr (local.get $rt)) (call $cdr (local.get $t)))
    (then (call $fail (i32.const 23) (local.get $r))))
  (if (i32.eqz (call $is_fix (local.get $i)))
    (then (call $fail (i32.const 2) (local.get $i))))
  (if (i64.ge_u (call $unfix (local.get $i)) (i64.extend_i32_u (call $obj_len (local.get $r))))
    (then (call $fail (i32.const 12) (local.get $i))))
  (i32.add
    (i32.add (local.get $addr) (i32.const 16))
    (i32.shl (i32.wrap_i64 (call $unfix (local.get $i))) (i32.const 3))))

;; record_ref(r, t, i) -> field i; record_set(r, t, i, v) stores it, gives unspecified
(func $record_ref (export "record_ref") (param $r i64) (param $t i64) (param $i i64) (result i64)
  (i64.load (call $record_slot (local.get $r) (local.get $t) (local.get $i))))

(func $record_set (export "record_set") (param $r i64) (param $t i64) (param $i i64) (param $v i64) (result i64)
  (i64.store (call $record_slot (local.get $r) (local.get $t) (local.get $i)) (local.get $v))
  (i64.const 34))

;; is_procedure_value(v) -> 1 for a closure or a compiled procedure
(func $is_procedure_value (param $v i64) (result i32)
  (i32.or (call $is_closure (local.get $v)) (call $is_compiled (local.get $v))))

;; method_define(g, t, proc): the entry for the generic g takes (t . proc), replacing
;; an entry of the same type in place, else going on the front of the entries
(func $method_define (export "method_define") (param $g i64) (param $t i64) (param $proc i64) (result i64)
  (local $cell i64)
  (local $e i64)
  (if (i32.eqz (call $is_symbol (local.get $g)))
    (then (call $fail (i32.const 11) (local.get $g))))
  (drop (call $check_type (local.get $t)))
  (if (i32.eqz (call $is_procedure_value (local.get $proc)))
    (then (call $fail (i32.const 6) (local.get $proc))))
  ;; the generic's cell
  (local.set $e (global.get $methods))
  (block $found
    (loop $next
      (if (i32.eqz (call $is_pair (local.get $e)))
        (then
          (local.set $cell (call $cons (local.get $g) (i64.const 2)))
          (global.set $methods (call $cons (local.get $cell) (global.get $methods)))
          (br $found)))
      (if (i64.eq (call $car (call $car (local.get $e))) (local.get $g))
        (then (local.set $cell (call $car (local.get $e))) (br $found)))
      (local.set $e (call $cdr (local.get $e)))
      (br $next)))
  ;; an entry of the same type
  (local.set $e (call $cdr (local.get $cell)))
  (block $stored
    (loop $next
      (if (i32.eqz (call $is_pair (local.get $e)))
        (then
          (drop (call $set_cdr (local.get $cell)
            (call $cons (call $cons (local.get $t) (local.get $proc)) (call $cdr (local.get $cell)))))
          (br $stored)))
      (if (call $same_type (call $car (call $car (local.get $e))) (local.get $t))
        (then
          (drop (call $set_cdr (call $car (local.get $e)) (local.get $proc)))
          (br $stored)))
      (local.set $e (call $cdr (local.get $e)))
      (br $next)))
  (i64.const 34))

;; lookup(g, r) -> the procedure of g for the type of r; 0 if there is none (or r is
;; not a record); 1 if there is none but an entry has a type of r's name and another key
(func $lookup (param $g i64) (param $r i64) (result i64)
  (local $rt i64)
  (local $e i64)
  (local $t i64)
  (local $stale i64)
  (if (i32.eqz (call $is_record (local.get $r)))
    (then (return (i64.const 0))))
  (local.set $rt (call $record_type (local.get $r)))
  ;; the generic's entries
  (local.set $e (global.get $methods))
  (block $have
    (loop $next
      (if (i32.eqz (call $is_pair (local.get $e)))
        (then (return (i64.const 0))))
      (if (i64.eq (call $car (call $car (local.get $e))) (local.get $g))
        (then (local.set $e (call $cdr (call $car (local.get $e)))) (br $have)))
      (local.set $e (call $cdr (local.get $e)))
      (br $next)))
  (loop $scan
    (if (call $is_pair (local.get $e))
      (then
        (local.set $t (call $car (call $car (local.get $e))))
        (if (call $same_type (local.get $t) (local.get $rt))
          (then (return (call $cdr (call $car (local.get $e))))))
        (if (i64.eq (call $car (local.get $t)) (call $car (local.get $rt)))
          (then (local.set $stale (i64.const 1))))
        (local.set $e (call $cdr (local.get $e)))
        (br $scan))))
  (local.get $stale))

;; method_find(g, r) -> the procedure; error 22 (value (g r)) if none, 23 (value r) if stale
(func $method_find (export "method_find") (param $g i64) (param $r i64) (result i64)
  (local $p i64)
  (local.set $p (call $lookup (local.get $g) (local.get $r)))
  (if (i64.eqz (local.get $p))
    (then
      (call $fail (i32.const 22)
        (call $cons (local.get $g) (call $cons (local.get $r) (i64.const 2))))))
  (if (i64.eq (local.get $p) (i64.const 1))
    (then (call $fail (i32.const 23) (local.get $r))))
  (local.get $p))

;; method_has(g, r) -> 1 exactly when method_find would return
(func $method_has (export "method_has") (param $g i64) (param $r i64) (result i32)
  (i64.gt_u (call $lookup (local.get $g) (local.get $r)) (i64.const 1)))

;; count_pairs(l) -> the number of pairs in the list l (stops at a non-pair)
(func $count_pairs (param $l i64) (result i32)
  (local $n i32)
  (block $done
    (loop $next
      (br_if $done (i32.eqz (call $is_pair (local.get $l))))
      (local.set $n (i32.add (local.get $n) (i32.const 1)))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (local.get $n))

;; drop_entries(l, name) -> the list l without the entries (type . proc) whose type
;; has the name `name`, unlinked in place
(func $drop_entries (param $l i64) (param $name i64) (result i64)
  (local $prev i64)
  (local $cur i64)
  (block $head
    (loop $next
      (br_if $head (i32.eqz (call $is_pair (local.get $l))))
      (br_if $head
        (i64.ne (call $car (call $car (call $car (local.get $l)))) (local.get $name)))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (if (i32.eqz (call $is_pair (local.get $l)))
    (then (return (local.get $l))))
  (local.set $prev (local.get $l))
  (local.set $cur (call $cdr (local.get $l)))
  (block $done
    (loop $scan
      (br_if $done (i32.eqz (call $is_pair (local.get $cur))))
      (if (i64.eq (call $car (call $car (call $car (local.get $cur)))) (local.get $name))
        (then (drop (call $set_cdr (local.get $prev) (call $cdr (local.get $cur)))))
        (else (local.set $prev (local.get $cur))))
      (local.set $cur (call $cdr (local.get $cur)))
      (br $scan)))
  (local.get $l))

;; drop_empty(l) -> the list l without the generic cells (g . nil), unlinked in place
(func $drop_empty (param $l i64) (result i64)
  (local $prev i64)
  (local $cur i64)
  (block $head
    (loop $next
      (br_if $head (i32.eqz (call $is_pair (local.get $l))))
      (br_if $head (i32.eqz (call $is_nil (call $cdr (call $car (local.get $l))))))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (if (i32.eqz (call $is_pair (local.get $l)))
    (then (return (local.get $l))))
  (local.set $prev (local.get $l))
  (local.set $cur (call $cdr (local.get $l)))
  (block $done
    (loop $scan
      (br_if $done (i32.eqz (call $is_pair (local.get $cur))))
      (if (call $is_nil (call $cdr (call $car (local.get $cur))))
        (then (drop (call $set_cdr (local.get $prev) (call $cdr (local.get $cur)))))
        (else (local.set $prev (local.get $cur))))
      (local.set $cur (call $cdr (local.get $cur)))
      (br $scan)))
  (local.get $l))

;; method_remove_type(name) -> the number of entries removed, a fixnum
(func $method_remove_type (export "method_remove_type") (param $name i64) (result i64)
  (local $e i64)
  (local $cell i64)
  (local $before i32)
  (local $removed i32)
  (if (i32.eqz (call $is_symbol (local.get $name)))
    (then (call $fail (i32.const 11) (local.get $name))))
  (local.set $e (global.get $methods))
  (block $done
    (loop $next
      (br_if $done (i32.eqz (call $is_pair (local.get $e))))
      (local.set $cell (call $car (local.get $e)))
      (local.set $before (call $count_pairs (call $cdr (local.get $cell))))
      (drop (call $set_cdr (local.get $cell)
        (call $drop_entries (call $cdr (local.get $cell)) (local.get $name))))
      (local.set $removed
        (i32.add (local.get $removed)
          (i32.sub (local.get $before) (call $count_pairs (call $cdr (local.get $cell))))))
      (local.set $e (call $cdr (local.get $e)))
      (br $next)))
  (global.set $methods (call $drop_empty (global.get $methods)))
  (call $fix (local.get $removed)))
