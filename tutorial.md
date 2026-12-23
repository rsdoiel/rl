# Tutorial: a table of contents for Markdown

This tutorial builds a small, useful program in two modules. `MdToc` reads a
Markdown document and writes its table of contents, a nested list of links to
its headings:

~~~shell
wil run mdtoc/MdToc user_manual.md
~~~

~~~markdown
- [wil User Manual](#wil-user-manual)
  - [Quick Start](#quick-start)
  - [Command Reference](#command-reference)
  - [Concepts](#concepts)
  - [More documentation](#more-documentation)
~~~

Paste the list into the top of a long document and each line jumps to its
section, on GitHub and on a site built with pandoc, which make the same
anchors for these headings.

Along the way it uses records and a method, `cond`, `map` and `filter`, files,
the built-in `Strings`, `Fmt`, `Io` and `Os` modules, tests, and an
application directory. It assumes you
have read [A program in modules](README.md#a-program-in-modules) in the
README. The files are in `examples/`, and a Go test
(`internal/cli/examples_test.go`) runs every step below and checks that each
piece of code shown here is in them.

| File | What it is |
|---|---|
| [examples/toc/Toc.wil](examples/toc/Toc.wil) | the library: finds headings, makes the table |
| [examples/toc/Toc_test.wil](examples/toc/Toc_test.wil) | its tests |
| [examples/mdtoc/MdToc.wil](examples/mdtoc/MdToc.wil) | the program: the command line, input and output |
| [examples/mdtoc/wil.imports](examples/mdtoc/wil.imports) | says where `Toc`'s compiled files are |

Each name links to the file, to read it whole or save a copy. To follow along,
copy the `toc` and `mdtoc` directories, keeping them side by side, and run the
commands below from the directory that holds them.

## The language it uses

wil is a Lisp: a program is lists, a call is `(procedure argument ...)`, and a
loop is a procedure that calls itself in tail position, which wil makes without
growing the stack. Besides `quote`, `if`, `begin`, `lambda`, `define`, `set!`
and `let`, every program has `cond`, `and`, `or` and `let*`, and the list
procedures `map`, `for-each`, `filter`, `reverse`, `member`, `assoc`,
`equal?`, `<=` and `>=`, all as in Scheme. Only `#f` is false: `0` and `""`
are true.

## The Heading record

`Toc` imports `Strings` and `Fmt` and exports two procedures, `headings` and
`table`. Everything else in the module is private to it.

~~~lisp
(module Toc
  (import Strings Fmt)
  (export headings table)
  ; A Heading is one heading of the document: its level (1 to 6), its text, and
  ; the anchor a link to it uses.
  (record Heading level text anchor)
~~~

`(record Heading level text anchor)` defines `make-Heading`, the test
`Heading?`, and for each field a reader and a writer, such as `Heading-text`
and `set-Heading-text!`.

A record can have methods. `Fmt.Stringer` is an interface of the built-in
`Fmt` module with one method, `string`. When a `Heading` has it, `Fmt.sprint`
and `%v` show the heading as a Markdown link instead of `#<Toc.Heading ...>`:

~~~lisp
  (method Heading
          (Fmt.string h)
          (string-append "[" (Heading-text h) "](#" (Heading-anchor h) ")"))
~~~

## Finding a heading

A heading line starts with one to six `#` characters and then a space or a
tab. `count-hashes` steps along the line's bytes with `string-byte-ref` and
stops at the first byte that is not `#` (byte 35). It calls itself in tail
position, so it is a loop:

~~~lisp
  (define (count-hashes line i)
    (if (and (< i (string-length line)) (= (string-byte-ref line i) 35))
        (count-hashes line (+ i 1))
        i))
~~~

`and` stops at the first false test, so `string-byte-ref` is never asked for a
byte past the end. `heading-level` checks the rest:

~~~lisp
  (define (heading-level line)
    (let ((n (count-hashes line 0)))
      (if (and (<= 1 n)
               (<= n 6)
               (< n (string-length line))
               (blank? (string-byte-ref line n)))
          n
          0)))
~~~

`heading-text` takes what follows the `#`s with `Strings.sub` (a start and an
end, in bytes), trims it, and drops a closing sequence, the `##` in
`## Title ##`. `cond` takes the first clause whose test is true:

~~~lisp
  (define (strip-closing s)
    (let ((i (closing-start s (string-length s))))
      (cond ((= i (string-length s)) s)
            ((= i 0) "")
            ((blank? (string-byte-ref s (- i 1)))
             (Strings.trim-space (Strings.sub s 0 i)))
            (else s))))
~~~

`heading` puts the parts together. It gives a `Heading`, or `#f` when the line
is not a heading.

~~~lisp
  (define (heading line seen)
    (let ((level (heading-level line)))
      (if (= level 0)
          #f
          (let ((text (heading-text line level)))
            (if (= (string-length text) 0)
                #f
                (make-Heading level text (unique (anchor text) seen 0)))))))
~~~

## Anchors

The anchor of `Working on a module: test, vet and fmt` is
`working-on-a-module-test-vet-and-fmt`: lower case, spaces to `-`, other
punctuation dropped, as GitHub makes them. `Strings.runes` gives the text's
code points as a list of numbers. `map` turns each space (32) into `-` (45),
and `filter` keeps what an anchor may hold. `let*` binds `runes` before
`dashed`, which uses it:

~~~lisp
  (define (anchor text)
    (let* ((runes (Strings.runes (Strings.to-lower text)))
           (dashed (map (lambda (r) (if (= r 32) 45 r)) runes)))
      (Strings.from-runes (filter keep-rune? dashed))))
~~~

~~~lisp
  (define (keep-rune? r)
    (or (and (>= r 97) (<= r 122))
        (and (>= r 48) (<= r 57))
        (= r 45)
        (= r 95)
        (and (> r 127) (not (and (>= r 8192) (<= r 8303))))))
~~~

Two headings with the same text need different anchors, so the second
`## Example` becomes `example-1`. `unique` tries `a`, then `a-1`, `a-2` and so
on, until `member` does not find it in `seen`:

~~~lisp
  (define (unique a seen n)
    (let ((candidate (if (= n 0) a (string-append a "-" (Strings.from-int n)))))
      (if (member candidate seen) (unique a seen (+ n 1)) candidate)))
~~~

## Walking the lines

`headings` splits the text into lines and hands them to `collect`. Nothing is
assigned. Everything `collect` must remember between lines is an argument of
the next call: `fence`, the fence of the code block it is in (or `#f`); `seen`,
the anchors so far; and `found`, the headings so far, last first. A `#` line
inside a fenced code block is a shell comment, not a heading, so `collect`
skips lines until the closing fence.

~~~lisp
  (define (collect lines fence seen found)
    (if (null? lines)
        (reverse found)
        (let* ((line (car lines))
               (rest (cdr lines))
               (h (if fence #f (heading line seen))))
          (cond (fence (collect rest
                                (if (closes? line fence) #f fence)
                                seen
                                found))
                ((fence-of line) (collect rest (fence-of line) seen found))
                (h (collect rest
                            #f
                            (cons (Heading-anchor h) seen)
                            (cons h found)))
                (else (collect rest #f seen found))))))
~~~

~~~lisp
  (define (headings text)
    (collect (Strings.split text "\n") #f (quote ()) (quote ())))
~~~

Consing each heading onto `found` puts the last one first, so at the end
`reverse` turns the list around.

## Writing the table

`table` keeps the headings no deeper than `depth`, finds the top level among
them, and makes each a list item, indented two spaces for each level below the
top one. The link itself comes from the `Fmt.string` method, through
`Fmt.sprint`:

~~~lisp
  (define (table hs depth)
    (let* ((kept (filter (lambda (h) (<= (Heading-level h) depth)) hs))
           (level (top kept 6)))
      (map (lambda (h) (string-append (indent h level) "- " (Fmt.sprint h)))
           kept))))
~~~

## Testing the library

`toc/Toc_test.wil` is compiled together with `Toc`, so its tests can call the
private procedures too. `expect` compares with `equal?`, which compares
strings by their bytes and lists element by element:

~~~lisp
  (define (expect t what got want)
    (if (equal? got want)
        #t
        (Test.error t (Fmt.sprintf "%s: got %v, want %v" what got want))))
~~~

A document is written as a list of lines:

~~~lisp
  (define (test-table t)
    (expect-toc t
                (list "# Guide"
                      ""
                      "Some text."
                      ""
                      "## Install"
                      "## Use it ##"
                      "### Options")
                6
                (list "- [Guide](#guide)"
                      "  - [Install](#install)"
                      "  - [Use it](#use-it)"
                      "    - [Options](#options)")))
~~~

Other tests cover anchors, closing sequences, `-depth`, a document whose top
level is 2, code blocks and repeated headings. Run them from the directory that
holds `toc` and `mdtoc`:

~~~shell
wil test -v toc
~~~

## The program

`MdToc` imports `Toc` and four built-in modules:

~~~text
wil run MdToc [-depth N] [-o FILE] [FILE.md]
~~~

It reads `FILE.md`, or standard input when no file is named, and writes to the
file `-o` names, or to standard output. A record holds what the command line
asks for, `#f` standing for a standard stream:

~~~lisp
  (record Options depth input output)
~~~

`Os.args` is the command line after the program's name, a list of strings.
`parse` reads it into an `Options` record with the writers the record defines,
such as `set-Options-depth!`. A clause of `cond` may hold several forms, done
in order. Anything it does not understand is a usage error: the program says so
on standard error and exits with 2, as `wil` itself does for a wrong command
line.

~~~lisp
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
~~~

## Reading and writing files

`(Os.open name)` opens a file for reading and gives an `Io.File`, the same kind
of value as `(Io.stdin)`, so `Io.read-text` reads either. When the file cannot
be opened, `Os.open` does not stop the program: it gives an `Os.Error`, and
`Os.error?` tells the two apart. The program decides what to do. `MdToc` writes
the error, which prints as Go's message, and exits with 66, the code `sysexits`
gives input that cannot be read. A file it opened it closes with `Io.close`.

~~~lisp
  (define (read-input name)
    (let ((f (if name (Os.open name) (Io.stdin))))
      (cond ((Os.error? f) (fail f 66))
            (name (let ((text (Io.read-text f)))
                    (Io.close f)
                    text))
            (else (Io.read-text f)))))
~~~

~~~lisp
  (define (fail err code)
    (begin (Fmt.fprintln (Io.stderr) "MdToc:" err)
      (Os.exit code)))
~~~

`(Os.create name)` creates a file, or empties one that exists, for writing.
`for-each` writes each line of the table with `Io.write-line`; it is `map` for
what the procedure does, not for a list of results. A file that cannot be
created ends the program with 73.

~~~lisp
  (define (write-output name lines)
    (let ((f (if name (Os.create name) (Io.stdout))))
      (cond ((Os.error? f) (fail f 73))
            (else (for-each (lambda (line) (Io.write-line f line)) lines)
                  (if name (Io.close f) #t)))))
~~~

A file left open is closed when the program ends, and nothing written is lost,
but closing what you open is a good habit: a program that runs for a long time
can run out of files.

`main` reads the steps in order with `let*`: the options, the text, the table.

~~~lisp
  (define (main)
    (let* ((opts (parse (Os.args) (make-Options 6 #f #f)))
           (text (read-input (Options-input opts)))
           (lines (Toc.table (Toc.headings text) (Options-depth opts))))
      (write-output (Options-output opts) lines))))
~~~

`mdtoc/wil.imports` says where `Toc`'s compiled files are. The built-in modules
need no entry.

~~~lisp
(imports (Toc "../toc"))
~~~

## Compile, run and build

From `examples/`, compile the library before the program that imports it, then
run the program on a document:

~~~shell
wil compile toc/Toc.wil
wil compile mdtoc/MdToc.wil
wil run mdtoc/MdToc ../README.md
wil run mdtoc/MdToc -depth 1 ../README.md    # - [WAT Implemented Lisp](#wat-implemented-lisp)
wil run mdtoc/MdToc -depth 2 -o toc.md ../user_manual.md
wil run mdtoc/MdToc missing.md               # MdToc: open missing.md: no such file or directory, exit status 66
wil run mdtoc/MdToc -depth 0 ../README.md    # usage: ..., exit status 2
~~~

With no file named, it reads standard input, so it works in a pipeline too:

~~~shell
cat ../CHANGES.md | wil run mdtoc/MdToc -depth 2
~~~

`wil build` writes an application directory holding `MdToc` and `Toc`, which
runs from anywhere:

~~~shell
wil build -o mdtoc-app mdtoc/MdToc.wil
wil run mdtoc-app ../CHANGES.md
~~~

## Things to try

- Setext headings, a line of text underlined with `===` or `---`, are not
  found. Add them to `collect`: it needs the line before, as another argument.
- Add `-from N` to leave out headings above level `N`, such as the document's
  title.
- A heading that holds a link, `## [wil](https://...)`, gets an anchor with the
  address in it. Drop the `(...)` part before making the anchor.
- pandoc keeps the dots in a heading's anchor (`v0.0.1-2026-12-21`), where
  GitHub drops them (`v001--2026-12-21`). Add `-pandoc` for pandoc's anchors.
- `collect` ends a code block at any line that starts with the same three
  characters. CommonMark wants a closing fence at least as long as the
  opening one. Keep the whole fence in `fence` and compare lengths.
- Write the tests first for each of these, in `Toc_test.wil`.
