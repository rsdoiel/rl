; Helpers for the compiler (DR-0022). Every global of the compiler begins with
; "c:", because a program's macros are installed in the same environment.
; rl has no quote shorthand, and a macro body may use only primitives and
; macros (DR-0011).

(define-macro (c:cond . clauses)
  (if (null? clauses)
      #f
      (if (eq? (car (car clauses)) (quote else))
          (cons (quote begin) (cdr (car clauses)))
          (list (quote if) (car (car clauses))
                (cons (quote begin) (cdr (car clauses)))
                (cons (quote c:cond) (cdr clauses))))))

; c:and and c:or take two booleans
(define-macro (c:and a b) (list (quote if) a b #f))
(define-macro (c:or a b) (list (quote if) a #t b))

; Reject the program: write the form, then trap with the reason, so that
; standard error ends "FORMrl error 1: REASON".
(define (c:fail form reason)
  (write form)
  (car reason))

(define (c:memq x l)
  (c:cond ((null? l) #f)
          ((eq? x (car l)) #t)
          (else (c:memq x (cdr l)))))

(define (c:assq x l)
  (c:cond ((null? l) #f)
          ((eq? x (car (car l))) (car l))
          (else (c:assq x (cdr l)))))

(define (c:proper? l)
  (c:cond ((null? l) #t)
          ((pair? l) (c:proper? (cdr l)))
          (else #f)))

; the forms left on standard input
(define (c:read-all)
  (let ((form (read)))
    (if (eof-object? form)
        (quote ())
        (cons form (c:read-all)))))
