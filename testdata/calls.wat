;; A hand-written stand-in for a compiled module (DR-0004, DR-0008 to DR-0021),
;; used to test the runtime before there is a compiler. It follows "Compiled
;; modules" in contract/CONTRACT.md, so it shows what the compiler has to emit.
;; It imports the runtime as "rl", defines some compiled procedures and then
;; evaluates standard input.
;; A fixnum n is written as the constant 2n+1, and () is 2.
;; It uses return_call_indirect: assemble with wat2wasm --enable-tail-call.
(module
  (type $proc (func (param i32 i32) (result i32)))
  (import "rl" "memory" (memory 2))
  (import "rl" "table" (table 8192 funcref))
  (import "rl" "code_base" (global $base i32))
  (import "rl" "rt_init" (func $rt_init))
  (import "rl" "eval" (func $eval (param i32) (result i32)))
  (import "rl" "code_of" (func $code_of (param i32) (result i32)))
  (import "rl" "make_compiled" (func $make_compiled (param i32 i32) (result i32)))
  (import "rl" "compiled_code" (func $compiled_code (param i32) (result i32)))
  (import "rl" "compiled_ref" (func $compiled_ref (param i32 i32) (result i32)))
  (import "rl" "compiled_set" (func $compiled_set (param i32 i32 i32)))
  (import "rl" "arity_error" (func $arity_error (param i32)))
  (import "rl" "push" (func $push (param i32)))
  (import "rl" "pop" (func $pop (result i32)))
  (import "rl" "global_cell" (func $global_cell (param i32) (result i32)))
  (import "rl" "global_ref" (func $global_ref (param i32) (result i32)))
  (import "rl" "global_set" (func $global_set (param i32 i32) (result i32)))
  (import "rl" "intern" (func $intern (param i32 i32) (result i32)))
  (import "rl" "cons" (func $cons (param i32 i32) (result i32)))
  (import "rl" "cdr" (func $cdr (param i32) (result i32)))
  (import "rl" "set_cdr" (func $set_cdr (param i32 i32) (result i32)))
  (import "rl" "num_add" (func $num_add (param i32 i32) (result i32)))
  (import "rl" "num_sub" (func $num_sub (param i32 i32) (result i32)))
  (import "rl" "num_eq" (func $num_eq (param i32 i32) (result i32)))
  (import "rl" "read_datum" (func $read_datum (result i32)))
  (import "rl" "is_eof" (func $is_eof (param i32) (result i32)))

  (elem (offset (global.get $base))
        $add1 $addk $call1 $count $gather $tail1
        $call2 $konst $peek $bump $make_counter $counter_body)

  ;; the names, in the reader's input buffer, which rt_init does not use
  (data (i32.const 0x100)
    "add1add10call1countgathertail1call2konstpeekbumpmake-counterlatercountersevendefine-macro")

  ;; one cell for each global the module names
  (global $g_add1 (mut i32) (i32.const 0))
  (global $g_add10 (mut i32) (i32.const 0))
  (global $g_call1 (mut i32) (i32.const 0))
  (global $g_count (mut i32) (i32.const 0))
  (global $g_gather (mut i32) (i32.const 0))
  (global $g_tail1 (mut i32) (i32.const 0))
  (global $g_call2 (mut i32) (i32.const 0))
  (global $g_konst (mut i32) (i32.const 0))
  (global $g_peek (mut i32) (i32.const 0))
  (global $g_bump (mut i32) (i32.const 0))
  (global $g_make_counter (mut i32) (i32.const 0))
  (global $g_later (mut i32) (i32.const 0))
  (global $g_counter (mut i32) (i32.const 0))
  ;; the quoted constants
  (global $k_list (mut i32) (i32.const 0))
  (global $k_macro (mut i32) (i32.const 0))

  ;; (add1 x)
  (func $add1 (type $proc)
    (local $x i32) (local $r i32)
    (if (i32.ne (local.get 1) (i32.const 1))
      (then (call $arity_error (local.get 1))))
    (local.set $x (call $pop))
    (call $push (local.get $x))
    (local.set $r (call $num_add (local.get $x) (i32.const 3)))
    (drop (call $pop))
    (local.get $r))

  ;; (add10 x): 10 is captured. A procedure that reads a capture keeps self on
  ;; the stack: a tail caller has dropped its frame, so nothing else may hold it.
  (func $addk (type $proc)
    (local $x i32) (local $r i32)
    (if (i32.ne (local.get 1) (i32.const 1))
      (then (call $arity_error (local.get 1))))
    (local.set $x (call $pop))
    (call $push (local.get 0))
    (call $push (local.get $x))
    (local.set $r
      (call $num_add (local.get $x) (call $compiled_ref (local.get 0) (i32.const 0))))
    (drop (call $pop))
    (drop (call $pop))
    (local.get $r))

  ;; (call1 f x): a call that is not a tail call
  (func $call1 (type $proc)
    (local $x i32) (local $f i32) (local $r i32)
    (if (i32.ne (local.get 1) (i32.const 2))
      (then (call $arity_error (local.get 1))))
    (local.set $x (call $pop))
    (local.set $f (call $pop))
    (call $push (local.get $f))
    (call $push (local.get $x))
    (call $push (local.get $x))                       ;; the argument
    (local.set $r
      (call_indirect (type $proc)
        (local.get $f) (i32.const 1) (call $code_of (local.get $f))))
    (drop (call $pop))
    (drop (call $pop))
    (local.get $r))

  ;; (count n): (if (= n 0) 99 (count (- n 1))). The call to itself goes through
  ;; the global, like any other: the name may be redefined.
  (func $count (type $proc)
    (local $n i32) (local $f i32) (local $a i32)
    (if (i32.ne (local.get 1) (i32.const 1))
      (then (call $arity_error (local.get 1))))
    (local.set $n (call $pop))
    (call $push (local.get $n))
    (if (i32.eq (call $num_eq (local.get $n) (i32.const 1)) (i32.const 18))
      (then
        (drop (call $pop))
        (return (i32.const 199))))
    (local.set $f (call $global_ref (global.get $g_count)))
    (call $push (local.get $f))
    (call $push (call $num_sub (local.get $n) (i32.const 3)))    ;; the argument
    ;; a tail call: take the arguments off, drop the frame, put them back
    (local.set $a (call $pop))
    (drop (call $pop))
    (drop (call $pop))
    (call $push (local.get $a))
    (return_call_indirect (type $proc)
      (local.get $f) (i32.const 1) (call $code_of (local.get $f))))

  ;; (gather a ...): the arguments as a list. Those not yet consed are still on
  ;; the stack; what is handed to cons is the runtime's to keep.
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
    (local $x i32) (local $f i32) (local $a i32)
    (if (i32.ne (local.get 1) (i32.const 2))
      (then (call $arity_error (local.get 1))))
    (local.set $x (call $pop))
    (local.set $f (call $pop))
    (call $push (local.get $f))
    (call $push (local.get $x))
    (call $push (local.get $x))                       ;; the argument
    (local.set $a (call $pop))
    (drop (call $pop))
    (drop (call $pop))
    (call $push (local.get $a))
    (return_call_indirect (type $proc)
      (local.get $f) (i32.const 1) (call $code_of (local.get $f))))

  ;; (call2 f a b)
  (func $call2 (type $proc)
    (local $a i32) (local $b i32) (local $f i32) (local $r i32)
    (if (i32.ne (local.get 1) (i32.const 3))
      (then (call $arity_error (local.get 1))))
    (local.set $b (call $pop))
    (local.set $a (call $pop))
    (local.set $f (call $pop))
    (call $push (local.get $f))
    (call $push (local.get $a))
    (call $push (local.get $b))
    (call $push (local.get $a))                       ;; the arguments
    (call $push (local.get $b))
    (local.set $r
      (call_indirect (type $proc)
        (local.get $f) (i32.const 2) (call $code_of (local.get $f))))
    (drop (call $pop))
    (drop (call $pop))
    (drop (call $pop))
    (local.get $r))

  ;; (konst): (quote (1 2 3))
  (func $konst (type $proc)
    (if (i32.ne (local.get 1) (i32.const 0))
      (then (call $arity_error (local.get 1))))
    (global.get $k_list))

  ;; (peek): the global later, which this module never defines
  (func $peek (type $proc)
    (if (i32.ne (local.get 1) (i32.const 0))
      (then (call $arity_error (local.get 1))))
    (call $global_ref (global.get $g_later)))

  ;; (bump): (set! counter (+ counter 1))
  (func $bump (type $proc)
    (if (i32.ne (local.get 1) (i32.const 0))
      (then (call $arity_error (local.get 1))))
    (call $global_set
      (global.get $g_counter)
      (call $num_add (call $global_ref (global.get $g_counter)) (i32.const 3))))

  ;; (make-counter): (let ((n 0)) (lambda () (set! n (+ n 1)) n)). n is set!, so
  ;; it lives in a box, here the cdr of a pair.
  (func $make_counter (type $proc)
    (local $box i32) (local $f i32)
    (if (i32.ne (local.get 1) (i32.const 0))
      (then (call $arity_error (local.get 1))))
    (local.set $box (call $cons (i32.const 2) (i32.const 1)))
    (call $push (local.get $box))
    (local.set $f
      (call $make_compiled (i32.add (global.get $base) (i32.const 11)) (i32.const 1)))
    (call $compiled_set (local.get $f) (i32.const 0) (local.get $box))
    (drop (call $pop))
    (local.get $f))

  ;; the lambda in make-counter
  (func $counter_body (type $proc)
    (local $box i32) (local $r i32)
    (if (i32.ne (local.get 1) (i32.const 0))
      (then (call $arity_error (local.get 1))))
    (call $push (local.get 0))
    (local.set $box (call $compiled_ref (local.get 0) (i32.const 0)))
    (drop (call $set_cdr (local.get $box)
                         (call $num_add (call $cdr (local.get $box)) (i32.const 3))))
    (local.set $r (call $cdr (local.get $box)))
    (drop (call $pop))
    (local.get $r))

  ;; define(cell, slot, captured): (define name (lambda ...)) at top level
  (func $define (param $cell i32) (param $k i32) (param $n i32) (result i32)
    (local $f i32)
    (local.set $f
      (call $make_compiled (i32.add (global.get $base) (local.get $k)) (local.get $n)))
    (drop (call $set_cdr (local.get $cell) (local.get $f)))
    (local.get $f))

  (func (export "_start")
    (local $v i32) (local $head i32)
    (call $rt_init)
    (global.set $g_add1 (call $global_cell (call $intern (i32.const 0x100) (i32.const 4))))
    (global.set $g_add10 (call $global_cell (call $intern (i32.const 0x104) (i32.const 5))))
    (global.set $g_call1 (call $global_cell (call $intern (i32.const 0x109) (i32.const 5))))
    (global.set $g_count (call $global_cell (call $intern (i32.const 0x10E) (i32.const 5))))
    (global.set $g_gather (call $global_cell (call $intern (i32.const 0x113) (i32.const 6))))
    (global.set $g_tail1 (call $global_cell (call $intern (i32.const 0x119) (i32.const 5))))
    (global.set $g_call2 (call $global_cell (call $intern (i32.const 0x11E) (i32.const 5))))
    (global.set $g_konst (call $global_cell (call $intern (i32.const 0x123) (i32.const 5))))
    (global.set $g_peek (call $global_cell (call $intern (i32.const 0x128) (i32.const 4))))
    (global.set $g_bump (call $global_cell (call $intern (i32.const 0x12C) (i32.const 4))))
    (global.set $g_make_counter (call $global_cell (call $intern (i32.const 0x130) (i32.const 12))))
    (global.set $g_later (call $global_cell (call $intern (i32.const 0x13C) (i32.const 5))))
    (global.set $g_counter (call $global_cell (call $intern (i32.const 0x141) (i32.const 7))))

    ;; (quote (1 2 3)), pushed and never popped
    (global.set $k_list
      (call $cons (i32.const 3) (call $cons (i32.const 5) (call $cons (i32.const 7) (i32.const 2)))))
    (call $push (global.get $k_list))

    ;; (quote (define-macro (seven) 7)). (seven) is on the stack while the rest
    ;; is being made.
    (local.set $head (call $cons (call $intern (i32.const 0x148) (i32.const 5)) (i32.const 2)))
    (call $push (local.get $head))
    (global.set $k_macro
      (call $cons (call $intern (i32.const 0x14D) (i32.const 12))
        (call $cons (local.get $head) (call $cons (i32.const 15) (i32.const 2)))))
    (drop (call $pop))
    (call $push (global.get $k_macro))

    ;; the top-level forms, in order
    (drop (call $eval (global.get $k_macro)))
    (drop (call $define (global.get $g_add1) (i32.const 0) (i32.const 0)))
    (call $compiled_set
      (call $define (global.get $g_add10) (i32.const 1) (i32.const 1))
      (i32.const 0) (i32.const 21))
    (drop (call $define (global.get $g_call1) (i32.const 2) (i32.const 0)))
    (drop (call $define (global.get $g_count) (i32.const 3) (i32.const 0)))
    (drop (call $define (global.get $g_gather) (i32.const 4) (i32.const 0)))
    (drop (call $define (global.get $g_tail1) (i32.const 5) (i32.const 0)))
    (drop (call $define (global.get $g_call2) (i32.const 6) (i32.const 0)))
    (drop (call $define (global.get $g_konst) (i32.const 7) (i32.const 0)))
    (drop (call $define (global.get $g_peek) (i32.const 8) (i32.const 0)))
    (drop (call $define (global.get $g_bump) (i32.const 9) (i32.const 0)))
    (drop (call $define (global.get $g_make_counter) (i32.const 10) (i32.const 0)))

    ;; then standard input
    (block $done
      (loop $next
        (local.set $v (call $read_datum))
        (br_if $done (call $is_eof (local.get $v)))
        (drop (call $eval (local.get $v)))
        (br $next)))))
