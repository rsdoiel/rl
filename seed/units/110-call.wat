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
(global $next_slot (export "slot_next") (mut i32) (i32.const 3))

;; The slots given back (DR-0058): a permanent 1 KiB bitmap, one bit per slot
;; below $next_slot, set when the slot is free. It is allocated by the first
;; release. A range freed at the top lowers $next_slot instead.
(global $free_map (mut i32) (i32.const 0))

(func $slot_free (param $i i32) (result i32)
  (i32.and
    (i32.shr_u (i32.load8_u (i32.add (global.get $free_map) (i32.shr_u (local.get $i) (i32.const 3))))
               (i32.and (local.get $i) (i32.const 7)))
    (i32.const 1)))

(func $slot_free_set (param $i i32) (param $on i32)
  (local $byte i32)
  (local $m i32)
  (local.set $byte (i32.add (global.get $free_map) (i32.shr_u (local.get $i) (i32.const 3))))
  (local.set $m (i32.shl (i32.const 1) (i32.and (local.get $i) (i32.const 7))))
  (i32.store8 (local.get $byte)
    (if (result i32) (local.get $on)
      (then (i32.or (i32.load8_u (local.get $byte)) (local.get $m)))
      (else (i32.and (i32.load8_u (local.get $byte)) (i32.xor (local.get $m) (i32.const -1)))))))

;; slots_reserve(n) -> the first of n table slots, for a loaded module's
;; procedures (DS-0001): the first run of n free slots given back, else the
;; next unused ones. Traps (16) when the table is full.
(func $slots_take (param $n i32) (result i32)
  (local $first i32)
  (local $i i32)
  (local $run i32)
  (if (i32.and (i32.ne (global.get $free_map) (i32.const 0)) (i32.and (i32.gt_s (local.get $n) (i32.const 0))
                                               (i32.le_u (local.get $n) (global.get $next_slot))))
    (then
      (local.set $i (i32.const 3))
      (loop $scan
        (if (i32.lt_u (local.get $i) (global.get $next_slot))
          (then
            (if (call $slot_free (local.get $i))
              (then
                (local.set $run (i32.add (local.get $run) (i32.const 1)))
                (if (i32.eq (local.get $run) (local.get $n))
                  (then
                    (local.set $first (i32.sub (i32.add (local.get $i) (i32.const 1)) (local.get $n)))
                    (local.set $i (local.get $first))
                    (loop $take
                      (if (i32.lt_u (local.get $i) (i32.add (local.get $first) (local.get $n)))
                        (then
                          (call $slot_free_set (local.get $i) (i32.const 0))
                          (local.set $i (i32.add (local.get $i) (i32.const 1)))
                          (br $take))))
                    (return (local.get $first)))))
              (else (local.set $run (i32.const 0))))
            (local.set $i (i32.add (local.get $i) (i32.const 1)))
            (br $scan))))))
  (local.set $first (global.get $next_slot))
  (if (i32.gt_u (local.get $n) (i32.sub (i32.const 8192) (local.get $first)))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (global.set $next_slot (i32.add (local.get $first) (local.get $n)))
  (local.get $first))

(global $slot_calls (export "slot_calls") (mut i32) (i32.const 0))
(global $slot_last (export "slot_last") (mut i32) (i32.const 0))
(global $slot_last_n (export "slot_last_n") (mut i32) (i32.const 0))

;; slots_reserve(n) -> first, as slots_take; it also notes the call: slot_calls
;; counts them and slot_last and slot_last_n are the latest range. The host reads
;; them around a module's _init to learn which slots the module took (DR-0058).
(func $slots_reserve (export "slots_reserve") (param $n i32) (result i32)
  (local $first i32)
  (local.set $first (call $slots_take (local.get $n)))
  (global.set $slot_calls (i32.add (global.get $slot_calls) (i32.const 1)))
  (global.set $slot_last (local.get $first))
  (global.set $slot_last_n (local.get $n))
  (local.get $first))

;; slots_release(first, n): give back n slots from first (DR-0058). Each table
;; entry becomes null, so a stale call traps instead of running old code. The
;; range must lie in [code_base, slot_next); anything else traps (16). Slots
;; already free stay free. A freed run at the top lowers slot_next.
(func $slots_release (export "slots_release") (param $first i32) (param $n i32)
  (local $i i32)
  (local $end i32)
  (local.set $end (i32.add (local.get $first) (local.get $n)))
  (if (i32.or (i32.or (i32.lt_u (local.get $first) (i32.const 3)) (i32.lt_s (local.get $n) (i32.const 0)))
              (i32.or (i32.lt_u (local.get $end) (local.get $first)) (i32.gt_u (local.get $end) (global.get $next_slot))))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (if (i32.eqz (global.get $free_map))
    (then (global.set $free_map (call $alloc_perm (i32.const 1024)))))
  (local.set $i (local.get $first))
  (loop $each
    (if (i32.lt_u (local.get $i) (local.get $end))
      (then
        (table.set (local.get $i) (ref.null func))
        (call $slot_free_set (local.get $i) (i32.const 1))
        (local.set $i (i32.add (local.get $i) (i32.const 1)))
        (br $each))))
  (loop $top
    (if (i32.and (i32.gt_u (global.get $next_slot) (i32.const 3))
                 (call $slot_free (i32.sub (global.get $next_slot) (i32.const 1))))
      (then
        (global.set $next_slot (i32.sub (global.get $next_slot) (i32.const 1)))
        (call $slot_free_set (global.get $next_slot) (i32.const 0))
        (br $top)))))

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
