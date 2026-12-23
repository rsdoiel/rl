---
title: wil-modules
section: 7
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-modules - the built-in modules: Os, Io, Path, Strings, Fmt and Test

# DESCRIPTION

Six modules are built into wil and need no entry in wil.imports. A module
names one with (import Strings) and calls a procedure as in (Strings.index S T).
Test is registered only by **test**, for the tests in Name_test.wil files.

A procedure with no answer gives #f, not a magic number. A wrong type is error
11, a bad index or range error 12, and an input or output failure error 21
(see wil-exit-status(7) for what an error does to a program). Strings
are UTF-8, and every offset and count is in bytes unless a name says rune.

# OS

Arguments, the environment and files.

(Os.args)
: the program's arguments, a list of strings

(Os.getenv NAME)
: the environment variable's value, or #f when it is not set

(Os.getwd)
: the current directory

(Os.app-dir)
: the application directory, or #f when the program is not in one

(Os.open PATH)
: open a file for reading and give an Io.File; when it cannot be opened give an
  Os.Error, and the program goes on

(Os.create PATH)
: create a file, or truncate one that exists, for writing; gives an Io.File or
  an Os.Error

(Os.error? V)
: #t for an Os.Error and #f for anything else

(Os.exit CODE)
: end the program with the exit code, 0 to 255

Os.Error is a record of the text of Go's error message, such as open x.md: no
such file or directory. Fmt.string gives the text, so Fmt.sprint and the %v
verb show it.

# IO

Readers and writers. Io.File is a record of one private field; the standard
streams and the files Os opens are Io.Files. A record of a program's own with a
read, write or close method is a reader, writer or closer too.

(Io.stdin), (Io.stdout), (Io.stderr)
: the standard streams; a program cannot close them

(Io.read R N)
: up to N bytes, 1 or more, as a bytevector, waiting until some arrive; an
  empty bytevector at the end of the input

(Io.write W X)
: write all of X, a string or a bytevector, and give the number of bytes

(Io.close C)
: close a file and give #t; closing it twice, or reading or writing it after,
  is error 21

(Io.read-all R)
: everything left in R, as a bytevector

(Io.read-text R)
: the same as a string; error 13 when it is not UTF-8

(Io.write-line W S)
: write the string S and a newline, and give the number of bytes

Interfaces: Io.Reader (read), Io.Writer (write), Io.Closer (close). Files are
not buffered, and **run** and **test** close those a program left open. A
written file therefore needs no close to keep its data, but a program that
opens many files should close each.

# PATH

Slash-separated names after Go's path package, whatever the machine.

(Path.base P), (Path.dir P), (Path.ext P), (Path.clean P)
: the last element, all but the last, the extension with its dot, and the
  shortest equivalent path

(Path.is-abs P)
: #t when the path starts with a slash

(Path.join P ...)
: join any number of elements, cleaned

# STRINGS

Byte offsets, with Go's strings package as the model. A cut inside a UTF-8
character is error 12, never a broken string.

(Strings.sub S START END)
: the bytes from START up to END; error 12 when START is after END, or when
  either is outside S or inside a character

(Strings.index S T), (Strings.last-index S T)
: the byte offset of the first or last T in S, or #f

(Strings.contains S T), (Strings.has-prefix S T), (Strings.has-suffix S T)
: #t or #f

(Strings.equal S T), (Strings.compare S T)
: #t or #f; -1, 0 or 1 by bytes

(Strings.split S SEP)
: a list of strings; an empty SEP splits into characters

(Strings.join LIST SEP)
: the strings of LIST with SEP between

(Strings.fields S)
: S split on white space

(Strings.trim-space S), (Strings.trim S CUTSET)
: S without leading and trailing white space, or characters of CUTSET

(Strings.replace S OLD NEW N)
: replace the first N places, or all of them when N is -1; N below -1 is error 12

(Strings.repeat S N)
: S N times; error 12 when N is negative or the result would be too long

(Strings.to-upper S), (Strings.to-lower S)
: change the case

(Strings.rune-count S)
: the number of characters

(Strings.runes S)
: the code points, a list of integers

(Strings.rune-at S I)
: the code point starting at byte offset I; error 12 unless I is inside S and
  the start of a character

(Strings.rune-width R)
: the UTF-8 bytes of the code point R, 1 to 4

(Strings.from-runes LIST), (Strings.from-rune R)
: a string from code points; error 12 for a surrogate or a value above 10FFFF

(Strings.from-symbol SYM)
: the symbol's name

(Strings.from-int N), (Strings.parse-int S)
: N in decimal; the integer in S, which may have a sign, or #f when S is not a
  decimal integer that fits

Nothing converts silently: a number is not a string until from-int says so.

# FMT

Formatting after Go's fmt package. The sprint family gives a string; the fprint
family writes to any writer, in one write, so a bad verb writes nothing.

(Fmt.sprint X ...), (Fmt.sprintln X ...), (Fmt.sprintf FORMAT X ...)
: a string; sprint puts a space between two operands that are not strings and
  sprintln always does and adds a newline

(Fmt.fprint W X ...), (Fmt.fprintln W X ...), (Fmt.fprintf W FORMAT X ...)
: write to W and give the number of bytes

The verbs are %v %s %d %x %q %c %t and %%. %v shows any value as print does,
strings quoted. %s takes a string, a bytevector holding UTF-8 (error 13 when it
does not) or a record with Fmt.string, and gives the plain text. %d and %x take
an integer, %q a string, %c an integer code point and %t a boolean, written
true or false. A verb given the wrong type is error 11; a missing or extra
argument, an unknown verb or a % at the end is error 12.

Between the % and the verb may come the flags - (pad on the right) and 0 (pad
with zeros, for %d and %x only), a width and a precision, as in %5d, %-8s,
%05d and %.3s. A width counts characters; a precision is the most characters
of %s, %v and %q, and the least digits of %d and %x.

(Fmt.string X)
: the Fmt.Stringer method; a record that defines it is shown by it in %v, %s
  and the sprint family

# TEST

Registered by **test** only. Each test procedure takes a Test.T, and what the
test records through it is reported when it ends. Messages are strings; build
one with Fmt.sprintf.

(Test.error T MSG)
: record a failure and go on

(Test.fatal T MSG)
: record a failure and stop this test

(Test.log T MSG)
: record a line shown with the test's result

(Test.fail T), (Test.fail-now T)
: mark the test failed and go on; mark it failed and stop it

(Test.failed? T)
: #t when the test has failed so far

(Test.skip T MSG)
: record the reason and stop; the report counts the test as skipped

# SEE ALSO

wil(1), wil-imports(7), wil-test(1), wil-exit-status(7)
