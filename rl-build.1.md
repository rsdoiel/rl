---
title: rl-build
section: 1
header: user manual
footer: version 0.0.1 d6b850b
date: 2026-12-21
author: R. S. Doiel
---

# NAME

rl-build - write an application directory for a module that has a main

# SYNOPSIS

rl build [-o DIR] Name.rl

# DESCRIPTION

**build** takes a module that has a main and writes an application directory:
the module's Name.wasm and Name.symb, the files of every module it imports, and
an rl.imports that maps each module to the directory itself and names the entry
module in an (app ...) form, with the rl version and the time built.

Without -o the directory is named for the source, in the current directory. A
directory that **build** did not make, and that is not empty, is refused. A
bare program (no module form) is run with rl FILE.rl and cannot be
built.

# OPTIONS

-o DIR
: write the application directory to DIR

-h, -help
: display this page

# EXIT STATUS

0
: the directory was written

2
: the command line is wrong

65
: the compiler refused the source, an import is missing or out of step, the
  module has no main, or the directory is refused

66
: Name.rl is missing or unreadable

70
: the directory could not be written

# SEE ALSO

rl(1), rl-run(1), rl-imports(7)
