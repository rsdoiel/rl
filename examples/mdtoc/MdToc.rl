; MdToc writes the table of contents of a Markdown document.
;
;   rl run MdToc [-depth N] [-o FILE] [FILE.md]
;
; It reads FILE.md, or standard input when no file is named, and writes to the
; file -o names, or to standard output. -depth N leaves out headings deeper
; than level N (1 to 6; all by default).
(module MdToc
  (import Toc Io Os Strings Fmt)
  ; Options is what the command line asks for: a depth, and the names of the
  ; input and output files, #f for the standard streams.
  (record Options depth input output)
  ; usage explains the command line on standard error and exits with 2.
  (define (usage)
    (begin (Io.write-line (Io.stderr)
                          "usage: MdToc [-depth N] [-o FILE] [FILE.md]")
      (Os.exit 2)))
  ; depth-in checks that n, from Strings.parse-int, is a level from 1 to 6.
  (define (depth-in n) (if (and n (>= n 1) (<= n 6)) n (usage)))
  ; parse reads the command line into opts, an Options record.
  (define (parse args opts)
    (cond ((null? args) opts)
          ((and (equal? (car args) "-depth") (pair? (cdr args)))
           (set-Options-depth! opts
                               (depth-in (Strings.parse-int (car (cdr args)))))
           (parse (cdr (cdr args)) opts))
          ((and (equal? (car args) "-o") (pair? (cdr args)))
           (set-Options-output! opts (car (cdr args)))
           (parse (cdr (cdr args)) opts))
          ((and (null? (cdr args)) (not (Strings.has-prefix (car args) "-")))
           (set-Options-input! opts (car args))
           opts)
          (else (usage))))
  ; fail reports err, an Os.Error, on standard error and exits with code.
  (define (fail err code)
    (begin (Fmt.fprintln (Io.stderr) "MdToc:" err)
      (Os.exit code)))
  ; read-input gives the text of the file named, or of standard input. A file
  ; that cannot be opened ends the program with 66, the sysexits code for
  ; input that cannot be read.
  (define (read-input name)
    (let ((f (if name (Os.open name) (Io.stdin))))
      (cond ((Os.error? f) (fail f 66))
            (name (let ((text (Io.read-text f)))
                    (Io.close f)
                    text))
            (else (Io.read-text f)))))
  ; write-output writes the lines to the file named, or to standard output. A
  ; file that cannot be created ends the program with 73, the sysexits code
  ; for output that cannot be created.
  (define (write-output name lines)
    (let ((f (if name (Os.create name) (Io.stdout))))
      (cond ((Os.error? f) (fail f 73))
            (else (for-each (lambda (line) (Io.write-line f line)) lines)
                  (if name (Io.close f) #t)))))
  (define (main)
    (let* ((opts (parse (Os.args) (make-Options 6 #f #f)))
           (text (read-input (Options-input opts)))
           (lines (Toc.table (Toc.headings text) (Options-depth opts))))
      (write-output (Options-output opts) lines))))
