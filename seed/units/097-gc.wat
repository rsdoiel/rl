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
(global $gm_hi    (mut i32) (i32.const 0))
;; DR-0058: the slot bitmap, a permanent 1 KiB block (one bit per table slot),
;; allocated by the first gc_mark, cleared at the start of each mark and set for
;; the code slot of every compiled procedure marked. $gc_count counts the
;; collections that have swept.
(global $slot_map (mut i32) (i32.const 0))
(global $gc_count (export "gc_count") (mut i32) (i32.const 0))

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
  (global.set $gm_sp (i32.add (global.get $gm_sp) (i32.const 8)))
  (if (i32.gt_u (global.get $gm_sp) (global.get $gm_hi))
    (then (global.set $gm_hi (global.get $gm_sp)))))

;; slot_mark(slot): note that a compiled procedure with this code slot was reached
(func $slot_mark (param $slot i32)
  (local $byte i32)
  (if (i32.or (i32.eqz (global.get $slot_map)) (i32.ge_u (local.get $slot) (i32.const 8192)))
    (then (return)))
  (local.set $byte (i32.add (global.get $slot_map) (i32.shr_u (local.get $slot) (i32.const 3))))
  (i32.store8 (local.get $byte)
    (i32.or (i32.load8_u (local.get $byte))
            (i32.shl (i32.const 1) (i32.and (local.get $slot) (i32.const 7))))))

;; slot_marked(slot) -> 1 if the last gc_mark reached a compiled procedure whose
;; code is table slot slot (0 before any mark, and for a slot out of range)
(func $slot_marked (export "slot_marked") (param $slot i32) (result i32)
  (if (i32.or (i32.eqz (global.get $slot_map)) (i32.ge_u (local.get $slot) (i32.const 8192)))
    (then (return (i32.const 0))))
  (i32.and
    (i32.shr_u (i32.load8_u (i32.add (global.get $slot_map) (i32.shr_u (local.get $slot) (i32.const 3))))
               (i32.and (local.get $slot) (i32.const 7)))
    (i32.const 1)))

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
        (call $slot_mark (i32.load offset=4 (local.get $addr)))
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
  (if (i32.eqz (global.get $slot_map))
    (then
      ;; a collection that cannot get the room does not run, as with its scratch
      (if (i32.eqz (call $try_grow_to (i32.add (global.get $hp) (i32.const 1280))))
        (then (return (i32.const 0))))
      (global.set $slot_map (call $alloc_perm (i32.const 1024)))))
  (memory.fill (global.get $slot_map) (i32.const 0) (i32.const 1024))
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
  (global.set $gm_hi (local.get $base))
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


;; next_start(from, end) -> the lowest address in [from, end) where an object
;; starts, or end if none does. from is a multiple of 8.
(func $next_start (param $from i32) (param $end i32) (result i32)
  (local $map i32)
  (local $bit i32)
  (local $b i32)
  (loop $next
    (if (i32.ge_u (local.get $from) (local.get $end)) (then (return (local.get $end))))
    (local.set $map (i32.load (call $chunk_slot (local.get $from))))
    (if (i32.eqz (local.get $map))
      (then
        ;; no map: nothing starts in this stretch
        (local.set $from
          (i32.add (i32.const 0x29408)
            (i32.shl (i32.add (i32.shr_u (i32.sub (local.get $from) (i32.const 0x29408)) (i32.const 23)) (i32.const 1)) (i32.const 23))))
        (br $next)))
    (local.set $bit (i32.shr_u (i32.and (i32.sub (local.get $from) (i32.const 0x29408)) (i32.const 0x7FFFFF)) (i32.const 3)))
    (local.set $b
      (i32.shr_u (i32.load8_u (i32.add (local.get $map) (i32.shr_u (local.get $bit) (i32.const 3))))
                 (i32.and (local.get $bit) (i32.const 7))))
    (if (local.get $b)
      (then
        (local.set $from (i32.add (local.get $from) (i32.shl (i32.ctz (local.get $b)) (i32.const 3))))
        (return (select (local.get $from) (local.get $end) (i32.lt_u (local.get $from) (local.get $end))))))
    (local.set $from
      (i32.add (local.get $from) (i32.shl (i32.sub (i32.const 8) (i32.and (local.get $bit) (i32.const 7))) (i32.const 3))))
    (br $next))
  (local.get $end))

(func $clear_start (param $addr i32)
  (local $bit i32)
  (local $byte i32)
  (local.set $bit (i32.shr_u (i32.and (i32.sub (local.get $addr) (i32.const 0x29408)) (i32.const 0x7FFFFF)) (i32.const 3)))
  (local.set $byte (i32.add (i32.load (call $chunk_slot (local.get $addr))) (i32.shr_u (local.get $bit) (i32.const 3))))
  (i32.store8 (local.get $byte)
    (i32.and (i32.load8_u (local.get $byte))
             (i32.xor (i32.shl (i32.const 1) (i32.and (local.get $bit) (i32.const 7))) (i32.const -1)))))

;; gc_sweep() -> bytes freed. Call it right after a gc_mark that returned 1, with
;; nothing allocated in between. Each run of unmarked objects becomes one free
;; block on the free lists, which are rebuilt from nothing; a run that reaches
;; $hp lowers $hp instead. The scratch memory above is zeroed, so memory above
;; $hp is always zero. Sets gc_freed, gc_live, and the next trigger (DR-0057).
(func $gc_sweep (export "gc_sweep") (result i32)
  (local $cur i32)
  (local $nxt i32)
  (local $run i32)
  (local $hp0 i32)
  (local $freed i32)
  (local $live i32)
  (local $perm i32)
  (local $i i32)
  (local $n i32)
  (local $a i32)
  (local $end i32)
  (if (i32.eqz (global.get $gm_map)) (then (return (i32.const 0))))
  (local.set $hp0 (global.get $hp))
  ;; the bytes the permanent blocks take, which are not live data
  (local.set $n (i32.load (i32.const 0x8A00)))
  (loop $pm
    (if (i32.lt_u (local.get $i) (local.get $n))
      (then
        (local.set $a (i32.load (i32.add (i32.const 0x8A08) (i32.shl (local.get $i) (i32.const 2)))))
        (local.set $perm
          (i32.add (local.get $perm)
            (i32.sub (call $next_start (i32.add (local.get $a) (i32.const 8)) (local.get $hp0)) (local.get $a))))
        (local.set $i (i32.add (local.get $i) (i32.const 1)))
        (br $pm))))
  (memory.fill (i32.const 0x8900) (i32.const 0) (i32.const 132))
  (global.set $fl_mask (i64.const 0))
  (local.set $cur (i32.const 0x29408))
  (loop $walk
    (if (i32.lt_u (local.get $cur) (local.get $hp0))
      (then
        (local.set $nxt (call $next_start (i32.add (local.get $cur) (i32.const 8)) (local.get $hp0)))
        (if (call $mark_get (local.get $cur))
          (then
            (if (local.get $run)
              (then
                (call $add_free (local.get $run) (i32.sub (local.get $cur) (local.get $run)))
                (local.set $freed (i32.add (local.get $freed) (i32.sub (local.get $cur) (local.get $run))))
                (local.set $run (i32.const 0))))
            (local.set $live (i32.add (local.get $live) (i32.sub (local.get $nxt) (local.get $cur)))))
          (else
            (if (local.get $run)
              (then (call $clear_start (local.get $cur)))
              (else (local.set $run (local.get $cur))))))
        (local.set $cur (local.get $nxt))
        (br $walk))))
  (local.set $end (local.get $hp0))
  (if (local.get $run)
    (then
      (local.set $freed (i32.add (local.get $freed) (i32.sub (local.get $hp0) (local.get $run))))
      (call $clear_start (local.get $run))
      (global.set $hp (local.get $run))))
  ;; memory above $hp is zero heap again: the old free tail and the scratch
  (local.set $end (global.get $gm_map))
  (local.set $end (i32.add (local.get $end) (global.get $gm_bytes)))
  (if (i32.lt_u (local.get $end) (global.get $gm_hi)) (then (local.set $end (global.get $gm_hi))))
  (if (i32.lt_u (local.get $end) (local.get $hp0)) (then (local.set $end (local.get $hp0))))
  (memory.fill (global.get $hp) (i32.const 0) (i32.sub (local.get $end) (global.get $hp)))
  (global.set $gm_map (i32.const 0))
  (global.set $gc_freed (local.get $freed))
  (global.set $gc_count (i32.add (global.get $gc_count) (i32.const 1)))
  (local.set $live (i32.sub (local.get $live) (local.get $perm)))
  (global.set $gc_live (local.get $live))
  (global.set $gc_since (i32.const 0))
  (global.set $gc_due (i32.const 0))
  (global.set $gc_limit
    (select (local.get $live) (i32.const 0x100000) (i32.gt_u (local.get $live) (i32.const 0x100000))))
  (local.get $freed))

;; gc_collect() -> 1 if a collection ran, 0 if it could not get scratch memory.
;; Call it only where the probe says it is safe: between calls from the host, or
;; at the points DR-0057 names.
(func $gc_collect (export "gc_collect") (result i32)
  (if (i32.eqz (call $gc_mark)) (then (return (i32.const 0))))
  (drop (call $gc_sweep))
  (i32.const 1))

;; gc_poll(): a safe point. Collects if the allocator has asked ($gc_due), the
;; collector is on ($gc_on, set by the host once every root is registered) and
;; no Go function is running ($gc_hold, which the host raises around one, since
;; Go holds values the collector cannot see). A collection that cannot get its
;; scratch memory is skipped, and the next try waits for another $gc_limit bytes.
(func $gc_poll (export "gc_poll")
  (if (i32.and (global.get $gc_due)
               (i32.and (global.get $gc_on) (i32.eqz (global.get $gc_hold))))
    (then
      (if (i32.eqz (call $gc_collect))
        (then
          (global.set $gc_since (i32.const 0))
          (global.set $gc_due (i32.const 0)))))))

;; root_remove(cell) -> 1 if cell, a pair root_add put on the list, was taken off
;; it, else 0 (an absent or already removed cell). What it held may be freed by
;; the next collection (DR-0058).
(func $root_remove (export "root_remove") (param $cell i64) (result i32)
  (local $l i64)
  (if (i64.eq (global.get $gc_roots) (local.get $cell))
    (then
      (global.set $gc_roots (call $cdr (local.get $cell)))
      (return (i32.const 1))))
  (local.set $l (global.get $gc_roots))
  (loop $next
    (if (i32.eqz (call $is_pair (local.get $l)))
      (then (return (i32.const 0))))
    (if (i64.eq (call $cdr (local.get $l)) (local.get $cell))
      (then
        (drop (call $set_cdr (local.get $l) (call $cdr (local.get $cell))))
        (return (i32.const 1))))
    (local.set $l (call $cdr (local.get $l)))
    (br $next))
  (i32.const 0))

;; roots_head() -> the head of the registered roots list: the cell the latest
;; root_add made (the host keeps it to give to root_remove)
(func $roots_head (export "roots_head") (result i64)
  (global.get $gc_roots))
