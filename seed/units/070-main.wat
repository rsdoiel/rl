;; Unit 070: the entry point. See contract/CONTRACT.md "Unit 070, entry".

;; read_print(len) -> outlen: read the first form from the len bytes at INBUF
;; and print it to OUTBUF. Returns the number of bytes written; 0 for input
;; that holds no form. Traps on malformed input.
(func $read_print (export "read_print") (param $len i32) (result i32)
  (local $v i64)
  (call $err_clear)
  (call $read_init (local.get $len))
  (call $out_reset)
  (local.set $v (call $read))
  (if (i64.ne (local.get $v) (i64.const 26))
    (then (call $print (local.get $v))))
  (call $out_len))
