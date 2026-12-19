;; Unit 050: the reader. See contract/CONTRACT.md "Unit 050". Reads from $rp
;; up to $re. read and read_list recurse on the Wasm call stack.

;; read_init(len): point the reader at len bytes of INBUF. Traps if len > 0x4000.
(func $read_init (export "read_init") (param $len i32)
  (if (i32.gt_u (local.get $len) (i32.const 0x4000))
    (then (call $fail (i32.const 12) (i64.const 34))))
  (global.set $rp (i32.const 0x100))
  (global.set $re (i32.add (i32.const 0x100) (local.get $len))))

;; peek() -> the next byte without consuming it, or -1 at the end
(func $peek (export "peek") (result i32)
  (if (result i32) (i32.ge_u (global.get $rp) (global.get $re))
    (then (i32.const -1))
    (else (i32.load8_u (global.get $rp)))))

;; is_digit(c) -> 1 for '0'..'9'
(func $is_digit (export "is_digit") (param $c i32) (result i32)
  (i32.lt_u (i32.sub (local.get $c) (i32.const 48)) (i32.const 10)))

;; is_delim(c) -> 1 for end (-1), space, tab, CR, LF, '(' , ')', ';' and '"'
;; (DR-0049: a symbol ends at a quote)
(func $is_delim (export "is_delim") (param $c i32) (result i32)
  (i32.or
    (i32.or
      (i32.or (i32.eq (local.get $c) (i32.const -1)) (i32.eq (local.get $c) (i32.const 32)))
      (i32.or (i32.eq (local.get $c) (i32.const 9)) (i32.eq (local.get $c) (i32.const 10))))
    (i32.or
      (i32.or (i32.eq (local.get $c) (i32.const 13)) (i32.eq (local.get $c) (i32.const 40)))
      (i32.or
        (i32.or (i32.eq (local.get $c) (i32.const 41)) (i32.eq (local.get $c) (i32.const 59)))
        (i32.eq (local.get $c) (i32.const 34))))))

;; skip_ws(): skip spaces, tabs, CR, LF and ';' comments (to end of line)
(func $skip_ws (export "skip_ws")
  (local $c i32)
  (loop $again
    (local.set $c (call $peek))
    (if (i32.or
          (i32.or (i32.eq (local.get $c) (i32.const 32)) (i32.eq (local.get $c) (i32.const 9)))
          (i32.or (i32.eq (local.get $c) (i32.const 10)) (i32.eq (local.get $c) (i32.const 13))))
      (then
        (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
        (br $again)))
    (if (i32.eq (local.get $c) (i32.const 59))
      (then
        (block $eol
          (loop $skip
            (local.set $c (call $peek))
            (br_if $eol (i32.eq (local.get $c) (i32.const -1)))
            (br_if $eol (i32.eq (local.get $c) (i32.const 10)))
            (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
            (br $skip)))
        (br $again)))))

;; all_digits(from, to) -> 1 if every byte in [from, to) is a digit
(func $all_digits (param $from i32) (param $to i32) (result i32)
  (loop $next
    (if (i32.ge_u (local.get $from) (local.get $to))
      (then (return (i32.const 1))))
    (if (i32.eqz (call $is_digit (i32.load8_u (local.get $from))))
      (then (return (i32.const 0))))
    (local.set $from (i32.add (local.get $from) (i32.const 1)))
    (br $next))
  (i32.const 0))

;; parse_int(neg, from, to) -> fixnum of the decimal digits in [from, to).
;; Traps if the value is outside -4611686018427387904 .. 4611686018427387903. Digits are
;; accumulated unsigned; 461168601842738790 is the largest value that can take another
;; digit without passing 4611686018427387904.
(func $parse_int (param $neg i32) (param $from i32) (param $to i32) (result i64)
  (local $acc i64)
  (loop $next
    (if (i32.lt_u (local.get $from) (local.get $to))
      (then
        (if (i64.gt_u (local.get $acc) (i64.const 461168601842738790))
          (then (call $fail (i32.const 3) (i64.const 34))))
        (local.set $acc
          (i64.add (i64.mul (local.get $acc) (i64.const 10))
                   (i64.extend_i32_u
                     (i32.sub (i32.load8_u (local.get $from)) (i32.const 48)))))
        (if (i64.gt_u (local.get $acc) (i64.const 4611686018427387904))
          (then (call $fail (i32.const 3) (i64.const 34))))
        (local.set $from (i32.add (local.get $from) (i32.const 1)))
        (br $next))))
  (if (local.get $neg)
    (then (return (call $tag (i64.sub (i64.const 0) (local.get $acc))))))
  (if (i64.gt_u (local.get $acc) (i64.const 4611686018427387903))
    (then (call $fail (i32.const 3) (i64.const 34))))
  (call $tag (local.get $acc)))

;; read_atom() -> a fixnum if the token is [+-]digits, true or false if it is
;; exactly #t or #f, otherwise an interned symbol
(func $read_atom (export "read_atom") (result i64)
  (local $start i32)
  (local $ds i32)
  (local $c i32)
  (local.set $start (global.get $rp))
  (loop $scan
    (if (i32.eqz (call $is_delim (call $peek)))
      (then
        (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
        (br $scan))))
  (local.set $ds (local.get $start))
  (local.set $c (i32.load8_u (local.get $start)))
  (if (i32.or (i32.eq (local.get $c) (i32.const 43)) (i32.eq (local.get $c) (i32.const 45)))
    (then (local.set $ds (i32.add (local.get $start) (i32.const 1)))))
  (if (i32.and
        (i32.lt_u (local.get $ds) (global.get $rp))
        (call $all_digits (local.get $ds) (global.get $rp)))
    (then
      (return (call $parse_int
                (i32.eq (local.get $c) (i32.const 45))
                (local.get $ds)
                (global.get $rp)))))
  ;; exactly "#t" or "#f" is a boolean, not a symbol
  (if (i32.and
        (i32.eq (i32.sub (global.get $rp) (local.get $start)) (i32.const 2))
        (i32.eq (local.get $c) (i32.const 35)))
    (then
      (local.set $c (i32.load8_u offset=1 (local.get $start)))
      (if (i32.eq (local.get $c) (i32.const 116)) (then (return (i64.const 18))))
      (if (i32.eq (local.get $c) (i32.const 102)) (then (return (i64.const 10))))))
  (call $intern (local.get $start) (i32.sub (global.get $rp) (local.get $start))))

;; read_list() -> the list up to the matching ')'. '(' is already consumed.
;; Traps at the end of input.
(func $read_list (export "read_list") (result i64)
  (local $head i64)
  (local $tail i64)
  (local $cell i64)
  (local.set $head (i64.const 2))
  (loop $next
    (call $skip_ws)
    (if (i32.eq (call $peek) (i32.const -1))
      (then (call $fail (i32.const 13) (i64.const 34))))
    (if (i32.eq (call $peek) (i32.const 41))
      (then
        (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
        (return (local.get $head))))
    (if (call $at_dot)
      (then
        (if (call $is_nil (local.get $head))                ;; nothing before the dot
          (then (call $fail (i32.const 13) (i64.const 34))))
        (drop (call $set_cdr (local.get $tail) (call $read_tail)))
        (return (local.get $head))))
    (local.set $cell (call $cons (call $read) (i64.const 2)))
    (if (call $is_nil (local.get $head))
      (then (local.set $head (local.get $cell)))
      (else (drop (call $set_cdr (local.get $tail) (local.get $cell)))))
    (local.set $tail (local.get $cell))
    (br $next))
  unreachable)

;; at_dot() -> 1 if the next thing to read is a dot on its own: a "." followed
;; by a delimiter or the end. "..." and ".a" are ordinary symbols.
(func $at_dot (result i32)
  (if (i32.ne (call $peek) (i32.const 46))
    (then (return (i32.const 0))))
  (if (i32.ge_u (i32.add (global.get $rp) (i32.const 1)) (global.get $re))
    (then (return (i32.const 1))))
  (call $is_delim (i32.load8_u offset=1 (global.get $rp))))

;; read_tail() -> the form after the dot in "(a . b)", having consumed the ")"
;; that must follow it. Called with the dot still unread.
(func $read_tail (result i64)
  (local $v i64)
  (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
  (local.set $v (call $read))
  (if (i64.eq (local.get $v) (i64.const 26))              ;; "(a ." and no more
    (then (call $fail (i32.const 13) (i64.const 34))))
  (call $skip_ws)
  (if (i32.ne (call $peek) (i32.const 41))
    (then (call $fail (i32.const 13) (i64.const 34))))
  (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
  (local.get $v))

;; The position after the closing quote of the string str_scan last read
(global $sq_end (mut i32) (i32.const 0))

;; hex_val(c) -> 0 to 15 for a hex digit, else -1
(func $hex_val (param $c i32) (result i32)
  (if (i32.lt_u (i32.sub (local.get $c) (i32.const 48)) (i32.const 10))
    (then (return (i32.sub (local.get $c) (i32.const 48)))))
  (if (i32.lt_u (i32.sub (local.get $c) (i32.const 97)) (i32.const 6))
    (then (return (i32.sub (local.get $c) (i32.const 87)))))
  (if (i32.lt_u (i32.sub (local.get $c) (i32.const 65)) (i32.const 6))
    (then (return (i32.sub (local.get $c) (i32.const 55)))))
  (i32.const -1))

;; put(dst, n, b) -> n + 1; stores b at dst + n unless dst is 0 (counting only)
(func $put (param $dst i32) (param $n i32) (param $b i32) (result i32)
  (if (local.get $dst)
    (then (i32.store8 (i32.add (local.get $dst) (local.get $n)) (local.get $b))))
  (i32.add (local.get $n) (i32.const 1)))

;; str_scan(dst) -> the byte count of the string literal at $rp, after its
;; opening quote. With dst 0 it only counts; otherwise it writes the decoded
;; bytes at dst. It sets $sq_end to the position after the closing quote.
;; Error 13 at the end of input, on an unknown or bad escape.
(func $str_scan (param $dst i32) (result i32)
  (local $i i32)
  (local $n i32)
  (local $c i32)
  (local $h i32)
  (local $h2 i32)
  (local $cp i32)
  (local $digits i32)
  (local.set $i (global.get $rp))
  (loop $next
    (if (i32.ge_u (local.get $i) (global.get $re))
      (then (call $fail (i32.const 13) (i64.const 34))))
    (local.set $c (i32.load8_u (local.get $i)))
    (local.set $i (i32.add (local.get $i) (i32.const 1)))
    (if (i32.eq (local.get $c) (i32.const 34))
      (then
        (global.set $sq_end (local.get $i))
        (return (local.get $n))))
    (if (i32.ne (local.get $c) (i32.const 92))
      (then
        (local.set $n (call $put (local.get $dst) (local.get $n) (local.get $c)))
        (br $next)))
    ;; an escape
    (if (i32.ge_u (local.get $i) (global.get $re))
      (then (call $fail (i32.const 13) (i64.const 34))))
    (local.set $c (i32.load8_u (local.get $i)))
    (local.set $i (i32.add (local.get $i) (i32.const 1)))
    (if (i32.or (i32.eq (local.get $c) (i32.const 34)) (i32.eq (local.get $c) (i32.const 92)))
      (then
        (local.set $n (call $put (local.get $dst) (local.get $n) (local.get $c)))
        (br $next)))
    (if (i32.eq (local.get $c) (i32.const 110))             ;; \n
      (then
        (local.set $n (call $put (local.get $dst) (local.get $n) (i32.const 10)))
        (br $next)))
    (if (i32.eq (local.get $c) (i32.const 116))             ;; \t
      (then
        (local.set $n (call $put (local.get $dst) (local.get $n) (i32.const 9)))
        (br $next)))
    (if (i32.eq (local.get $c) (i32.const 114))             ;; \r
      (then
        (local.set $n (call $put (local.get $dst) (local.get $n) (i32.const 13)))
        (br $next)))
    (if (i32.eq (local.get $c) (i32.const 48))             ;; \0
      (then
        (local.set $n (call $put (local.get $dst) (local.get $n) (i32.const 0)))
        (br $next)))
    (if (i32.eq (local.get $c) (i32.const 120))             ;; \xHH, a byte below 0x80
      (then
        (if (i32.ge_u (i32.add (local.get $i) (i32.const 1)) (global.get $re))
          (then (call $fail (i32.const 13) (i64.const 34))))
        (local.set $h (call $hex_val (i32.load8_u (local.get $i))))
        (local.set $h2 (call $hex_val (i32.load8_u offset=1 (local.get $i))))
        (if (i32.or (i32.lt_s (local.get $h) (i32.const 0)) (i32.lt_s (local.get $h2) (i32.const 0)))
          (then (call $fail (i32.const 13) (i64.const 34))))
        (local.set $cp (i32.or (i32.shl (local.get $h) (i32.const 4)) (local.get $h2)))
        (if (i32.ge_u (local.get $cp) (i32.const 0x80))
          (then (call $fail (i32.const 13) (i64.const 34))))
        (local.set $n (call $put (local.get $dst) (local.get $n) (local.get $cp)))
        (local.set $i (i32.add (local.get $i) (i32.const 2)))
        (br $next)))
    (if (i32.eq (local.get $c) (i32.const 117))             ;; \u{H...}
      (then
        (if (i32.or
              (i32.ge_u (local.get $i) (global.get $re))
              (i32.ne (i32.load8_u (local.get $i)) (i32.const 123)))
          (then (call $fail (i32.const 13) (i64.const 34))))
        (local.set $i (i32.add (local.get $i) (i32.const 1)))
        (local.set $cp (i32.const 0))
        (local.set $digits (i32.const 0))
        (block $closed
          (loop $hex
            (if (i32.ge_u (local.get $i) (global.get $re))
              (then (call $fail (i32.const 13) (i64.const 34))))
            (local.set $c (i32.load8_u (local.get $i)))
            (local.set $i (i32.add (local.get $i) (i32.const 1)))
            (br_if $closed (i32.eq (local.get $c) (i32.const 125)))
            (local.set $h (call $hex_val (local.get $c)))
            (local.set $digits (i32.add (local.get $digits) (i32.const 1)))
            (if (i32.or (i32.lt_s (local.get $h) (i32.const 0)) (i32.gt_u (local.get $digits) (i32.const 6)))
              (then (call $fail (i32.const 13) (i64.const 34))))
            (local.set $cp (i32.or (i32.shl (local.get $cp) (i32.const 4)) (local.get $h)))
            (br $hex)))
        (if (i32.or
              (i32.eqz (local.get $digits))
              (i32.or
                (i32.gt_u (local.get $cp) (i32.const 0x10FFFF))
                (i32.lt_u (i32.sub (local.get $cp) (i32.const 0xD800)) (i32.const 0x800))))
          (then (call $fail (i32.const 13) (i64.const 34))))
        (if (i32.lt_u (local.get $cp) (i32.const 0x80))
          (then
            (local.set $n (call $put (local.get $dst) (local.get $n) (local.get $cp)))
            (br $next)))
        (if (i32.lt_u (local.get $cp) (i32.const 0x800))
          (then
            (local.set $n (call $put (local.get $dst) (local.get $n)
              (i32.or (i32.const 0xC0) (i32.shr_u (local.get $cp) (i32.const 6)))))
            (local.set $n (call $put (local.get $dst) (local.get $n)
              (i32.or (i32.const 0x80) (i32.and (local.get $cp) (i32.const 0x3F)))))
            (br $next)))
        (if (i32.lt_u (local.get $cp) (i32.const 0x10000))
          (then
            (local.set $n (call $put (local.get $dst) (local.get $n)
              (i32.or (i32.const 0xE0) (i32.shr_u (local.get $cp) (i32.const 12)))))
            (local.set $n (call $put (local.get $dst) (local.get $n)
              (i32.or (i32.const 0x80) (i32.and (i32.shr_u (local.get $cp) (i32.const 6)) (i32.const 0x3F)))))
            (local.set $n (call $put (local.get $dst) (local.get $n)
              (i32.or (i32.const 0x80) (i32.and (local.get $cp) (i32.const 0x3F)))))
            (br $next)))
        (local.set $n (call $put (local.get $dst) (local.get $n)
          (i32.or (i32.const 0xF0) (i32.shr_u (local.get $cp) (i32.const 18)))))
        (local.set $n (call $put (local.get $dst) (local.get $n)
          (i32.or (i32.const 0x80) (i32.and (i32.shr_u (local.get $cp) (i32.const 12)) (i32.const 0x3F)))))
        (local.set $n (call $put (local.get $dst) (local.get $n)
          (i32.or (i32.const 0x80) (i32.and (i32.shr_u (local.get $cp) (i32.const 6)) (i32.const 0x3F)))))
        (local.set $n (call $put (local.get $dst) (local.get $n)
          (i32.or (i32.const 0x80) (i32.and (local.get $cp) (i32.const 0x3F)))))
        (br $next)))
    ;; any other escape
    (call $fail (i32.const 13) (i64.const 34)))
  unreachable)

;; read_string() -> the string whose opening quote is already consumed. A first
;; pass counts the bytes, a second writes them into the new string, which is
;; then checked as UTF-8. Error 13 on a bad literal.
(func $read_string (export "read_string") (result i64)
  (local $len i32)
  (local $s i32)
  (local $end i32)
  (local.set $len (call $str_scan (i32.const 0)))
  (local.set $end (global.get $sq_end))
  (local.set $s (call $alloc (i32.add (i32.const 4) (local.get $len))))
  (i32.store (local.get $s)
    (i32.or (i32.shl (local.get $len) (i32.const 8)) (i32.const 4)))
  (drop (call $str_scan (i32.add (local.get $s) (i32.const 4))))
  (if (i32.eqz (call $utf8_valid (i32.add (local.get $s) (i32.const 4)) (local.get $len)))
    (then (call $fail (i32.const 13) (i64.const 34))))
  (global.set $rp (local.get $end))
  (i64.extend_i32_u (local.get $s)))

;; read() -> one form; eof (26) at the end of input. Traps on a stray ')'.
(func $read (export "read") (result i64)
  (local $c i32)
  (call $skip_ws)
  (local.set $c (call $peek))
  (if (i32.eq (local.get $c) (i32.const -1))
    (then (return (i64.const 26))))
  (if (i32.eq (local.get $c) (i32.const 40))
    (then
      (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
      (return (call $read_list))))
  (if (i32.eq (local.get $c) (i32.const 34))              ;; a string
    (then
      (global.set $rp (i32.add (global.get $rp) (i32.const 1)))
      (return (call $read_string))))
  (if (i32.eq (local.get $c) (i32.const 41))
    (then (call $fail (i32.const 13) (i64.const 34))))
  (if (call $at_dot)                                        ;; a dot outside a list
    (then (call $fail (i32.const 13) (i64.const 34))))
  (call $read_atom))
