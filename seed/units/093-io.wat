;; Unit 093: input and output through WASI. See contract/CONTRACT.md "Unit 093".
;;
;; fd_read and fd_write take a list of (address, length) pairs, the iovecs, and
;; say how many bytes moved through a word the caller names. We use one iovec at
;; 0x60 (address at 0x60, length at 0x64) and the count at 0x68. Either call may
;; move fewer bytes than asked, so both are used in loops. A non-zero result is
;; an errno, which traps with error code 21.

;; io_once(fd, addr, len, write) -> the number of bytes moved by one call
(func $io_once (param $fd i32) (param $addr i32) (param $len i32) (param $write i32) (result i32)
  (local $errno i32)
  (i32.store (i32.const 0x60) (local.get $addr))
  (i32.store (i32.const 0x64) (local.get $len))
  (local.set $errno
    (if (result i32) (local.get $write)
      (then (call $wasi_write (local.get $fd) (i32.const 0x60) (i32.const 1) (i32.const 0x68)))
      (else (call $wasi_read (local.get $fd) (i32.const 0x60) (i32.const 1) (i32.const 0x68)))))
  (if (local.get $errno)
    (then (call $fail (i32.const 21) (call $fix (local.get $errno)))))
  (i32.load (i32.const 0x68)))

;; write_all(fd, addr, len): write every byte. A write that takes nothing would
;; loop for ever, so it traps.
(func $write_all (param $fd i32) (param $addr i32) (param $len i32)
  (local $n i32)
  (block $done
    (loop $next
      (br_if $done (i32.eqz (local.get $len)))
      (local.set $n
        (call $io_once (local.get $fd) (local.get $addr) (local.get $len) (i32.const 1)))
      (if (i32.eqz (local.get $n))
        (then (call $fail (i32.const 21) (i64.const 34))))
      (local.set $addr (i32.add (local.get $addr) (local.get $n)))
      (local.set $len (i32.sub (local.get $len) (local.get $n)))
      (br $next))))

;; 1 from rt_init until standard input has been read
(global $unread (mut i32) (i32.const 0))

;; slurp_stdin(): read all of standard input into the heap and point the reader
;; at it. Chunks of 64 KiB are taken one after another with nothing in
;; between, so together they are one buffer; if a map of the heap has to come
;; between, the buffer moves to a block twice the size. It is never freed.
(func $slurp_stdin
  (local $start i32)
  (local $pos i32)
  (local $end i32)
  (local $size i32)
  (local $more i32)
  (local $n i32)
  (global.set $unread (i32.const 0))
  (local.set $start (call $alloc_perm (i32.const 0x10000)))
  (local.set $pos (local.get $start))
  (local.set $end (i32.add (local.get $start) (i32.const 0x10000)))
  (block $eof
    (loop $next
      (if (i32.eq (local.get $pos) (local.get $end))
        (then
          (local.set $more (call $alloc_cont (i32.const 0x10000)))
          (if (i32.eq (local.get $more) (local.get $end))
            (then (local.set $end (i32.add (local.get $end) (i32.const 0x10000))))
            (else
              ;; a map came between: take a block twice the size and copy
              (local.set $size (i32.sub (local.get $end) (local.get $start)))
              (local.set $more (call $alloc_perm (i32.shl (local.get $size) (i32.const 1))))
              (memory.copy (local.get $more) (local.get $start) (local.get $size))
              (local.set $start (local.get $more))
              (local.set $pos (i32.add (local.get $more) (local.get $size)))
              (local.set $end (i32.add (local.get $more) (i32.shl (local.get $size) (i32.const 1))))))))
      (local.set $n
        (call $io_once (i32.const 0) (local.get $pos)
                       (i32.sub (local.get $end) (local.get $pos)) (i32.const 0)))
      (br_if $eof (i32.eqz (local.get $n)))
      (local.set $pos (i32.add (local.get $pos) (local.get $n)))
      (br $next)))
  (global.set $rp (local.get $start))
  (global.set $re (local.get $pos)))

;; read_datum() -> the next form of the input being read, unevaluated, or the
;; end-of-file object. The program and its data share the one input. After
;; rt_init the first call reads all of standard input.
(func $read_datum (export "read_datum") (result i64)
  (if (global.get $unread)
    (then (call $slurp_stdin)))
  (call $read))

;; is_eof(v) -> 1 if v is the end-of-file object
(func $is_eof (export "is_eof") (param $v i64) (result i32)
  (i64.eq (local.get $v) (i64.const 26)))

;; write_bytes(bv) -> unspecified; the bytes go to standard output
(func $write_bytes (export "write_bytes") (param $bv i64) (result i64)
  (drop (call $check_bytevector (local.get $bv)))
  (call $write_all (i32.const 1)
                   (i32.add (i32.wrap_i64 (local.get $bv)) (i32.const 4))
                   (call $obj_len (local.get $bv)))
  (i64.const 34))

;; write_string(s) -> unspecified; the string's bytes go to standard output with
;; no quotes (DR-0049). Error 11 unless a string.
(func $write_string (export "write_string") (param $s i64) (result i64)
  (drop (call $check_string (local.get $s)))
  (call $write_all (i32.const 1)
                   (i32.add (i32.wrap_i64 (local.get $s)) (i32.const 4))
                   (call $obj_len (local.get $s)))
  (i64.const 34))

;; write_to(fd, v) -> unspecified; v is printed to fd. It borrows the output
;; buffer and leaves it empty.
(func $write_to (param $fd i32) (param $v i64) (result i64)
  (call $out_reset)
  (call $print (local.get $v))
  (call $write_all (local.get $fd) (i32.const 0x4100) (call $out_len))
  (call $out_reset)
  (i64.const 34))

;; write_value(v) -> v printed to standard output
(func $write_value (export "write_value") (param $v i64) (result i64)
  (call $write_to (i32.const 1) (local.get $v)))

;; write_error(v) -> v printed to standard error (DR-0038)
(func $write_error (export "write_error") (param $v i64) (result i64)
  (call $write_to (i32.const 2) (local.get $v)))

(data (i32.const 0x70) "rl error ")

;; flush_error(): send the output buffer to standard error and empty it
(func $flush_error
  (call $write_all (i32.const 2) (i32.const 0x4100) (call $out_len))
  (call $out_reset))

;; report_error(): "rl error CODE: VALUE" and a newline on standard error, or
;; the code alone when there is no value. The code goes out first, so it is seen
;; even if printing the value fails.
(func $report_error
  (call $out_reset)
  (call $out_data (i32.const 0x70) (i32.const 9))
  (call $print_uint (i64.extend_i32_u (global.get $err_code)))
  (if (i64.ne (global.get $err_value) (i64.const 34))
    (then
      (call $out_byte (i32.const 58))
      (call $out_byte (i32.const 32))
      (call $flush_error)
      (call $print (global.get $err_value))))
  (call $out_byte (i32.const 10))
  (call $flush_error))

(elem (i32.const 0) $report_error)
