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

; Reject the program: write the form to standard error, then trap with the
; reason, so that standard error ends "FORMrl error 1: REASON".
(define (c:fail form reason)
  (write-error form)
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

; Lists can be as long as the source, and compiled code recurses on the Wasm
; stack, so what walks a list is a loop: a tail call that collects the result
; backwards. Recursion is kept for nesting.

; l backwards, in front of tail
(define (c:revappend l tail)
  (if (null? l)
      tail
      (c:revappend (cdr l) (cons (car l) tail))))

(define (c:reverse l) (c:revappend l (quote ())))

; (f x) for each x of l, first to last
(define (c:map f l) (c:map-loop f l (quote ())))

(define (c:map-loop f l done)
  (if (null? l)
      (c:reverse done)
      (let ((x (f (car l))))
        (c:map-loop f (cdr l) (cons x done)))))

; the lists (f x) gives, joined
(define (c:append-map f l) (c:append-map-loop f l (quote ())))

(define (c:append-map-loop f l done)
  (if (null? l)
      (c:reverse done)
      (let ((x (f (car l))))
        (c:append-map-loop f (cdr l) (c:revappend x done)))))

; the n numbers from "from" on
(define (c:range from n) (c:range-loop from (+ from n) (quote ())))

(define (c:range-loop from end done)
  (if (< from end)
      (c:range-loop from (- end 1) (cons (- end 1) done))
      done))

; the forms left on standard input
(define (c:read-all) (c:read-loop (quote ())))

(define (c:read-loop done)
  (let ((form (read)))
    (if (eof-object? form)
        (c:reverse done)
        (c:read-loop (cons form done)))))
