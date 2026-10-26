;; Unit 000: memory and globals. See contract/CONTRACT.md.
(memory (export "memory") 2)
(global $hp     (mut i32) (i32.const 0x8100))
(global $symtab (mut i32) (i32.const 2))
(global $rp     (mut i32) (i32.const 0x100))
(global $re     (mut i32) (i32.const 0x100))
(global $op     (mut i32) (i32.const 0x4100))
