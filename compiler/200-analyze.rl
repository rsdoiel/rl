; Pass 2, analyze (DR-0023). (c:analyze-program forms) takes what pass 1 gives
; and resolves every name:
;   (program globals constants procs (nlocals boxed form ...))
; A procedure is (params rest nlocals boxed ncaptures body). The nodes are
;   (imm v) (unspecified) (constant k)
;   (local n) (free i) (global name)
;   (unbox ref) (set-box ref e) (set-global name e) (define name e)
;   (if c a b) (seq e ...) (let ((n e) ...) body) (closure p ref ...)
;   (prim name e ...) (call f e ...)

(define c:globals (quote ()))
(define c:constants (quote ()))
(define c:procs (quote ()))     ; (number . procedure)
(define c:nprocs 0)
(define c:nlocals 0)            ; of the procedure being analyzed
(define c:boxed (quote ()))     ; its locals that are held in a box
(define c:unspecified (if #f #f))

; the primitives that may be called directly: (name least most), where -1 is
; any number. apply and eval are always ordinary calls (DR-0019).
(define c:arity
  (quote ((+ 2 2) (- 2 2) (* 2 2) (quotient 2 2) (remainder 2 2) (= 2 2)
          (< 2 2) (> 2 2) (cons 2 2) (eq? 2 2) (car 1 1) (cdr 1 1) (null? 1 1)
          (pair? 1 1) (number? 1 1) (symbol? 1 1) (not 1 1)
          (make-bytevector 1 2) (bytevector-length 1 1)
          (bytevector-u8-ref 2 2) (bytevector-u8-set! 3 3) (bitwise-and 2 2)
          (bitwise-or 2 2) (bitwise-xor 2 2) (arithmetic-shift 2 2)
          (list 0 -1) (length 1 1) (append 0 -1) (bytevector? 1 1)
          (symbol->bytevector 1 1) (read 0 0) (eof-object? 1 1)
          (write-bytevector 1 1) (write 1 1))))

; Globals, constants

(define (c:global name)
  (if (c:memq name c:globals)
      #f
      (set! c:globals (append c:globals (list name))))
  name)

; the position of x in l, counting from i, or #f
(define (c:index x l i)
  (c:cond ((null? l) #f)
          ((eq? x (car l)) i)
          (else (c:index x (cdr l) (+ i 1)))))

; one constant for each distinct object, so that eq? answers as on the seed
(define (c:constant v)
  (let ((k (c:index v c:constants 0)))
    (if k
        (list (quote constant) k)
        (let ((n (length c:constants)))
          (set! c:constants (append c:constants (list v)))
          (list (quote constant) n)))))

(define (c:boolean-or-nil? v)
  (c:or (null? v) (c:or (eq? v #t) (eq? v #f))))

; can v be built again from what a module holds?
(define (c:data? v)
  (c:cond ((number? v) #t)
          ((symbol? v) #t)
          ((pair? v) (c:and (c:data? (car v)) (c:data? (cdr v))))
          (else (c:boolean-or-nil? v))))

; a value that stands for itself; form is shown if it cannot be kept
(define (c:literal v form)
  (c:cond ((c:or (number? v) (c:boolean-or-nil? v)) (list (quote imm) v))
          ((eq? v c:unspecified) (list (quote unspecified)))
          ((c:data? v) (c:constant v))
          (else (c:fail form (quote bad-constant)))))

; Names in a form that pass 1 has expanded

(define (c:param-names params)
  (c:cond ((null? params) (quote ()))
          ((pair? params) (cons (car params) (c:param-names (cdr params))))
          (else (list params))))

(define (c:binding-names bindings)
  (if (null? bindings)
      (quote ())
      (cons (car (car bindings)) (c:binding-names (cdr bindings)))))

(define (c:binding-values bindings)
  (if (null? bindings)
      (quote ())
      (cons (car (cdr (car bindings))) (c:binding-values (cdr bindings)))))

; found, followed by the names form uses that are not in bound
(define (c:free form bound found)
  (c:cond
    ((symbol? form)
     (if (c:or (c:memq form bound) (c:memq form found))
         found
         (append found (list form))))
    ((not (pair? form)) found)
    ((eq? (car form) (quote quote)) found)
    ((eq? (car form) (quote lambda))
     (c:free-list (cdr (cdr form))
                  (append (c:param-names (car (cdr form))) bound)
                  found))
    ((eq? (car form) (quote let))
     (c:free-list (cdr (cdr form))
                  (append (c:binding-names (car (cdr form))) bound)
                  (c:free-list (c:binding-values (car (cdr form))) bound found)))
    ((c:special? (car form)) (c:free-list (cdr form) bound found))
    (else (c:free-list form bound found))))

(define (c:special? head)
  (c:or (eq? head (quote if))
        (c:or (eq? head (quote begin)) (eq? head (quote set!)))))

(define (c:free-list forms bound found)
  (if (null? forms)
      found
      (let ((next (c:free (car forms) bound found)))
        (c:free-list (cdr forms) bound next))))

; is the variable called name set! by form?
(define (c:sets? name form)
  (c:cond
    ((not (pair? form)) #f)
    ((eq? (car form) (quote quote)) #f)
    ((eq? (car form) (quote set!))
     (c:or (eq? name (car (cdr form))) (c:sets? name (car (cdr (cdr form))))))
    ((eq? (car form) (quote lambda))
     (c:and (not (c:memq name (c:param-names (car (cdr form)))))
            (c:sets-any? name (cdr (cdr form)))))
    ((eq? (car form) (quote let))
     (c:or (c:sets-any? name (c:binding-values (car (cdr form))))
           (c:and (not (c:memq name (c:binding-names (car (cdr form)))))
                  (c:sets-any? name (cdr (cdr form))))))
    (else (c:sets-any? name form))))

(define (c:sets-any? name forms)
  (c:cond ((null? forms) #f)
          ((c:sets? name (car forms)) #t)
          (else (c:sets-any? name (cdr forms)))))

; Scopes. An entry is (name ref boxed), and the first one for a name wins.

(define (c:entry-ref entry) (car (cdr entry)))
(define (c:entry-boxed entry) (car (cdr (cdr entry))))

(define (c:use entry)
  (if (c:entry-boxed entry)
      (list (quote unbox) (c:entry-ref entry))
      (c:entry-ref entry)))

; a new local for name, whose scope is the forms of body
(define (c:bind name body)
  (let ((n c:nlocals)
        (boxed (c:sets-any? name body)))
    (set! c:nlocals (+ n 1))
    (if boxed (set! c:boxed (append c:boxed (list n))) #f)
    (list name (list (quote local) n) boxed)))

(define (c:bind-all names body)
  (if (null? names)
      (quote ())
      (let ((first (c:bind (car names) body)))
        (cons first (c:bind-all (cdr names) body)))))

; later entries go in front, so the last of a repeated name wins
(define (c:extend entries env)
  (if (null? entries)
      env
      (c:extend (cdr entries) (cons (car entries) env))))

; Expressions

(define (c:analyze form env)
  (c:cond
    ((symbol? form) (c:variable form env))
    ((not (pair? form)) (c:literal form form))
    (else (c:analyze-pair form (car form) env))))

(define (c:variable name env)
  (let ((entry (c:assq name env)))
    (if entry
        (c:use entry)
        (list (quote global) (c:global name)))))

(define (c:analyze-pair form head env)
  (c:cond
    ((eq? head (quote quote)) (c:literal (car (cdr form)) form))
    ((eq? head (quote if)) (c:analyze-if (cdr form) env))
    ((eq? head (quote begin)) (c:body (cdr form) env))
    ((eq? head (quote lambda))
     (c:closure form (car (cdr form)) (cdr (cdr form)) env))
    ((eq? head (quote let))
     (c:analyze-let (car (cdr form)) (cdr (cdr form)) env))
    ((eq? head (quote set!))
     (c:analyze-set (car (cdr form)) (car (cdr (cdr form))) env))
    (else (c:application form head env))))

(define (c:analyze-list forms env)
  (if (null? forms)
      (quote ())
      (let ((first (c:analyze (car forms) env)))
        (cons first (c:analyze-list (cdr forms) env)))))

(define (c:analyze-if parts env)
  (let ((nodes (c:analyze-list parts env)))
    (cons (quote if)
          (if (null? (cdr (cdr nodes)))
              (append nodes (list (list (quote unspecified))))
              nodes))))

(define (c:body forms env)
  (c:cond ((null? forms) (list (quote unspecified)))
          ((null? (cdr forms)) (c:analyze (car forms) env))
          (else (cons (quote seq) (c:analyze-list forms env)))))

; a set! local is always boxed (DR-0016)
(define (c:analyze-set name value env)
  (let ((entry (c:assq name env)))
    (if entry
        (list (quote set-box) (c:entry-ref entry) (c:analyze value env))
        (list (quote set-global) (c:global name) (c:analyze value env)))))

(define (c:analyze-let bindings body env)
  (let ((values (c:analyze-list (c:binding-values bindings) env)))
    (let ((entries (c:bind-all (c:binding-names bindings) body)))
      (list (quote let)
            (c:let-pairs entries values)
            (c:body body (c:extend entries env))))))

(define (c:let-pairs entries values)
  (if (null? entries)
      (quote ())
      (cons (list (car (cdr (c:entry-ref (car entries)))) (car values))
            (c:let-pairs (cdr entries) (cdr values)))))

(define (c:application form head env)
  (if (c:direct? head (length (cdr form)) env)
      (cons (quote prim) (cons head (c:analyze-list (cdr form) env)))
      (cons (quote call) (c:analyze-list form env))))

; DR-0015
(define (c:direct? head argc env)
  (c:cond ((not (symbol? head)) #f)
          ((c:assq head env) #f)
          ((c:memq head c:assigned) #f)
          (else (c:fits? (c:assq head c:arity) argc))))

(define (c:fits? arity argc)
  (c:cond ((not arity) #f)
          ((< argc (car (cdr arity))) #f)
          ((< (car (cdr (cdr arity))) 0) #t)
          (else (not (> argc (car (cdr (cdr arity))))))))

; Procedures

; the entries of env that names refer to, in that order
(define (c:captured names env)
  (if (null? names)
      (quote ())
      (let ((entry (c:assq (car names) env)))
        (if entry
            (cons entry (c:captured (cdr names) env))
            (c:captured (cdr names) env)))))

; the same variables as seen from inside: (free i)
(define (c:inside entries i)
  (if (null? entries)
      (quote ())
      (cons (list (car (car entries))
                  (list (quote free) i)
                  (c:entry-boxed (car entries)))
            (c:inside (cdr entries) (+ i 1)))))

(define (c:refs entries)
  (if (null? entries)
      (quote ())
      (cons (c:entry-ref (car entries)) (c:refs (cdr entries)))))

(define (c:required params)
  (if (pair? params) (+ 1 (c:required (cdr params))) 0))

(define (c:rest? params)
  (c:cond ((pair? params) (c:rest? (cdr params)))
          (else (not (null? params)))))

; procedures are numbered before their bodies are analyzed
(define (c:closure form params body env)
  (let ((captured (c:captured (c:free form (quote ()) (quote ())) env))
        (number c:nprocs)
        (nlocals c:nlocals)
        (boxed c:boxed))
    (set! c:nprocs (+ number 1))
    (set! c:nlocals 0)
    (set! c:boxed (quote ()))
    (let ((entries (c:bind-all (c:param-names params) body)))
      (let ((node (c:body body (c:extend entries (c:inside captured 0)))))
        (set! c:procs
              (cons (cons number
                          (list (c:required params) (c:rest? params)
                                c:nlocals c:boxed (length captured) node))
                    c:procs))))
    (set! c:nlocals nlocals)
    (set! c:boxed boxed)
    (cons (quote closure) (cons number (c:refs captured)))))

(define (c:proc-list i)
  (if (= i c:nprocs)
      (quote ())
      (cons (cdr (c:assq i c:procs)) (c:proc-list (+ i 1)))))

; The top level

(define (c:analyze-top form)
  (c:cond
    ((not (pair? form)) (c:analyze form (quote ())))
    ((eq? (car form) (quote define))
     (list (quote define)
           (c:global (car (cdr form)))
           (c:analyze (car (cdr (cdr form))) (quote ()))))
    ; DR-0021: the runtime's eval, whatever the program calls eval
    ((eq? (car form) (quote define-macro))
     (list (quote prim) (quote eval) (c:literal form form)))
    (else (c:analyze form (quote ())))))

(define (c:analyze-tops forms)
  (if (null? forms)
      (quote ())
      (let ((first (c:analyze-top (car forms))))
        (cons first (c:analyze-tops (cdr forms))))))

(define (c:analyze-program forms)
  (let ((nodes (c:analyze-tops forms)))
    (list (quote program)
          c:globals
          c:constants
          (c:proc-list 0)
          (cons c:nlocals (cons c:boxed nodes)))))
