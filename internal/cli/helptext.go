package cli

// helpText is the manual page of rl.
const helpText = `%{app_name}(1) user manual | version {version} {release_hash}

# NAME

{app_name} - compile and run a Robert's Lisp program

# SYNOPSIS

{app_name} FILE.rl

{app_name} compile Name.rl

{app_name} build [-o DIR] Name.rl

{app_name} run Name [ARG ...]

{app_name} -h | -v | -l

# DESCRIPTION

Compiles FILE.rl to WebAssembly and runs it with wazero. Nothing else needs to
be installed.

The program's standard input, output and error are those of {app_name}. Its
first (read) reads **all of standard input**, so at a terminal it waits for end
of file (Ctrl-D) before it gives the first item. A program that never reads does
not wait.

(write VALUE) and (write-bytevector BYTES) go to standard output;
(write-error VALUE) goes to standard error.

**compile** takes a source holding one module, (module Name ...), and writes
Name.wasm and Name.symb beside it. The file must be named for its module, in
the same case. The symbol file lists the module's imports and exports. Each
imported module must be compiled first, and rl.imports, found in the source's
directory or the nearest one above it, says where its files are:

    (imports (Text "lib/Text") (Calc "vendor/Calc"))

A relative path is relative to the directory holding rl.imports.

**build** takes a module that has a main and writes an application directory:
the module's Name.wasm and Name.symb, the files of every module it imports, and
an rl.imports that maps each module to the directory itself and names the entry
module in an (app ...) form, with the rl version and the time built. -o gives
the directory; without it the directory is named for the source, in the current
directory. A directory that **build** did not make, and that is not empty, is
refused. A bare program is run with {app_name} FILE.rl and cannot be built.

**run** takes the name of an application directory or of a compiled module and
runs its main without compiling anything. A module may be given with or without
.rl, .wasm or .symb; run loads Name.symb and Name.wasm, then each import first,
found through rl.imports as for **compile**, and calls main, which takes no
arguments. The rest of the command line, ARG ..., is the program's own: it
reads it with (Os.args), a list of strings, which must be valid UTF-8 (exit 65
if not). A module without main is an error. A changed module must be compiled
again first; a file that is out of step with its symbol file is refused.

An application directory is one **build** wrote, or a hand-written one holding
Name.wasm and Name.symb for its own name. Its rl.imports (in the directory
itself, never searched for above it) names the entry module. An argument with a
path separator, or . or .., is used as given. A bare name is tried as a compiled
module in the current directory, then as a directory in the current directory,
then as a directory in each absolute directory of PATH; none found exits 66 and
names where it looked. A directory built by a newer {app_name} than this one is
refused.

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
: the compiler refused the source, or a module could not be loaded: an import is
  missing, its files are out of step, or the module has no main

66
: FILE.rl, or a compiled file for **run**, is missing or unreadable

70
: the compiled program could not be loaded
`
