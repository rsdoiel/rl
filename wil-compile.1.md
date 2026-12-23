---
title: wil-compile
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-compile - compile a module to Name.wasm and Name.symb

# SYNOPSIS

wil compile Name.wil

# DESCRIPTION

**compile** takes a source holding one module, (module Name ...), and writes
Name.wasm and Name.symb beside it. The file must be named for its module, in
the same case. The symbol file lists the module's imports and exports.

Each imported module must be compiled first. wil.imports, found in the source's
directory or the nearest one above it, says where its files are (see
wil-imports(7)). The standard modules (Os, Io, Path, Strings, Fmt) are
built into wil and need no entry.

# EXIT STATUS

0
: the module compiled

2
: the command line is wrong

65
: the compiler refused the source, an import is missing or out of step, or the
  file is not named for its module

66
: Name.wil is missing or unreadable

70
: Name.wasm or Name.symb could not be written

# SEE ALSO

wil(1), wil-build(1), wil-imports(7)
