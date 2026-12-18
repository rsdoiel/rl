package cli

// helpText is the manual page of rl.
const helpText = `%{app_name}(1) user manual | version {version} {release_hash}

# NAME

{app_name} - compile and run a Robert's Lisp program

# SYNOPSIS

{app_name} FILE.rl

{app_name} compile Name.rl

{app_name} build FILE.rl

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

**build** takes a program and writes FILE.wasm beside it without running it.

# EXIT STATUS

0
: the program ran

1
: the program trapped

2
: the command line is wrong

65
: the compiler refused the source

66
: FILE.rl is missing or unreadable

70
: the compiled program could not be loaded
`
