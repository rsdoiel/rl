;; Unit 000: imports, memory and globals. See contract/CONTRACT.md.
;; The only imports are WASI's read and write; imports must come first.
(import "wasi_snapshot_preview1" "fd_read"
  (func $wasi_read (param i32 i32 i32 i32) (result i32)))
(import "wasi_snapshot_preview1" "fd_write"
  (func $wasi_write (param i32 i32 i32 i32) (result i32)))
(memory (export "memory") 3)
(global $err_code  (mut i32) (i32.const 0))
;; $report: say errors on standard error (set by _start). $failing: an error is
;; already being reported, so a second one must not replace it.
(global $report  (mut i32) (i32.const 0))
(global $failing (mut i32) (i32.const 0))
;; The function table. Slot 0 holds the reporter, which unit 093 puts there; unit
;; 010's fail calls it through the table because it cannot name a later unit's
;; function. Slots 1 and 2 are unit 110's trampolines. A compiled module puts
;; its procedures from slot code_base (DR-0012).
(table (export "table") 8192 funcref)
(global (export "code_base") i32 (i32.const 3))
(type $reporter (func))
;; the type of every procedure in the table: (self argc) -> value (DR-0008)
(type $proc (func (param i64 i32) (result i64)))
(global $err_value (export "gc_err_value") (mut i64) (i64.const 34))
(global $hp (export "gc_hp") (mut i32) (i32.const 0x29408))
;; the collector (DR-0057): bytes allocated since the last collection, the
;; threshold, the flag alloc sets when it is passed, and the registered roots
(global $gc_since (export "gc_since") (mut i32) (i32.const 0))
(global $gc_limit (export "gc_limit") (mut i32) (i32.const 0x100000))
(global $gc_due (export "gc_due") (mut i32) (i32.const 0))
(global $gc_on (export "gc_on") (mut i32) (i32.const 0))
(global $gc_hold (export "gc_hold") (mut i32) (i32.const 0))
(global $fl_mask (mut i64) (i64.const 0))
(global $gc_freed (export "gc_freed") (mut i32) (i32.const 0))
(global $gc_live (export "gc_live") (mut i32) (i32.const 0))
(global $gc_roots (export "gc_roots") (mut i64) (i64.const 2))
(global $symtab (export "gc_symtab") (mut i64) (i64.const 2))
(global $rp     (mut i32) (i32.const 0x100))
(global $re     (mut i32) (i32.const 0x100))
(global $op     (mut i32) (i32.const 0x4100))
(global $genv (export "gc_genv") (mut i64) (i64.const 2))
(global $methods (export "gc_methods") (mut i64) (i64.const 2))
(global $sp (export "gc_sp") (mut i32) (i32.const 0))
(global $stack_base (export "gc_stack_base") (mut i32) (i32.const 0))
(global $stack_limit (mut i32) (i32.const 0))
(global $ex (export "gc_ex") (mut i64) (i64.const 2))
(global $env (export "gc_env") (mut i64) (i64.const 2))
(global $val (export "gc_val") (mut i64) (i64.const 34))
(global $s_quote (mut i64) (i64.const 0))
(global $s_if    (mut i64) (i64.const 0))
(global $s_begin (mut i64) (i64.const 0))
(global $s_lambda (mut i64) (i64.const 0))
(global $s_define (mut i64) (i64.const 0))
(global $s_set    (mut i64) (i64.const 0))
(global $s_let    (mut i64) (i64.const 0))
(global $s_define_macro (mut i64) (i64.const 0))
