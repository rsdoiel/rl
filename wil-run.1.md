---
title: wil-run
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-run - run an application directory or a compiled module

# SYNOPSIS

wil run Name [ARG ...]

# DESCRIPTION

**run** takes the name of an application directory or of a compiled module and
runs its main without compiling anything. A module may be given with or without
.wil, .wasm or .symb; run loads Name.symb and Name.wasm, then each import first,
found through wil.imports as for **compile**, and calls main, which takes no
arguments. A module without main is an error. A changed module must be compiled
again first; a file that is out of step with its symbol file is refused.

The rest of the command line, ARG ..., is the program's own: it reads it with
(Os.args), a list of strings, which must be valid UTF-8 (exit 65 if not).

How a name is found is in wil-imports(7).

# EXIT STATUS

0
: the program ran, or called (Os.exit 0)

any code from 0 to 255
: the program called (Os.exit CODE)

1
: the program trapped

2
: the command line is wrong

65
: a module could not be loaded: an import is missing, its files are out of
  step, the module has no main, or an argument is not UTF-8

66
: no compiled module or application directory of that name

70
: the compiled program could not be loaded

# SEE ALSO

wil(1), wil-build(1), wil-imports(7)
