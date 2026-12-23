---
title: wil-fmt
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-fmt - lay out .wil files in the one wil way

# SYNOPSIS

wil fmt [-list] [-d] [PATH ...]

# DESCRIPTION

**fmt** lays out .wil files in the one way there is, with no options for style:
two columns of indent, 80 wide. The output depends only on the forms, not on
how they were broken before.

A form that fits on a line is written on it, but a define, define-macro,
lambda, let or begin with more than one form in its body, a cond with more
than one clause and every module break. A special form (define, define-macro,
lambda, let, begin, module) keeps what comes before its body on its first line
and puts the body two columns in; any other call that breaks puts its
arguments under the first, one to a line, so an if has its then and else under
its test; a list in (quote ...) is filled to the width.

Comments are kept, one on a line of its own at the indent of the form after it
and one at the end of a line one space after the form; blank lines between
top-level forms are kept, at most one.

A file that differs is rewritten in place and its name printed. PATH is as for
**vet**.

# OPTIONS

-list
: list the files that would change and write nothing

-d, -diff
: show the difference and write nothing (wins over -list)

-h, -help
: display this page

# EXIT STATUS

0
: whether or not a file changed

2
: the command line is wrong

65
: a file cannot be read as wil (the file is left alone)

With several files, the highest code.

# SEE ALSO

wil(1), wil-vet(1)
