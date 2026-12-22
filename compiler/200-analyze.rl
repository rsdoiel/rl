; Pass 2, analyze. (c:analyze-program forms) takes what pass 1 gives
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
(define c:procs (quote ())) ; (number . procedure)
(define c:nprocs 0)
(define c:nlocals 0) ; of the procedure being analyzed
(define c:boxed (quote ())) ; its locals that are held in a box
(define c:unspecified (if #f #f))
(define c:module-name #f) ; of the module being analyzed
(define c:record-types (quote ())) ; its (Name (key k) (fields f ...)), see c:type-entry

; the primitives that may be called directly: (name least most), where -1 is
; any number. apply and eval are always ordinary calls.
(define c:arity
  (quote ((+ 2 2) (- 2 2) (* 2 2) (quotient 2 2) (remainder 2 2) (= 2 2) (< 2 2)
          (> 2 2) (cons 2 2) (eq? 2 2) (car 1 1) (cdr 1 1) (null? 1 1)
          (pair? 1 1) (number? 1 1) (symbol? 1 1) (not 1 1)
          (make-bytevector 1 2) (bytevector-length 1 1) (bytevector-u8-ref 2 2)
          (bytevector-u8-set! 3 3) (bitwise-and 2 2) (bitwise-or 2 2)
          (bitwise-xor 2 2) (arithmetic-shift 2 2) (list 0 -1) (length 1 1)
          (append 0 -1) (bytevector? 1 1) (symbol->bytevector 1 1) (read 0 0)
          (eof-object? 1 1) (write-bytevector 1 1) (write 1 1) (write-error 1 1)
          (%make-record 2 2) (%record-ref 3 3) (%record-set! 4 4)
          (%record-is 2 2) (%method-define 3 3) (%method-find 2 2)
          (%method-has 2 2) (string? 1 1) (string-length 1 1)
          (string-byte-ref 2 2) (string-append 0 -1) (string->bytevector 1 1)
          (bytevector->string 1 1) (write-string 1 1)
          (bytevector->symbol 1 1))))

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

(define (c:boolean-or-nil? v) (c:or (null? v) (c:or (eq? v #t) (eq? v #f))))

; can v be built again from what a module holds?
(define (c:data? v)
  (c:cond ((number? v) #t)
          ((symbol? v) #t)
          ((string? v) #t)
          ((pair? v) (c:and (c:data? (car v)) (c:data? (cdr v))))
          (else (c:boolean-or-nil? v))))

; a value that stands for itself; form is shown if it cannot be kept
(define (c:literal v form)
  (c:cond ((c:or (number? v) (c:boolean-or-nil? v)) (list (quote imm) v))
          ((eq? v c:unspecified) (list (quote unspecified)))
          ((c:data? v) (c:constant v))
          (else (c:fail form (quote bad-constant)))))

; Names in a form that pass 1 has expanded

(define (c:param-names params) (c:names-loop params (quote ())))

(define (c:names-loop params done)
  (c:cond ((null? params) (c:reverse done))
          ((pair? params) (c:names-loop (cdr params) (cons (car params) done)))
          (else (c:reverse (cons params done)))))

(define (c:binding-names bindings) (c:map (lambda (b) (car b)) bindings))

(define (c:binding-values bindings) (c:map (lambda (b) (car (cdr b))) bindings))

; found, followed by the names form uses that are not in bound
(define (c:free form bound found)
  (c:cond ((symbol? form)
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
                        (c:free-list (c:binding-values (car (cdr form)))
                                     bound
                                     found)))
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
  (c:cond ((not (pair? form)) #f)
          ((eq? (car form) (quote quote)) #f)
          ((eq? (car form) (quote set!))
           (c:or (eq? name (car (cdr form)))
                 (c:sets? name (car (cdr (cdr form))))))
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
  (let ((n c:nlocals) (boxed (c:sets-any? name body)))
    (set! c:nlocals (+ n 1))
    (if boxed (set! c:boxed (append c:boxed (list n))) #f)
    (list name (list (quote local) n) boxed)))

(define (c:bind-all names body)
  (c:map (lambda (name) (c:bind name body)) names))

; later entries go in front, so the last of a repeated name wins
(define (c:extend entries env)
  (if (null? entries) env (c:extend (cdr entries) (cons (car entries) env))))

; Expressions

(define (c:analyze form env)
  (c:cond ((symbol? form) (c:variable form env))
          ((not (pair? form)) (c:literal form form))
          (else (c:analyze-pair form (car form) env))))

(define (c:variable name env)
  (let ((entry (c:assq name env)))
    (if entry (c:use entry) (list (quote global) (c:global name)))))

(define (c:analyze-pair form head env)
  (c:cond ((eq? head (quote quote)) (c:literal (car (cdr form)) form))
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
  (c:map (lambda (form) (c:analyze form env)) forms))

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

; a set! local is always boxed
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

(define (c:let-pairs entries values) (c:pair-loop entries values (quote ())))

(define (c:pair-loop entries values done)
  (if (null? entries)
      (c:reverse done)
      (let ((pair (list (car (cdr (c:entry-ref (car entries)))) (car values))))
        (c:pair-loop (cdr entries) (cdr values) (cons pair done)))))

(define (c:application form head env)
  (c:cond ((eq? head (quote %type)) (c:analyze-type form))
          ((c:generic-head? head) (c:analyze-generic form env))
          ((c:direct? head (length (cdr form)) env)
           (cons (quote prim) (cons head (c:analyze-list (cdr form) env))))
          (else (cons (quote call) (c:analyze-list form env)))))

; (%type (quote Name)), which pass 1 wrote for (record Name ...), is the
; call of make_type on the qualified name Module.Name and the layout key
(define (c:analyze-type form)
  (let ((name (car (cdr (car (cdr form))))))
    (let ((entry (c:assq name c:record-types)))
      (if entry
          (list (quote prim)
                (quote %type)
                (c:literal (c:sym c:module-name "." name) form)
                (list (quote imm) (car (cdr (car (cdr entry))))))
          (c:fail form (quote no-such-record))))))

(define (c:generic-head? head)
  (c:or (eq? head (quote %method-find))
        (c:or (eq? head (quote %method-has))
              (eq? head (quote %method-define)))))

; (%method-find (quote m) ...) names the generic in full: m as written when it
; has a dot, else Module.m. The table of methods is keyed by that symbol.
(define (c:analyze-generic form env)
  (cons (quote prim)
        (cons (car form)
              (c:analyze-list (cons (list (quote quote)
                                          (c:qualify (car (cdr (car (cdr form))))))
                                    (cdr (cdr form)))
                              env))))

(define (c:qualify generic)
  (if (c:dot? (symbol->bytevector generic) 0)
      generic
      (c:sym c:module-name "." generic)))

; the position of the first dot of bytes at or after i, or #f
(define (c:dot-index bytes i)
  (c:cond ((not (< i (bytevector-length bytes))) #f)
          ((= (bytevector-u8-ref bytes i) 46) i)
          (else (c:dot-index bytes (+ i 1)))))

; the bytes from i up to end, as a symbol
(define (c:slice-sym bytes i end)
  (let ((out (make-bytevector (- end i))))
    (c:copy-slice bytes out i end 0)
    (bytevector->symbol out)))

(define (c:copy-slice from out i end at)
  (if (< i end)
      (begin (bytevector-u8-set! out at (bytevector-u8-ref from i))
        (c:copy-slice from out (+ i 1) end (+ at 1)))
      #f))

; the interfaces clause of a symbol file, or ()
(define (c:interfaces-of file)
  (let ((clause (c:assq (quote interfaces) (cdr file))))
    (if clause (cdr clause) (quote ()))))

; the argument count the interfaces give method m, or #f
(define (c:method-argc interfaces m)
  (c:cond ((null? interfaces) #f)
          ((c:assq m (cdr (car interfaces)))
           (car (cdr (c:assq m (cdr (car interfaces))))))
          (else (c:method-argc (cdr interfaces) m))))

; the argument count of generic g, written as in a method form: Module.m for
; the generic of an import, or m for one of this module. #f if there is none.
(define (c:generic-argc g own files imports)
  (let ((bytes (symbol->bytevector g)))
    (let ((dot (c:dot-index bytes 0)))
      (c:cond ((not dot) (c:method-argc own g))
              ((c:memq (c:slice-sym bytes 0 dot) imports)
               (c:method-argc (c:interfaces-of (c:symbol-file (c:slice-sym bytes
                                                                           0
                                                                           dot)
                                                              files))
                              (c:slice-sym bytes
                                           (+ dot 1)
                                           (bytevector-length bytes))))
              (else #f)))))

; each method (generic type argc) of the module has a generic and the same count
(define (c:check-methods methods own files imports)
  (c:cond ((null? methods) #t)
          (else (let ((argc (c:generic-argc (car (car methods))
                                            own
                                            files
                                            imports)))
                  (c:cond ((not argc)
                           (c:fail (car (car methods)) (quote unknown-method)))
                          ((not (= argc (car (cdr (cdr (car methods))))))
                           (c:fail (car (car methods)) (quote method-arity)))
                          (else (c:check-methods (cdr methods)
                                                 own
                                                 files
                                                 imports)))))))

; the generics that methods take from imports, written in full, so that an
; import used only so is used
(define (c:imported-generics methods)
  (c:cond ((null? methods) (quote ()))
          ((c:dot-index (symbol->bytevector (car (car methods))) 0)
           (cons (car (car methods)) (c:imported-generics (cdr methods))))
          (else (c:imported-generics (cdr methods)))))

; a record's entry in the symbol form: its layout key hashes the field names
(define (c:type-entry record)
  (list (car record)
        (list (quote key) (c:hash-datum 0 (car (cdr record))))
        (cons (quote fields) (car (cdr record)))))

; A call to a primitive is direct unless its name is bound locally or the
; source defines or sets it.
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
(define (c:captured names env) (c:captured-loop names env (quote ())))

(define (c:captured-loop names env done)
  (if (null? names)
      (c:reverse done)
      (let ((entry (c:assq (car names) env)))
        (c:captured-loop (cdr names) env (if entry (cons entry done) done)))))

; the same variables as seen from inside: (free i)
(define (c:inside entries i) (c:inside-loop entries i (quote ())))

(define (c:inside-loop entries i done)
  (if (null? entries)
      (c:reverse done)
      (let ((entry (list (car (car entries))
                         (list (quote free) i)
                         (c:entry-boxed (car entries)))))
        (c:inside-loop (cdr entries) (+ i 1) (cons entry done)))))

(define (c:refs entries) (c:map c:entry-ref entries))

(define (c:required params) (c:count-params params 0))

(define (c:count-params params n)
  (if (pair? params) (c:count-params (cdr params) (+ n 1)) n))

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
                          (list (c:required params)
                                (c:rest? params)
                                c:nlocals
                                c:boxed
                                (length captured)
                                node))
                    c:procs))))
    (set! c:nlocals nlocals)
    (set! c:boxed boxed)
    (cons (quote closure) (cons number (c:refs captured)))))

(define (c:proc-list)
  (c:map (lambda (i) (cdr (c:assq i c:procs))) (c:range 0 c:nprocs)))

; The top level

(define (c:analyze-top form)
  (c:cond ((not (pair? form)) (c:analyze form (quote ())))
          ((eq? (car form) (quote define))
           (list (quote define)
                 (c:global (car (cdr form)))
                 (c:analyze (car (cdr (cdr form))) (quote ()))))
          ; the module installs the macro with the runtime's eval, whatever the
          ; program calls eval
          ((eq? (car form) (quote define-macro))
           (list (quote prim) (quote eval) (c:literal form form)))
          (else (c:analyze form (quote ())))))

(define (c:analyze-tops forms) (c:map c:analyze-top forms))

(define (c:analyze-program forms)
  (let ((nodes (c:analyze-tops forms)))
    (list (quote program)
          c:globals
          c:constants
          (c:proc-list)
          (cons c:nlocals (cons c:boxed nodes)))))

; A module. (c:analyze-module forms) takes the source: the symbol files of the
; imports, each a (symbols name (key k) (imports ...) (exports entry ...)), and
; then the module. It gives
;   (module name (key k) (imports (name key) ...) (exports entry ...)
;     (own name ...) program clauses)
; An entry is (name), (name n) or (name n rest): a variable, or a procedure of n
; arguments, at least n with rest. main, if the module defines it, is private
; and a procedure of no arguments. own is what the module defines; the other
; globals of program are primitives and imports.

(define (c:analyze-module forms) (c:module-symbols forms (quote ())))

(define (c:module-symbols forms files)
  (if (c:clause? forms (quote symbols))
      (c:module-symbols (cdr forms) (cons (cdr (car forms)) files))
      (c:analyze-parts (cdr (c:expand-module forms)) files)))

; parts are pass 1's: name imports exports definitions init
(define (c:analyze-parts parts files)
  (let ((name (car parts))
        (imports (car (cdr parts)))
        (exports (car (cdr (cdr parts))))
        (defs (car (cdr (cdr (cdr parts)))))
        (init (car (cdr (cdr (cdr (cdr parts))))))
        (declared (car (cdr (cdr (cdr (cdr (cdr parts))))))))
    (c:analyze-declared name
                        imports
                        exports
                        defs
                        init
                        (car declared)
                        (car (cdr declared))
                        (car (cdr (cdr declared)))
                        files)))

(define (c:analyze-declared name
                            imports
                            exports
                            defs
                            init
                            records
                            methods
                            interfaces
                            files)
  (let ((own (c:map (lambda (d) (car (cdr d))) defs))
        (used (c:map (lambda (i) (c:symbol-file i files)) imports))
        (types (c:map c:type-entry records)))
    (set! c:module-name name)
    (set! c:record-types types)
    (c:check-definitions own)
    (c:check-methods methods interfaces used imports)
    (c:check-main own exports defs)
    (let ((program (c:analyze-program (c:revappend (c:reverse defs) init))))
      (c:check-set c:assigned own used)
      (c:check-globals (car (cdr program)) own used)
      (c:check-used used
                    (append (car (cdr program)) (c:imported-generics methods)))
      (let ((entries (c:map (lambda (e) (c:export-entry e defs)) exports)))
        (list (quote module)
              name
              (list (quote key)
                    (c:interface-key name
                                     (append entries
                                             (c:clauses types interfaces))))
              (cons (quote imports) (c:map c:import-key used))
              (cons (quote exports) entries)
              (cons (quote own) own)
              program
              (c:clauses types interfaces))))))

; the types and interfaces clauses of the symbol form, which the interface key
; hashes too, each only when there is something in it
(define (c:clauses types interfaces)
  (append (if (null? types) (quote ()) (list (cons (quote types) types)))
          (if (null? interfaces)
              (quote ())
              (list (cons (quote interfaces) interfaces)))))

; The symbol form of an analyzed module: what an importer's
; pass 2 reads ahead of its own module. It is
;   (symbols name (key k) (imports (name key) ...) (exports entry ...))
(define (c:symbol-form module)
  (append (list (quote symbols)
                (car (cdr module))
                (car (cdr (cdr module)))
                (car (cdr (cdr (cdr module))))
                (car (cdr (cdr (cdr (cdr module))))))
          (car (cdr (cdr (cdr (cdr (cdr (cdr (cdr module))))))))))

(define (c:symbol-file name files)
  (c:cond ((null? files) (c:fail name (quote no-symbol-file)))
          ((eq? name (car (car files))) (car files))
          (else (c:symbol-file name (cdr files)))))

(define (c:clause file word) (cdr (c:assq word (cdr file))))

(define (c:import-key file) (list (car file) (car (c:clause file (quote key)))))

(define (c:export-entry name defs)
  (let ((value (car (cdr (cdr (c:definition name defs))))))
    (c:cond ((not (pair? value)) (list name))
            ((not (eq? (car value) (quote lambda))) (list name))
            (else (let ((params (car (cdr value))))
                    (if (c:rest? params)
                        (list name (c:required params) (quote rest))
                        (list name (c:required params))))))))

; main is private and takes no arguments
(define (c:check-main own exports defs)
  (if (c:memq (quote main) own)
      (begin (if (c:memq (quote main) exports)
                 (c:fail (quote main) (quote main-exported))
                 #f)
        (c:check-main-form (car (cdr (cdr (c:definition (quote main) defs))))))
      #f))

(define (c:check-main-form value)
  (if (c:and (pair? value)
             (c:and (eq? (car value) (quote lambda)) (null? (car (cdr value)))))
      #t
      (c:fail (quote main) (quote bad-main))))

(define (c:definition name defs)
  (if (eq? name (car (cdr (car defs))))
      (car defs)
      (c:definition name (cdr defs))))

; The names a module may use

(define (c:check-definitions own)
  (c:cond ((null? own) #t)
          ((c:dot? (symbol->bytevector (car own)) 0)
           (c:fail (car own) (quote dot-in-definition)))
          (else (c:check-definitions (cdr own)))))

(define (c:dot? bytes i)
  (c:cond ((not (< i (bytevector-length bytes))) #f)
          ((= (bytevector-u8-ref bytes i) 46) #t)
          (else (c:dot? bytes (+ i 1)))))

; is name "Module.export" for one of the symbol files? rl cannot make a symbol
; from bytes, so it is the bytes that are compared.
(define (c:imported? name files)
  (c:cond ((null? files) #f)
          ((c:exported? (symbol->bytevector name)
                        (symbol->bytevector (car (car files)))
                        (c:clause (car files) (quote exports)))
           #t)
          (else (c:imported? name (cdr files)))))

(define (c:exported? name module entries)
  (c:cond ((null? entries) #f)
          ((c:full? name module (symbol->bytevector (car (car entries)))) #t)
          (else (c:exported? name module (cdr entries)))))

(define (c:full? name module export)
  (let ((m (bytevector-length module)))
    (c:cond ((not (= (bytevector-length name)
                     (+ m (+ 1 (bytevector-length export)))))
             #f)
            ((not (= (bytevector-u8-ref name m) 46)) #f)
            (else (c:and (c:same? module name 0 0)
                         (c:same? export name 0 (+ m 1)))))))

; are the bytes of part, from i on, those of whole from at on?
(define (c:same? part whole i at)
  (c:cond ((not (< i (bytevector-length part))) #t)
          ((not (= (bytevector-u8-ref part i) (bytevector-u8-ref whole at))) #f)
          (else (c:same? part whole (+ i 1) (+ at 1)))))

(define (c:check-set names own files)
  (c:cond ((null? names) #t)
          ((c:memq (car names) own) (c:check-set (cdr names) own files))
          ((c:imported? (car names) files)
           (c:fail (car names) (quote set-of-import)))
          ((c:memq (car names) c:primitive-names)
           (c:fail (car names) (quote set-of-primitive)))
          (else (c:fail (car names) (quote unknown-name)))))

(define (c:check-globals names own files)
  (c:cond ((null? names) #t)
          ((c:memq (car names) own) (c:check-globals (cdr names) own files))
          ((c:memq (car names) c:primitive-names)
           (c:check-globals (cdr names) own files))
          ((c:imported? (car names) files)
           (c:check-globals (cdr names) own files))
          (else (c:fail (car names) (quote unknown-name)))))

; An import the code never references is an error. A reference is a
; global named Module.export; a name in a quoted form is data and not one.
(define (c:check-used files names)
  (c:cond ((null? files) #t)
          ((c:uses? (car files) names) (c:check-used (cdr files) names))
          (else (c:fail (car (car files)) (quote unused-import)))))

(define (c:uses? file names)
  (c:cond ((null? names) #f)
          ((c:imported? (car names) (list file)) #t)
          (else (c:uses? file (cdr names)))))

; The interface key: a hash of the bytes of (name entry ...) as write
; shows it. rl cannot write into a bytevector, so the bytes are taken one piece
; at a time.

(define (c:hash-byte h b) (remainder (+ (* h 257) b) 2147483647))

(define (c:hash-bytes h bytes i)
  (if (< i (bytevector-length bytes))
      (c:hash-bytes (c:hash-byte h (bytevector-u8-ref bytes i)) bytes (+ i 1))
      h))

(define (c:hash-datum h x)
  (c:cond ((symbol? x) (c:hash-bytes h (symbol->bytevector x) 0))
          ((number? x) (c:hash-number h x))
          ((null? x) (c:hash-byte (c:hash-byte h 40) 41))
          (else (c:hash-tail (c:hash-datum (c:hash-byte h 40) (car x))
                             (cdr x)))))

(define (c:hash-tail h l)
  (if (null? l)
      (c:hash-byte h 41)
      (c:hash-tail (c:hash-datum (c:hash-byte h 32) (car l)) (cdr l))))

; n is not negative
(define (c:hash-number h n)
  (c:hash-byte (if (< n 10) h (c:hash-number h (quotient n 10)))
               (+ 48 (remainder n 10))))

(define (c:interface-key name entries) (c:hash-datum 0 (cons name entries)))
