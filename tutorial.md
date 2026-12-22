# Tutorial: a table of contents for Markdown

This tutorial builds a small, useful program in two modules. `MdToc` reads a
Markdown document on standard input and writes its table of contents, a nested
list of links to its headings:

~~~shell
rl run mdtoc/MdToc < user_manual.md
~~~

~~~markdown
- [rl User Manual](#rl-user-manual)
  - [Quick Start](#quick-start)
  - [Command Reference](#command-reference)
  - [Concepts](#concepts)
  - [More documentation](#more-documentation)
~~~

Paste the list into the top of a long document and each line jumps to its
section, on GitHub and on a site built with pandoc, which make the same
anchors for these headings.

Along the way it uses a record with a method, the built-in `Strings`, `Fmt`,
`Io` and `Os` modules, tests, and an application directory. It assumes you
have read [A program in modules](README.md#a-program-in-modules) in the
README. The files are in `examples/`, and a Go test
(`internal/cli/examples_test.go`) runs every step below and checks that each
piece of code shown here is in them.

~~~text
examples/
  toc/Toc.rl           the library: finds headings, makes the table
  toc/Toc_test.rl      its tests
  mdtoc/MdToc.rl       the program: the command line, input and output
  mdtoc/rl.imports     says where Toc's compiled files are
~~~

## A small core

rl's core language is small on purpose. A module has `quote`, `if`, `begin`,
`lambda`, `define`, `set!`, `let` and `define-macro`, and primitives such as
`car`, `cons`, `<`, `>`, `=`, `string-append` and `string-byte-ref`. There is
no `cond`, `and`, `or`, `<=` or `map` yet. The program below writes what it
needs as small procedures of its own, which is also a fair way to learn the
language. A loop is a procedure that calls itself in tail position; rl makes
those calls without growing the stack.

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
tab. `count-hashes` steps along the line's bytes with `string-byte-ref`, and
stops at the first byte that is not `#` (byte 35). It calls itself in tail
position, so it is a loop:

~~~lisp
  (define (count-hashes line i)
    (if (< i (string-length line))
        (if (= (string-byte-ref line i) 35) (count-hashes line (+ i 1)) i)
        i))
~~~

With no `<=` and no `and`, a range check is a procedure of its own and
the conditions nest:

~~~lisp
  (define (between? n lo hi) (if (< n lo) #f (not (> n hi))))
~~~

~~~lisp
  (define (heading-level line)
    (let ((n (count-hashes line 0)))
      (if (between? n 1 6)
          (if (< n (string-length line))
              (if (blank? (string-byte-ref line n)) n 0)
              0)
          0)))
~~~

`heading-text` takes what follows the `#`s with `Strings.sub` (a start and an
end, in bytes), trims it, and drops a closing sequence, the `##` in
`## Title ##`. `heading` puts the parts together. It gives a `Heading`, or
`#f` when the line is not a heading. Only `#f` is false in rl: `0` and `""` are
true.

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
punctuation dropped. `Strings.runes` gives the text's code points as a list of
numbers, `anchor-runes` builds a new list from them, and `Strings.from-runes`
turns it back into a string:

~~~lisp
  (define (anchor-runes rs)
    (if (null? rs)
        (quote ())
        (let ((r (car rs)) (rest (anchor-runes (cdr rs))))
          (if (= r 32) (cons 45 rest) (if (keep-rune? r) (cons r rest) rest)))))
~~~

~~~lisp
  (define (anchor text)
    (Strings.from-runes (anchor-runes (Strings.runes (Strings.to-lower text)))))
~~~

Two headings with the same text need different anchors, so the second
`## Example` becomes `example-1`. `unique` tries `a`, then `a-1`, `a-2` and so
on, until it finds one not in `seen`:

~~~lisp
  (define (unique a seen n)
    (let ((candidate (if (= n 0) a (string-append a "-" (Strings.from-int n)))))
      (if (member? candidate seen) (unique a seen (+ n 1)) candidate)))
~~~

## Walking the lines

`headings` splits the text into lines and hands them to `collect`. Nothing is
assigned. Everything `collect` must remember between lines is an argument of
the next call: `fence`, the fence of the code block it is in (or `#f`); `seen`,
the anchors so far; and `found`, the headings so far. A `#` line inside a
fenced code block is a shell comment, not a heading, so `collect` skips lines
until the closing fence.

~~~lisp
  (define (collect lines fence seen found)
    (if (null? lines)
        (reverse-onto found (quote ()))
        (let ((line (car lines)) (rest (cdr lines)))
          (if fence
              (collect rest
                       (if (Strings.has-prefix (Strings.trim-space line) fence)
                           #f
                           fence)
                       seen
                       found)
              (let ((opens (fence-of line)))
                (if opens
                    (collect rest opens seen found)
                    (let ((h (heading line seen)))
                      (if h
                          (collect rest
                                   #f
                                   (cons (Heading-anchor h) seen)
                                   (cons h found))
                          (collect rest #f seen found)))))))))
~~~

~~~lisp
  (define (headings text)
    (collect (Strings.split text "\n") #f (quote ()) (quote ())))
~~~

Consing each heading onto `found` puts the last one first, so at the end
`reverse-onto` turns the list around.

## Writing the table

`table` keeps the headings no deeper than `depth`, finds the top level among
them, and writes each as a list item. Each item is indented two spaces for each
level below the top one. The link itself comes from the `Fmt.string` method,
through `Fmt.sprint`:

~~~lisp
  (define (lines hs level)
    (if (null? hs)
        (quote ())
        (cons (string-append (indent (car hs) level) "- " (Fmt.sprint (car hs)))
              (lines (cdr hs) level))))
~~~

~~~lisp
  (define (table hs depth)
    (let ((kept (keep hs depth))) (lines kept (top kept 6)))))
~~~

## Testing the library

`toc/Toc_test.rl` is compiled together with `Toc`, so its tests can call the
private procedures too. Its helpers turn a document written as a list of lines
into a table of contents and compare the result with the lines expected:

~~~lisp
  (define (toc doc depth) (table (headings (Strings.join doc "\n")) depth))
~~~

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
level is 2, code blocks and repeated headings. Run them from `examples/`:

~~~shell
rl test -v toc
~~~

## The program

`MdToc` imports `Toc` and three built-in modules. `Os.args` is the command
line after the program's name, a list of strings. With nothing, every heading
is kept. With `-depth N`, the headings deeper than level `N` are left out.
Anything else is a usage error: the program says so on standard error and
exits with 2, as `rl` itself does for a wrong command line.

~~~lisp
  (define (usage)
    (begin (Io.write-line (Io.stderr) "usage: MdToc [-depth N] < FILE.md")
      (Os.exit 2)))
~~~

~~~lisp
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
~~~

`Strings.parse-int` gives a number, or `#f` for text that is not one, and
`depth-in` checks the number is from 1 to 6. `main` checks the command line
first, so a usage error never waits for input. Then it reads all of standard
input with `Io.read-text`, which gives a string, and writes each line of the
table with `Io.write-line`. The two `let`s are nested to put those steps in
that order:

~~~lisp
  (define (main)
    (let ((depth (depth-of (Os.args))))
      (let ((text (Io.read-text (Io.stdin))))
        (write-lines (Io.stdout) (Toc.table (Toc.headings text) depth))))))
~~~

`mdtoc/rl.imports` says where `Toc`'s compiled files are. The built-in modules
need no entry.

~~~lisp
(imports (Toc "../toc"))
~~~

## Compile, run and build

From `examples/`, compile the library before the program that imports it, then
run the program with a document on standard input:

~~~shell
rl compile toc/Toc.rl
rl compile mdtoc/MdToc.rl
rl run mdtoc/MdToc < ../README.md
rl run mdtoc/MdToc -depth 1 < ../README.md    # - [Robert's Lisp](#roberts-lisp)
rl run mdtoc/MdToc -depth 0 < ../README.md    # usage: ..., exit status 2
~~~

Files come in and go out by redirection. `Io` has standard input, output and
error, but it cannot open a file by name yet:

~~~shell
rl run mdtoc/MdToc -depth 2 < ../user_manual.md > toc.md
~~~

`rl build` writes an application directory holding `MdToc` and `Toc`, which
runs from anywhere:

~~~shell
rl build -o mdtoc-app mdtoc/MdToc.rl
rl run mdtoc-app < ../CHANGES.md
~~~

## Things to try

- Setext headings, a line of text underlined with `===` or `---`, are not
  found. Add them to `collect`: it needs the line before, as another argument.
- Add `-from N` to leave out headings above level `N`, such as the document's
  title.
- A heading that holds a link, `## [rl](https://...)`, gets an anchor with the
  address in it. Drop the `(...)` part before making the anchor.
- `collect` ends a code block at any line that starts with the same three
  characters. CommonMark wants a closing fence at least as long as the
  opening one. Keep the whole fence in `fence` and compare lengths.
- Write the tests first for each of these, in `Toc_test.rl`.
