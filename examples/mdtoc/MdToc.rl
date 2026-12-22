; MdToc writes the table of contents of the Markdown on standard input.
;
;   rl run MdToc [-depth N] < README.md
;
; -depth N leaves out headings deeper than level N (1 to 6; all by default).
(module MdToc
  (import Toc Io Os Strings)
  ; usage explains the command line on standard error and exits with 2.
  (define (usage)
    (begin (Io.write-line (Io.stderr) "usage: MdToc [-depth N] < FILE.md")
      (Os.exit 2)))
  ; depth-in checks that n, from Strings.parse-int, is a level from 1 to 6.
  (define (depth-in n)
    (if n (if (< n 1) (usage) (if (> n 6) (usage) n)) (usage)))
  ; depth-of reads the command line: nothing, or -depth and a number.
  (define (depth-of args)
    (if (null? args)
        6
        (if (Strings.equal (car args) "-depth")
            (if (null? (cdr args))
                (usage)
                (if (null? (cdr (cdr args)))
                    (depth-in (Strings.parse-int (car (cdr args))))
                    (usage)))
            (usage))))
  ; write-lines writes each string on a line of its own.
  (define (write-lines out items)
    (if (null? items)
        #t
        (begin (Io.write-line out (car items))
          (write-lines out (cdr items)))))
  (define (main)
    (let ((depth (depth-of (Os.args))))
      (let ((text (Io.read-text (Io.stdin))))
        (write-lines (Io.stdout) (Toc.table (Toc.headings text) depth))))))
