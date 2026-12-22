---
title: rl-vet
section: 1
header: user manual
footer: version 0.0.1 d6b850b
date: 2026-12-21
author: R. S. Doiel
---

# NAME

rl-vet - report mistakes in .rl files that are very likely wrong

# SYNOPSIS

rl vet [PATH ...]

# DESCRIPTION

**vet** reports the mistakes in .rl files that are very likely wrong, with no
word on layout: an import nothing uses, a module imported twice, a main that
takes arguments or is exported, a test- procedure that does not take one
argument, a test- name defined outside a _test.rl file, and a definition with
the name of a primitive. Each is a line "FILE:LINE: message" on standard error.

PATH is as for **test**, but every .rl file is vetted, a _test.rl file as
itself. A file that is not a (module ...) form is skipped. A module is read
together with its _test.rl file, so an import only the tests use counts as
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
: a file cannot be read as rl (unbalanced parentheses)

With several files, the highest code.

# SEE ALSO

rl(1), rl-test(1), rl-fmt(1)
