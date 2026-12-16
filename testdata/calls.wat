;; A hand-written stand-in for a compiled module (DR-0004, DR-0008 to DR-0012),
;; used to test the runtime before there is a compiler. It imports the seed as
;; "rl", defines a few compiled procedures and then evaluates standard input.
;; It uses return_call_indirect: assemble with wat2wasm --enable-tail-call.
(module
  (type $proc (func (param i32 i32) (result i32)))
  (import "rl" "memory" (memory 2))
  (import "rl" "table" (table 8192 funcref))
  (import "rl" "code_base" (global $base i32))
  (import "rl" "rt_init" (func $rt_init))
  (import "rl" "read_datum" (func $read_datum (result i32)))
  (import "rl" "is_eof" (func $is_eof (param i32) (result i32)))
  (import "rl" "eval" (func $eval (param i32) (result i32)))
  (import "rl" "intern" (func $intern (param i32 i32) (result i32)))
  (import "rl" "global_define" (func $global_define (param i32 i32)))
  (import "rl" "make_compiled" (func $make_compiled (param i32 i32) (result i32)))
  (import "rl" "compiled_code" (func $compiled_code (param i32) (result i32)))
  (import "rl" "compiled_ref" (func $compiled_ref (param i32 i32) (result i32)))
  (import "rl" "compiled_set" (func $compiled_set (param i32 i32 i32)))
  (import "rl" "code_of" (func $code_of (param i32) (result i32)))
  (import "rl" "push" (func $push (param i32)))
  (import "rl" "pop" (func $pop (result i32)))
  (import "rl" "cons" (func $cons (param i32 i32) (result i32)))
  (import "rl" "num_add" (func $add (param i32 i32) (result i32)))
  (import "rl" "num_sub" (func $sub (param i32 i32) (result i32)))
  (import "rl" "num_eq" (func $num_eq (param i32 i32) (result i32)))

  (elem (offset (global.get $base))
        $add1 $addk $call1 $count $gather $tail1 $call2)
  (data $names "add1add10call1countgathertail1call2")

  ;; (add1 x)
  (func $add1 (type $proc)
    (call $add (call $pop) (i32.const 3)))

  ;; (add10 x): 10 is captured
  (func $addk (type $proc)
    (call $add (call $pop) (call $compiled_ref (local.get 0) (i32.const 0))))

  ;; (call1 f x): a call that is not a tail call
  (func $call1 (type $proc)
    (local $x i32) (local $f i32)
    (local.set $x (call $pop))
    (local.set $f (call $pop))
    (call $push (local.get $x))
    (call_indirect (type $proc)
      (local.get $f) (i32.const 1) (call $code_of (local.get $f))))

  ;; (count n): a self tail call down to 0, then 99
  (func $count (type $proc)
    (local $n i32)
    (local.set $n (call $pop))
    (if (i32.eq (call $num_eq (local.get $n) (i32.const 1)) (i32.const 18))
      (then (return (i32.const 199))))
    (call $push (call $sub (local.get $n) (i32.const 3)))
    (return_call_indirect (type $proc)
      (local.get 0) (i32.const 1) (call $compiled_code (local.get 0))))

  ;; (gather a ...): the arguments as a list
  (func $gather (type $proc)
    (local $n i32) (local $l i32)
    (local.set $n (local.get 1))
    (local.set $l (i32.const 2))
    (block $done
      (loop $next
        (br_if $done (i32.eqz (local.get $n)))
        (local.set $l (call $cons (call $pop) (local.get $l)))
        (local.set $n (i32.sub (local.get $n) (i32.const 1)))
        (br $next)))
    (local.get $l))

  ;; (tail1 f x): the same as call1, as a tail call
  (func $tail1 (type $proc)
    (local $x i32) (local $f i32)
    (local.set $x (call $pop))
    (local.set $f (call $pop))
    (call $push (local.get $x))
    (return_call_indirect (type $proc)
      (local.get $f) (i32.const 1) (call $code_of (local.get $f))))

  ;; (call2 f a b)
  (func $call2 (type $proc)
    (local $a i32) (local $b i32) (local $f i32)
    (local.set $b (call $pop))
    (local.set $a (call $pop))
    (local.set $f (call $pop))
    (call $push (local.get $a))
    (call $push (local.get $b))
    (call_indirect (type $proc)
      (local.get $f) (i32.const 2) (call $code_of (local.get $f))))

  ;; define(name address, length, slot, captured) -> the new procedure
  (func $define (param $at i32) (param $len i32) (param $k i32) (param $n i32)
                (result i32)
    (local $f i32)
    (local.set $f
      (call $make_compiled (i32.add (global.get $base) (local.get $k)) (local.get $n)))
    (call $global_define (call $intern (local.get $at) (local.get $len)) (local.get $f))
    (local.get $f))

  (func (export "_start")
    (local $v i32)
    (call $rt_init)
    ;; names go in the reader's input buffer, which _start does not use
    (memory.init $names (i32.const 0x100) (i32.const 0) (i32.const 35))
    (drop (call $define (i32.const 0x100) (i32.const 4) (i32.const 0) (i32.const 0)))
    (call $compiled_set
      (call $define (i32.const 0x104) (i32.const 5) (i32.const 1) (i32.const 1))
      (i32.const 0) (i32.const 21))
    (drop (call $define (i32.const 0x109) (i32.const 5) (i32.const 2) (i32.const 0)))
    (drop (call $define (i32.const 0x10E) (i32.const 5) (i32.const 3) (i32.const 0)))
    (drop (call $define (i32.const 0x113) (i32.const 6) (i32.const 4) (i32.const 0)))
    (drop (call $define (i32.const 0x119) (i32.const 5) (i32.const 5) (i32.const 0)))
    (drop (call $define (i32.const 0x11E) (i32.const 5) (i32.const 6) (i32.const 0)))
    (block $done
      (loop $next
        (local.set $v (call $read_datum))
        (br_if $done (call $is_eof (local.get $v)))
        (drop (call $eval (local.get $v)))
        (br $next)))))
