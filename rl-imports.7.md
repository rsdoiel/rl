%rl-imports(7) user manual | version 0.0.1 bfabc7a

# NAME

rl-imports - rl.imports, application directories and how a module is found

# DESCRIPTION

A module's imports are named in its (import ...) clause. rl.imports says where
each imported module's compiled files are:

    (imports (Text "lib/Text") (Calc "vendor/Calc"))

**compile** finds rl.imports in the source's directory or the nearest one
above it. A relative path is relative to the directory holding rl.imports. The
standard modules (Os, Io, Path, Strings, Fmt) are built into rl and
need no entry.

# APPLICATION DIRECTORIES

An application directory is one **build** wrote, or a hand-written one holding
Name.wasm and Name.symb for its own name. Its rl.imports (in the directory
itself, never searched for above it) maps each module to the directory and
names the entry module in an (app ...) form. A directory built by a newer
rl than this one is refused.

# HOW RUN FINDS A NAME

An argument with a path separator, or . or .., is used as given. A bare name is
tried as a compiled module in the current directory, then as a directory in
the current directory, then as a directory in each absolute directory of PATH;
none found exits 66 and names where it looked.

# SEE ALSO

rl(1), rl-compile(1), rl-build(1), rl-run(1)
