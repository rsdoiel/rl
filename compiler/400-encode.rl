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
      (cons (+ 128 (bitwise-and n 127))
            (c:uleb (arithmetic-shift n -7)))))

; the lowest seven bits of a signed number, and the number that is left
(define (c:leb low rest)
  (if (c:or (c:and (= rest 0) (< low 64))
            (c:and (= rest -1) (> low 63)))
      (list low)
      (cons (+ low 128) (c:sleb rest))))

(define (c:sleb n)
  (c:leb (bitwise-and n 127) (arithmetic-shift n -7)))

; the signed LEB128 of 2n+1, which rl cannot compute for every n
(define (c:fix n)
  (c:leb (+ (arithmetic-shift (bitwise-and n 63) 1) 1)
         (arithmetic-shift n -6)))

; a count, then the things counted
(define (c:vector count bytes) (append (c:uleb count) bytes))

(define (c:sized bytes) (c:vector (length bytes) bytes))

(define (c:name s)
  (let ((bv (symbol->bytevector s)))
    (c:sized (c:bytes-of bv 0))))

(define (c:bytes-of bv i)
  (if (= i (bytevector-length bv))
      (quote ())
      (cons (bytevector-u8-ref bv i) (c:bytes-of bv (+ i 1)))))

; The imports (DR-0019, DR-0025), in order: (name parameters results)

(define c:imports
  (quote ((rt_init 0 0) (eval 1 1) (code_of 1 1) (make_compiled 2 1)
          (compiled_code 1 1) (compiled_ref 2 1) (compiled_set 3 0)
          (arity_error 1 0) (push 1 0) (pop 0 1) (global_cell 1 1)
          (global_ref 1 1) (global_set 2 1) (intern 2 1) (cons 2 1) (car 1 1)
          (cdr 1 1) (set_cdr 2 1) (fix 1 1) (num_add 2 1) (num_sub 2 1)
          (num_mul 2 1) (num_quotient 2 1) (num_remainder 2 1) (num_eq 2 1)
          (num_lt 2 1) (num_gt 2 1) (bit_and 2 1) (bit_or 2 1) (bit_xor 2 1)
          (arithmetic_shift 2 1) (eq 2 1) (is_nil 1 1) (is_pair 1 1)
          (is_fix 1 1) (is_symbol 1 1) (is_bytevector 1 1) (is_eof 1 1)
          (make_bool 1 1) (list_length 1 1) (list_append 1 1)
          (make_bytevector 2 1) (bytevector_length 1 1) (bytevector_ref 2 1)
          (bytevector_set 3 1) (symbol_bytes 1 1) (read_datum 0 1)
          (write_bytes 1 1) (write_value 1 1))))

(define (c:function-index name imports i)
  (if (eq? name (car (car imports)))
      i
      (c:function-index name (cdr imports) (+ i 1))))

; Types. A signature is (parameters results); type 0 is (self argc) -> value.

(define (c:same-type? a b)
  (c:and (= (car a) (car b)) (= (car (cdr a)) (car (cdr b)))))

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

(define c:types (c:add-types c:imports (quote ((2 1)))))

(define (c:i32s n)
  (if (= n 0)
      (quote ())
      (cons 127 (c:i32s (- n 1)))))

(define (c:type-entries types)
  (if (null? types)
      (quote ())
      (let ((params (car (car types)))
            (results (car (cdr (car types)))))
        (append (list 96)
                (c:vector params (c:i32s params))
                (c:vector results (c:i32s results))
                (c:type-entries (cdr types))))))

(define (c:import-entries imports)
  (if (null? imports)
      (quote ())
      (append (c:name (quote rl))
              (c:name (car (car imports)))
              (list 0)
              (c:uleb (c:type-index (cdr (car imports)) c:types 0))
              (c:import-entries (cdr imports)))))

; memory of 2 pages, table of 8192 funcref, and the global code_base
(define (c:import-section)
  (c:vector
    (+ 3 (length c:imports))
    (append (c:name (quote rl)) (c:name (quote memory)) (list 2 0 2)
            (c:name (quote rl)) (c:name (quote table)) (list 1 112 0)
            (c:uleb 8192)
            (c:name (quote rl)) (c:name (quote code_base)) (list 3 127 0)
            (c:import-entries c:imports))))

; Instructions, by their names in WAT

(define c:plain-opcodes
  (quote ((drop . 26) (i32.eq . 70) (i32.ne . 71) (i32.lt_s . 72)
          (i32.add . 106) (i32.sub . 107))))

; those followed by one number that is not negative
(define c:index-opcodes
  (quote ((br . 12) (local.get . 32) (local.set . 33) (global.get . 35)
          (global.set . 36))))

(define (c:instruction in)
  (let ((op (car in)))
    (c:cond
      ((eq? op (quote i32.const)) (cons 65 (c:sleb (car (cdr in)))))
      ((eq? op (quote i32.fix)) (cons 65 (c:fix (car (cdr in)))))
      ((eq? op (quote call))
       (cons 16 (c:uleb (c:function-index (car (cdr in)) c:imports 0))))
      ((eq? op (quote call_indirect)) (list 17 0 0))
      ((eq? op (quote return_call_indirect)) (list 19 0 0))
      ((eq? op (quote if)) (c:if in))
      ((eq? op (quote loop))
       (append (list 3 64) (c:instructions (car (cdr in))) (list 11)))
      ((c:assq op c:plain-opcodes)
       (list (cdr (c:assq op c:plain-opcodes))))
      (else
       (cons (cdr (c:assq op c:index-opcodes)) (c:uleb (car (cdr in))))))))

; (if type then else): an empty else is left out
(define (c:if in)
  (let ((type (car (cdr in)))
        (then (car (cdr (cdr in))))
        (other (car (cdr (cdr (cdr in))))))
    (append (list 4 (if (null? type) 64 127))
            (c:instructions then)
            (if (null? other)
                (quote ())
                (cons 5 (c:instructions other)))
            (list 11))))

(define (c:instructions code)
  (if (null? code)
      (quote ())
      (append (c:instruction (car code)) (c:instructions (cdr code)))))

; A function, (nlocals instruction ...): its size, its locals as one run of
; i32, the instructions and end.
(define (c:code-entry func)
  (let ((nlocals (car func)))
    (c:sized
      (append (if (= nlocals 0)
                  (list 0)
                  (append (list 1) (c:uleb nlocals) (list 127)))
              (c:instructions (cdr func))
              (list 11)))))

(define (c:code-entries funcs)
  (if (null? funcs)
      (quote ())
      (append (c:code-entry (car funcs)) (c:code-entries (cdr funcs)))))

; Sections

; n functions of type 0, then _start
(define (c:function-types n start-type)
  (if (= n 0)
      (list start-type)
      (cons 0 (c:function-types (- n 1) start-type))))

(define (c:global-entries n)
  (if (= n 0)
      (quote ())
      (append (list 127 1 65 0 11) (c:global-entries (- n 1)))))

(define (c:indices from n)
  (if (= n 0)
      (quote ())
      (append (c:uleb from) (c:indices (+ from 1) (- n 1)))))

(define (c:name-bytes names)
  (if (null? names)
      (quote ())
      (append (c:bytes-of (symbol->bytevector (car names)) 0)
              (c:name-bytes (cdr names)))))

(define (c:encode module)
  (let ((nglobals (car (cdr module)))
        (names (car (cdr (cdr module))))
        (funcs (car (cdr (cdr (cdr module)))))
        (start (car (cdr (cdr (cdr (cdr module)))))))
    (let ((nimports (length c:imports))
          (nprocs (length funcs)))
      (append
        (list
          (cons 1 (c:vector (length c:types) (c:type-entries c:types)))
          (cons 2 (c:import-section))
          (cons 3 (c:vector (+ nprocs 1)
                            (c:function-types
                              nprocs
                              (c:type-index (quote (0 0)) c:types 0)))))
        (if (= nglobals 0)
            (quote ())
            (list (cons 6 (c:vector nglobals (c:global-entries nglobals)))))
        ; the export of _start, a function
        (list (cons 7 (append (list 1) (c:name (quote _start)) (list 0)
                              (c:uleb (+ nimports nprocs)))))
        ; the procedures, put in the table from code_base on
        (if (= nprocs 0)
            (quote ())
            (list (cons 9 (append (list 1 0 35 0 11)
                                  (c:vector nprocs
                                            (c:indices nimports nprocs))))))
        (list
          (cons 10 (c:vector (+ nprocs 1)
                             (append (c:code-entries funcs) (c:code-entry start))))
          ; the symbol names, at 0x100
          (cons 11 (append (list 1 0 65) (c:sleb 256) (list 11)
                           (c:sized (c:name-bytes names)))))))))

; Output

(define (c:fill bv i bytes)
  (if (null? bytes)
      bv
      (begin
        (bytevector-u8-set! bv i (car bytes))
        (c:fill bv (+ i 1) (cdr bytes)))))

(define (c:write-bytes bytes)
  (write-bytevector (c:fill (make-bytevector (length bytes)) 0 bytes)))

(define (c:write-sections sections)
  (if (null? sections)
      #t
      (begin
        (c:write-bytes (cons (car (car sections))
                             (c:sized (cdr (car sections)))))
        (c:write-sections (cdr sections)))))

; the magic number "\0asm" and version 1, then the sections
(define (c:emit sections)
  (begin
    (c:write-bytes (list 0 97 115 109 1 0 0 0))
    (c:write-sections sections)))
