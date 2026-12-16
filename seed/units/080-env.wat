;; Unit 080: lists and environments. See contract/CONTRACT.md "Environments".
;;
;; An environment is a list of (symbol . value) pairs, innermost first; nil is
;; the empty local environment. Globals are a second list in $genv. Every loop
;; here is iterative: nothing in the evaluator recurses on the Wasm call stack.
;;
;; Idiom used throughout this unit, worth copying:
;;   (block $done (loop $next (br_if $done COND) ... (br $next)))
;; br_if $done leaves the loop when COND is non-zero; (br $next) goes round again.
;; A loop never repeats by itself: falling off its end exits it.

;; find_binding(sym, list) -> the (sym . value) pair in list whose car is sym,
;; or 0 when there is none. 0 is safe as "none" because no object lives at 0.
;; car traps if an element of list is not a pair, and cdr traps if list is
;; improper, so a malformed environment never reads garbage.
(func $find_binding (param $sym i32) (param $list i32) (result i32)
  (local $b i32)
  (block $done
    (loop $next
      ;; stack is empty at each statement: every call below consumes its operands
      (br_if $done (call $is_nil (local.get $list)))
      (local.set $b (call $car (local.get $list)))
      (if (call $eq (call $car (local.get $b)) (local.get $sym))
        (then (return (local.get $b))))
      (local.set $list (call $cdr (local.get $list)))
      (br $next)))
  (i32.const 0))

;; env_lookup(sym, env) -> the binding pair; searches env, then $genv.
;; Traps if sym is not bound anywhere. The caller gets the pair, not the value,
;; so set! can store through it with set_cdr.
(func $env_lookup (export "env_lookup") (param $sym i32) (param $env i32) (result i32)
  (local $b i32)
  (local.set $b (call $find_binding (local.get $sym) (local.get $env)))
  (if (i32.eqz (local.get $b))
    (then (local.set $b (call $find_binding (local.get $sym) (global.get $genv)))))
  (if (i32.eqz (local.get $b))
    (then (call $fail (i32.const 5) (local.get $sym))))
  (local.get $b))

;; env_extend(params, args, env) -> env with one new (param . arg) pair per
;; parameter in front. params is a list of symbols; a symbol in place of the
;; list, or of its final nil, is bound to the list of the arguments left over.
;; Traps if there are too few or too many arguments or a parameter is not a
;; symbol. Allocation order: the inner cons builds the binding, the outer cons
;; links it onto env.
(func $env_extend (export "env_extend")
    (param $params i32) (param $args i32) (param $env i32) (result i32)
  (local $all i32)
  (local.set $all (local.get $args))
  (block $done
    (loop $next
      (br_if $done (i32.eqz (call $is_pair (local.get $params))))
      (if (call $is_nil (local.get $args))
        (then (call $fail (i32.const 7) (local.get $all))))
      (if (i32.eqz (call $is_symbol (call $car (local.get $params))))
        (then (call $fail (i32.const 9) (call $car (local.get $params)))))
      (local.set $env
        (call $cons
          (call $cons (call $car (local.get $params)) (call $car (local.get $args)))
          (local.get $env)))
      (local.set $params (call $cdr (local.get $params)))
      (local.set $args (call $cdr (local.get $args)))
      (br $next)))
  (if (call $is_symbol (local.get $params))                 ;; the rest parameter
    (then
      (return
        (call $cons (call $cons (local.get $params) (local.get $args)) (local.get $env)))))
  ;; params ran out: it must have ended in nil, and args must be used up
  (if (i32.eqz (i32.and (call $is_nil (local.get $params)) (call $is_nil (local.get $args))))
    (then (call $fail (i32.const 7) (local.get $all))))
  (local.get $env))

;; check_params(params): trap unless params is nil, a symbol, or a list of
;; symbols ending in nil or a symbol. lambda and define check when the procedure
;; is made, not when it is first called.
(func $check_params (export "check_params") (param $params i32)
  (block $done
    (loop $next
      (br_if $done (i32.eqz (call $is_pair (local.get $params))))
      (if (i32.eqz (call $is_symbol (call $car (local.get $params))))
        (then (call $fail (i32.const 9) (call $car (local.get $params)))))
      (local.set $params (call $cdr (local.get $params)))
      (br $next)))
  (if (i32.eqz (i32.or (call $is_nil (local.get $params)) (call $is_symbol (local.get $params))))
    (then (call $fail (i32.const 9) (local.get $params)))))

;; global_define(sym, v): update the binding in $genv, or put a new one in front.
;; Updating in place (set_cdr) keeps closures that already saw the binding correct.
(func $global_define (export "global_define") (param $sym i32) (param $v i32)
  (local $b i32)
  (local.set $b (call $find_binding (local.get $sym) (global.get $genv)))
  (if (local.get $b)
    (then (drop (call $set_cdr (local.get $b) (local.get $v))))
    (else
      (global.set $genv
        (call $cons (call $cons (local.get $sym) (local.get $v)) (global.get $genv))))))

;; list_reverse(l) -> a new list with the elements in the opposite order.
;; Traps if l is not a proper list. Consing onto an accumulator reverses for free.
(func $list_reverse (export "list_reverse") (param $l i32) (result i32)
  (local $acc i32)
  (local $all i32)
  (local.set $all (local.get $l))
  (local.set $acc (i32.const 2))
  (block $done
    (loop $next
      (br_if $done (i32.eqz (call $is_pair (local.get $l))))
      (local.set $acc (call $cons (call $car (local.get $l)) (local.get $acc)))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (if (i32.eqz (call $is_nil (local.get $l)))
    (then (call $fail (i32.const 10) (local.get $all))))
  (local.get $acc))

;; list_length(l) -> the number of pairs in l. Traps if l is not a proper list.
(func $list_length (export "list_length") (param $l i32) (result i32)
  (local $n i32)
  (local $all i32)
  (local.set $all (local.get $l))
  (block $done
    (loop $next
      (br_if $done (i32.eqz (call $is_pair (local.get $l))))
      (local.set $n (i32.add (local.get $n) (i32.const 1)))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (if (i32.eqz (call $is_nil (local.get $l)))
    (then (call $fail (i32.const 10) (local.get $all))))
  (local.get $n))

;; check_len(form, min, max): trap unless form is a proper list whose length is
;; between min and max inclusive. list_length itself traps on an improper list.
(func $check_len (export "check_len") (param $form i32) (param $min i32) (param $max i32)
  (local $n i32)
  (local.set $n (call $list_length (local.get $form)))
  (if (i32.or (i32.lt_u (local.get $n) (local.get $min))
              (i32.gt_u (local.get $n) (local.get $max)))
    (then (call $fail (i32.const 8) (local.get $form)))))
