; The compiler's entry (DR-0022): compile the source left on standard input and
; write the module to standard output. Nothing else belongs in this file, since
; the tests load every file but this one.
(c:emit (c:encode (c:generate (c:analyze-program (c:expand-program (c:read-all))))))
