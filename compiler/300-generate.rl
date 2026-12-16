; Pass 3, generate (DR-0023). (c:generate program) takes what pass 2 gives:
;   (module nglobals names funcs start)
; names are the symbols whose bytes go in the data segment at 0x100, and each
; of funcs, and start, is (nlocals instruction ...). Instructions are named as
; in WAT; (if type then else) and (loop body) hold lists. (i32.fix n) is the
; constant for the fixnum n, which rl cannot compute for every n.
;
; The rules (DR-0016, "Compiled modules" in the contract): a value that could
; be lost is pushed on the explicit stack; the arguments of a call are pushed
; as they are evaluated; a procedure pops what it pushed before it returns or
; makes a tail call. c:depth counts those words, and c:gen leaves it as it
; found it, whatever the code it gives does.

(define c:depth 0)
(define c:next 0)               ; the next free Wasm local
(define c:base 0)               ; the Wasm local that holds rl local 0
(define c:names (quote ()))
(define c:cells (quote ()))     ; the globals, in order

; Instructions

(define (c:op name) (list (list name)))
(define (c:op1 name x) (list (list name x)))
(define (c:const n) (c:op1 (quote i32.const) n))
(define (c:get n) (c:op1 (quote local.get) n))
(define (c:set n) (c:op1 (quote local.set) n))
(define (c:call name) (c:op1 (quote call) name))

(define c:push (quote ((call push))))
(define c:pop-one (quote ((call pop) (drop))))

(define (c:pops n)
  (if (= n 0)
      (quote ())
      (append c:pop-one (c:pops (- n 1)))))

; in tail position the frame goes, and the value is left to be returned
(define (c:finish code tail)
  (if tail (append code (c:pops c:depth)) code))

(define (c:temp)
  (let ((n c:next))
    (set! c:next (+ n 1))
    n))

; Symbol names

(define (c:name-length s) (bytevector-length (symbol->bytevector s)))

(define (c:add-name s)
  (if (c:memq s c:names)
      #f
      (set! c:names (append c:names (list s)))))

(define (c:add-names datum)
  (c:cond ((symbol? datum) (c:add-name datum))
          ((pair? datum)
           (c:add-names (car datum))
           (c:add-names (cdr datum)))
          (else #f)))

(define (c:name-offset s names at)
  (if (eq? s (car names))
      at
      (c:name-offset s (cdr names) (+ at (c:name-length (car names))))))

(define (c:names-size names)
  (if (null? names)
      0
      (+ (c:name-length (car names)) (c:names-size (cdr names)))))

(define (c:intern s)
  (append (c:const (c:name-offset s c:names 256))
          (c:const (c:name-length s))
          (c:call (quote intern))))

; Values

(define (c:atom v)
  (c:cond ((number? v) (c:op1 (quote i32.fix) v))
          ((symbol? v) (c:intern v))
          ((null? v) (c:const 2))
          ((eq? v #t) (c:const 18))
          (else (c:const 10))))

; reading these gives the same value later, and nothing can lose it
(define (c:trivial? node)
  (c:memq (car node) (quote (imm unspecified constant local free))))

(define (c:cell name) (c:index name c:cells 1))

(define (c:constant-global k) (+ 1 (+ (length c:cells) k)))

(define (c:arg1 node) (car (cdr node)))
(define (c:arg2 node) (car (cdr (cdr node))))
(define (c:arg3 node) (car (cdr (cdr (cdr node)))))

(define (c:gen node tail)
  (let ((kind (car node)))
    (c:cond
      ((eq? kind (quote if)) (c:gen-if node tail))
      ((eq? kind (quote seq)) (c:gen-seq (cdr node) tail))
      ((eq? kind (quote let)) (c:gen-let (c:arg1 node) (c:arg2 node) tail))
      ((eq? kind (quote call)) (c:gen-call (c:arg1 node) (cdr (cdr node)) tail))
      ((eq? kind (quote prim))
       (c:finish (c:gen-prim (c:arg1 node) (cdr (cdr node))) tail))
      (else (c:finish (c:gen-simple node kind) tail)))))

(define (c:gen-simple node kind)
  (c:cond
    ((eq? kind (quote imm)) (c:atom (c:arg1 node)))
    ((eq? kind (quote unspecified)) (c:const 34))
    ((eq? kind (quote constant))
     (c:op1 (quote global.get) (c:constant-global (c:arg1 node))))
    ((eq? kind (quote local)) (c:get (+ c:base (c:arg1 node))))
    ((eq? kind (quote free))
     (append (c:get 0) (c:const (c:arg1 node)) (c:call (quote compiled_ref))))
    ((eq? kind (quote global))
     (append (c:op1 (quote global.get) (c:cell (c:arg1 node)))
             (c:call (quote global_ref))))
    ((eq? kind (quote unbox))
     (append (c:gen (c:arg1 node) #f) (c:call (quote cdr))))
    ((eq? kind (quote set-box))
     (let ((box (c:gen (c:arg1 node) #f)))
       (let ((value (c:gen (c:arg2 node) #f)))
         (append box value (c:call (quote set_cdr)) (c:op (quote drop))
                 (c:const 34)))))
    ((eq? kind (quote set-global))
     (append (c:op1 (quote global.get) (c:cell (c:arg1 node)))
             (c:gen (c:arg2 node) #f)
             (c:call (quote global_set))))
    ((eq? kind (quote define))
     (append (c:op1 (quote global.get) (c:cell (c:arg1 node)))
             (c:gen (c:arg2 node) #f)
             (c:call (quote set_cdr)) (c:op (quote drop)) (c:const 34)))
    (else (c:gen-closure (c:arg1 node) (cdr (cdr node))))))

(define (c:gen-if node tail)
  (let ((test (c:gen (c:arg1 node) #f)))
    (let ((then (c:gen (c:arg2 node) tail)))
      (let ((else-code (c:gen (c:arg3 node) tail)))
        (append test (c:const 10) (c:op (quote i32.ne))
                (list (list (quote if) (quote (result i32)) then else-code)))))))

(define (c:gen-seq nodes tail)
  (if (null? (cdr nodes))
      (c:gen (car nodes) tail)
      (let ((first (c:gen (car nodes) #f)))
        (append first (c:op (quote drop)) (c:gen-seq (cdr nodes) tail)))))

; keep the value in Wasm local w
(define (c:keep w)
  (set! c:depth (+ c:depth 1))
  (append (c:get w) c:push))

; put what local w holds in a box (DR-0016), and keep the box
(define (c:box w)
  (append (c:const 2) (c:get w) (c:call (quote cons)) (c:set w) (c:keep w)))

(define (c:gen-bindings pairs)
  (if (null? pairs)
      (quote ())
      (let ((n (car (car pairs))))
        (let ((w (+ c:base n))
              (value (c:gen (car (cdr (car pairs))) #f)))
          (let ((code (append value (c:set w)
                              (if (c:memq n c:boxed)
                                  (append (c:const 2) (c:get w)
                                          (c:call (quote cons)) (c:set w))
                                  (quote ())))))
            (let ((kept (c:keep w)))
              (append code kept (c:gen-bindings (cdr pairs)))))))))

(define (c:gen-let pairs body tail)
  (let ((before c:depth))
    (let ((bindings (c:gen-bindings pairs)))
      (let ((code (c:gen body tail)))
        (let ((after (if tail (quote ()) (c:pops (- c:depth before)))))
          (set! c:depth before)
          (append bindings code after))))))

; a new procedure, with its captured values put in
(define (c:gen-closure number refs)
  (let ((make (append (c:op1 (quote global.get) 0)
                      (c:const number)
                      (c:op (quote i32.add))
                      (c:const (length refs))
                      (c:call (quote make_compiled)))))
    (if (null? refs)
        make
        (let ((f (c:temp)))
          (append make (c:set f) (c:gen-captures f refs 0) (c:get f))))))

(define (c:gen-captures f refs i)
  (if (null? refs)
      (quote ())
      (let ((ref (c:gen (car refs) #f)))
        (append (c:get f) (c:const i) ref (c:call (quote compiled_set))
                (c:gen-captures f (cdr refs) (+ i 1))))))

; The operands of a primitive: (before gets pushed). before evaluates those
; that are not trivial into locals and pushes them; gets puts all on the Wasm
; stack; pushed is how many to pop afterwards.
(define (c:operands nodes)
  (if (null? nodes)
      (list (quote ()) (quote ()) 0)
      (let ((node (car nodes)))
        (if (c:trivial? node)
            (let ((value (c:gen node #f)))
              (let ((rest (c:operands (cdr nodes))))
                (list (car rest)
                      (append value (car (cdr rest)))
                      (car (cdr (cdr rest))))))
            (let ((value (c:gen node #f))
                  (t (c:temp)))
              (let ((kept (c:keep t)))
                (let ((rest (c:operands (cdr nodes))))
                  (list (append value (c:set t) kept (car rest))
                        (append (c:get t) (car (cdr rest)))
                        (+ 1 (car (cdr (cdr rest))))))))))))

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
          (eval . eval))))

; those that give 0 or 1, made into #f or #t
(define c:predicate-names
  (quote ((eq? . eq) (null? . is_nil) (pair? . is_pair) (number? . is_fix)
          (symbol? . is_symbol) (bytevector? . is_bytevector)
          (eof-object? . is_eof))))

(define (c:conses n)
  (if (= n 0)
      (quote ())
      (append (c:call (quote cons)) (c:conses (- n 1)))))

(define (c:apply-prim name gets argc)
  (c:cond
    ((eq? name (quote list)) (append gets (c:const 2) (c:conses argc)))
    ((eq? name (quote append))
     (append gets (c:const 2) (c:conses argc) (c:call (quote list_append))))
    ((eq? name (quote length))
     (append gets (c:call (quote list_length)) (c:call (quote fix))))
    ((eq? name (quote not))
     (append gets (c:const 10) (c:op (quote i32.eq))
             (c:call (quote make_bool))))
    ((c:and (eq? name (quote make-bytevector)) (= argc 1))
     (append gets (c:op1 (quote i32.fix) 0) (c:call (quote make_bytevector))))
    ((c:assq name c:predicate-names)
     (append gets (c:call (cdr (c:assq name c:predicate-names)))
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
  (if (null? args)
      (quote ())
      (let ((value (c:gen (car args) #f)))
        (set! c:depth (+ c:depth 1))
        (append value c:push (c:gen-args (cdr args))))))

(define (c:invoke operator argc how)
  (append operator (c:const argc) operator (c:call (quote code_of))
          (c:op how)))

(define (c:gen-call f args tail)
  (let ((before c:depth)
        (argc (length args))
        (value (c:gen f #f)))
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
            (c:invoke operator argc (quote return_call_indirect)))))

; pop n words into the locals from first on, the last one first
(define (c:pop-into first n)
  (if (= n 0)
      (quote ())
      (append (c:call (quote pop)) (c:set (+ first (- n 1)))
              (c:pop-into first (- n 1)))))

(define (c:push-from first n)
  (if (= n 0)
      (quote ())
      (append (c:get first) c:push (c:push-from (+ first 1) (- n 1)))))

; Procedures. Wasm locals 0 and 1 are self and argc.

(define (c:arity-check required rest)
  (append (c:get 1) (c:const required)
          (c:op (if rest (quote i32.lt_s) (quote i32.ne)))
          (list (list (quote if) (quote ())
                      (append (c:get 1) (c:call (quote arity_error)))
                      (quote ())))))

; Cons the arguments beyond the required ones onto local list. self is not yet
; in the frame, so it is pushed around the allocation.
(define (c:gather required list-local captures)
  (let ((count (c:temp))
        (x (c:temp)))
    (append
      (c:get 1) (c:set count) (c:const 2) (c:set list-local)
      (c:op1
        (quote loop)
        (append
          (c:get count) (c:const required) (c:op (quote i32.ne))
          (list
            (list (quote if) (quote ())
                  (append
                    (c:call (quote pop)) (c:set x)
                    (if (> captures 0) (append (c:get 0) c:push) (quote ()))
                    (c:get x) (c:get list-local) (c:call (quote cons))
                    (c:set list-local)
                    (if (> captures 0) c:pop-one (quote ()))
                    (c:get count) (c:const 1) (c:op (quote i32.sub))
                    (c:set count)
                    (c:op1 (quote br) 1))
                  (quote ()))))))))

; the parameters, rl locals i up to total
(define (c:pop-params n)
  (if (= n 0)
      (quote ())
      (append (c:call (quote pop)) (c:set (+ 1 n)) (c:pop-params (- n 1)))))

(define (c:keep-params i total)
  (if (= i total)
      (quote ())
      (let ((kept (c:keep (+ 2 i))))
        (append kept (c:keep-params (+ i 1) total)))))

(define (c:box-params i total)
  (c:cond ((= i total) (quote ()))
          ((c:memq i c:boxed)
           (let ((boxed (c:box (+ 2 i))))
             (append boxed (c:box-params (+ i 1) total))))
          (else (c:box-params (+ i 1) total))))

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
                      (begin (set! c:depth 1) (append (c:get 0) c:push))
                      (quote ()))))
        (let ((kept (c:keep-params 0 total)))
          (let ((boxes (c:box-params 0 total)))
            (let ((code (c:gen body #t)))
              (cons (- c:next 2)
                    (append check gather take self kept boxes code)))))))))

(define (c:gen-procs procs)
  (if (null? procs)
      (quote ())
      (let ((first (c:gen-proc (car procs))))
        (cons first (c:gen-procs (cdr procs))))))

; _start

(define (c:gen-cells cells i)
  (if (null? cells)
      (quote ())
      (append (c:intern (car cells))
              (c:call (quote global_cell))
              (c:op1 (quote global.set) i)
              (c:gen-cells (cdr cells) (+ i 1)))))

; a quoted value, built with its car kept while the cdr is made
(define (c:gen-datum datum)
  (c:cond
    ((not (pair? datum)) (c:atom datum))
    ((pair? (car datum))
     (let ((head (c:gen-datum (car datum)))
           (t (c:temp)))
       (let ((tail (c:gen-datum (cdr datum))))
         (append head (c:set t) (c:get t) c:push
                 (c:get t) tail (c:call (quote cons))
                 c:pop-one))))
    (else
     (let ((head (c:atom (car datum))))
       (append head (c:gen-datum (cdr datum)) (c:call (quote cons)))))))

; a quoted list stays on the explicit stack for good (DR-0017)
(define (c:gen-constants constants i)
  (if (null? constants)
      (quote ())
      (let ((datum (car constants)))
        (let ((value (c:gen-datum datum)))
          (append value
                  (c:op1 (quote global.set) i)
                  (if (pair? datum)
                      (append (c:op1 (quote global.get) i) c:push)
                      (quote ()))
                  (c:gen-constants (cdr constants) (+ i 1)))))))

(define (c:gen-forms forms)
  (if (null? forms)
      (quote ())
      (let ((first (c:gen (car forms) #f)))
        (append first (c:op (quote drop)) (c:gen-forms (cdr forms))))))

(define (c:gen-start top constants)
  (set! c:base 0)
  (set! c:next (car top))
  (set! c:depth 0)
  (set! c:boxed (car (cdr top)))
  (let ((cells (c:gen-cells c:cells 1)))
    (let ((built (c:gen-constants constants (c:constant-global 0))))
      (let ((code (c:gen-forms (cdr (cdr top)))))
        (cons c:next
              (append (c:call (quote rt_init)) cells built code))))))

(define (c:generate program)
  (let ((cells (c:arg1 program))
        (constants (c:arg2 program))
        (procs (c:arg3 program))
        (top (car (cdr (cdr (cdr (cdr program)))))))
    (set! c:cells cells)
    (set! c:names (quote ()))
    (c:add-names cells)
    (c:add-names constants)
    ; the input buffer holds the names (DR-0017), and the table has 8192 slots
    ; of which the seed uses 3 (DR-0012)
    (if (> (c:names-size c:names) 16384)
        (c:fail (quote names) (quote too-many-symbol-names))
        #f)
    (if (> (length procs) 8189)
        (c:fail (quote procedures) (quote too-many-procedures))
        #f)
    (let ((funcs (c:gen-procs procs)))
      (let ((start (c:gen-start top constants)))
        (list (quote module)
              (+ (length cells) (length constants))
              c:names
              funcs
              start)))))
