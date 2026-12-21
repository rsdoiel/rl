# Installing rl

rl is a single program written in Go. It is a concept-stage experiment: the
compiler compiles itself, but rl is not yet a usable Lisp. You can take a
release or build it from the source.

## From a release

Releases are zip files on the
[releases page](https://github.com/rsdoiel/rl/releases) for Linux (x86_64 and
aarch64, which includes the Raspberry Pi), macOS (x86_64 and arm64) and Windows
(x86_64 and arm64). Unzip one and put `bin/rl` (`bin\rl.exe` on Windows) on your
PATH. The man pages are in `man/man1` and `man/man7`, and as Markdown in
`rl.1.md` and the `rl-*.md` files beside it.

The `rl` program needs nothing else installed: it carries the seed and the
compiler and runs them itself.

### macOS

The program is not signed, so macOS may refuse to open it the first time. Clear
the quarantine flag that a download sets:

~~~shell
xattr -d com.apple.quarantine bin/rl
~~~

### Windows

Windows SmartScreen may warn about a program from the internet. Choose
**More info**, then **Run anyway**, or unblock the file first in PowerShell:

~~~ps1
Unblock-File bin\rl.exe
~~~

## From the source

### Requirements

- Go 1.27.5 or later
- wabt (`wat2wasm`) 1.0.36 or later, to assemble the seed
- wasmtime 48.0.11 or later, to build the compiler
- GNU Make 3 or later
- Pandoc 3 or later, only for the rendered man page (`make man`, `make install`)

wabt and wasmtime are needed only to build `rl`, not to run it.
[DEVELOPER_NOTES.md](DEVELOPER_NOTES.md) says how to install them.

### Build and install

~~~shell
git clone https://github.com/rsdoiel/rl
cd rl
make
make test
make install
~~~

`make` builds `bin/rl`. `go install` alone does not work, because `make` first
has to build the two WebAssembly modules the program embeds. `make install`
copies `bin/rl` to `$HOME/bin` and the man pages to `$HOME/man`, or under
another directory with `make install PREFIX=/usr/local`. `make uninstall`
(with the same `PREFIX`) removes them.

## Try it

~~~shell
rl -version
cat >three.rl <<'EOF'
(write (+ 1 2))
(write-string "\n")
EOF
rl three.rl
rl -help
rl help index
~~~
