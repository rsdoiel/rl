; Run after the compiler, with the compiler's source as input: writes that
; source with every macro use expanded, a form at a time, since write holds at
; most 15872 bytes. Every top-level form of the compiler is a list, so the
; forms need nothing between them.
(define (c:dump forms)
  (if (null? forms)
      #t
      (begin (write (car forms))
        (c:dump (cdr forms)))))
(c:dump (c:expand-program (c:read-all)))
