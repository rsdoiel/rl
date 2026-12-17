;; Unit 120: the evaluator's entry point. See contract/CONTRACT.md "Unit 120".

;; eval_print(len) -> outlen: read every form in the len bytes at INBUF, evaluate
;; each in turn, and print the last value to OUTBUF. Nothing is printed for no
;; forms or an unspecified last value (outlen 0). Calls eval_init first if no
;; stack exists yet; later calls keep the globals the earlier ones defined. The
;; stack is left as it was found, since loaded modules keep roots on it; after
;; a trap the host calls stack_reset.
(func $eval_print (export "eval_print") (param $len i32) (result i32)
  (local $v i64)
  (local $r i64)
  (if (i32.eqz (global.get $stack_base))
    (then (call $eval_init)))
  (global.set $report (i32.const 0))
  (call $err_clear)
  (call $read_init (local.get $len))
  (call $out_reset)
  (local.set $r (i64.const 34))
  (block $done
    (loop $next
      (local.set $v (call $read))
      (br_if $done (i64.eq (local.get $v) (i64.const 26)))
      (local.set $r (call $eval (local.get $v)))
      (br $next)))
  (if (i64.ne (local.get $r) (i64.const 34))
    (then (call $print (local.get $r))))
  (call $out_len))

;; rt_init(): make ready to run a program from standard input: eval_init, errors
;; reported on standard error, and input to be read when first asked for. _start
;; and a compiled module's own _start begin with it.
(func $rt_init (export "rt_init")
  (call $eval_init)
  (call $err_clear)
  (global.set $report (i32.const 1))
  (global.set $unread (i32.const 1)))

;; _start(): the WASI entry. Evaluate the forms on standard input in turn and
;; print nothing: output is what the program writes. A form that calls read
;; takes the form after it from the same input.
(func $start (export "_start")
  (local $v i64)
  (call $rt_init)
  (call $slurp_stdin)  ;; the program is the input
  (block $done
    (loop $next
      (local.set $v (call $read))
      (br_if $done (call $is_eof (local.get $v)))
      (drop (call $eval (local.get $v)))
      (br $next))))
