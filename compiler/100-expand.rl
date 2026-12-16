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
          eof-object? write-bytevector write eval)))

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
  (c:cond ((null? params) scope)
          ((pair? params)
           (cons (c:check-name (car params) form)
                 (c:param-scope (cdr params) scope form)))
          (else (cons (c:check-name params form) scope))))

(define (c:expand-list forms scope)
  (if (null? forms)
      (quote ())
      (let ((first (c:expand (car forms) scope)))
        (cons first (c:expand-list (cdr forms) scope)))))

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
  (if (null? bindings)
      (quote ())
      (let ((b (car bindings)))
        (c:check b 2 2)
        (let ((first (list (c:check-name (car b) form)
                           (c:expand (car (cdr b)) scope))))
          (cons first (c:expand-bindings (cdr bindings) scope form))))))

(define (c:binding-scope bindings scope)
  (if (null? bindings)
      scope
      (cons (car (car bindings)) (c:binding-scope (cdr bindings) scope))))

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

(define (c:expand-program forms)
  (if (null? forms)
      (quote ())
      (let ((first (c:top (car forms))))
        (append first (c:expand-program (cdr forms))))))
