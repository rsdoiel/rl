; The built-in macros and procedures every program and module has: cond, and,
; or and let*, expanded in pass 1, and map, for-each, filter, reverse, <=, >=,
; equal?, member and assoc, whose definitions pass 1 adds to a program that
; refers to them. The names are reserved: a program cannot define or set! them.
; This source runs on the seed too, which has none of them, so it is written
; with c:cond and if.

; A name the compiler makes for a temporary. It starts with % and holds a
; space, so no source can write it and no program variable is captured.
(define c:or-temp (bytevector->symbol (string->bytevector "% or")))

(define (c:generated? name)
  (let ((bytes (symbol->bytevector name)))
    (c:and (> (bytevector-length bytes) 0)
           (c:and (= (bytevector-u8-ref bytes 0) 37) (c:has-space? bytes 0)))))

(define (c:has-space? bytes i)
  (c:cond ((= i (bytevector-length bytes)) #f)
          ((= (bytevector-u8-ref bytes i) 32) #t)
          (else (c:has-space? bytes (+ i 1)))))

; (and e ...): #t for none, the value of the last unless one is #f.
(define (c:and-expander . args)
  (c:cond ((null? args) #t)
          ((null? (cdr args)) (car args))
          (else (list (quote if) (car args) (cons (quote and) (cdr args)) #f))))

; (or e ...): #f for none, else the first value that is not #f, each
; evaluated once.
(define (c:or-expander . args)
  (c:cond ((null? args) #f)
          ((null? (cdr args)) (car args))
          (else (list (quote let)
                      (list (list c:or-temp (car args)))
                      (list (quote if)
                            c:or-temp
                            c:or-temp
                            (cons (quote or) (cdr args)))))))

; (cond clause ...): each clause (test body ...), (test), or last (else body ...).
(define (c:cond-expander . clauses)
  (if (null? clauses) (c:fail (cons (quote cond) clauses) (quote bad-form)) #f)
  (c:cond-clauses (cons (quote cond) clauses) clauses))

(define (c:cond-clauses form clauses)
  (let ((clause (car clauses))
        (rest (cdr clauses)))
    (c:cond ((not (pair? clause)) (c:fail form (quote bad-form)))
            ((not (c:proper? clause)) (c:fail form (quote bad-form)))
            ((eq? (car clause) (quote else))
             (c:cond ((not (null? rest)) (c:fail form (quote bad-form)))
                     ((null? (cdr clause)) (c:fail form (quote bad-form)))
                     (else (cons (quote begin) (cdr clause)))))
            ((null? (cdr clause))
             (if (null? rest)
                 (car clause)
                 (list (quote let)
                       (list (list c:or-temp (car clause)))
                       (list (quote if)
                             c:or-temp
                             c:or-temp
                             (cons (quote cond) rest)))))
            ((null? rest)
             (list (quote if) (car clause) (cons (quote begin) (cdr clause))))
            (else (list (quote if)
                        (car clause)
                        (cons (quote begin) (cdr clause))
                        (cons (quote cond) rest))))))

; (let* ((name value) ...) body ...): nested lets.
(define (c:let*-expander . parts)
  (let ((form (cons (quote let*) parts)))
    (c:cond ((null? parts) (c:fail form (quote bad-form)))
            ((null? (cdr parts)) (c:fail form (quote bad-form)))
            ((not (c:proper? (car parts))) (c:fail form (quote bad-form)))
            ((null? (car parts)) (cons (quote let) parts))
            ((null? (cdr (car parts))) (cons (quote let) parts))
            (else (list (quote let)
                        (list (car (car parts)))
                        (cons (quote let*) (cons (cdr (car parts)) (cdr parts))))))))

; pass 1 starts with these in its macro list
(define c:builtin-macros
  (list (cons (quote cond) c:cond-expander)
        (cons (quote and) c:and-expander)
        (cons (quote or) c:or-expander)
        (cons (quote let*) c:let*-expander)))

(define c:builtin-macro-names (quote (cond and or let*)))

; The built-in procedures, as source. Each loops through a procedure bound
; locally, so a program gains only the names below.
(define c:builtin-procedures
  (quote ((reverse (lambda (items)
                     (let ((loop #f))
                       (set! loop
                             (lambda (items done)
                               (if (null? items)
                                   done
                                   (loop (cdr items) (cons (car items) done)))))
                       (loop items (quote ())))))
          (map (lambda (f items . more)
                 (if (null? more)
                     (let ((loop #f))
                       (set! loop
                             (lambda (items done)
                               (if (null? items)
                                   (reverse done)
                                   (loop (cdr items) (cons (f (car items)) done)))))
                       (loop items (quote ())))
                     (let ((ends? #f) (cars #f) (cdrs #f) (loop #f))
                       (set! ends?
                             (lambda (lists)
                               (cond ((null? lists) #f)
                                     ((null? (car lists)) #t)
                                     (else (ends? (cdr lists))))))
                       (set! cars
                             (lambda (lists)
                               (if (null? lists)
                                   (quote ())
                                   (cons (car (car lists)) (cars (cdr lists))))))
                       (set! cdrs
                             (lambda (lists)
                               (if (null? lists)
                                   (quote ())
                                   (cons (cdr (car lists)) (cdrs (cdr lists))))))
                       (set! loop
                             (lambda (lists done)
                               (if (ends? lists)
                                   (reverse done)
                                   (loop (cdrs lists)
                                         (cons (apply f (cars lists)) done)))))
                       (loop (cons items more) (quote ()))))))
          (for-each (lambda (f items . more)
                      (if (null? more)
                          (let ((loop #f))
                            (set! loop
                                  (lambda (items)
                                    (if (null? items)
                                        (if #f #f)
                                        (begin (f (car items))
                                          (loop (cdr items))))))
                            (loop items))
                          (begin (apply map f items more) (if #f #f)))))
          (filter (lambda (keep? items)
                    (let ((loop #f))
                      (set! loop
                            (lambda (items done)
                              (cond ((null? items) (reverse done))
                                    ((keep? (car items))
                                     (loop (cdr items) (cons (car items) done)))
                                    (else (loop (cdr items) done)))))
                      (loop items (quote ())))))
          (<= (lambda (a b) (not (> a b))))
          (>= (lambda (a b) (not (< a b))))
          (equal? (lambda (a b)
                    (cond ((eq? a b) #t)
                          ((string? a)
                           (and (string? b)
                                (= (string-length a) (string-length b))
                                (let ((loop #f))
                                  (set! loop
                                        (lambda (i)
                                          (cond ((= i (string-length a)) #t)
                                                ((= (string-byte-ref a i)
                                                    (string-byte-ref b i))
                                                 (loop (+ i 1)))
                                                (else #f))))
                                  (loop 0))))
                          ((pair? a)
                           (and (pair? b)
                                (equal? (car a) (car b))
                                (equal? (cdr a) (cdr b))))
                          (else #f))))
          (member (lambda (x items)
                    (cond ((null? items) #f)
                          ((equal? x (car items)) items)
                          (else (member x (cdr items))))))
          (assoc (lambda (x pairs)
                   (cond ((null? pairs) #f)
                         ((equal? x (car (car pairs))) (car pairs))
                         (else (assoc x (cdr pairs)))))))))

(define c:builtin-procedure-names (c:map (lambda (p) (car p)) c:builtin-procedures))

; The reason a program may not define or set! name, or #f.
(define (c:builtin-reason name)
  (c:cond ((c:memq name c:builtin-macro-names) (quote built-in-macro-name))
          ((c:memq name c:builtin-procedure-names)
           (quote built-in-procedure-name))
          (else #f)))

; The definitions of the built-in procedures the program refers to, and of
; those they refer to, for pass 1 to put ahead of the program's own. added
; holds the names done so far.
(define (c:builtin-definitions) (c:builtin-loop (quote ()) (quote ())))

(define (c:builtin-loop added defs)
  (let ((next (c:builtin-needed c:builtin-procedures added)))
    (if next
        (c:builtin-loop (cons (car next) added)
                        (cons (list (quote define)
                                    (car next)
                                    (c:expand (car (cdr next)) (quote ())))
                              defs))
        defs)))

; the first built-in procedure the program refers to that is not yet added
(define (c:builtin-needed procs added)
  (c:cond ((null? procs) #f)
          ((c:and (c:memq (car (car procs)) c:seen)
                  (not (c:memq (car (car procs)) added)))
           (car procs))
          (else (c:builtin-needed (cdr procs) added))))
