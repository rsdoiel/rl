---
title: wil-imports
section: 7
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-imports - wil.imports, application directories and how a module is found

# DESCRIPTION

A module's imports are named in its (import ...) clause. wil.imports maps each
imported module to the **directory** that holds its compiled files, Name.wasm
and Name.symb, not to the files themselves:

    (imports (Greet "../lib") (Calc "vendor/calc"))

Here Greet is read from ../lib/Greet.symb and ../lib/Greet.wasm, and Calc from
vendor/calc/Calc.symb and vendor/calc/Calc.wasm. The directory need not be
named for the module, and one directory can hold several modules.

**compile** finds wil.imports in the source's directory or the nearest one
above it. A relative path is relative to the directory holding wil.imports. The
standard modules (Os, Io, Path, Strings, Fmt) are built into wil and
need no entry; wil-modules(7) lists what they offer. examples/ in the source repository has a worked example.

# APPLICATION DIRECTORIES

An application directory is one **build** wrote, or a hand-written one holding
Name.wasm and Name.symb for its own name. Its wil.imports (in the directory
itself, never searched for above it) maps each module to the directory and
names the entry module in an (app ...) form. A directory built by a newer
wil than this one is refused.

# HOW RUN FINDS A NAME

An argument with a path separator, or . or .., is used as given. A bare name is
tried as a compiled module in the current directory, then as a directory in
the current directory, then as a directory in each absolute directory of PATH;
none found exits 66 and names where it looked.

# SEE ALSO

wil(1), wil-compile(1), wil-build(1), wil-run(1),
wil-modules(7)
