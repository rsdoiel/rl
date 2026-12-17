;; Unit 110: the way into the function table (DR-0010, DR-0012). See
;; contract/CONTRACT.md "Calling procedures".
;;
;; A compiled call site pushes its arguments on the explicit stack and does
;; call_indirect through slot code_of(f) with (f, argc). Compiled procedures
;; have their own slot; closures and primitives share the two trampolines below,
;; so the call site never needs to know which kind f is.

;; code_of(f) -> the slot that runs f. Traps unless f is a procedure.
(func $code_of (export "code_of") (param $f i64) (result i32)
  (if (call $is_compiled (local.get $f))
    (then (return (call $compiled_code (local.get $f)))))
  (if (call $is_closure (local.get $f))
    (then
      (if (i32.eqz (call $is_macro (local.get $f)))
        (then (return (i32.const 1))))))
  (if (call $is_primitive (local.get $f))
    (then (return (i32.const 2))))
  (call $fail (i32.const 6) (local.get $f)) unreachable)

;; the first table slot not yet given out; it starts at code_base
(global $next_slot (mut i32) (i32.const 3))

;; slots_reserve(n) -> the first of n table slots, for a loaded module's
;; procedures (DS-0001). Slots are never given back (DR-0034).
(func $slots_reserve (export "slots_reserve") (param $n i32) (result i32)
  (local $first i32)
  (local.set $first (global.get $next_slot))
  (if (i32.gt_u (local.get $n) (i32.sub (i32.const 8192) (local.get $first)))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (global.set $next_slot (i32.add (local.get $first) (local.get $n)))
  (local.get $first))

;; finish_apply(f, args) -> the value of f applied to args, by running the
;; evaluator until that call returns. It may be entered while an evaluator is
;; already running: the frames below HALT are not touched.
(func $finish_apply (param $f i64) (param $args i64) (result i64)
  (call $push (i64.const 0))                        ;; HALT
  (call $run (call $apply (local.get $f) (local.get $args))))

;; slot 1: a closure called from compiled code
(func $call_closure (type $proc)
  (call $finish_apply (local.get 0) (call $pop_args (local.get 1))))

;; slot 2: a primitive called from compiled code. apply (28) and eval (35) need
;; the evaluator's machine; the others are a direct call.
(func $call_primitive (type $proc)
  (local $id i32)
  (local $args i64)
  (local.set $id (call $prim_id (local.get 0)))
  (local.set $args (call $pop_args (local.get 1)))
  (if (i32.or (i32.eq (local.get $id) (i32.const 28))
              (i32.eq (local.get $id) (i32.const 35)))
    (then (return (call $finish_apply (local.get 0) (local.get $args)))))
  (call $call_prim (local.get $id) (local.get $args)))

(elem (i32.const 1) $call_closure $call_primitive)

;; arity_error(argc): a compiled prologue was given the wrong number of
;; arguments (DR-0018). They are still on the stack; the error's value is the
;; list of them, as it is for an evaluated procedure. Never returns.
(func $arity_error (export "arity_error") (param $argc i32)
  (call $fail (i32.const 7) (call $pop_args (local.get $argc))))
