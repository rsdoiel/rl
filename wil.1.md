---
title: wil
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil - compile and run a WAT Implemented Lisp program

# SYNOPSIS

wil FILE.wil

wil compile Name.wil

wil build [-o DIR] Name.wil

wil run Name [ARG ...]

wil test [-v] [-run PATTERN] [-timeout DURATION] [PATH ...]

wil vet [PATH ...]

wil fmt [-list] [-d] [PATH ...]

wil help [index | TOPIC]

wil version

wil license

wil -h | -v | -l

# DESCRIPTION

Compiles FILE.wil to WebAssembly and runs it with wazero. Nothing else needs to
be installed.

The program's standard input, output and error are those of wil. Its
first (read) reads **all of standard input**, so at a terminal it waits for end
of file (Ctrl-D) before it gives the first item. A program that never reads does
not wait.

(write VALUE) and (write-bytevector BYTES) go to standard output;
(write-error VALUE) goes to standard error.

Every program and module has the forms **cond** (without =>), **and**, **or**
and **let***, and the procedures map, for-each, filter, reverse, member, assoc,
equal?, <= and >=. map and for-each take one list or more; equal? compares pairs
and strings by their contents and everything else as eq? does. A program cannot
redefine or set! any of these names.

A program in modules is compiled, built and run with the verbs, and its source
is tested, vetted and laid out with the others. Each verb has a page of its
own: wil help VERB, or wil VERB -h.

compile
: compile a module to Name.wasm and Name.symb

build
: write an application directory for a module that has a main

run
: run an application directory or a compiled module

test
: run the tests in Name_test.wil files

vet
: report mistakes in .wil files that are very likely wrong

fmt
: lay out .wil files in the one wil way

help
: show this page, the list of topics (help index) or one topic's page

version
: display the version and the release hash, as -v does

license
: display the license, as -l does

# OPTIONS

-h, -help [TOPIC]
: display this page, or one topic's page; -help index lists the topics

-v, -version
: display the version and the release hash

-l, -license
: display the license

# EXIT STATUS

For wil FILE.wil and **run**:

0
: the program ran, or a module's main called (Os.exit 0) under **run**

any code from 0 to 255
: a module's main called (Os.exit CODE) under **run**; a bare program
  (FILE.wil with no module form) cannot import Os, so it cannot choose its code

1
: the program trapped

2
: the command line is wrong

65
: the compiler refused the source, or a module could not be loaded: an import is
  missing, its files are out of step, or the module has no main

66
: FILE.wil, or a compiled file for **run**, is missing or unreadable

70
: the compiled program could not be loaded

Each verb's page gives its own codes; wil-exit-status(7) has them all.

# SEE ALSO

wil-compile(1), wil-build(1), wil-run(1),
wil-test(1), wil-vet(1), wil-fmt(1),
wil-imports(7), wil-modules(7), wil-exit-status(7)
