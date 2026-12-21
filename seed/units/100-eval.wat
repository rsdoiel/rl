;; Unit 100: the evaluator core. See contract/CONTRACT.md "Machine".
;;
;; This is a loop over an explicit stack, not a recursive eval. Two registers
;; carry the work: $ex (the form to evaluate) and $env, and one carries the
;; answer: $val. The loop is always in one of two modes:
;;   mode 0  evaluate $ex in $env      -> step_eval
;;   mode 1  a value is ready in $val; hand it to the frame on top of the stack
;;                                     -> step_return
;; and each step says which mode comes next (0 or 1), or 2 for "finished".
;; Nothing below recurses, so a deeply nested program uses stack words, not
;; Wasm call depth.
;;
;; Frame kinds (raw words on top of each frame; see the contract table):
;;   0 HALT  1 IF [env then else]  2 SEQ [env rest]  3 ARGS [env todo done]
;;   4 DEF [name]  5 SET [env name]  6 EXPAND [env]
;;
;; The names of the special forms are interned once, in eval_init, from the
;; bytes of the data segments below (the reserved low memory, 0x10 to 0xFF).
;; A symbol is then recognised by eq, one i32 compare.

(data (i32.const 0x10) "quote")
(data (i32.const 0x18) "if")
(data (i32.const 0x20) "begin")
(data (i32.const 0x28) "lambda")
(data (i32.const 0x30) "define")
(data (i32.const 0x38) "set!")
(data (i32.const 0x40) "let")
(data (i32.const 0x48) "define-macro")

;; intern_const(addr, len) -> the interned symbol for the bytes at addr
(func $intern_const (param $addr i32) (param $len i32) (result i64)
  (call $intern (local.get $addr) (local.get $len)))

;; A closure is a 16-byte headerless cell: params, body, env, and a word that is
;; 1 for a macro and 0 for a procedure. The value is the cell's address | 6.

;; make_closure(params, body, env) -> a new closure
(func $make_closure (export "make_closure")
    (param $params i64) (param $body i64) (param $env i64) (result i64)
  (local $addr i32)
  (local.set $addr (call $alloc (i32.const 32)))
  (i64.store (local.get $addr) (local.get $params))
  (i64.store offset=8 (local.get $addr) (local.get $body))
  (i64.store offset=16 (local.get $addr) (local.get $env))
  (i64.store offset=24 (local.get $addr) (i64.const 0))
  (i64.extend_i32_u (i32.or (local.get $addr) (i32.const 6))))

;; check_closure(v) -> the cell address (v with the tag bits cleared); traps
;; unless v is a closure
(func $check_closure (param $v i64) (result i32)
  (if (i32.eqz (call $is_closure (local.get $v)))
    (then (call $fail (i32.const 11) (local.get $v))))
  (i32.sub (i32.wrap_i64 (local.get $v)) (i32.const 6)))

;; closure_params(c), closure_body(c), closure_env(c): the cell's fields
(func $closure_params (export "closure_params") (param $c i64) (result i64)
  (i64.load (call $check_closure (local.get $c))))

(func $closure_body (export "closure_body") (param $c i64) (result i64)
  (i64.load offset=8 (call $check_closure (local.get $c))))

(func $closure_env (export "closure_env") (param $c i64) (result i64)
  (i64.load offset=16 (call $check_closure (local.get $c))))

;; eval_init(): make a stack, empty the globals, intern the special form names,
;; and define the primitives.
;; Call it once before eval. Calling it again discards all global definitions.
(func $eval_init (export "eval_init")
  (call $stack_init)
  (global.set $genv (i64.const 2))
  (global.set $s_quote (call $intern_const (i32.const 0x10) (i32.const 5)))
  (global.set $s_if    (call $intern_const (i32.const 0x18) (i32.const 2)))
  (global.set $s_begin (call $intern_const (i32.const 0x20) (i32.const 5)))
  (global.set $s_lambda (call $intern_const (i32.const 0x28) (i32.const 6)))
  (global.set $s_define (call $intern_const (i32.const 0x30) (i32.const 6)))
  (global.set $s_set    (call $intern_const (i32.const 0x38) (i32.const 4)))
  (global.set $s_let    (call $intern_const (i32.const 0x40) (i32.const 3)))
  (global.set $s_define_macro (call $intern_const (i32.const 0x48) (i32.const 12)))
  (call $bind_primitives))

;; eval_quote(form) -> mode 1: (quote x) is x, unevaluated
(func $eval_quote (param $form i64) (result i32)
  (call $check_len (local.get $form) (i32.const 2) (i32.const 2))
  (global.set $val (call $car (call $cdr (local.get $form))))
  (i32.const 1))

;; eval_if(form) -> mode 0: (if test then [else]).
;; Pushes IF [env then else] and starts evaluating test. A missing else is the
;; unspecified value (34), which evaluates to itself.
(func $eval_if (param $form i64) (result i32)
  (local $rest i64)
  (local $else i64)
  (call $check_len (local.get $form) (i32.const 3) (i32.const 4))
  (local.set $rest (call $cdr (local.get $form)))             ;; (test then [else])
  (local.set $else (i64.const 34))
  (if (i32.eqz (call $is_nil (call $cdr (call $cdr (local.get $rest)))))
    (then (local.set $else (call $car (call $cdr (call $cdr (local.get $rest)))))))
  (call $push (global.get $env))
  (call $push (call $car (call $cdr (local.get $rest))))      ;; then
  (call $push (local.get $else))
  (call $push (i64.const 1))                                  ;; kind IF
  (global.set $ex (call $car (local.get $rest)))              ;; test
  (i32.const 0))

;; run_body(body) -> mode 0: evaluate the non-empty list of forms body in $env.
;; The last form is evaluated with no frame left behind (a tail position);
;; earlier ones keep SEQ [env rest].
(func $run_body (param $body i64) (result i32)
  (if (i32.eqz (call $is_nil (call $cdr (local.get $body))))
    (then
      (call $push (global.get $env))
      (call $push (call $cdr (local.get $body)))              ;; the forms still to run
      (call $push (i64.const 2))))                            ;; kind SEQ
  (global.set $ex (call $car (local.get $body)))
  (i32.const 0))

;; eval_begin(form) -> next mode: (begin f1 f2 ...). Empty gives unspecified.
(func $eval_begin (param $form i64) (result i32)
  (local $body i64)
  (local.set $body (call $cdr (local.get $form)))
  (call $check_len (local.get $form) (i32.const 1) (i32.const 0x7FFFFFFF))
  (if (call $is_nil (local.get $body))
    (then (global.set $val (i64.const 34)) (return (i32.const 1))))
  (call $run_body (local.get $body)))

;; eval_lambda(form) -> mode 1: (lambda (param ...) body ...) makes a closure over
;; the current $env. check_params says what the parameter list may be:
;; (a b), (a . rest) or a lone symbol.
(func $eval_lambda (param $form i64) (result i32)
  (call $check_len (local.get $form) (i32.const 3) (i32.const 0x7FFFFFFF))
  (call $check_params (call $car (call $cdr (local.get $form))))
  (global.set $val
    (call $make_closure
      (call $car (call $cdr (local.get $form)))
      (call $cdr (call $cdr (local.get $form)))
      (global.get $env)))
  (i32.const 1))

;; check_name(v) -> v; traps unless v is a symbol
(func $check_name (param $v i64) (result i64)
  (if (i32.eqz (call $is_symbol (local.get $v)))
    (then (call $fail (i32.const 9) (local.get $v))))
  (local.get $v))

;; eval_define(form) -> next mode. Top level only: $env must be nil.
;;   (define name expr)           push DEF [name], evaluate expr
;;   (define (name p ...) body)   the same as (define name (lambda (p ...) body)),
;;                                but the closure is made here, so no form is built
(func $eval_define (param $form i64) (result i32)
  (local $target i64)
  (local $params i64)
  (if (i32.eqz (call $is_nil (global.get $env)))
    (then (call $fail (i32.const 14) (local.get $form))))
  (call $check_len (local.get $form) (i32.const 3) (i32.const 0x7FFFFFFF))
  (local.set $target (call $car (call $cdr (local.get $form))))
  (if (call $is_pair (local.get $target))
    (then
      (local.set $params (call $cdr (local.get $target)))
      (call $check_params (local.get $params))
      (call $global_define
        (call $check_name (call $car (local.get $target)))
        (call $make_closure (local.get $params)
                            (call $cdr (call $cdr (local.get $form)))
                            (global.get $env)))
      (global.set $val (i64.const 34))
      (return (i32.const 1))))
  (call $check_len (local.get $form) (i32.const 3) (i32.const 3))
  (call $push (call $check_name (local.get $target)))
  (call $push (i64.const 4))                                  ;; kind DEF
  (global.set $ex (call $car (call $cdr (call $cdr (local.get $form)))))
  (i32.const 0))

;; eval_define_macro(form) -> mode 1: (define-macro (name p ...) body ...) makes a
;; closure, marks it as a macro and binds name to it. Top level only.
(func $eval_define_macro (param $form i64) (result i32)
  (local $target i64)
  (local $params i64)
  (local $c i64)
  (if (i32.eqz (call $is_nil (global.get $env)))
    (then (call $fail (i32.const 14) (local.get $form))))
  (call $check_len (local.get $form) (i32.const 3) (i32.const 0x7FFFFFFF))
  (local.set $target (call $car (call $cdr (local.get $form))))
  (local.set $params (call $cdr (local.get $target)))        ;; traps unless a pair
  (call $check_params (local.get $params))
  (local.set $c (call $make_closure (local.get $params)
                                    (call $cdr (call $cdr (local.get $form)))
                                    (global.get $env)))
  (i64.store offset=24
    (i32.sub (i32.wrap_i64 (local.get $c)) (i32.const 6)) (i64.const 1))
  (call $global_define
    (call $check_name (call $car (local.get $target)))
    (local.get $c))
  (global.set $val (i64.const 34))
  (i32.const 1))

;; eval_set(form) -> mode 0: (set! name expr). Pushes SET [env name] and
;; evaluates expr; the binding is looked up when the value comes back.
(func $eval_set (param $form i64) (result i32)
  (call $check_len (local.get $form) (i32.const 3) (i32.const 3))
  (call $push (global.get $env))
  (call $push (call $check_name (call $car (call $cdr (local.get $form)))))
  (call $push (i64.const 5))                                  ;; kind SET
  (global.set $ex (call $car (call $cdr (call $cdr (local.get $form)))))
  (i32.const 0))

;; eval_let(form) -> mode 0: rewrite (let ((a x) (b y)) body ...) into
;; ((lambda (a b) body ...) x y) and evaluate that. The head of the new call is
;; a form starting with $s_lambda itself, so a variable named lambda cannot
;; change what let means.
(func $eval_let (param $form i64) (result i32)
  (local $list i64)
  (local $b i64)
  (local $params i64)
  (local $inits i64)
  (call $check_len (local.get $form) (i32.const 3) (i32.const 0x7FFFFFFF))
  (local.set $list (call $car (call $cdr (local.get $form))))
  (local.set $params (i64.const 2))
  (local.set $inits (i64.const 2))
  (block $done
    (loop $next
      (br_if $done (call $is_nil (local.get $list)))
      (local.set $b (call $car (local.get $list)))
      (call $check_len (local.get $b) (i32.const 2) (i32.const 2))
      (local.set $params (call $cons (call $car (local.get $b)) (local.get $params)))
      (local.set $inits (call $cons (call $car (call $cdr (local.get $b))) (local.get $inits)))
      (local.set $list (call $cdr (local.get $list)))
      (br $next)))
  ;; both lists were built backwards
  (global.set $ex
    (call $cons
      (call $cons (global.get $s_lambda)
        (call $cons (call $list_reverse (local.get $params))
                    (call $cdr (call $cdr (local.get $form)))))
      (call $list_reverse (local.get $inits))))
  (i32.const 0))

;; eval_call(form) -> mode 0: start a call. Pushes ARGS [env todo done] with
;; todo = the operands after the operator and done = (), then evaluates the
;; operator. Operator and operands are evaluated left to right.
(func $eval_call (param $form i64) (result i32)
  (drop (call $list_length (local.get $form)))                ;; traps on (f . x)
  (call $push (global.get $env))
  (call $push (call $cdr (local.get $form)))
  (call $push (i64.const 2))                                  ;; done = ()
  (call $push (i64.const 3))                                  ;; kind ARGS
  (global.set $ex (call $car (local.get $form)))
  (i32.const 0))

;; push_args(args) -> argc: push the list's values, first one deepest
(func $push_args (param $args i64) (result i32)
  (local $n i32)
  (block $done
    (loop $next
      (br_if $done (call $is_nil (local.get $args)))
      (call $push (call $car (local.get $args)))
      (local.set $n (i32.add (local.get $n) (i32.const 1)))
      (local.set $args (call $cdr (local.get $args)))
      (br $next)))
  (local.get $n))

;; pop_args(argc) -> the list of the top argc words, the deepest one first
(func $pop_args (param $n i32) (result i64)
  (local $args i64)
  (local.set $args (i64.const 2))
  (block $done
    (loop $next
      (br_if $done (i32.eqz (local.get $n)))
      (local.set $args (call $cons (call $pop) (local.get $args)))
      (local.set $n (i32.sub (local.get $n) (i32.const 1)))
      (br $next)))
  (local.get $args))

;; apply(f, args) -> next mode: apply f to the list args.
;;   primitive: the result is $val, mode 1.
;;   compiled:  push the arguments and call its code, which removes them;
;;              the result is $val, mode 1.
;;   closure:   enter it.
;;   anything else, a macro included, is not a procedure and traps.
;; The ARGS frame is already popped, so a call in tail position adds no frame.
;;   the primitive apply (id 28): replace f and args by the ones it names, and
;;   carry on. A loop, so apply of apply does not recurse and a call made
;;   through apply in tail position is still a tail call.
;;   the primitive eval (id 35): its one argument becomes $ex and the local
;;   environment becomes empty, mode 0. No frame is pushed, so eval in tail
;;   position is a tail call; the caller's frames restore its environment.
;; enter(f, args) -> next mode: $env becomes the closure's env plus one binding
;; per parameter (env_extend traps on a wrong argument count), and its body runs.
(func $enter (param $f i64) (param $args i64) (result i32)
  (global.set $env
    (call $env_extend (call $closure_params (local.get $f))
                      (local.get $args)
                      (call $closure_env (local.get $f))))
  ;; nil means top level to eval_define. A body must never look like that,
  ;; so a call that would leave $env empty gets one binding named nil, which
  ;; no symbol can match.
  (if (call $is_nil (global.get $env))
    (then
      (global.set $env
        (call $cons (call $cons (i64.const 2) (i64.const 2)) (i64.const 2)))))
  (call $run_body (call $closure_body (local.get $f))))

(func $apply (param $f i64) (param $args i64) (result i32)
  (block $direct
    (loop $spread
      (br_if $direct (i64.ne (local.get $f) (call $prim_value (i32.const 28))))
      (call $check_len (local.get $args) (i32.const 2) (i32.const 0x7FFFFFFF))
      (local.set $f (call $car (local.get $args)))
      (local.set $args (call $apply_spread (call $cdr (local.get $args))))
      (br $spread)))
  (if (i64.eq (local.get $f) (call $prim_value (i32.const 35)))
    (then
      (call $check_len (local.get $args) (i32.const 1) (i32.const 1))
      (global.set $ex (call $car (local.get $args)))
      (global.set $env (i64.const 2))
      (return (i32.const 0))))
  (if (call $is_primitive (local.get $f))
    (then
      (global.set $val (call $call_prim (call $prim_id (local.get $f)) (local.get $args)))
      (return (i32.const 1))))
  (if (call $is_compiled (local.get $f))
    (then
      (global.set $val
        (call_indirect (type $proc)
          (local.get $f)
          (call $push_args (local.get $args))
          (call $compiled_code (local.get $f))))
      (return (i32.const 1))))
  (if (call $is_macro (local.get $f))
    (then (call $fail (i32.const 6) (local.get $f))))
  (if (call $is_closure (local.get $f))
    (then (return (call $enter (local.get $f) (local.get $args)))))
  (call $fail (i32.const 6) (local.get $f)) unreachable)

;; step_eval() -> next mode: evaluate $ex in $env.
;;   symbol -> its value;   other non-pair -> itself;   pair -> special form
(func $step_eval (result i32)
  (local $form i64)
  (local $head i64)
  (local.set $form (global.get $ex))
  (if (call $is_symbol (local.get $form))
    (then
      (global.set $val (call $cdr (call $env_lookup (local.get $form) (global.get $env))))
      (return (i32.const 1))))
  (if (i32.eqz (call $is_pair (local.get $form)))
    (then
      (global.set $val (local.get $form))
      (return (i32.const 1))))
  (local.set $head (call $car (local.get $form)))
  (if (call $eq (local.get $head) (global.get $s_quote))
    (then (return (call $eval_quote (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_if))
    (then (return (call $eval_if (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_begin))
    (then (return (call $eval_begin (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_lambda))
    (then (return (call $eval_lambda (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_define))
    (then (return (call $eval_define (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_define_macro))
    (then (return (call $eval_define_macro (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_set))
    (then (return (call $eval_set (local.get $form)))))
  (if (call $eq (local.get $head) (global.get $s_let))
    (then (return (call $eval_let (local.get $form)))))
  (call $eval_call (local.get $form)))

;; step_return() -> next mode: give $val to the frame on top of the stack.
;; Pops in the reverse of the order the frame was pushed.
(func $step_return (result i32)
  (local $kind i64)
  (local $a i64)
  (local $b i64)
  (local.set $kind (call $pop))
  (if (i64.eqz (local.get $kind))                   ;; HALT: the answer is $val
    (then (return (i32.const 2))))
  (if (i64.eq (local.get $kind) (i64.const 1))      ;; IF: [env then else]
    (then
      (local.set $a (call $pop))                    ;; else
      (local.set $b (call $pop))                    ;; then
      (global.set $env (call $pop))
      ;; only #f (10) is false; nil and 0 are true
      (global.set $ex
        (select (local.get $b) (local.get $a)
                (i64.ne (global.get $val) (i64.const 10))))
      (return (i32.const 0))))
  (if (i64.eq (local.get $kind) (i64.const 2))      ;; SEQ: [env rest]
    (then
      (local.set $a (call $pop))                    ;; rest, never empty
      (global.set $env (call $pop))
      (if (call $is_nil (call $cdr (local.get $a)))
        (then)                                      ;; one form left: frame stays popped
        (else
          (call $push (global.get $env))
          (call $push (call $cdr (local.get $a)))
          (call $push (i64.const 2))))
      (global.set $ex (call $car (local.get $a)))
      (return (i32.const 0))))
  (if (i64.eq (local.get $kind) (i64.const 3))      ;; ARGS: [env todo done]
    (then
      (local.set $a (call $pop))                    ;; done, newest value first
      (local.set $b (call $pop))                    ;; todo, the forms not yet started
      (global.set $env (call $pop))
      ;; done is empty when $val is the operator. A macro takes the operand
      ;; forms as they are; EXPAND then evaluates what it returns, here.
      (if (i32.and (call $is_nil (local.get $a)) (call $is_macro (global.get $val)))
        (then
          (call $push (global.get $env))
          (call $push (i64.const 6))                ;; kind EXPAND
          (return (call $enter (global.get $val) (local.get $b)))))
      (local.set $a (call $cons (global.get $val) (local.get $a)))
      (if (call $is_nil (local.get $b))
        (then                                       ;; all evaluated: f a1 ... an
          (local.set $a (call $list_reverse (local.get $a)))
          (return (call $apply (call $car (local.get $a)) (call $cdr (local.get $a))))))
      (call $push (global.get $env))
      (call $push (call $cdr (local.get $b)))
      (call $push (local.get $a))
      (call $push (i64.const 3))
      (global.set $ex (call $car (local.get $b)))
      (return (i32.const 0))))
  (if (i64.eq (local.get $kind) (i64.const 4))      ;; DEF: [name]
    (then
      (call $global_define (call $pop) (global.get $val))
      (global.set $val (i64.const 34))
      (return (i32.const 1))))
  (if (i64.eq (local.get $kind) (i64.const 5))      ;; SET: [env name]
    (then
      (local.set $a (call $pop))                    ;; name
      (global.set $env (call $pop))
      (drop (call $set_cdr (call $env_lookup (local.get $a) (global.get $env))
                           (global.get $val)))
      (global.set $val (i64.const 34))
      (return (i32.const 1))))
  (if (i64.eq (local.get $kind) (i64.const 6))      ;; EXPAND: [env]
    (then
      (global.set $env (call $pop))
      (global.set $ex (global.get $val))
      (return (i32.const 0))))
  (call $fail (i32.const 20) (i64.const 34)) unreachable)

;; run(mode) -> $val: step the machine from that mode until a HALT frame
(func $run (param $mode i32) (result i64)
  (loop $step
    (call $gc_poll)
    (if (i32.eqz (local.get $mode))
      (then (local.set $mode (call $step_eval)))
      (else (local.set $mode (call $step_return))))
    (br_if $step (i32.ne (local.get $mode) (i32.const 2))))
  (global.get $val))

;; eval(expr) -> the value of expr in the empty local environment. Requires
;; eval_init to have been called (push traps otherwise). Leaves the stack as it found it.
(func $eval (export "eval") (param $expr i64) (result i64)
  (global.set $ex (local.get $expr))
  (global.set $env (i64.const 2))
  (call $push (i64.const 0))                        ;; HALT
  (call $run (i32.const 0)))
