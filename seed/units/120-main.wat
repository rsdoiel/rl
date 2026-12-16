;; Unit 120: the evaluator's entry point. See contract/CONTRACT.md "Unit 120".

;; eval_print(len) -> outlen: read every form in the len bytes at INBUF, evaluate
;; each in turn, and print the last value to OUTBUF. Nothing is printed for no
;; forms or an unspecified last value (outlen 0). Calls eval_init first if no
;; stack exists yet; later calls keep the globals the earlier ones defined.
(func $eval_print (export "eval_print") (param $len i32) (result i32)
  (local $v i32)
  (local $r i32)
  (if (i32.eqz (global.get $stack_base))
    (then (call $eval_init)))
  ;; a trap in an earlier call leaves its frames behind; drop them
  (global.set $sp (global.get $stack_base))
  (call $err_clear)
  (call $read_init (local.get $len))
  (call $out_reset)
  (local.set $r (i32.const 34))
  (block $done
    (loop $next
      (local.set $v (call $read))
      (br_if $done (i32.eq (local.get $v) (i32.const 26)))
      (local.set $r (call $eval (local.get $v)))
      (br $next)))
  (if (i32.ne (local.get $r) (i32.const 34))
    (then (call $print (local.get $r))))
  (call $out_len))
