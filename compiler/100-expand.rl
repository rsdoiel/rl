; Pass 1, expand. (c:expand-program forms) gives the list of top-level
; forms with every macro use expanded, (define (f ...) ...) rewritten to
; (define f (lambda ...)) and top-level begin spliced. define-macro forms stay
; where they were, for the module to install when it runs. A define or
; define-macro below top level (other than directly in a top-level begin), and
; a macro used above its definition, defined twice, or also defined or set!,
; are rejected here.

(define c:macros c:builtin-macros) ; (name . expander), the built-in ones first
(define c:seen (quote ())) ; globals used, defined or set! so far
(define c:assigned (quote ())) ; globals the source defines or sets
(define c:records (quote ())) ; (name (field ...)) of the module's records, newest first
(define c:methods (quote ())) ; (generic type argc) of its methods, newest first
(define c:method-inits (quote ())) ; the expressions that install them, newest first
(define c:interfaces (quote ())) ; (name (method argc) ...) of its interfaces, newest first

(define c:primitive-names
  (quote (+ - * quotient remainder = < > cons eq? car cdr null? pair? number?
          symbol? not make-bytevector bytevector-length bytevector-u8-ref
          bytevector-u8-set! bitwise-and bitwise-or bitwise-xor arithmetic-shift
          list length append apply bytevector? symbol->bytevector read
          eof-object? write-bytevector write eval write-error
          bytevector->symbol)))

(define (c:note name)
  (if (c:memq name c:seen) #f (set! c:seen (cons name c:seen))))

(define (c:assign name)
  (c:note name)
  (set! c:assigned (cons name c:assigned)))

; the macro that name means where the names in scope are local, or #f
(define (c:macro name scope)
  (c:cond ((not (symbol? name)) #f)
          ((c:memq name scope) #f)
          (else (c:assq name c:macros))))

; form is a proper list of at least min parts and, unless max is 0, at most max
(define (c:check form min max)
  (c:cond ((not (c:proper? form)) (c:fail form (quote bad-form)))
          ((< (length form) min) (c:fail form (quote bad-form)))
          ((c:and (> max 0) (> (length form) max))
           (c:fail form (quote bad-form)))
          (else #t)))

; a name starting with % is reserved for what the compiler writes; one that
; also holds a space can only come from the compiler (c:generated?)
(define (c:check-name name form)
  (c:cond ((not (symbol? name)) (c:fail form (quote bad-form)))
          ((c:and (c:reserved? name) (not (c:generated? name)))
           (c:fail form (quote reserved-name)))
          (else name)))

; a global the program may not define or set!: a built-in's name
(define (c:check-builtin name form)
  (let ((reason (c:builtin-reason name)))
    (if reason (c:fail form reason) name)))

(define (c:reserved? name)
  (let ((bytes (symbol->bytevector name)))
    (c:and (> (bytevector-length bytes) 0) (= (bytevector-u8-ref bytes 0) 37))))

; the names a parameter list binds, added to scope
(define (c:param-scope params scope form)
  (c:param-loop params (quote ()) scope form))

(define (c:param-loop params names scope form)
  (c:cond ((null? params) (c:revappend names scope))
          ((pair? params)
           (let ((name (c:check-name (car params) form)))
             (c:param-loop (cdr params) (cons name names) scope form)))
          (else (let ((name (c:check-name params form)))
                  (c:revappend (cons name names) scope)))))

(define (c:expand-list forms scope)
  (c:map (lambda (form) (c:expand form scope)) forms))

; one expression, below top level or not itself a definition
(define (c:expand form scope)
  (c:cond ((symbol? form) (if (c:memq form scope) #f (c:note form)) form)
          ((not (pair? form)) form)
          (else (c:expand-pair form (car form) scope))))

(define (c:expand-pair form head scope)
  (c:cond ((eq? head (quote quote)) (c:check form 2 2) form)
          ((eq? head (quote if))
           (c:check form 3 4)
           (cons head (c:expand-list (cdr form) scope)))
          ((eq? head (quote begin))
           (c:check form 1 0)
           (cons head (c:expand-list (cdr form) scope)))
          ((eq? head (quote lambda))
           (c:expand-lambda form (car (cdr form)) (cdr (cdr form)) scope))
          ((eq? head (quote let)) (c:expand-let form scope))
          ((eq? head (quote set!)) (c:expand-set form scope))
          ((c:or (eq? head (quote define)) (eq? head (quote define-macro)))
           (c:fail form (quote define-below-top-level)))
          ((eq? head (quote record))
           (c:fail form (quote record-below-top-level)))
          ((eq? head (quote interface))
           (c:fail form (quote interface-below-top-level)))
          ((eq? head (quote method))
           (c:fail form (quote method-below-top-level)))
          (else (c:expand-use form (c:macro head scope) scope))))

; a macro use or a call
(define (c:expand-use form macro scope)
  (c:check form 1 0)
  (if macro
      (c:expand (apply (cdr macro) (cdr form)) scope)
      (c:expand-list form scope)))

(define (c:expand-lambda form params body scope)
  (c:check form 3 0)
  (let ((inner (c:param-scope params scope form)))
    (cons (quote lambda) (cons params (c:expand-list body inner)))))

(define (c:expand-set form scope)
  (c:check form 3 3)
  (let ((name (c:check-name (car (cdr form)) form)))
    (c:cond ((c:memq name scope) #f)
            ((c:builtin-reason name) (c:check-builtin name form))
            ((c:assq name c:macros) (c:fail form (quote macro-name-reused)))
            (else (c:assign name)))
    (list (quote set!) name (c:expand (car (cdr (cdr form))) scope))))

(define (c:expand-let form scope)
  (c:check form 3 0)
  (c:check (car (cdr form)) 0 0)
  (let ((bindings (c:expand-bindings (car (cdr form)) scope form)))
    (cons (quote let)
          (cons bindings
                (c:expand-list (cdr (cdr form))
                               (c:binding-scope bindings scope))))))

(define (c:expand-bindings bindings scope form)
  (c:map (lambda (b)
           (c:check b 2 2)
           (list (c:check-name (car b) form) (c:expand (car (cdr b)) scope)))
         bindings))

(define (c:binding-scope bindings scope)
  (c:revappend (c:reverse (c:map (lambda (b) (car b)) bindings)) scope))

; The top level. Each of these gives a list of forms, since a begin splices.

(define (c:top form)
  (c:cond ((not (pair? form)) (list (c:expand form (quote ()))))
          ((eq? (car form) (quote define-macro)) (c:top-macro form))
          ((eq? (car form) (quote define)) (c:top-define form))
          ((eq? (car form) (quote record))
           (c:fail form (quote record-outside-module)))
          ((eq? (car form) (quote interface))
           (c:fail form (quote interface-outside-module)))
          ((eq? (car form) (quote method))
           (c:fail form (quote method-outside-module)))
          ((eq? (car form) (quote begin))
           (c:check form 1 0)
           (c:expand-program (cdr form)))
          (else (c:top-use form (c:macro (car form) (quote ()))))))

; a macro use at top level may expand to a definition
(define (c:top-use form macro)
  (if macro
      (begin (c:check form 1 0)
        (c:top (apply (cdr macro) (cdr form))))
      (list (c:expand form (quote ())))))

(define (c:top-define form)
  (c:check form 3 0)
  (let ((target (car (cdr form))))
    (if (pair? target)
        (c:define form
                  (car target)
                  (cons (quote lambda) (cons (cdr target) (cdr (cdr form)))))
        (begin (c:check form 3 3)
          (c:define form target (car (cdr (cdr form))))))))

(define (c:define form name value)
  (c:check-name name form)
  (c:check-builtin name form)
  (if (c:assq name c:macros)
      (c:fail form (quote macro-name-reused))
      (c:assign name))
  (list (list (quote define) name (c:expand value (quote ())))))

; The form is evaluated, so that eval finds the macro, and a procedure with the
; same parameters and body is kept as the expander.
(define (c:top-macro form)
  (c:check form 3 0)
  (let ((target (car (cdr form))))
    (if (pair? target) #f (c:fail form (quote bad-form)))
    (let ((name (c:check-builtin (c:check-name (car target) form) form)))
      (c:cond ((c:assq name c:macros) (c:fail form (quote macro-defined-twice)))
              ((c:memq name c:seen)
               (c:fail form (quote macro-used-above-its-definition)))
              ((c:memq name c:primitive-names)
               (c:fail form (quote macro-named-like-a-primitive)))
              (else #t))
      (c:param-scope (cdr target) (quote ()) form)
      (eval form)
      (set! c:macros
            (cons (cons name
                        (eval (cons (quote lambda)
                                    (cons (cdr target) (cdr (cdr form))))))
                  c:macros))
      (list form))))

(define (c:expand-program forms) (c:append-map c:top forms))

; A whole program: its forms expanded, after the definitions of the built-in
; procedures it refers to. (c:expand-program alone is for the compiler's own
; source, which refers to none.)
(define (c:expand-whole-program forms)
  (let ((expanded (c:expand-program forms)))
    (append (c:builtin-definitions) expanded)))

; A module. (c:expand-module forms) takes the source, whose one form
; is (module name (import ...) (export ...) form...), and gives
;   (module name imports exports definitions init)
; where each definition is a (define name e) and init holds the expressions of
; the closing begin. Macros are expanded and not kept.

(define (c:expand-module forms)
  (if (null? (cdr forms)) #f (c:fail (car (cdr forms)) (quote after-module)))
  (c:module (car forms)))

(define (c:module form)
  (set! c:records (quote ()))
  (set! c:methods (quote ()))
  (set! c:method-inits (quote ()))
  (set! c:interfaces (quote ()))
  (c:check form 2 0)
  (let ((name (c:check-name (car (cdr form)) form)))
    (c:module-imports name (cdr (cdr form)))))

; does forms start with a clause headed by word?
(define (c:clause? forms word)
  (c:cond ((null? forms) #f)
          ((not (pair? (car forms))) #f)
          (else (eq? (car (car forms)) word))))

(define (c:clause-names clause)
  (c:check clause 1 0)
  (c:check-names (cdr clause) (quote ()) clause)
  (cdr clause))

(define (c:check-names names seen clause)
  (if (null? names)
      #t
      (let ((name (c:check-name (car names) clause)))
        (if (c:memq name seen) (c:fail (cdr clause) (quote named-twice)) #f)
        (c:check-names (cdr names) (cons name seen) clause))))

(define (c:module-imports name forms)
  (if (c:clause? forms (quote import))
      (c:module-exports name (c:clause-names (car forms)) (cdr forms))
      (c:module-exports name (quote ()) forms)))

(define (c:module-exports name imports forms)
  (if (c:clause? forms (quote export))
      (c:module-body name
                     imports
                     (c:clause-names (car forms))
                     (cdr forms)
                     (quote ())
                     (quote ()))
      (c:module-body name imports (quote ()) forms (quote ()) (quote ()))))

; done holds the definitions so far, newest first, and names what they define
(define (c:module-body name imports exports forms done names)
  (c:cond ((null? forms)
           (c:module-result name imports exports done names (quote ())))
          ((c:clause? forms (quote begin))
           (c:check (car forms) 1 0)
           (if (null? (cdr forms))
               #f
               (c:fail (car forms) (quote begin-not-last)))
           (c:module-result name
                            imports
                            exports
                            done
                            names
                            (c:expand-list (cdr (car forms)) (quote ()))))
          (else (c:module-add name
                              imports
                              exports
                              (cdr forms)
                              done
                              names
                              (c:definitions (car forms))))))

(define (c:module-add name imports exports forms done names new)
  (if (null? new)
      (c:module-body name imports exports forms done names)
      (let ((defined (car (cdr (car new)))))
        (if (c:memq defined names) (c:fail defined (quote defined-twice)) #f)
        (c:module-add name
                      imports
                      exports
                      forms
                      (cons (car new) done)
                      (cons defined names)
                      (cdr new)))))

(define (c:module-result name imports exports done names init)
  (c:check-exports exports names)
  (c:check-receivers c:methods c:records)
  (list (quote module)
        name
        imports
        exports
        (append (c:builtin-definitions) (c:reverse done))
        (append (c:reverse c:method-inits) init)
        (list (c:reverse c:records)
              (c:reverse c:methods)
              (c:reverse c:interfaces))))

; a method's type is a record of the module, wherever the forms stand
(define (c:check-receivers methods records)
  (c:cond ((null? methods) #t)
          ((c:assq (car (cdr (car methods))) records)
           (c:check-receivers (cdr methods) records))
          (else (c:fail (car (cdr (car methods))) (quote method-receiver)))))

(define (c:check-exports exports names)
  (c:cond ((null? exports) #t)
          ((c:memq (car exports) names) (c:check-exports (cdr exports) names))
          (else (c:fail (car exports) (quote export-undefined)))))

; the definitions a form of a module's body stands for
(define (c:definitions form)
  (c:cond ((not (pair? form)) (c:fail form (quote not-a-definition)))
          ((eq? (car form) (quote define)) (c:top-define form))
          ((eq? (car form) (quote define-macro)) (c:top-macro form) (quote ()))
          ((eq? (car form) (quote record)) (c:record form))
          ((eq? (car form) (quote interface)) (c:interface form))
          ((eq? (car form) (quote method)) (c:method form))
          (else (c:defining-use form (c:macro (car form) (quote ()))))))

(define (c:defining-use form macro)
  (if macro #f (c:fail form (quote not-a-definition)))
  (c:check form 1 0)
  (c:spliced (apply (cdr macro) (cdr form))))

; what a macro gave: a begin splices
(define (c:spliced form)
  (c:cond ((not (pair? form)) (c:definitions form))
          ((eq? (car form) (quote begin))
           (c:check form 1 0)
           (c:append-map c:spliced (cdr form)))
          (else (c:definitions form))))
;
; Records. (record Name field ...) stands for ordinary definitions that
; call the intrinsics %type, %make-record, %record-ref, %record-set! and
; %record-is, which pass 2 and pass 3 know. Name has the type's descriptor in
; Name%type; the other names are make-Name, Name?, Name-f and set-Name-f!. Pass 1
; does not hash the layout: %type gives the name, and pass 2 adds the module's
; name and the key. The record is also listed, as (Name (field ...)), in the
; seventh part of the module.

(define (c:record form)
  (c:check form 2 0)
  (let ((name (c:check-record-part (car (cdr form)) form))
        (fields (cdr (cdr form))))
    (c:check-names fields (quote ()) form)
    (c:map (lambda (f) (c:check-record-part f form)) fields)
    (set! c:records (cons (list name fields) c:records))
    (c:append-map c:top-define (c:record-defs name fields))))

; a record or field name has no dot (that would read as a module's name) and no %
(define (c:check-record-part name form)
  (c:check-name name form)
  (if (c:or (c:has-byte? (symbol->bytevector name) 0 46)
            (c:has-byte? (symbol->bytevector name) 0 37))
      (c:fail form (quote bad-record-name))
      name))

(define (c:has-byte? bytes i byte)
  (c:cond ((= i (bytevector-length bytes)) #f)
          ((= (bytevector-u8-ref bytes i) byte) #t)
          (else (c:has-byte? bytes (+ i 1) byte))))

; the symbol whose name is the parts joined, each a symbol or a string
(define (c:sym . parts)
  (bytevector->symbol (c:join (c:map c:part-bytes parts))))

(define (c:part-bytes part)
  (c:cond ((symbol? part) (symbol->bytevector part))
          ((bytevector? part) part)
          (else (string->bytevector part))))

(define (c:join parts)
  (c:join-copy parts (make-bytevector (c:join-length parts 0)) 0))

(define (c:join-length parts n)
  (if (null? parts)
      n
      (c:join-length (cdr parts) (+ n (bytevector-length (car parts))))))

(define (c:join-copy parts out at)
  (if (null? parts)
      out
      (begin (c:copy-bytes (car parts) out at 0)
        (c:join-copy (cdr parts) out (+ at (bytevector-length (car parts)))))))

(define (c:copy-bytes from out at i)
  (if (< i (bytevector-length from))
      (begin (bytevector-u8-set! out (+ at i) (bytevector-u8-ref from i))
        (c:copy-bytes from out at (+ i 1)))
      #f))

; the definitions, as source for c:top-define
(define (c:record-defs name fields)
  (let ((type (c:sym name "%type")))
    (cons (list (quote define)
                type
                (list (quote %type) (list (quote quote) name)))
          (cons (c:make-def name fields type)
                (cons (list (quote define)
                            (list (c:sym name "?") (quote v))
                            (list (quote %record-is) (quote v) type))
                      (c:accessor-defs name fields type 0))))))

(define (c:make-def name fields type)
  (let ((temp (c:sym name "%r")))
    (list (quote define)
          (cons (c:sym "make-" name) fields)
          (list (quote let)
                (list (list temp
                            (list (quote %make-record) type (length fields))))
                (cons (quote begin)
                      (append (c:field-sets temp type fields 0)
                              (list temp)))))))

(define (c:field-sets temp type fields i)
  (if (null? fields)
      (quote ())
      (cons (list (quote %record-set!) temp type i (car fields))
            (c:field-sets temp type (cdr fields) (+ i 1)))))

; Name-f and set-Name-f! for each field, in order
(define (c:accessor-defs name fields type i)
  (if (null? fields)
      (quote ())
      (cons (list (quote define)
                  (list (c:sym name "-" (car fields)) (quote r))
                  (list (quote %record-ref) (quote r) type i))
            (cons (list (quote define)
                        (list (c:sym "set-" name "-" (car fields) "!")
                              (quote r)
                              (quote v))
                        (list (quote %record-set!) (quote r) type i (quote v)))
                  (c:accessor-defs name (cdr fields) type (+ i 1))))))

; Interfaces and methods. (interface Name (m argc) ...) defines each
; method m as a procedure of argc arguments that finds the procedure for the
; type of its first argument and calls it with all of them, and Name?, which is
; true of a value whose type has every method. %method-find and %method-has take
; the method's name, which pass 2 qualifies with the module's.

(define (c:interface form)
  (c:check form 3 0)
  (let ((name (c:check-record-part (car (cdr form)) form))
        (methods (cdr (cdr form))))
    (c:map (lambda (m) (c:check-method-clause m form)) methods)
    (c:check-names (c:map (lambda (m) (car m)) methods) (quote ()) form)
    (set! c:interfaces (cons (cons name methods) c:interfaces))
    (c:append-map c:top-define (c:interface-defs name methods))))

; (m argc), argc a number of at least 1 (the receiver counts)
(define (c:check-method-clause m form)
  (c:check m 2 2)
  (c:check-record-part (car m) form)
  (if (c:and (number? (car (cdr m))) (> (car (cdr m)) 0))
      m
      (c:fail form (quote bad-form))))

(define (c:interface-defs name methods)
  (append (c:map (lambda (m) (c:generic-def (car m) (car (cdr m)))) methods)
          (list (list (quote define)
                      (list (c:sym name "?") (quote v))
                      (c:has-all methods)))))

; (define (m a1 ... an) ((%method-find (quote m) a1) a1 ... an))
(define (c:generic-def m argc)
  (let ((params (c:param-syms 1 argc)))
    (list (quote define)
          (cons m params)
          (cons (list (quote %method-find) (list (quote quote) m) (car params))
                params))))

; the parameters a<from> to a<to>
(define (c:param-syms from to)
  (if (> from to)
      (quote ())
      (cons (c:sym "a" (c:digits from)) (c:param-syms (+ from 1) to))))

; the decimal digits of n, as a bytevector
(define (c:digits n)
  (if (< n 10)
      (c:one-byte (+ 48 n))
      (c:join (list (c:digits (quotient n 10))
                    (c:one-byte (+ 48 (remainder n 10)))))))

(define (c:one-byte b)
  (let ((v (make-bytevector 1)))
    (bytevector-u8-set! v 0 b)
    v))

; (if (%method-has (quote m1) v) (if ... #t #f) #f)
(define (c:has-all methods)
  (if (null? methods)
      #t
      (list (quote if)
            (list (quote %method-has)
                  (list (quote quote) (car (car methods)))
                  (quote v))
            (c:has-all (cdr methods))
            #f)))

; (method Type (G p arg ...) body ...) defines nothing; it adds the expression
; that installs the procedure when the module starts.
(define (c:method form)
  (c:check form 4 0)
  (let ((type (c:check-name (car (cdr form)) form))
        (signature (car (cdr (cdr form))))
        (body (cdr (cdr (cdr form)))))
    (c:check signature 2 0)
    (let ((generic (c:check-name (car signature) form))
          (params (cdr signature)))
      (c:check-names params (quote ()) form)
      (c:check-method-unique generic type form c:methods)
      (set! c:methods (cons (list generic type (length params)) c:methods))
      (set! c:method-inits
            (cons (c:expand (list (quote %method-define)
                                  (list (quote quote) generic)
                                  (c:sym type "%type")
                                  (cons (quote lambda) (cons params body)))
                            (quote ()))
                  c:method-inits))
      (quote ()))))

(define (c:check-method-unique generic type form methods)
  (c:cond ((null? methods) #t)
          ((c:and (eq? generic (car (car methods)))
                  (eq? type (car (cdr (car methods)))))
           (c:fail form (quote duplicate-method)))
          (else (c:check-method-unique generic type form (cdr methods)))))
