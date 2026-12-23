# Installing wil

wil is a single program, `wil`. Once installed it needs nothing else: it carries
the seed and the compiler and runs them itself. What wil is and how to use it
are in [README.md](README.md).

There are two ways to install it: the installer scripts, which fetch a release,
or building from the source.

## With the installer scripts

On macOS or Linux (including Raspberry Pi OS), run this in a terminal:

~~~shell
curl https://rsdoiel.github.io/wil/installer.sh | sh
~~~

On Windows, in PowerShell:

~~~ps1
irm https://rsdoiel.github.io/wil/installer.ps1 | iex
~~~

The installer downloads the release zip for your system from the
[releases page](https://github.com/rsdoiel/wil/releases) into your `Downloads`
folder, checks it against the release's checksums, and puts `wil` in your
`bin` folder (`$HOME/bin`, or `bin` in your home folder on Windows), adding
that folder to your PATH if it is missing. The shell installer also puts the
man pages in `$HOME/man`. To install another version, give it to the shell
installer: `sh installer.sh 0.0.1`.

You can also download a zip from the releases page yourself, unzip it, and
put `bin/wil` (`bin\wil.exe` on Windows) on your PATH.

### macOS and Windows security warnings

`wil` is not signed, so macOS or Windows may refuse to run it the first time.
See [INSTALL_NOTES_macOS.md](INSTALL_NOTES_macOS.md) or
[INSTALL_NOTES_Windows.md](INSTALL_NOTES_Windows.md).

## From the source

### Requirements

- Go 1.27.5 or later
- wabt (`wat2wasm`) 1.0.36 or later, to assemble the seed
- wasmtime 48.0.11 or later, to build the compiler
- GNU Make 3 or later
- Pandoc 3 or later, for the man pages

wabt and wasmtime are needed only to build `wil`, not to run it.
[DEVELOPER_NOTES.md](DEVELOPER_NOTES.md) says how to install them.

### Build, test and install

~~~shell
git clone https://github.com/rsdoiel/wil
cd wil
make
make test
make install
~~~

`make` builds `bin/wil`. `go install` alone does not work, because `make` first
has to build the two WebAssembly modules the program embeds. `make install`
copies `bin/wil` to `$HOME/bin` and the man pages to `$HOME/man`, or under
another directory with `make install PREFIX=/usr/local`. `make uninstall`
(with the same `PREFIX`) removes them.

## Check the installation

~~~shell
wil -version
wil help index
~~~

Then follow "A program in modules" in [README.md](README.md).
