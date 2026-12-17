package cli

// helpText is the manual page of rl.
const helpText = `%{app_name}(1) user manual | version {version} {release_hash}

# NAME

{app_name} - compile and run a Robert's Lisp program

# SYNOPSIS

{app_name} FILE.rl

{app_name} -h | -v | -l

# DESCRIPTION

Compiles FILE.rl to WebAssembly and runs it with wazero. Nothing else needs to
be installed.

The program's standard input, output and error are those of {app_name}. It
reads **all of standard input before it starts**, so at a terminal it waits for
end of file (Ctrl-D), even if it never reads. Use "< /dev/null" when there is
no input.

(write VALUE) goes to standard error; (write-bytevector BYTES) goes to standard
output.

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
