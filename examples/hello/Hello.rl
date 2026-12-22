; Hello is a program module: it has a main, and imports Greet and Os.
(module Hello
  (import Greet Os)
  ; greet-all writes a greeting for each name, one to a line.
  (define (greet-all names)
    (if (null? names)
        #t
        (begin (write-string (Greet.greeting (car names)))
          (write-string "\n")
          (greet-all (cdr names)))))
  (define (main)
    (let ((names (Os.args)))
      (greet-all (if (null? names) (list "world") names)))))
