---
title: rl
section: 1
header: user manual
footer: version 0.0.1 78f9d00
date: 2026-12-21
author: R. S. Doiel
---

# NAME

rl - compile and run a Robert's Lisp program

# SYNOPSIS

rl FILE.rl

rl compile Name.rl

rl build [-o DIR] Name.rl

rl run Name [ARG ...]

rl test [-v] [-run PATTERN] [-timeout DURATION] [PATH ...]

rl vet [PATH ...]

rl fmt [-list] [-d] [PATH ...]

rl help [index | TOPIC]

rl version

rl license

rl -h | -v | -l

# DESCRIPTION

Compiles FILE.rl to WebAssembly and runs it with wazero. Nothing else needs to
be installed.

The program's standard input, output and error are those of rl. Its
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
own: rl help VERB, or rl VERB -h.

compile
: compile a module to Name.wasm and Name.symb

build
: write an application directory for a module that has a main

run
: run an application directory or a compiled module

test
: run the tests in Name_test.rl files

vet
: report mistakes in .rl files that are very likely wrong

fmt
: lay out .rl files in the one rl way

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

For rl FILE.rl and **run**:

0
: the program ran, or a module's main called (Os.exit 0) under **run**

any code from 0 to 255
: a module's main called (Os.exit CODE) under **run**; a bare program
  (FILE.rl with no module form) cannot import Os, so it cannot choose its code

1
: the program trapped

2
: the command line is wrong

65
: the compiler refused the source, or a module could not be loaded: an import is
  missing, its files are out of step, or the module has no main

66
: FILE.rl, or a compiled file for **run**, is missing or unreadable

70
: the compiled program could not be loaded

Each verb's page gives its own codes; rl-exit-status(7) has them all.

# SEE ALSO

rl-compile(1), rl-build(1), rl-run(1),
rl-test(1), rl-vet(1), rl-fmt(1),
rl-imports(7), rl-modules(7), rl-exit-status(7)
