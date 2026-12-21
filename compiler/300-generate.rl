; Pass 3, generate (DR-0023). (c:generate program) takes what pass 2 gives:
;   (module nglobals names funcs start)
; names are the symbols whose bytes go in the data segment at 0x100, and each
; of funcs, and start, is (nlocals instruction ...). Instructions are named as
; in WAT; (if type then else) and (loop body) hold lists. A value is i64 and a raw
; number, such as a count or an offset, is i32 (DR-0037). (i64.fix n) is the
; constant for the fixnum n, which rl cannot compute for every n.
;
; The rules (DR-0016, "Compiled modules" in the contract): a value that could
; be lost is pushed on the explicit stack; the arguments of a call are pushed
; as they are evaluated; a procedure pops what it pushed before it returns or
; makes a tail call. c:depth counts those words, and c:gen leaves it as it
; found it, whatever the code it gives does.

(define c:depth 0)
(define c:next 0) ; the next free Wasm local
(define c:base 0) ; the Wasm local that holds rl local 0
(define c:names (quote ()))
(define c:cells (quote ())) ; the globals, in order
(define c:code-global 0) ; the global that holds the first table slot

; Instructions

(define (c:op name) (list (list name)))
(define (c:op1 name x) (list (list name x)))
(define (c:const n) (c:op1 (quote i32.const) n)) ; a raw number
(define (c:value n) (c:op1 (quote i64.const) n)) ; the bits of a value
(define (c:get n) (c:op1 (quote local.get) n))
(define (c:set n) (c:op1 (quote local.set) n))
(define (c:call name) (c:op1 (quote call) name))

(define c:push (quote ((call push))))
(define c:pop-one (quote ((call pop) (drop))))

(define (c:pops n) (c:append-map (lambda (i) c:pop-one) (c:range 0 n)))

; in tail position the frame goes, and the value is left to be returned
(define (c:finish code tail) (if tail (append code (c:pops c:depth)) code))

(define (c:temp)
  (let ((n c:next))
    (set! c:next (+ n 1))
    n))

; Symbol names

; A name is a symbol, or (module export), whose bytes are "module.export", or
; a string, whose bytes are its own (DR-0049); strings sit with the names, and
; the module makes each with make_string.
(define (c:name-length s)
  (c:cond ((pair? s)
           (+ (c:name-length (car s)) (+ 1 (c:name-length (car (cdr s))))))
          ((string? s) (string-length s))
          (else (bytevector-length (symbol->bytevector s)))))

(define (c:add-name s)
  (if (c:memq s c:names) #f (set! c:names (append c:names (list s)))))

(define (c:add-names datum)
  (c:cond ((symbol? datum) (c:add-name datum))
          ((string? datum) (c:add-name datum))
          ((pair? datum) (c:add-names (car datum)) (c:add-names (cdr datum)))
          (else #f)))

(define (c:name-offset s names at)
  (if (eq? s (car names))
      at
      (c:name-offset s (cdr names) (+ at (c:name-length (car names))))))

(define (c:names-size names) (c:size-loop names 0))

(define (c:size-loop names size)
  (if (null? names)
      size
      (c:size-loop (cdr names) (+ size (c:name-length (car names))))))

(define (c:intern s)
  (append (c:const (c:name-offset s c:names 256))
          (c:const (c:name-length s))
          (c:call (quote intern))))

; Values

(define (c:make-string s)
  (append (c:const (c:name-offset s c:names 256))
          (c:const (c:name-length s))
          (c:call (quote make_string))))

(define (c:atom v)
  (c:cond ((number? v) (c:op1 (quote i64.fix) v))
          ((symbol? v) (c:intern v))
          ((string? v) (c:make-string v))
          ((null? v) (c:value 2))
          ((eq? v #t) (c:value 18))
          (else (c:value 10))))

; reading these gives the same value later, and nothing can lose it
(define (c:trivial? node)
  (c:memq (car node) (quote (imm unspecified constant local free))))

; after the global that holds the first table slot come the cells, then the
; constants
(define (c:cell name) (c:index name c:cells (+ c:code-global 1)))

(define (c:constant-global k) (+ (+ c:code-global 1) (+ (length c:cells) k)))

(define (c:arg1 node) (car (cdr node)))
(define (c:arg2 node) (car (cdr (cdr node))))
(define (c:arg3 node) (car (cdr (cdr (cdr node)))))

(define (c:gen node tail)
  (let ((kind (car node)))
    (c:cond ((eq? kind (quote if)) (c:gen-if node tail))
            ((eq? kind (quote seq)) (c:gen-seq (cdr node) tail))
            ((eq? kind (quote let))
             (c:gen-let (c:arg1 node) (c:arg2 node) tail))
            ((eq? kind (quote call))
             (c:gen-call (c:arg1 node) (cdr (cdr node)) tail))
            ((eq? kind (quote prim))
             (c:finish (c:gen-prim (c:arg1 node) (cdr (cdr node))) tail))
            (else (c:finish (c:gen-simple node kind) tail)))))

(define (c:gen-simple node kind)
  (c:cond ((eq? kind (quote imm)) (c:atom (c:arg1 node)))
          ((eq? kind (quote unspecified)) (c:value 34))
          ((eq? kind (quote constant))
           (c:op1 (quote global.get) (c:constant-global (c:arg1 node))))
          ((eq? kind (quote local)) (c:get (+ c:base (c:arg1 node))))
          ((eq? kind (quote free))
           (append (c:get 0)
                   (c:const (c:arg1 node))
                   (c:call (quote compiled_ref))))
          ((eq? kind (quote global))
           (append (c:op1 (quote global.get) (c:cell (c:arg1 node)))
                   (c:call (quote global_ref))))
          ((eq? kind (quote unbox))
           (append (c:gen (c:arg1 node) #f) (c:call (quote cdr))))
          ((eq? kind (quote set-box))
           (let ((box (c:gen (c:arg1 node) #f)))
             (let ((value (c:gen (c:arg2 node) #f)))
               (append box
                       value
                       (c:call (quote set_cdr))
                       (c:op (quote drop))
                       (c:value 34)))))
          ((eq? kind (quote set-global))
           (append (c:op1 (quote global.get) (c:cell (c:arg1 node)))
                   (c:gen (c:arg2 node) #f)
                   (c:call (quote global_set))))
          ((eq? kind (quote define))
           (append (c:op1 (quote global.get) (c:cell (c:arg1 node)))
                   (c:gen (c:arg2 node) #f)
                   (c:call (quote set_cdr))
                   (c:op (quote drop))
                   (c:value 34)))
          (else (c:gen-closure (c:arg1 node) (cdr (cdr node))))))

(define (c:gen-if node tail)
  (let ((test (c:gen (c:arg1 node) #f)))
    (let ((then (c:gen (c:arg2 node) tail)))
      (let ((else-code (c:gen (c:arg3 node) tail)))
        (append test
                (c:value 10)
                (c:op (quote i64.ne))
                (list (list (quote if)
                            (quote (result i64))
                            then
                            else-code)))))))

(define (c:gen-seq nodes tail) (c:seq-loop nodes tail (quote ())))

(define (c:seq-loop nodes tail done)
  (if (null? (cdr nodes))
      (let ((last (c:gen (car nodes) tail)))
        (c:reverse (c:revappend last done)))
      (let ((code (c:gen (car nodes) #f)))
        (c:seq-loop (cdr nodes)
                    tail
                    (c:revappend (c:op (quote drop))
                                 (c:revappend code done))))))

; keep the value in Wasm local w
(define (c:keep w)
  (set! c:depth (+ c:depth 1))
  (append (c:get w) c:push))

; put what local w holds in a box (DR-0016), and keep the box
(define (c:box w)
  (append (c:value 2) (c:get w) (c:call (quote cons)) (c:set w) (c:keep w)))

(define (c:gen-bindings pairs) (c:append-map c:gen-binding pairs))

(define (c:gen-binding pair)
  (let ((n (car pair)))
    (let ((w (+ c:base n)) (value (c:gen (car (cdr pair)) #f)))
      (let ((code (append value
                          (c:set w)
                          (if (c:memq n c:boxed)
                              (append (c:value 2)
                                      (c:get w)
                                      (c:call (quote cons))
                                      (c:set w))
                              (quote ())))))
        (let ((kept (c:keep w))) (append code kept))))))

(define (c:gen-let pairs body tail)
  (let ((before c:depth))
    (let ((bindings (c:gen-bindings pairs)))
      (let ((code (c:gen body tail)))
        (let ((after (if tail (quote ()) (c:pops (- c:depth before)))))
          (set! c:depth before)
          (append bindings code after))))))

; a new procedure, with its captured values put in
(define (c:gen-closure number refs)
  (let ((make (append (c:op1 (quote global.get) c:code-global)
                      (c:const number)
                      (c:op (quote i32.add))
                      (c:const (length refs))
                      (c:call (quote make_compiled)))))
    (if (null? refs)
        make
        (let ((f (c:temp)))
          (append make (c:set f) (c:gen-captures f refs) (c:get f))))))

(define (c:gen-captures f refs)
  (c:append-map (lambda (i-ref)
                  (let ((ref (c:gen (cdr i-ref) #f)))
                    (append (c:get f)
                            (c:const (car i-ref))
                            ref
                            (c:call (quote compiled_set)))))
                (c:numbered refs)))

; ((0 . x) (1 . y) ...) for (x y ...)
(define (c:numbered l) (c:number-loop l 0 (quote ())))

(define (c:number-loop l i done)
  (if (null? l)
      (c:reverse done)
      (c:number-loop (cdr l) (+ i 1) (cons (cons i (car l)) done))))

; The operands of a primitive: (before gets pushed). before evaluates those
; that are not trivial into locals and pushes them; gets puts all on the Wasm
; stack; pushed is how many to pop afterwards.
(define (c:operands nodes) (c:operand-loop nodes (quote ()) (quote ()) 0))

(define (c:operand-loop nodes before gets pushed)
  (if (null? nodes)
      (list (c:reverse before) (c:reverse gets) pushed)
      (let ((node (car nodes)))
        (if (c:trivial? node)
            (let ((value (c:gen node #f)))
              (c:operand-loop (cdr nodes)
                              before
                              (c:revappend value gets)
                              pushed))
            (let ((value (c:gen node #f)) (t (c:temp)))
              (let ((kept (c:keep t)))
                (c:operand-loop (cdr nodes)
                                (c:revappend (append value (c:set t) kept)
                                             before)
                                (c:revappend (c:get t) gets)
                                (+ pushed 1))))))))

; the runtime function for a primitive that is one call
(define c:runtime-names
  (quote ((+ . num_add) (- . num_sub) (* . num_mul) (quotient . num_quotient)
          (remainder . num_remainder) (= . num_eq) (< . num_lt) (> . num_gt)
          (cons . cons) (car . car) (cdr . cdr)
          (make-bytevector . make_bytevector)
          (bytevector-length . bytevector_length)
          (bytevector-u8-ref . bytevector_ref)
          (bytevector-u8-set! . bytevector_set) (bitwise-and . bit_and)
          (bitwise-or . bit_or) (bitwise-xor . bit_xor)
          (arithmetic-shift . arithmetic_shift)
          (symbol->bytevector . symbol_bytes) (read . read_datum)
          (write-bytevector . write_bytes) (write . write_value)
          (write-error . write_error) (string-length . string_length)
          (string-byte-ref . string_ref)
          (string->bytevector . string_to_bytevector)
          (bytevector->string . bytevector_to_string)
          (write-string . write_string) (%type . make_type)
          (%make-record . make_record) (%record-ref . record_ref)
          (%record-set! . record_set) (%method-define . method_define)
          (%method-find . method_find)
          (bytevector->symbol . bytevector_to_symbol) (eval . eval))))

; those that give 0 or 1, made into #f or #t
(define c:predicate-names
  (quote ((eq? . eq) (null? . is_nil) (pair? . is_pair) (number? . is_fix)
          (symbol? . is_symbol) (bytevector? . is_bytevector)
          (string? . is_string) (eof-object? . is_eof) (%record-is . record_is)
          (%method-has . method_has))))

(define (c:conses n)
  (c:append-map (lambda (i) (c:call (quote cons))) (c:range 0 n)))

(define (c:apply-prim name gets argc)
  (c:cond ((eq? name (quote list)) (append gets (c:value 2) (c:conses argc)))
          ((eq? name (quote append))
           (append gets
                   (c:value 2)
                   (c:conses argc)
                   (c:call (quote list_append))))
          ((eq? name (quote string-append))
           (append gets
                   (c:value 2)
                   (c:conses argc)
                   (c:call (quote string_append))))
          ((eq? name (quote length))
           (append gets (c:call (quote list_length)) (c:call (quote fix))))
          ((eq? name (quote not))
           (append gets
                   (c:value 10)
                   (c:op (quote i64.eq))
                   (c:call (quote make_bool))))
          ((c:and (eq? name (quote make-bytevector)) (= argc 1))
           (append gets
                   (c:op1 (quote i64.fix) 0)
                   (c:call (quote make_bytevector))))
          ((c:assq name c:predicate-names)
           (append gets
                   (c:call (cdr (c:assq name c:predicate-names)))
                   (c:call (quote make_bool))))
          (else (append gets (c:call (cdr (c:assq name c:runtime-names)))))))

(define (c:gen-prim name args)
  (let ((before c:depth))
    (let ((operands (c:operands args)))
      (set! c:depth before)
      (append (car operands)
              (c:apply-prim name (car (cdr operands)) (length args))
              (c:pops (car (cdr (cdr operands))))))))

; Calls. The operator is evaluated first, then the arguments, as on the seed.

(define (c:gen-args args)
  (c:append-map (lambda (arg)
                  (let ((value (c:gen arg #f)))
                    (set! c:depth (+ c:depth 1))
                    (append value c:push)))
                args))

(define (c:invoke operator argc how)
  (append operator (c:const argc) operator (c:call (quote code_of)) (c:op how)))

(define (c:gen-call f args tail)
  (let ((before c:depth) (argc (length args)) (value (c:gen f #f)))
    (let ((t (if (c:trivial? f) #f (c:temp))))
      (let ((head (if t (append value (c:set t) (c:keep t)) (quote ())))
            (operator (if t (c:get t) value)))
        (let ((pushed (c:gen-args args)))
          (let ((code (if tail
                          (c:tail-call operator argc)
                          (append (c:invoke operator argc (quote call_indirect))
                                  (if t c:pop-one (quote ()))))))
            (set! c:depth before)
            (append head pushed code)))))))

; take the arguments off, drop the frame and put them back
(define (c:tail-call operator argc)
  (let ((first c:next))
    (set! c:next (+ first argc))
    (append (c:pop-into first argc)
            (c:pops (- c:depth argc))
            (c:push-from first argc)
            ; an empty loop: the one place wazero checks for a cancelled context
            (c:op1 (quote loop) (quote ()))
            (c:invoke operator argc (quote return_call_indirect)))))

; pop n words into the locals from first on, the last one first
(define (c:pop-into first n)
  (c:append-map (lambda (i)
                  (append (c:call (quote pop)) (c:set (- (+ first (- n 1)) i))))
                (c:range 0 n)))

(define (c:push-from first n)
  (c:append-map (lambda (w) (append (c:get w) c:push)) (c:range first n)))

; Procedures. Wasm locals 0 and 1 are self and argc.

(define (c:arity-check required rest)
  (append (c:get 1)
          (c:const required)
          (c:op (if rest (quote i32.lt_s) (quote i32.ne)))
          (list (list (quote if)
                      (quote ())
                      (append (c:get 1) (c:call (quote arity_error)))
                      (quote ())))))

; Cons the arguments beyond the required ones onto local list, counting argc,
; Wasm local 1, down to the required ones. self is not yet in the frame, so it
; is pushed around the allocation.
(define (c:gather required list-local captures)
  (let ((x (c:temp)))
    (append (c:value 2)
            (c:set list-local)
            (c:op1 (quote loop)
                   (append (c:get 1)
                           (c:const required)
                           (c:op (quote i32.ne))
                           (list (list (quote if)
                                       (quote ())
                                       (append (c:call (quote pop))
                                               (c:set x)
                                               (if (> captures 0)
                                                   (append (c:get 0) c:push)
                                                   (quote ()))
                                               (c:get x)
                                               (c:get list-local)
                                               (c:call (quote cons))
                                               (c:set list-local)
                                               (if (> captures 0)
                                                   c:pop-one
                                                   (quote ()))
                                               (c:get 1)
                                               (c:const 1)
                                               (c:op (quote i32.sub))
                                               (c:set 1)
                                               (c:op1 (quote br) 1))
                                       (quote ()))))))))

; the parameters, rl locals i up to total
(define (c:pop-params n)
  (c:append-map (lambda (i) (append (c:call (quote pop)) (c:set (+ 1 (- n i)))))
                (c:range 0 n)))

(define (c:keep-params i total)
  (c:append-map (lambda (j) (c:keep (+ 2 j))) (c:range i (- total i))))

(define (c:box-params i total)
  (c:append-map (lambda (j) (if (c:memq j c:boxed) (c:box (+ 2 j)) (quote ())))
                (c:range i (- total i))))

(define (c:gen-proc proc)
  (let ((required (car proc))
        (rest (car (cdr proc)))
        (nlocals (car (cdr (cdr proc))))
        (boxed (car (cdr (cdr (cdr proc)))))
        (captures (car (cdr (cdr (cdr (cdr proc))))))
        (body (car (cdr (cdr (cdr (cdr (cdr proc))))))))
    (set! c:base 2)
    (set! c:next (+ 2 nlocals))
    (set! c:depth 0)
    (set! c:boxed boxed)
    (let ((total (if rest (+ required 1) required)))
      (let ((check (c:arity-check required rest))
            (gather (if rest
                        (c:gather required (+ 2 required) captures)
                        (quote ())))
            (take (c:pop-params required))
            (self (if (> captures 0)
                      (begin (set! c:depth 1)
                        (append (c:get 0) c:push))
                      (quote ()))))
        (let ((kept (c:keep-params 0 total)))
          (let ((boxes (c:box-params 0 total)))
            (let ((code (c:gen body #t)))
              (cons (- c:next 2)
                    (append check
                            gather
                            take
                            self
                            kept
                            boxes
                            (c:call (quote gc_poll))
                            code)))))))))

(define (c:gen-procs procs) (c:map c:gen-proc procs))

; _start

(define (c:gen-cells cells i)
  (c:append-map (lambda (i-cell)
                  (append (c:intern (cdr i-cell))
                          (c:call (quote global_cell))
                          (c:op1 (quote global.set) (+ i (car i-cell)))))
                (c:numbered cells)))

; a quoted value, built with its car kept while the cdr is made
(define (c:gen-datum datum) (c:datum-loop datum (quote ()) (quote ())))

; front, backwards, is the code that makes the cars, and back the code that
; then makes the pairs, the innermost first
(define (c:datum-loop datum front back)
  (c:cond ((not (pair? datum))
           (let ((last (c:atom datum)))
             (append (c:reverse (c:revappend last front)) back)))
          ((pair? (car datum))
           (let ((head (c:gen-datum (car datum))) (t (c:temp)))
             (let ((code (append head (c:set t) (c:get t) c:push (c:get t))))
               (c:datum-loop (cdr datum)
                             (c:revappend code front)
                             (append (c:call (quote cons)) c:pop-one back)))))
          (else (let ((head (c:atom (car datum))))
                  (c:datum-loop (cdr datum)
                                (c:revappend head front)
                                (append (c:call (quote cons)) back))))))

; a quoted list stays on the explicit stack for good (DR-0017)
(define (c:gen-constants constants i)
  (c:append-map (lambda (i-datum)
                  (let ((n (+ i (car i-datum))) (datum (cdr i-datum)))
                    (let ((value (c:gen-datum datum)))
                      (append value
                              (c:op1 (quote global.set) n)
                              (if (c:or (pair? datum) (string? datum))
                                  (append (c:op1 (quote global.get) n) c:push)
                                  (quote ()))))))
                (c:numbered constants)))

(define (c:gen-forms forms)
  (c:append-map (lambda (form)
                  (let ((code (c:gen form #f)))
                    (append code (c:op (quote drop)))))
                forms))

(define (c:gen-start top constants)
  (set! c:base 0)
  (set! c:next (car top))
  (set! c:depth 0)
  (set! c:boxed (car (cdr top)))
  (let ((cells (c:gen-cells c:cells 1)))
    (let ((built (c:gen-constants constants (c:constant-global 0))))
      (let ((code (c:gen-forms (cdr (cdr top)))))
        (cons c:next (append (c:call (quote rt_init)) cells built code))))))

; the input buffer holds the names (DR-0017), and the table has 8192 slots of
; which the seed uses 3 (DR-0012)
(define (c:check-limits procs)
  (if (> (c:names-size c:names) 16384)
      (c:fail (quote names) (quote too-many-symbol-names))
      #f)
  (if (> (length procs) 8189)
      (c:fail (quote procedures) (quote too-many-procedures))
      #f))

(define (c:generate program)
  (let ((cells (c:arg1 program))
        (constants (c:arg2 program))
        (procs (c:arg3 program))
        (top (car (cdr (cdr (cdr (cdr program)))))))
    (set! c:code-global 0)
    (set! c:cells cells)
    (set! c:names (quote ()))
    (c:add-names cells)
    (c:add-names constants)
    (c:check-limits procs)
    (let ((funcs (c:gen-procs procs)))
      (let ((start (c:gen-start top constants)))
        (list (quote module)
              (+ (length cells) (length constants))
              c:names
              funcs
              start)))))

; A module. (c:generate-module analyzed) takes what c:analyze-module gives and
; returns
;   (loadable nglobals names key exports funcs init main)
; Global 1 holds the first of the table slots the module reserves, an i32; the
; cells and constants follow. exports are the globals of the cells to publish,
; and init is (nlocals instruction ...), as funcs are. main is #f, or for a
; module that defines main (DR-0042) a function of the same shape that calls it
; and drops the value. A module starts no runtime: the host has, once for the
; session.

(define (c:generate-module module)
  (let ((name (car (cdr module)))
        (key (car (cdr (car (cdr (cdr module))))))
        (exports (c:map (lambda (e) (car e))
                        (cdr (car (cdr (cdr (cdr (cdr module))))))))
        (own (cdr (car (cdr (cdr (cdr (cdr (cdr module))))))))
        (program (car (cdr (cdr (cdr (cdr (cdr (cdr module)))))))))
    (let ((cells (c:arg1 program))
          (constants (c:arg2 program))
          (procs (c:arg3 program))
          (top (car (cdr (cdr (cdr (cdr program)))))))
      (set! c:code-global 1)
      (set! c:cells cells)
      (set! c:names (quote ()))
      (let ((entries (c:map (lambda (cell)
                              (if (c:memq cell exports) (list name cell) cell))
                            cells)))
        (c:add-each entries)
        (c:add-names constants)
        (c:check-limits procs)
        (let ((funcs (c:gen-procs procs)))
          (let ((init (c:gen-init top
                                  constants
                                  entries
                                  own
                                  exports
                                  (length procs))))
            (list (quote loadable)
                  (+ 1 (+ (length cells) (length constants)))
                  c:names
                  key
                  (c:map c:cell exports)
                  funcs
                  init
                  (c:gen-main own))))))))

; _main calls the procedure main, which takes no arguments
(define (c:gen-main own)
  (if (c:memq (quote main) own)
      (begin (set! c:base 0)
        (set! c:next 0)
        (set! c:depth 0)
        (set! c:boxed (quote ()))
        (let ((code (c:gen (list (quote call)
                                 (list (quote global) (quote main)))
                           #f)))
          (cons c:next (append code (c:op (quote drop))))))
      #f))

(define (c:add-each names)
  (if (null? names)
      #t
      (begin (c:add-name (car names))
        (c:add-each (cdr names)))))

; take n table slots and put the procedures there
(define (c:gen-slots n)
  (if (= n 0)
      (quote ())
      (append (c:const n)
              (c:call (quote slots_reserve))
              (c:op1 (quote global.set) 1)
              (c:op1 (quote global.get) 1)
              (c:const 0)
              (c:const n)
              (c:op (quote table.init)))))

; A cell of the module's own is new, holds unbound (DR-0014) and stays on the
; stack as its root. Any other is the global environment's.
(define (c:gen-module-cell entry name i own)
  (if (c:memq name own)
      (append (c:intern entry)
              (c:value 42)
              (c:call (quote cons))
              (c:op1 (quote global.set) i)
              (c:op1 (quote global.get) i)
              c:push)
      (append (c:intern entry)
              (c:call (quote global_cell))
              (c:op1 (quote global.set) i))))

(define (c:gen-module-cells entries names i own done)
  (if (null? names)
      (c:reverse done)
      (let ((code (c:gen-module-cell (car entries) (car names) i own)))
        (c:gen-module-cells (cdr entries)
                            (cdr names)
                            (+ i 1)
                            own
                            (c:revappend code done)))))

; the exports are published last, so a load that fails publishes nothing
(define (c:gen-binds exports)
  (c:append-map (lambda (name)
                  (append (c:op1 (quote global.get) (c:cell name))
                          (c:call (quote global_bind))))
                exports))

; A loadable module's cells and constants live in Wasm globals only; the
; collector cannot read them, so init gives it one list of them (DR-0057).
(define (c:gen-roots lo hi)
  (let ((acc (c:temp)))
    (append (c:value 2)
            (c:set acc)
            (c:append-map (lambda (g)
                            (append (c:op1 (quote global.get) g)
                                    (c:get acc)
                                    (c:call (quote cons))
                                    (c:set acc)))
                          (c:range lo (- (+ hi 1) lo)))
            (c:get acc)
            (c:call (quote root_add)))))

(define (c:gen-init top constants entries own exports nprocs)
  (set! c:base 0)
  (set! c:next (car top))
  (set! c:depth 0)
  (set! c:boxed (car (cdr top)))
  (let ((slots (c:gen-slots nprocs))
        (cells (c:gen-module-cells entries c:cells 2 own (quote ()))))
    (let ((built (c:gen-constants constants (c:constant-global 0))))
      (let ((code (c:gen-forms (cdr (cdr top)))))
        (let ((roots (c:gen-roots 2
                                  (+ 1
                                     (+ (length c:cells) (length constants))))))
          (cons c:next
                (append slots
                        cells
                        built
                        code
                        (c:gen-binds exports)
                        roots)))))))
