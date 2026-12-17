; Pass 1, expand (DR-0023). (c:expand-program forms) gives the list of top-level
; forms with every macro use expanded, (define (f ...) ...) rewritten to
; (define f (lambda ...)) and top-level begin spliced. define-macro forms stay
; where they were, for the module to install when it runs (DR-0021). What
; DR-0024 does not accept is rejected here.

(define c:macros (quote ()))    ; (name . expander)
(define c:seen (quote ()))      ; globals used, defined or set! so far
(define c:assigned (quote ()))  ; globals the source defines or sets (DR-0015)

(define c:primitive-names
  (quote (+ - * quotient remainder = < > cons eq? car cdr null? pair? number?
          symbol? not make-bytevector bytevector-length bytevector-u8-ref
          bytevector-u8-set! bitwise-and bitwise-or bitwise-xor arithmetic-shift
          list length append apply bytevector? symbol->bytevector read
          eof-object? write-bytevector write eval
          write-error)))

(define (c:note name)
  (if (c:memq name c:seen)
      #f
      (set! c:seen (cons name c:seen))))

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
          ((c:and (> max 0) (> (length form) max)) (c:fail form (quote bad-form)))
          (else #t)))

(define (c:check-name name form)
  (if (symbol? name) name (c:fail form (quote bad-form))))

; the names a parameter list binds, added to scope
(define (c:param-scope params scope form)
  (c:param-loop params (quote ()) scope form))

(define (c:param-loop params names scope form)
  (c:cond
    ((null? params) (c:revappend names scope))
    ((pair? params)
     (let ((name (c:check-name (car params) form)))
       (c:param-loop (cdr params) (cons name names) scope form)))
    (else (let ((name (c:check-name params form)))
            (c:revappend (cons name names) scope)))))

(define (c:expand-list forms scope)
  (c:map (lambda (form) (c:expand form scope)) forms))

; one expression, below top level or not itself a definition
(define (c:expand form scope)
  (c:cond
    ((symbol? form)
     (if (c:memq form scope) #f (c:note form))
     form)
    ((not (pair? form)) form)
    (else (c:expand-pair form (car form) scope))))

(define (c:expand-pair form head scope)
  (c:cond
    ((eq? head (quote quote))
     (c:check form 2 2)
     form)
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
  (c:cond
    ((not (pair? form)) (list (c:expand form (quote ()))))
    ((eq? (car form) (quote define-macro)) (c:top-macro form))
    ((eq? (car form) (quote define)) (c:top-define form))
    ((eq? (car form) (quote begin))
     (c:check form 1 0)
     (c:expand-program (cdr form)))
    (else (c:top-use form (c:macro (car form) (quote ()))))))

; a macro use at top level may expand to a definition
(define (c:top-use form macro)
  (if macro
      (begin
        (c:check form 1 0)
        (c:top (apply (cdr macro) (cdr form))))
      (list (c:expand form (quote ())))))

(define (c:top-define form)
  (c:check form 3 0)
  (let ((target (car (cdr form))))
    (if (pair? target)
        (c:define form (car target)
                  (cons (quote lambda) (cons (cdr target) (cdr (cdr form)))))
        (begin
          (c:check form 3 3)
          (c:define form target (car (cdr (cdr form))))))))

(define (c:define form name value)
  (c:check-name name form)
  (if (c:assq name c:macros)
      (c:fail form (quote macro-name-reused))
      (c:assign name))
  (list (list (quote define) name (c:expand value (quote ())))))

; The form is evaluated, so that eval finds the macro, and a procedure with the
; same parameters and body is kept as the expander (DR-0011).
(define (c:top-macro form)
  (c:check form 3 0)
  (let ((target (car (cdr form))))
    (if (pair? target) #f (c:fail form (quote bad-form)))
    (let ((name (c:check-name (car target) form)))
      (c:cond
        ((c:assq name c:macros) (c:fail form (quote macro-defined-twice)))
        ((c:memq name c:seen) (c:fail form (quote macro-used-above-its-definition)))
        ((c:memq name c:primitive-names)
         (c:fail form (quote macro-named-like-a-primitive)))
        (else #t))
      (c:param-scope (cdr target) (quote ()) form)
      (eval form)
      (set! c:macros
            (cons (cons name (eval (cons (quote lambda)
                                         (cons (cdr target) (cdr (cdr form))))))
                  c:macros))
      (list form))))

(define (c:expand-program forms) (c:append-map c:top forms))

; A module (DR-0033). (c:expand-module forms) takes the source, whose one form
; is (module name (import ...) (export ...) form...), and gives
;   (module name imports exports definitions init)
; where each definition is a (define name e) and init holds the expressions of
; the closing begin. Macros are expanded and not kept (DS-0001).

(define (c:expand-module forms)
  (if (null? (cdr forms)) #f (c:fail (car (cdr forms)) (quote after-module)))
  (c:module (car forms)))

(define (c:module form)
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
      (c:module-body name imports (c:clause-names (car forms)) (cdr forms)
                     (quote ()) (quote ()))
      (c:module-body name imports (quote ()) forms (quote ()) (quote ()))))

; done holds the definitions so far, newest first, and names what they define
(define (c:module-body name imports exports forms done names)
  (c:cond
    ((null? forms)
     (c:module-result name imports exports done names (quote ())))
    ((c:clause? forms (quote begin))
     (c:check (car forms) 1 0)
     (if (null? (cdr forms)) #f (c:fail (car forms) (quote begin-not-last)))
     (c:module-result name imports exports done names
                      (c:expand-list (cdr (car forms)) (quote ()))))
    (else
     (c:module-add name imports exports (cdr forms) done names
                   (c:definitions (car forms))))))

(define (c:module-add name imports exports forms done names new)
  (if (null? new)
      (c:module-body name imports exports forms done names)
      (let ((defined (car (cdr (car new)))))
        (if (c:memq defined names) (c:fail defined (quote defined-twice)) #f)
        (c:module-add name imports exports forms
                      (cons (car new) done) (cons defined names) (cdr new)))))

(define (c:module-result name imports exports done names init)
  (c:check-exports exports names)
  (list (quote module) name imports exports (c:reverse done) init))

(define (c:check-exports exports names)
  (c:cond ((null? exports) #t)
          ((c:memq (car exports) names) (c:check-exports (cdr exports) names))
          (else (c:fail (car exports) (quote export-undefined)))))

; the definitions a form of a module's body stands for
(define (c:definitions form)
  (c:cond
    ((not (pair? form)) (c:fail form (quote not-a-definition)))
    ((eq? (car form) (quote define)) (c:top-define form))
    ((eq? (car form) (quote define-macro)) (c:top-macro form) (quote ()))
    (else (c:defining-use form (c:macro (car form) (quote ()))))))

(define (c:defining-use form macro)
  (if macro #f (c:fail form (quote not-a-definition)))
  (c:check form 1 0)
  (c:spliced (apply (cdr macro) (cdr form))))

; what a macro gave: a begin splices
(define (c:spliced form)
  (c:cond
    ((not (pair? form)) (c:definitions form))
    ((eq? (car form) (quote begin))
     (c:check form 1 0)
     (c:append-map c:spliced (cdr form)))
    (else (c:definitions form))))
