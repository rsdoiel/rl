;; Unit 030: pairs. See contract/CONTRACT.md "Value tags" and "Functions".
;; A pair value p is address|4; car is at p-4, cdr is at p.

;; check_pair(p) -> p; traps unless p is a pair
(func $check_pair (param $p i64) (result i32)
  (if (i32.eqz (call $is_pair (local.get $p)))
    (then (call $fail (i32.const 1) (local.get $p))))
  (i32.wrap_i64 (local.get $p)))

;; cons(a, d) -> a new pair
(func $cons (export "cons") (param $a i64) (param $d i64) (result i64)
  (local $addr i32)
  (local.set $addr (call $alloc (i32.const 16)))
  (i64.store (local.get $addr) (local.get $a))
  (i64.store offset=8 (local.get $addr) (local.get $d))
  (i64.extend_i32_u (i32.or (local.get $addr) (i32.const 4))))

;; car(p) -> first element; traps unless p is a pair
(func $car (export "car") (param $p i64) (result i64)
  (i64.load (i32.sub (call $check_pair (local.get $p)) (i32.const 4))))

;; cdr(p) -> rest; traps unless p is a pair
(func $cdr (export "cdr") (param $p i64) (result i64)
  (i64.load (i32.add (call $check_pair (local.get $p)) (i32.const 4))))

;; set_car(p, v) -> p; traps unless p is a pair
(func $set_car (export "set_car") (param $p i64) (param $v i64) (result i64)
  (i64.store (i32.sub (call $check_pair (local.get $p)) (i32.const 4)) (local.get $v))
  (local.get $p))

;; set_cdr(p, v) -> p; traps unless p is a pair
(func $set_cdr (export "set_cdr") (param $p i64) (param $v i64) (result i64)
  (i64.store (i32.add (call $check_pair (local.get $p)) (i32.const 4)) (local.get $v))
  (local.get $p))
