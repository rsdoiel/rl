; Pass 4, encode (DR-0023). (c:encode module) takes what pass 3 gives and
; returns the sections of the Wasm module in order, each (id byte ...), with
; the bytes as fixnums. (c:emit sections) writes the module to standard output.
; The bytes are those wat2wasm gives for the same module: the shortest LEB128
; numbers, no empty sections, and types listed as they are first used.

; LEB128

; a number that is not negative
(define (c:uleb n)
  (if (< n 128)
      (list n)
      (cons (+ 128 (bitwise-and n 127)) (c:uleb (arithmetic-shift n -7)))))

; the lowest seven bits of a signed number, and the number that is left
(define (c:leb low rest)
  (if (c:or (c:and (= rest 0) (< low 64)) (c:and (= rest -1) (> low 63)))
      (list low)
      (cons (+ low 128) (c:sleb rest))))

(define (c:sleb n) (c:leb (bitwise-and n 127) (arithmetic-shift n -7)))

; the signed LEB128 of 2n+1, which rl cannot compute for every n
(define (c:fix n)
  (c:leb (+ (arithmetic-shift (bitwise-and n 63) 1) 1) (arithmetic-shift n -6)))

; a count, then the things counted
(define (c:vector count bytes) (append (c:uleb count) bytes))

(define (c:sized bytes) (c:vector (length bytes) bytes))

(define (c:name s)
  (let ((bv (symbol->bytevector s))) (c:sized (c:bytes-of bv 0))))

(define (c:bytes-of bv i)
  (c:map (lambda (j) (bytevector-u8-ref bv j))
         (c:range i (- (bytevector-length bv) i))))

; The imports (DR-0019, DR-0025), in order: (name parameters results), each a
; list of types

(define c:imports
  (quote ((rt_init () ()) (eval (i64) (i64)) (code_of (i64) (i32))
          (make_compiled (i32 i32) (i64)) (compiled_code (i64) (i32))
          (compiled_ref (i64 i32) (i64)) (compiled_set (i64 i32 i64) ())
          (arity_error (i32) ()) (push (i64) ()) (pop () (i64))
          (global_cell (i64) (i64)) (global_ref (i64) (i64))
          (global_set (i64 i64) (i64)) (intern (i32 i32) (i64))
          (cons (i64 i64) (i64)) (car (i64) (i64)) (cdr (i64) (i64))
          (set_cdr (i64 i64) (i64)) (fix (i32) (i64)) (num_add (i64 i64) (i64))
          (num_sub (i64 i64) (i64)) (num_mul (i64 i64) (i64))
          (num_quotient (i64 i64) (i64)) (num_remainder (i64 i64) (i64))
          (num_eq (i64 i64) (i64)) (num_lt (i64 i64) (i64))
          (num_gt (i64 i64) (i64)) (bit_and (i64 i64) (i64))
          (bit_or (i64 i64) (i64)) (bit_xor (i64 i64) (i64))
          (arithmetic_shift (i64 i64) (i64)) (eq (i64 i64) (i32))
          (is_nil (i64) (i32)) (is_pair (i64) (i32)) (is_fix (i64) (i32))
          (is_symbol (i64) (i32)) (is_bytevector (i64) (i32))
          (is_eof (i64) (i32)) (make_bool (i32) (i64)) (list_length (i64) (i32))
          (list_append (i64) (i64)) (make_bytevector (i64 i64) (i64))
          (bytevector_length (i64) (i64)) (bytevector_ref (i64 i64) (i64))
          (bytevector_set (i64 i64 i64) (i64)) (symbol_bytes (i64) (i64))
          (read_datum () (i64)) (write_bytes (i64) (i64))
          (write_value (i64) (i64)) (write_error (i64) (i64))
          (global_bind (i64) ()) (slots_reserve (i32) (i32))
          (is_string (i64) (i32)) (make_string (i32 i32) (i64))
          (string_length (i64) (i64)) (string_ref (i64 i64) (i64))
          (string_append (i64) (i64)) (string_to_bytevector (i64) (i64))
          (bytevector_to_string (i64) (i64)) (write_string (i64) (i64))
          (bytevector_to_symbol (i64) (i64)) (make_type (i64 i64) (i64))
          (make_record (i64 i64) (i64)) (record_ref (i64 i64 i64) (i64))
          (record_set (i64 i64 i64 i64) (i64)) (record_is (i64 i64) (i32))
          (method_define (i64 i64 i64) (i64)) (method_find (i64 i64) (i64))
          (method_has (i64 i64) (i32)) (gc_poll () ()) (root_add (i64) ()))))

(define (c:function-index name imports i)
  (if (eq? name (car (car imports)))
      i
      (c:function-index name (cdr imports) (+ i 1))))

; Types. A signature is (parameters results); type 0 is (self argc) -> value.

(define (c:same-list? a b)
  (c:cond ((null? a) (null? b))
          ((null? b) #f)
          ((eq? (car a) (car b)) (c:same-list? (cdr a) (cdr b)))
          (else #f)))

(define (c:same-type? a b)
  (c:and (c:same-list? (car a) (car b))
         (c:same-list? (car (cdr a)) (car (cdr b)))))

(define (c:type-index type types i)
  (c:cond ((null? types) #f)
          ((c:same-type? type (car types)) i)
          (else (c:type-index type (cdr types) (+ i 1)))))

(define (c:add-types imports types)
  (c:cond ((null? imports) types)
          ((c:type-index (cdr (car imports)) types 0)
           (c:add-types (cdr imports) types))
          (else (c:add-types (cdr imports)
                             (append types (list (cdr (car imports))))))))

(define c:types (c:add-types c:imports (quote (((i64 i32) (i64))))))

(define (c:type-byte type) (if (eq? type (quote i64)) 126 127))

(define (c:type-bytes types)
  (c:vector (length types) (c:map c:type-byte types)))

(define (c:type-entries types)
  (c:append-map (lambda (type)
                  (append (list 96)
                          (c:type-bytes (car type))
                          (c:type-bytes (car (cdr type)))))
                types))

(define (c:import-entries imports)
  (c:append-map (lambda (import)
                  (append (c:name (quote rl))
                          (c:name (car import))
                          (list 0)
                          (c:uleb (c:type-index (cdr import) c:types 0))))
                imports))

; memory of 2 pages, table of 8192 funcref, and the global code_base
(define (c:import-section)
  (c:vector (+ 3 (length c:imports))
            (append (c:name (quote rl))
                    (c:name (quote memory))
                    (list 2 0 2)
                    (c:name (quote rl))
                    (c:name (quote table))
                    (list 1 112 0)
                    (c:uleb 8192)
                    (c:name (quote rl))
                    (c:name (quote code_base))
                    (list 3 127 0)
                    (c:import-entries c:imports))))

; Instructions, by their names in WAT

(define c:plain-opcodes
  (quote ((drop . 26) (i32.eq . 70) (i32.ne . 71) (i32.lt_s . 72)
          (i32.add . 106) (i32.sub . 107) (i64.eq . 81) (i64.ne . 82))))

; those followed by one number that is not negative
(define c:index-opcodes
  (quote ((br . 12) (local.get . 32) (local.set . 33) (global.get . 35)
          (global.set . 36))))

(define (c:instruction in)
  (let ((op (car in)))
    (c:cond ((eq? op (quote i32.const)) (cons 65 (c:sleb (car (cdr in)))))
            ((eq? op (quote i64.const)) (cons 66 (c:sleb (car (cdr in)))))
            ((eq? op (quote i64.fix)) (cons 66 (c:fix (car (cdr in)))))
            ((eq? op (quote call))
             (cons 16 (c:uleb (c:function-index (car (cdr in)) c:imports 0))))
            ((eq? op (quote call_indirect)) (list 17 0 0))
            ((eq? op (quote return_call_indirect)) (list 19 0 0))
            ((eq? op (quote table.init)) (list 252 12 0 0)) ; segment 0, table 0
            ((eq? op (quote if)) (c:if in))
            ((eq? op (quote loop))
             (append (list 3 64) (c:instructions (car (cdr in))) (list 11)))
            ((c:assq op c:plain-opcodes)
             (list (cdr (c:assq op c:plain-opcodes))))
            (else (cons (cdr (c:assq op c:index-opcodes))
                        (c:uleb (car (cdr in))))))))

; (if type then else): an empty else is left out
(define (c:if in)
  (let ((type (car (cdr in)))
        (then (car (cdr (cdr in))))
        (other (car (cdr (cdr (cdr in))))))
    (append (list 4 (if (null? type) 64 126))
            (c:instructions then)
            (if (null? other) (quote ()) (cons 5 (c:instructions other)))
            (list 11))))

(define (c:instructions code) (c:append-map c:instruction code))

; A function, (nlocals instruction ...): its size, its locals as one run of
; i64, the instructions and end.
(define (c:code-entry func)
  (let ((nlocals (car func)))
    (c:sized (append (if (= nlocals 0)
                         (list 0)
                         (append (list 1) (c:uleb nlocals) (list 126)))
                     (c:instructions (cdr func))
                     (list 11)))))

(define (c:code-entries funcs) (c:append-map c:code-entry funcs))

; Sections

; n functions of type 0, then k of type last-type
(define (c:function-types n k last-type)
  (c:revappend (c:map (lambda (i) 0) (c:range 0 n))
               (c:map (lambda (i) last-type) (c:range 0 k))))

(define (c:global-entries n)
  (c:append-map (lambda (i) (list 126 1 66 0 11)) (c:range 0 n)))

(define (c:indices from n) (c:append-map c:uleb (c:range from n)))

; a name is a symbol, or (module export), whose bytes are "module.export"
(define (c:name-bytes-of name)
  (if (pair? name)
      (append (c:name-bytes-of (car name))
              (cons 46 (c:name-bytes-of (car (cdr name)))))
      (c:bytes-of (if (string? name)
                      (string->bytevector name)
                      (symbol->bytevector name))
                  0)))

(define (c:name-bytes names) (c:append-map c:name-bytes-of names))

; the sections every module starts with; n procedures, then k functions of no
; arguments and no results
(define (c:head-sections n k)
  (list (cons 1 (c:vector (length c:types) (c:type-entries c:types)))
        (cons 2 (c:import-section))
        (cons 3
              (c:vector (+ n k)
                        (c:function-types n
                                          k
                                          (c:type-index (quote (() ()))
                                                        c:types
                                                        0))))))

; the code, and the symbol names at 0x100; lasts are the functions after the
; procedures
(define (c:tail-sections funcs lasts names)
  (list (cons 10
              (c:vector (+ (length funcs) (length lasts))
                        (append (c:code-entries funcs) (c:code-entries lasts))))
        (cons 11
              (append (list 1 0 65)
                      (c:sleb 256)
                      (list 11)
                      (c:sized (c:name-bytes names))))))

(define (c:encode module)
  (if (eq? (car module) (quote loadable))
      (c:encode-loadable module)
      (c:encode-program module)))

(define (c:encode-program module)
  (let ((nglobals (car (cdr module)))
        (names (car (cdr (cdr module))))
        (funcs (car (cdr (cdr (cdr module)))))
        (start (car (cdr (cdr (cdr (cdr module)))))))
    (let ((nimports (length c:imports)) (nprocs (length funcs)))
      (append (c:head-sections nprocs 1)
              (if (= nglobals 0)
                  (quote ())
                  (list (cons 6
                              (c:vector nglobals (c:global-entries nglobals)))))
              ; the export of _start, a function
              (list (cons 7
                          (append (list 1)
                                  (c:name (quote _start))
                                  (list 0)
                                  (c:uleb (+ nimports nprocs)))))
              ; the procedures, put in the table from code_base on
              (if (= nprocs 0)
                  (quote ())
                  (list (cons 9
                              (append (list 1 0 35 0 11)
                                      (c:vector nprocs
                                                (c:indices nimports nprocs))))))
              (c:tail-sections funcs (list start) names)))))

; A loadable module (DS-0001) exports _init in place of _start and its
; interface key as the i32 global _key. Its procedures are in a passive element
; segment, which _init puts in the slots it reserves.

; the first table slot, an i32; the cells and constants; then _key
(define (c:loadable-globals n key)
  (append (list 127 1 65 0 11)
          (c:global-entries (- n 1))
          (append (list 127 0 65) (c:sleb key) (list 11))))

; _key comes after the imported code_base and the n globals of the module
; and _main, when there is one, is the function after _init
(define (c:loadable-exports init n main)
  (append (list (if main 3 2))
          (c:name (quote _init))
          (cons 0 (c:uleb init))
          (if main
              (append (c:name (quote _main)) (cons 0 (c:uleb (+ init 1))))
              (quote ()))
          (c:name (quote _key))
          (cons 3 (c:uleb (+ n 1)))))

(define (c:encode-loadable module)
  (let ((nglobals (car (cdr module)))
        (names (car (cdr (cdr module))))
        (key (car (cdr (cdr (cdr module)))))
        (funcs (car (cdr (cdr (cdr (cdr (cdr module)))))))
        (init (car (cdr (cdr (cdr (cdr (cdr (cdr module))))))))
        (main (car (cdr (cdr (cdr (cdr (cdr (cdr (cdr module))))))))))
    (let ((nimports (length c:imports)) (nprocs (length funcs)))
      (append (c:head-sections nprocs (if main 2 1))
              (list (cons 6
                          (c:vector (+ nglobals 1)
                                    (c:loadable-globals nglobals key)))
                    (cons 7
                          (c:loadable-exports (+ nimports nprocs)
                                              nglobals
                                              main)))
              (if (= nprocs 0)
                  (quote ())
                  (list (cons 9
                              (append (list 1 1 0)
                                      (c:vector nprocs
                                                (c:indices nimports nprocs))))))
              (c:tail-sections funcs
                               (if main (list init main) (list init))
                               names)))))

; Output

(define (c:fill bv i bytes)
  (if (null? bytes)
      bv
      (begin (bytevector-u8-set! bv i (car bytes))
        (c:fill bv (+ i 1) (cdr bytes)))))

(define (c:write-bytes bytes)
  (write-bytevector (c:fill (make-bytevector (length bytes)) 0 bytes)))

(define (c:write-sections sections)
  (if (null? sections)
      #t
      (begin (c:write-bytes (cons (car (car sections))
                                  (c:sized (cdr (car sections)))))
        (c:write-sections (cdr sections)))))

; the magic number "\0asm" and version 1, then the sections
(define (c:emit sections)
  (begin (c:write-bytes (list 0 97 115 109 1 0 0 0))
    (c:write-sections sections)))
