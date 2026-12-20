;; Unit 097: the mark phase of the collector (DR-0057, DR-0016). See
;; contract/CONTRACT.md "Collector".
;;
;; gc_mark() marks every object reachable from the roots: the exported globals,
;; the registered roots, and every word of the explicit stack, taken as a value
;; when it looks like a pointer to an object (conservatively, DR-0016). The mark
;; bitmap (one bit per 8 bytes of heap, indexed from HEAP_START) and the mark
;; stack are scratch above $hp: that memory is heap again afterwards, so nothing
;; is reserved between collections. The bitmap stays until the next gc_mark.

(global $gm_map   (export "gc_markmap")   (mut i32) (i32.const 0))
(global $gm_bytes (export "gc_markbytes") (mut i32) (i32.const 0))
(global $gm_sp    (mut i32) (i32.const 0))
(global $gm_fail  (mut i32) (i32.const 0))

;; try_grow_to(end) -> 1 if memory reaches end, else 0 (a collection that cannot
;; get its scratch does not run; the caller goes on)
(func $try_grow_to (param $end i32) (result i32)
  (local $size i32)
  (local.set $size (i32.shl (memory.size) (i32.const 16)))
  (if (i32.gt_u (local.get $end) (local.get $size))
    (then
      (if (i32.eq
            (memory.grow
              (i32.shr_u
                (i32.add (i32.sub (local.get $end) (local.get $size)) (i32.const 65535))
                (i32.const 16)))
            (i32.const -1))
        (then (return (i32.const 0))))))
  (i32.const 1))

;; start_bit(addr) -> 1 if an object starts at addr (addr in [HEAP_START, $hp))
(func $start_bit (param $addr i32) (result i32)
  (local $map i32)
  (local $bit i32)
  (local.set $map (i32.load (call $chunk_slot (local.get $addr))))
  (if (i32.eqz (local.get $map)) (then (return (i32.const 0))))
  (local.set $bit (i32.shr_u (i32.and (i32.sub (local.get $addr) (i32.const 0x29408)) (i32.const 0x7FFFFF)) (i32.const 3)))
  (i32.and
    (i32.shr_u (i32.load8_u (i32.add (local.get $map) (i32.shr_u (local.get $bit) (i32.const 3))))
               (i32.and (local.get $bit) (i32.const 7)))
    (i32.const 1)))

;; no_start_between(lo, hi) -> 1 if no object starts in [lo, hi): the block at
;; lo really has that many bytes
(func $no_start_between (param $lo i32) (param $hi i32) (result i32)
  (loop $next
    (if (i32.ge_u (local.get $lo) (local.get $hi)) (then (return (i32.const 1))))
    (if (call $start_bit (local.get $lo)) (then (return (i32.const 0))))
    (local.set $lo (i32.add (local.get $lo) (i32.const 8)))
    (br $next))
  (i32.const 1))

;; mark_get(addr) -> 1 if addr's object is marked
(func $mark_get (param $addr i32) (result i32)
  (local $bit i32)
  (local.set $bit (i32.shr_u (i32.sub (local.get $addr) (i32.const 0x29408)) (i32.const 3)))
  (i32.and
    (i32.shr_u (i32.load8_u (i32.add (global.get $gm_map) (i32.shr_u (local.get $bit) (i32.const 3))))
               (i32.and (local.get $bit) (i32.const 7)))
    (i32.const 1)))

(func $mark_set (param $addr i32)
  (local $bit i32)
  (local $byte i32)
  (local.set $bit (i32.shr_u (i32.sub (local.get $addr) (i32.const 0x29408)) (i32.const 3)))
  (local.set $byte (i32.add (global.get $gm_map) (i32.shr_u (local.get $bit) (i32.const 3))))
  (i32.store8 (local.get $byte)
    (i32.or (i32.load8_u (local.get $byte))
            (i32.shl (i32.const 1) (i32.and (local.get $bit) (i32.const 7))))))

;; mark_push(w): put a word that looks like a pointer to an object on the mark
;; stack; anything else is dropped. The stack grows as far as memory will; if it
;; cannot, the mark is abandoned ($gm_fail).
(func $mark_push (param $w i64)
  (local $tag i32)
  (local.set $tag (i32.wrap_i64 (i64.and (local.get $w) (i64.const 7))))
  (if (i32.or (i32.and (i32.ne (local.get $tag) (i32.const 0))
                       (i32.and (i32.ne (local.get $tag) (i32.const 4))
                                (i32.ne (local.get $tag) (i32.const 6))))
              (i64.ne (i64.shr_u (local.get $w) (i64.const 32)) (i64.const 0)))
    (then (return)))
  (if (i32.or (i32.lt_u (i32.wrap_i64 (local.get $w)) (i32.const 0x29408))
              (i32.ge_u (i32.wrap_i64 (local.get $w)) (global.get $hp)))
    (then (return)))
  (if (i32.eqz (call $try_grow_to (i32.add (global.get $gm_sp) (i32.const 8))))
    (then (global.set $gm_fail (i32.const 1)) (return)))
  (i64.store (global.get $gm_sp) (local.get $w))
  (global.set $gm_sp (i32.add (global.get $gm_sp) (i32.const 8))))

;; mark_word(w): mark the object w points to, if it is one, and push what it holds
(func $mark_word (param $w i64)
  (local $addr i32)
  (local $tag i32)
  (local $h i32)
  (local $len i32)
  (local $need i32)
  (local $i i32)
  (local.set $tag (i32.wrap_i64 (i64.and (local.get $w) (i64.const 7))))
  (local.set $addr (i32.and (i32.wrap_i64 (local.get $w)) (i32.const -8)))
  ;; an address that no object starts at is a word that only looks like a pointer
  (if (i32.eqz (call $start_bit (local.get $addr))) (then (return)))
  (if (call $mark_get (local.get $addr)) (then (return)))
  (block $done
    (if (i32.eq (local.get $tag) (i32.const 4))
      (then
        (if (i32.gt_u (i32.add (local.get $addr) (i32.const 16)) (global.get $hp)) (then (return)))
        (if (i32.eqz (call $no_start_between (i32.add (local.get $addr) (i32.const 8)) (i32.add (local.get $addr) (i32.const 16)))) (then (return)))
        (call $mark_set (local.get $addr))
        (call $mark_push (i64.load (local.get $addr)))
        (call $mark_push (i64.load (i32.add (local.get $addr) (i32.const 8))))
        (br $done)))
    (if (i32.eq (local.get $tag) (i32.const 6))
      (then
        (if (i32.gt_u (i32.add (local.get $addr) (i32.const 32)) (global.get $hp)) (then (return)))
        (if (i32.eqz (call $no_start_between (i32.add (local.get $addr) (i32.const 8)) (i32.add (local.get $addr) (i32.const 32)))) (then (return)))
        (call $mark_set (local.get $addr))
        (call $mark_push (i64.load (local.get $addr)))
        (call $mark_push (i64.load (i32.add (local.get $addr) (i32.const 8))))
        (call $mark_push (i64.load (i32.add (local.get $addr) (i32.const 16))))
        (br $done)))
    ;; tag 000: a heap object with a header
    (local.set $h (i32.load (local.get $addr)))
    (local.set $len (i32.shr_u (local.get $h) (i32.const 8)))
    (local.set $h (i32.and (local.get $h) (i32.const 0xFF)))
    (if (i32.or (i32.eq (local.get $h) (i32.const 1))
                (i32.or (i32.eq (local.get $h) (i32.const 2)) (i32.eq (local.get $h) (i32.const 4))))
      (then
        (local.set $need (i32.and (i32.add (i32.add (local.get $len) (i32.const 4)) (i32.const 7)) (i32.const -8)))
        (if (call $block_fits (local.get $addr) (local.get $need))
          (then (call $mark_set (local.get $addr))))
        (br $done)))
    (if (i32.eq (local.get $h) (i32.const 3))
      (then
        (local.set $need (i32.add (i32.const 8) (i32.shl (local.get $len) (i32.const 3))))
        (if (i32.eqz (call $block_fits (local.get $addr) (local.get $need))) (then (return)))
        (call $mark_set (local.get $addr))
        (local.set $i (i32.const 0))
        (loop $cap
          (if (i32.lt_u (local.get $i) (local.get $len))
            (then
              (call $mark_push (i64.load (i32.add (i32.add (local.get $addr) (i32.const 8)) (i32.shl (local.get $i) (i32.const 3)))))
              (local.set $i (i32.add (local.get $i) (i32.const 1)))
              (br $cap))))
        (br $done)))
    (if (i32.eq (local.get $h) (i32.const 5))
      (then
        (local.set $need (i32.add (i32.const 16) (i32.shl (local.get $len) (i32.const 3))))
        (if (i32.eqz (call $block_fits (local.get $addr) (local.get $need))) (then (return)))
        (call $mark_set (local.get $addr))
        (call $mark_push (i64.load (i32.add (local.get $addr) (i32.const 8))))
        (local.set $i (i32.const 0))
        (loop $fld
          (if (i32.lt_u (local.get $i) (local.get $len))
            (then
              (call $mark_push (i64.load (i32.add (i32.add (local.get $addr) (i32.const 16)) (i32.shl (local.get $i) (i32.const 3)))))
              (local.set $i (i32.add (local.get $i) (i32.const 1)))
              (br $fld))))
        (br $done)))))

;; block_fits(addr, need) -> 1 if the block at addr has at least need bytes: it
;; ends by $hp and no object starts inside it
(func $block_fits (param $addr i32) (param $need i32) (result i32)
  (local $end i32)
  (local.set $end (i32.add (local.get $addr) (local.get $need)))
  (if (i32.or (i32.lt_u (local.get $end) (local.get $addr)) (i32.gt_u (local.get $end) (global.get $hp)))
    (then (return (i32.const 0))))
  (call $no_start_between (i32.add (local.get $addr) (i32.const 8)) (local.get $end)))

;; gc_mark() -> 1 if every reachable object is marked, 0 if the scratch memory
;; could not be had (nothing is freed after a 0)
(func $gc_mark (export "gc_mark") (result i32)
  (local $bytes i32)
  (local $map i32)
  (local $base i32)
  (local $i i32)
  (local $n i32)
  (local $w i32)
  (local.set $bytes
    (i32.and (i32.add (i32.shr_u (i32.sub (global.get $hp) (i32.const 0x29408)) (i32.const 6)) (i32.const 15)) (i32.const -8)))
  (local.set $map (global.get $hp))
  (local.set $base (i32.add (local.get $map) (local.get $bytes)))
  (if (i32.eqz (call $try_grow_to (i32.add (local.get $base) (i32.const 0x10000))))
    (then (return (i32.const 0))))
  (memory.fill (local.get $map) (i32.const 0) (local.get $bytes))
  (global.set $gm_map (local.get $map))
  (global.set $gm_bytes (local.get $bytes))
  (global.set $gm_sp (local.get $base))
  (global.set $gm_fail (i32.const 0))
  ;; the permanent blocks are never freed and are not values
  (local.set $n (i32.load (i32.const 0x8A00)))
  (loop $perm
    (if (i32.lt_u (local.get $i) (local.get $n))
      (then
        (call $mark_set (i32.load (i32.add (i32.const 0x8A08) (i32.shl (local.get $i) (i32.const 2)))))
        (local.set $i (i32.add (local.get $i) (i32.const 1)))
        (br $perm))))
  ;; the roots
  (call $mark_push (global.get $symtab))
  (call $mark_push (global.get $genv))
  (call $mark_push (global.get $methods))
  (call $mark_push (global.get $ex))
  (call $mark_push (global.get $env))
  (call $mark_push (global.get $val))
  (call $mark_push (global.get $err_value))
  (call $mark_push (global.get $gc_roots))
  (local.set $w (global.get $stack_base))
  (loop $stk
    (if (i32.lt_u (local.get $w) (global.get $sp))
      (then
        (call $mark_push (i64.load (local.get $w)))
        (local.set $w (i32.add (local.get $w) (i32.const 8)))
        (br $stk))))
  (loop $drain
    (if (i32.and (i32.gt_u (global.get $gm_sp) (local.get $base)) (i32.eqz (global.get $gm_fail)))
      (then
        (global.set $gm_sp (i32.sub (global.get $gm_sp) (i32.const 8)))
        (call $mark_word (i64.load (global.get $gm_sp)))
        (br $drain))))
  (i32.eqz (global.get $gm_fail)))

;; gc_is_marked(v) -> 1 if the object v points to was marked by the last gc_mark
(func $gc_is_marked (export "gc_is_marked") (param $v i64) (result i32)
  (local $addr i32)
  (local.set $addr (i32.and (i32.wrap_i64 (local.get $v)) (i32.const -8)))
  (if (i32.or (i32.eqz (global.get $gm_map))
              (i32.or (i32.lt_u (local.get $addr) (i32.const 0x29408)) (i32.ge_u (local.get $addr) (global.get $hp))))
    (then (return (i32.const 0))))
  (call $mark_get (local.get $addr)))
