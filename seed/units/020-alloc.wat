;; Unit 020: the allocator. See contract/CONTRACT.md "Heap" and DR-0057.
;;
;; Memory is handed out by bumping $hp. Every object has a start bit in a map
;; with one bit per 8 bytes of heap; the size of an object is the distance to
;; the next start bit (the heap is dense). The map is in chunks of 128 KiB, one
;; for each 8 MiB stretch of heap. The first chunk, with the table of chunks, the
;; free list heads and the permanent block table, is in the fixed region below
;; HEAP_START; each later chunk is taken from the heap the first time an
;; allocation starts in its stretch, and is permanent.
;;
;;   0x8100  chunk table, 512 words: the map address of each stretch, 0 if none
;;   0x8900  free list heads, 33 words: 0 is the large list, n the list of n*8 bytes
;;   0x8A00  permanent blocks: a count, then (from 0x8A08) up to 640 start addresses
;;   0x9408  the map of stretch 0 (128 KiB)
;;   0x29408 HEAP_START

;; stretch 0's map is at 0x9408
(data (i32.const 0x8100) "\08\94\00\00")

;; grow_to(end): make memory reach end. Traps (16) if it cannot.
(func $grow_to (param $end i32)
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
        (then (call $fail (i32.const 16) (i64.const 34)))))))

;; chunk_slot(addr) -> the address of addr's entry in the chunk table
(func $chunk_slot (param $addr i32) (result i32)
  (i32.add (i32.const 0x8100)
    (i32.shl
      (i32.shr_u (i32.sub (local.get $addr) (i32.const 0x29408)) (i32.const 23))
      (i32.const 2))))

;; set_start(addr): record that an object starts at addr. addr's stretch has a chunk.
(func $set_start (param $addr i32)
  (local $off i32)
  (local $bit i32)
  (local $byte i32)
  (local.set $off (i32.sub (local.get $addr) (i32.const 0x29408)))
  (local.set $bit (i32.shr_u (i32.and (local.get $off) (i32.const 0x7FFFFF)) (i32.const 3)))
  (local.set $byte
    (i32.add (i32.load (call $chunk_slot (local.get $addr)))
             (i32.shr_u (local.get $bit) (i32.const 3))))
  (i32.store8 (local.get $byte)
    (i32.or (i32.load8_u (local.get $byte))
            (i32.shl (i32.const 1) (i32.and (local.get $bit) (i32.const 7))))))

;; perm_add(addr): record a block the collector must never free
(func $perm_add (param $addr i32)
  (local $n i32)
  (local.set $n (i32.load (i32.const 0x8A00)))
  (if (i32.ge_u (local.get $n) (i32.const 640))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (i32.store (i32.add (i32.const 0x8A08) (i32.shl (local.get $n) (i32.const 2))) (local.get $addr))
  (i32.store (i32.const 0x8A00) (i32.add (local.get $n) (i32.const 1))))

;; make_chunk(addr): put the map of addr's stretch at addr, and move $hp past it
(func $make_chunk (param $addr i32)
  (local $end i32)
  (local.set $end (i32.add (local.get $addr) (i32.const 0x20000)))
  (call $grow_to (local.get $end))
  (memory.fill (local.get $addr) (i32.const 0) (i32.const 0x20000))
  (i32.store (call $chunk_slot (local.get $addr)) (local.get $addr))
  (call $set_start (local.get $addr))
  (call $perm_add (local.get $addr))
  (global.set $hp (local.get $end)))

;; bump(size) -> address of size bytes (a multiple of 8) at $hp, in a stretch that has a map
(func $bump (param $size i32) (result i32)
  (local $addr i32)
  (local $end i32)
  (block $covered
    (loop $again
      (local.set $addr (global.get $hp))
      (br_if $covered (i32.load (call $chunk_slot (local.get $addr))))
      (call $make_chunk (local.get $addr))
      (br $again)))
  (local.set $end (i32.add (local.get $addr) (local.get $size)))
  (if (i32.lt_u (local.get $end) (local.get $addr))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (call $grow_to (local.get $end))
  (global.set $hp (local.get $end))
  (local.get $addr))

;; size_of(n) -> n rounded up to a multiple of 8, at least 8; traps (16) above 0x40000000
(func $size_of (param $n i32) (result i32)
  (if (i32.gt_u (local.get $n) (i32.const 0x40000000))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (select
    (i32.const 8)
    (i32.and (i32.add (local.get $n) (i32.const 7)) (i32.const -8))
    (i32.le_u (local.get $n) (i32.const 8))))

;; add_free(addr, size): put the block at addr on its free list. Its first word is
;; stamped 0xFF (a type no object has) with the link above it; a block of more
;; than 256 bytes keeps its size in the word at +8. $fl_mask has a bit for each
;; non-empty list (bit 0 is the large list).
(func $add_free (param $addr i32) (param $size i32)
  (local $idx i32)
  (local $slot i32)
  (local.set $idx (i32.shr_u (local.get $size) (i32.const 3)))
  (if (i32.gt_u (local.get $idx) (i32.const 32)) (then (local.set $idx (i32.const 0))))
  (local.set $slot (i32.add (i32.const 0x8900) (i32.shl (local.get $idx) (i32.const 2))))
  (i64.store (local.get $addr)
    (i64.or (i64.const 0xFF) (i64.shl (i64.extend_i32_u (i32.load (local.get $slot))) (i64.const 8))))
  (if (i32.eqz (local.get $idx))
    (then (i32.store (i32.add (local.get $addr) (i32.const 8)) (local.get $size))))
  (i32.store (local.get $slot) (local.get $addr))
  (global.set $fl_mask
    (i64.or (global.get $fl_mask) (i64.shl (i64.const 1) (i64.extend_i32_u (local.get $idx))))))

;; take_free(size) -> a zeroed block of size bytes (a multiple of 8, at least 8)
;; from the free lists, or 0 if none is big enough. A larger block is split; the
;; rest goes back on its list and gets a start bit.
(func $take_free (param $size i32) (result i32)
  (local $idx i32)
  (local $m i64)
  (local $k i32)
  (local $slot i32)
  (local $addr i32)
  (local $prev i32)
  (local $link i32)
  (local $bs i32)
  (local.set $idx (i32.shr_u (local.get $size) (i32.const 3)))
  (if (i32.le_u (local.get $idx) (i32.const 32))
    (then
      (local.set $m
        (i64.shl
          (i64.shr_u (i64.and (global.get $fl_mask) (i64.const 0x1FFFFFFFE)) (i64.extend_i32_u (local.get $idx)))
          (i64.extend_i32_u (local.get $idx))))
      (if (i64.ne (local.get $m) (i64.const 0))
        (then
          (local.set $k (i32.wrap_i64 (i64.ctz (local.get $m))))
          (local.set $slot (i32.add (i32.const 0x8900) (i32.shl (local.get $k) (i32.const 2))))
          (local.set $addr (i32.load (local.get $slot)))
          (local.set $link (i32.wrap_i64 (i64.shr_u (i64.load (local.get $addr)) (i64.const 8))))
          (i32.store (local.get $slot) (local.get $link))
          (if (i32.eqz (local.get $link))
            (then (global.set $fl_mask
                    (i64.and (global.get $fl_mask)
                             (i64.xor (i64.shl (i64.const 1) (i64.extend_i32_u (local.get $k))) (i64.const -1))))))
          (if (i32.gt_u (local.get $k) (local.get $idx))
            (then
              (call $set_start (i32.add (local.get $addr) (local.get $size)))
              (call $add_free (i32.add (local.get $addr) (local.get $size))
                              (i32.shl (i32.sub (local.get $k) (local.get $idx)) (i32.const 3)))))
          (memory.fill (local.get $addr) (i32.const 0) (local.get $size))
          (return (local.get $addr))))))
  ;; first fit in the large list
  (if (i64.eqz (i64.and (global.get $fl_mask) (i64.const 1))) (then (return (i32.const 0))))
  (local.set $addr (i32.load (i32.const 0x8900)))
  (loop $scan
    (if (local.get $addr)
      (then
        (local.set $bs (i32.load (i32.add (local.get $addr) (i32.const 8))))
        (local.set $link (i32.wrap_i64 (i64.shr_u (i64.load (local.get $addr)) (i64.const 8))))
        (if (i32.ge_u (local.get $bs) (local.get $size))
          (then
            (if (local.get $prev)
              (then (i64.store (local.get $prev)
                      (i64.or (i64.const 0xFF) (i64.shl (i64.extend_i32_u (local.get $link)) (i64.const 8)))))
              (else (i32.store (i32.const 0x8900) (local.get $link))))
            (if (i32.eqz (i32.load (i32.const 0x8900)))
              (then (global.set $fl_mask (i64.and (global.get $fl_mask) (i64.const -2)))))
            (if (i32.gt_u (local.get $bs) (local.get $size))
              (then
                (call $set_start (i32.add (local.get $addr) (local.get $size)))
                (call $add_free (i32.add (local.get $addr) (local.get $size))
                                (i32.sub (local.get $bs) (local.get $size)))))
            (memory.fill (local.get $addr) (i32.const 0) (local.get $size))
            (return (local.get $addr))))
        (local.set $prev (local.get $addr))
        (local.set $addr (local.get $link))
        (br $scan))))
  (i32.const 0))

;; alloc(n) -> address of an object of n bytes (rounded up to a multiple of 8, at
;; least 8), zeroed. It comes from a free list if one has room, else from $hp.
;; Sets its start bit and counts it toward the next collection. Traps if
;; n > 0x40000000 (as unsigned) or memory cannot grow.
(func $alloc (export "alloc") (param $n i32) (result i32)
  (local $size i32)
  (local $addr i32)
  (local.set $size (call $size_of (local.get $n)))
  (if (i64.ne (global.get $fl_mask) (i64.const 0))
    (then (local.set $addr (call $take_free (local.get $size)))))
  (if (i32.eqz (local.get $addr))
    (then (local.set $addr (call $bump (local.get $size)))))
  (call $set_start (local.get $addr))
  (global.set $gc_since (i32.add (global.get $gc_since) (local.get $size)))
  (if (i32.ge_u (global.get $gc_since) (global.get $gc_limit))
    (then (global.set $gc_due (i32.const 1))))
  (local.get $addr))

;; alloc_perm(n) -> a block like alloc's that the collector never frees and that
;; does not count toward the next collection: the stack, the input buffer.
(func $alloc_perm (export "alloc_perm") (param $n i32) (result i32)
  (local $addr i32)
  (local.set $addr (call $bump (call $size_of (local.get $n))))
  (call $set_start (local.get $addr))
  (call $perm_add (local.get $addr))
  (local.get $addr))

;; alloc_cont(n) -> the address of n more bytes that continue the block allocated
;; last, with no start bit of their own, or 0 if the next stretch has no map yet
;; (a map would come between). For a buffer that grows.
(func $alloc_cont (export "alloc_cont") (param $n i32) (result i32)
  (local $addr i32)
  (local.set $addr (global.get $hp))
  (if (i32.eqz (i32.load (call $chunk_slot (local.get $addr))))
    (then (return (i32.const 0))))
  (call $bump (call $size_of (local.get $n))))

;; heap_used() -> bytes between HEAP_START and $hp, maps included
(func $heap_used (export "heap_used") (result i32)
  (i32.sub (global.get $hp) (i32.const 0x29408)))
