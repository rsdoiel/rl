; The compiler's entry (DR-0022, DR-0042). The first datum on standard input
; says what the source is, and the source follows. Nothing else belongs in this
; file, since the tests load every file but this one.
;   build    a program: write the Wasm module
;   compile  a module: write its symbol form and then the Wasm module (DR-0040)

(define (c:build)
  (c:emit (c:encode (c:generate (c:analyze-program (c:expand-program (c:read-all)))))))

(define (c:compile)
  (let ((analyzed (c:analyze-module (c:read-all))))
    (write (c:symbol-form analyzed))
    (c:emit (c:encode (c:generate-module analyzed)))))

(define (c:main mode)
  (c:cond ((eq? mode (quote build)) (c:build))
          ((eq? mode (quote compile)) (c:compile))
          (else (c:fail mode (quote bad-mode)))))

(c:main (read))
