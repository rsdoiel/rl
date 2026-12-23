package cli

// helpText is the wil(1) page. Each verb and concept has a page of its own in
// topics.go; this one is the overview, and its EXIT STATUS shares exitGeneral
// with wil-exit-status(7).
const helpText = `---
title: {app_name}
section: 1
header: user manual
footer: version {version} {release_hash}
date: {release_date}
author: R. S. Doiel
---

# NAME

{app_name} - compile and run a WAT Implemented Lisp program

# SYNOPSIS

{app_name} FILE.wil

{app_name} compile Name.wil

{app_name} build [-o DIR] Name.wil

{app_name} run Name [ARG ...]

{app_name} test [-v] [-run PATTERN] [-timeout DURATION] [PATH ...]

{app_name} vet [PATH ...]

{app_name} fmt [-list] [-d] [PATH ...]

{app_name} help [index | TOPIC]

{app_name} version

{app_name} license

{app_name} -h | -v | -l

# DESCRIPTION

Compiles FILE.wil to WebAssembly and runs it with wazero. Nothing else needs to
be installed.

The program's standard input, output and error are those of {app_name}. Its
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
own: {app_name} help VERB, or {app_name} VERB -h.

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

For {app_name} FILE.wil and **run**:

` + exitGeneral + `
Each verb's page gives its own codes; {app_name}-exit-status(7) has them all.

# SEE ALSO

{app_name}-compile(1), {app_name}-build(1), {app_name}-run(1),
{app_name}-test(1), {app_name}-vet(1), {app_name}-fmt(1),
{app_name}-imports(7), {app_name}-modules(7), {app_name}-exit-status(7)
`
