---
title: wil-vet
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-vet - report mistakes in .wil files that are very likely wrong

# SYNOPSIS

wil vet [PATH ...]

# DESCRIPTION

**vet** reports the mistakes in .wil files that are very likely wrong, with no
word on layout: an import nothing uses, a module imported twice, a main that
takes arguments or is exported, a test- procedure that does not take one
argument, a test- name defined outside a _test.wil file, and a definition with
the name of a primitive. Each is a line "FILE:LINE: message" on standard error.

PATH is as for **test**, but every .wil file is vetted, a _test.wil file as
itself. A file that is not a (module ...) form is skipped. A module is read
together with its _test.wil file, so an import only the tests use counts as
used.

# OPTIONS

-h, -help
: display this page

# EXIT STATUS

0
: nothing to report

1
: a problem was reported

2
: the command line is wrong

65
: a file cannot be read as wil (unbalanced parentheses)

With several files, the highest code.

# SEE ALSO

wil(1), wil-test(1), wil-fmt(1)
