;; Unit 090: the evaluator's stack. See contract/CONTRACT.md "Machine".
;;
;; The stack is a region of linear memory that the seed owns, not the Wasm
;; operand stack. It grows upward: $sp is the address of the next free word,
;; $stack_base the first word, $stack_limit one past the last. Words are raw
;; i64s; the stack does not know whether a word is a value or a frame kind.
;; Nothing here recurses, and nothing here allocates after stack_alloc.

;; stack_alloc(words): reserve a stack of that many words from the heap and
;; make it empty. Traps if words is 0 or above 0x1000000 (64 MiB of stack).
;; Calling it again abandons the old region; there is no GC to take it back.
(func $stack_alloc (export "stack_alloc") (param $words i32)
  (if (i32.or (i32.eqz (local.get $words))
              (i32.gt_u (local.get $words) (i32.const 0x1000000)))
    (then (call $fail (i32.const 15) (i64.const 34))))
  ;; words << 3 is the byte count; alloc returns an 8-aligned address
  (global.set $stack_base (call $alloc_perm (i32.shl (local.get $words) (i32.const 3))))
  (global.set $sp (global.get $stack_base))
  (global.set $stack_limit
    (i32.add (global.get $stack_base) (i32.shl (local.get $words) (i32.const 3)))))

;; stack_init(): the standard stack, 65536 words (512 KiB).
(func $stack_init (export "stack_init")
  (call $stack_alloc (i32.const 65536)))

;; stack_depth() -> the number of words on the stack
(func $stack_depth (export "stack_depth") (result i32)
  (i32.shr_u (i32.sub (global.get $sp) (global.get $stack_base)) (i32.const 3)))

;; stack_reset(depth): cut the stack back to a depth stack_depth gave, and clear
;; the error. A host does this after a trap, which leaves its frames behind.
;; Traps if depth is more than the stack holds.
(func $stack_reset (export "stack_reset") (param $depth i32)
  (call $err_clear)
  (if (i32.gt_u (local.get $depth) (call $stack_depth))
    (then (call $fail (i32.const 15) (i64.const 34))))
  (global.set $sp
    (i32.add (global.get $stack_base) (i32.shl (local.get $depth) (i32.const 3)))))

;; push(w): store w at $sp and advance it. Traps when the stack is full.
;; Before stack_alloc, $sp and $stack_limit are both 0, so every push traps.
(func $push (export "push") (param $w i64)
  (if (i32.ge_u (global.get $sp) (global.get $stack_limit))
    (then (call $fail (i32.const 15) (i64.const 34))))
  (i64.store (global.get $sp) (local.get $w))
  (global.set $sp (i32.add (global.get $sp) (i32.const 8))))

;; pop() -> the word most recently pushed. Traps when the stack is empty.
;; The check is on $sp > $stack_base, so a pop before stack_alloc also traps.
(func $pop (export "pop") (result i64)
  (if (i32.le_u (global.get $sp) (global.get $stack_base))
    (then (call $fail (i32.const 15) (i64.const 34))))
  (global.set $sp (i32.sub (global.get $sp) (i32.const 8)))
  (i64.load (global.get $sp)))
