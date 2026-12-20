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
(func $find_binding (param $sym i64) (param $list i64) (result i64)
  (local $b i64)
  (block $done
    (loop $next
      ;; stack is empty at each statement: every call below consumes its operands
      (br_if $done (call $is_nil (local.get $list)))
      (local.set $b (call $car (local.get $list)))
      (if (call $eq (call $car (local.get $b)) (local.get $sym))
        (then (return (local.get $b))))
      (local.set $list (call $cdr (local.get $list)))
      (br $next)))
  (i64.const 0))

;; check_bound(cell) -> the value in cell. A global cell that global_cell made
;; and nothing has defined holds unbound (42): error 5, with the cell's symbol.
(func $check_bound (param $cell i64) (result i64)
  (local $v i64)
  (local.set $v (call $cdr (local.get $cell)))
  (if (i64.eq (local.get $v) (i64.const 42))
    (then (call $fail (i32.const 5) (call $car (local.get $cell)))))
  (local.get $v))

;; env_lookup(sym, env) -> the binding pair; searches env, then $genv.
;; Traps if sym is not bound anywhere, or if its binding holds unbound. Symbol
;; lookup and set! both come through here. The caller gets the pair, not the value,
;; so set! can store through it with set_cdr.
(func $env_lookup (export "env_lookup") (param $sym i64) (param $env i64) (result i64)
  (local $b i64)
  (local.set $b (call $find_binding (local.get $sym) (local.get $env)))
  (if (i64.eqz (local.get $b))
    (then (local.set $b (call $find_binding (local.get $sym) (global.get $genv)))))
  (if (i64.eqz (local.get $b))
    (then (call $fail (i32.const 5) (local.get $sym))))
  (drop (call $check_bound (local.get $b)))
  (local.get $b))

;; env_extend(params, args, env) -> env with one new (param . arg) pair per
;; parameter in front. params is a list of symbols; a symbol in place of the
;; list, or of its final nil, is bound to the list of the arguments left over.
;; Traps if there are too few or too many arguments or a parameter is not a
;; symbol. Allocation order: the inner cons builds the binding, the outer cons
;; links it onto env.
(func $env_extend (export "env_extend")
    (param $params i64) (param $args i64) (param $env i64) (result i64)
  (local $all i64)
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
(func $check_params (export "check_params") (param $params i64)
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
(func $global_define (export "global_define") (param $sym i64) (param $v i64)
  (local $b i64)
  (local.set $b (call $find_binding (local.get $sym) (global.get $genv)))
  (if (i64.ne (local.get $b) (i64.const 0))
    (then (drop (call $set_cdr (local.get $b) (local.get $v))))
    (else
      (global.set $genv
        (call $cons (call $cons (local.get $sym) (local.get $v)) (global.get $genv))))))

;; Compiled code holds on to global bindings (DR-0014): it asks for each cell
;; once, at start-up, and reads and writes it through the functions below.

;; global_cell(sym) -> the (sym . value) pair of the global sym. When there is
;; none it makes one holding unbound, so a procedure can name a global that is
;; defined later.
(func $global_cell (export "global_cell") (param $sym i64) (result i64)
  (local $b i64)
  (if (i32.eqz (call $is_symbol (local.get $sym)))
    (then (call $fail (i32.const 9) (local.get $sym))))
  (local.set $b (call $find_binding (local.get $sym) (global.get $genv)))
  (if (i64.eqz (local.get $b))
    (then
      (local.set $b (call $cons (local.get $sym) (i64.const 42)))
      (global.set $genv (call $cons (local.get $b) (global.get $genv)))))
  (local.get $b))

;; global_ref(cell) -> the value of the global; error 5 if it is unbound.
(func $global_ref (export "global_ref") (param $cell i64) (result i64)
  (call $check_bound (local.get $cell)))

;; global_set(cell, v) -> unspecified: set! on a global, which must be bound.
;; define does not come here: it writes the cell with set_cdr.
(func $global_set (export "global_set") (param $cell i64) (param $v i64) (result i64)
  (drop (call $check_bound (local.get $cell)))
  (drop (call $set_cdr (local.get $cell) (local.get $v)))
  (i64.const 34))

;; A module makes its own cells and enters them here once it has loaded
;; (DS-0001), so the module and its importers share them.

;; global_bind(cell): make cell the binding of the symbol in its car. A name
;; already bound takes the new cell; whoever holds the old one keeps it.
(func $global_bind (export "global_bind") (param $cell i64)
  (local $sym i64)
  (local $l i64)
  (local.set $sym (call $car (local.get $cell)))
  (if (i32.eqz (call $is_symbol (local.get $sym)))
    (then (call $fail (i32.const 9) (local.get $sym))))
  (local.set $l (global.get $genv))
  (block $done
    (loop $next
      (br_if $done (call $is_nil (local.get $l)))
      (if (call $eq (call $car (call $car (local.get $l))) (local.get $sym))
        (then
          (drop (call $set_car (local.get $l) (local.get $cell)))
          (return)))
      (local.set $l (call $cdr (local.get $l)))
      (br $next)))
  (global.set $genv (call $cons (local.get $cell) (global.get $genv))))

;; root_add(v): keep v, and what it reaches, alive for good (DR-0057). A module
;; gives the list of the cells and constants only its instance holds.
(func $root_add (export "root_add") (param $v i64)
  (global.set $gc_roots (call $cons (local.get $v) (global.get $gc_roots))))

;; global_unbind(sym): take sym out of the global environment. Nothing happens
;; if it is not there.
(func $global_unbind (export "global_unbind") (param $sym i64)
  (local $prev i64)
  (local $l i64)
  (if (i32.eqz (call $is_symbol (local.get $sym)))
    (then (call $fail (i32.const 9) (local.get $sym))))
  (local.set $l (global.get $genv))
  (block $done
    (loop $next
      (br_if $done (call $is_nil (local.get $l)))
      (if (call $eq (call $car (call $car (local.get $l))) (local.get $sym))
        (then
          (if (i64.eqz (local.get $prev))
            (then (global.set $genv (call $cdr (local.get $l))))
            (else (drop (call $set_cdr (local.get $prev) (call $cdr (local.get $l))))))
          (return)))
      (local.set $prev (local.get $l))
      (local.set $l (call $cdr (local.get $l)))
      (br $next))))

;; list_reverse(l) -> a new list with the elements in the opposite order.
;; Traps if l is not a proper list. Consing onto an accumulator reverses for free.
(func $list_reverse (export "list_reverse") (param $l i64) (result i64)
  (local $acc i64)
  (local $all i64)
  (local.set $all (local.get $l))
  (local.set $acc (i64.const 2))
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
(func $list_length (export "list_length") (param $l i64) (result i32)
  (local $n i32)
  (local $all i64)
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
(func $check_len (export "check_len") (param $form i64) (param $min i32) (param $max i32)
  (local $n i32)
  (local.set $n (call $list_length (local.get $form)))
  (if (i32.or (i32.lt_u (local.get $n) (local.get $min))
              (i32.gt_u (local.get $n) (local.get $max)))
    (then (call $fail (i32.const 8) (local.get $form)))))
