---
title: wil-build
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-build - write an application directory for a module that has a main

# SYNOPSIS

wil build [-o DIR] Name.wil

# DESCRIPTION

**build** takes a module that has a main and writes an application directory:
the module's Name.wasm and Name.symb, the files of every module it imports, and
a wil.imports that maps each module to the directory itself and names the entry
module in an (app ...) form, with the wil version and the time built.

Without -o the directory is named for the source, in the current directory. A
directory that **build** did not make, and that is not empty, is refused. A
bare program (no module form) is run with wil FILE.wil and cannot be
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
: Name.wil is missing or unreadable

70
: the directory could not be written

# SEE ALSO

wil(1), wil-run(1), wil-imports(7)
