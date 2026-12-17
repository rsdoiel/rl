;; Unit 020: the bump allocator. See contract/CONTRACT.md "Heap".

;; alloc(n) -> address of n bytes (rounded up to a multiple of 8) at $hp.
;; Advances $hp and grows memory when the new end is past the current size.
;; Traps if n > 0x40000000 (unsigned) or if memory.grow fails.
(func $alloc (export "alloc") (param $n i32) (result i32)
  (local $addr i32)
  (local $end i32)
  (local $size i32)
  (if (i32.gt_u (local.get $n) (i32.const 0x40000000))
    (then (call $fail (i32.const 16) (i64.const 34))))
  (local.set $addr (global.get $hp))
  (local.set $end
    (i32.add (local.get $addr)
      (i32.and (i32.add (local.get $n) (i32.const 7)) (i32.const -8))))
  (local.set $size (i32.shl (memory.size) (i32.const 16)))
  (if (i32.gt_u (local.get $end) (local.get $size))
    (then
      (if (i32.eq
            (memory.grow
              (i32.shr_u
                (i32.add (i32.sub (local.get $end) (local.get $size)) (i32.const 65535))
                (i32.const 16)))
            (i32.const -1))
        (then (call $fail (i32.const 16) (i64.const 34))))))
  (global.set $hp (local.get $end))
  (local.get $addr))

;; heap_used() -> bytes allocated so far
(func $heap_used (export "heap_used") (result i32)
  (i32.sub (global.get $hp) (i32.const 0x8100)))
