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
;;
;; The names of the special forms are interned once, in eval_init, from the
;; bytes of the data segments below (the reserved low memory, 0x10 to 0xFF).
;; A symbol is then recognised by eq, one i32 compare.

(data (i32.const 0x10) "quote")
(data (i32.const 0x18) "if")
(data (i32.const 0x20) "begin")
(data (i32.const 0x28) "lambda")

;; intern_const(addr, len) -> the interned symbol for the bytes at addr
(func $intern_const (param $addr i32) (param $len i32) (result i32)
  (call $intern (local.get $addr) (local.get $len)))

;; A closure is a 16-byte headerless cell: params, body, env, 0. The value is
;; the cell's address | 6.

;; make_closure(params, body, env) -> a new closure
(func $make_closure (export "make_closure")
    (param $params i32) (param $body i32) (param $env i32) (result i32)
  (local $addr i32)
  (local.set $addr (call $alloc (i32.const 16)))
  (i32.store (local.get $addr) (local.get $params))
  (i32.store offset=4 (local.get $addr) (local.get $body))
  (i32.store offset=8 (local.get $addr) (local.get $env))
  (i32.store offset=12 (local.get $addr) (i32.const 0))
  (i32.or (local.get $addr) (i32.const 6)))

;; check_closure(v) -> the cell address (v with the tag bits cleared); traps
;; unless v is a closure
(func $check_closure (param $v i32) (result i32)
  (if (i32.eqz (call $is_closure (local.get $v)))
    (then unreachable))
  (i32.sub (local.get $v) (i32.const 6)))

;; closure_params(c), closure_body(c), closure_env(c): the cell's fields
(func $closure_params (export "closure_params") (param $c i32) (result i32)
  (i32.load (call $check_closure (local.get $c))))

(func $closure_body (export "closure_body") (param $c i32) (result i32)
  (i32.load offset=4 (call $check_closure (local.get $c))))

(func $closure_env (export "closure_env") (param $c i32) (result i32)
  (i32.load offset=8 (call $check_closure (local.get $c))))

;; eval_init(): make a stack, empty the globals, intern the special form names,
;; and define the primitives.
;; Call it once before eval. Calling it again discards all global definitions.
(func $eval_init (export "eval_init")
  (call $stack_init)
  (global.set $genv (i32.const 2))
  (global.set $s_quote (call $intern_const (i32.const 0x10) (i32.const 5)))
  (global.set $s_if    (call $intern_const (i32.const 0x18) (i32.const 2)))
  (global.set $s_begin (call $intern_const (i32.const 0x20) (i32.const 5)))
  (global.set $s_lambda (call $intern_const (i32.const 0x28) (i32.const 6)))
  (call $bind_primitives))

;; eval_quote(form) -> mode 1: (quote x) is x, unevaluated
(func $eval_quote (param $form i32) (result i32)
  (call $check_len (local.get $form) (i32.const 2) (i32.const 2))
  (global.set $val (call $car (call $cdr (local.get $form))))
  (i32.const 1))

;; eval_if(form) -> mode 0: (if test then [else]).
;; Pushes IF [env then else] and starts evaluating test. A missing else is the
;; unspecified value (34), which evaluates to itself.
(func $eval_if (param $form i32) (result i32)
  (local $rest i32)
  (local $else i32)
  (call $check_len (local.get $form) (i32.const 3) (i32.const 4))
  (local.set $rest (call $cdr (local.get $form)))             ;; (test then [else])
  (local.set $else (i32.const 34))
  (if (i32.eqz (call $is_nil (call $cdr (call $cdr (local.get $rest)))))
    (then (local.set $else (call $car (call $cdr (call $cdr (local.get $rest)))))))
  (call $push (global.get $env))
  (call $push (call $car (call $cdr (local.get $rest))))      ;; then
  (call $push (local.get $else))
  (call $push (i32.const 1))                                  ;; kind IF
  (global.set $ex (call $car (local.get $rest)))              ;; test
  (i32.const 0))

;; run_body(body) -> mode 0: evaluate the non-empty list of forms body in $env.
;; The last form is evaluated with no frame left behind (a tail position);
;; earlier ones keep SEQ [env rest].
(func $run_body (param $body i32) (result i32)
  (if (i32.eqz (call $is_nil (call $cdr (local.get $body))))
    (then
      (call $push (global.get $env))
      (call $push (call $cdr (local.get $body)))              ;; the forms still to run
      (call $push (i32.const 2))))                            ;; kind SEQ
  (global.set $ex (call $car (local.get $body)))
  (i32.const 0))

;; eval_begin(form) -> next mode: (begin f1 f2 ...). Empty gives unspecified.
(func $eval_begin (param $form i32) (result i32)
  (local $body i32)
  (local.set $body (call $cdr (local.get $form)))
  (call $check_len (local.get $form) (i32.const 1) (i32.const 0x7FFFFFFF))
  (if (call $is_nil (local.get $body))
    (then (global.set $val (i32.const 34)) (return (i32.const 1))))
  (call $run_body (local.get $body)))

;; eval_lambda(form) -> mode 1: (lambda (param ...) body ...) makes a closure over
;; the current $env. The parameter list must be a proper list; env_extend checks
;; that each parameter is a symbol when the closure is called.
(func $eval_lambda (param $form i32) (result i32)
  (call $check_len (local.get $form) (i32.const 3) (i32.const 0x7FFFFFFF))
  (drop (call $list_length (call $car (call $cdr (local.get $form)))))
  (global.set $val
    (call $make_closure
      (call $car (call $cdr (local.get $form)))
      (call $cdr (call $cdr (local.get $form)))
      (global.get $env)))
  (i32.const 1))

;; eval_call(form) -> mode 0: start a call. Pushes ARGS [env todo done] with
;; todo = the operands after the operator and done = (), then evaluates the
;; operator. Operator and operands are evaluated left to right.
(func $eval_call (param $form i32) (result i32)
  (drop (call $list_length (local.get $form)))                ;; traps on (f . x)
  (call $push (global.get $env))
  (call $push (call $cdr (local.get $form)))
  (call $push (i32.const 2))                                  ;; done = ()
  (call $push (i32.const 3))                                  ;; kind ARGS
  (global.set $ex (call $car (local.get $form)))
  (i32.const 0))

;; apply(f, args) -> next mode: apply f to the list args.
;;   primitive: the result is $val, mode 1.
;;   closure:   $env becomes the closure's env plus one binding per parameter
;;              (env_extend traps on a wrong argument count), and its body runs.
;;   anything else is not a procedure and traps.
;; The ARGS frame is already popped, so a call in tail position adds no frame.
(func $apply (param $f i32) (param $args i32) (result i32)
  (if (call $is_primitive (local.get $f))
    (then
      (global.set $val (call $call_prim (call $prim_id (local.get $f)) (local.get $args)))
      (return (i32.const 1))))
  (if (call $is_closure (local.get $f))
    (then
      (global.set $env
        (call $env_extend (call $closure_params (local.get $f))
                          (local.get $args)
                          (call $closure_env (local.get $f))))
      (return (call $run_body (call $closure_body (local.get $f))))))
  unreachable)

;; step_eval() -> next mode: evaluate $ex in $env.
;;   symbol -> its value;   other non-pair -> itself;   pair -> special form
(func $step_eval (result i32)
  (local $form i32)
  (local $head i32)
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
  (call $eval_call (local.get $form)))

;; step_return() -> next mode: give $val to the frame on top of the stack.
;; Pops in the reverse of the order the frame was pushed.
(func $step_return (result i32)
  (local $kind i32)
  (local $a i32)
  (local $b i32)
  (local.set $kind (call $pop))
  (if (i32.eqz (local.get $kind))                   ;; HALT: the answer is $val
    (then (return (i32.const 2))))
  (if (i32.eq (local.get $kind) (i32.const 1))      ;; IF: [env then else]
    (then
      (local.set $a (call $pop))                    ;; else
      (local.set $b (call $pop))                    ;; then
      (global.set $env (call $pop))
      ;; only #f (10) is false; nil and 0 are true
      (global.set $ex
        (select (local.get $b) (local.get $a)
                (i32.ne (global.get $val) (i32.const 10))))
      (return (i32.const 0))))
  (if (i32.eq (local.get $kind) (i32.const 2))      ;; SEQ: [env rest]
    (then
      (local.set $a (call $pop))                    ;; rest, never empty
      (global.set $env (call $pop))
      (if (call $is_nil (call $cdr (local.get $a)))
        (then)                                      ;; one form left: frame stays popped
        (else
          (call $push (global.get $env))
          (call $push (call $cdr (local.get $a)))
          (call $push (i32.const 2))))
      (global.set $ex (call $car (local.get $a)))
      (return (i32.const 0))))
  (if (i32.eq (local.get $kind) (i32.const 3))      ;; ARGS: [env todo done]
    (then
      (local.set $a (call $pop))                    ;; done, newest value first
      (local.set $b (call $pop))                    ;; todo, the forms not yet started
      (global.set $env (call $pop))
      (local.set $a (call $cons (global.get $val) (local.get $a)))
      (if (call $is_nil (local.get $b))
        (then                                       ;; all evaluated: f a1 ... an
          (local.set $a (call $list_reverse (local.get $a)))
          (return (call $apply (call $car (local.get $a)) (call $cdr (local.get $a))))))
      (call $push (global.get $env))
      (call $push (call $cdr (local.get $b)))
      (call $push (local.get $a))
      (call $push (i32.const 3))
      (global.set $ex (call $car (local.get $b)))
      (return (i32.const 0))))
  unreachable)

;; eval(expr) -> the value of expr in the empty local environment. Requires
;; eval_init to have been called (push traps otherwise). Leaves the stack as it found it.
(func $eval (export "eval") (param $expr i32) (result i32)
  (local $mode i32)
  (global.set $ex (local.get $expr))
  (global.set $env (i32.const 2))
  (call $push (i32.const 0))                        ;; HALT
  (loop $step
    (if (i32.eqz (local.get $mode))
      (then (local.set $mode (call $step_eval)))
      (else (local.set $mode (call $step_return))))
    (br_if $step (i32.ne (local.get $mode) (i32.const 2))))
  (global.get $val))
