---
title: wil-exit-status
section: 7
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-exit-status - the exit codes of wil and each verb

# DESCRIPTION

wil follows the workspace's exit codes: 0 for success, 1 for a failure
the verb reports (a trap, a failed test, a vet problem), 2 for a wrong command
line, and the sysexits codes 65, 66 and 70.

# RUNNING A PROGRAM

For wil FILE.wil and **run**:

0
: the program ran, or a module's main called (Os.exit 0) under **run**

any code from 0 to 255
: a module's main called (Os.exit CODE) under **run**; a bare program
  (FILE.wil with no module form) cannot import Os, so it cannot choose its code

1
: the program trapped

2
: the command line is wrong

65
: the compiler refused the source, or a module could not be loaded: an import is
  missing, its files are out of step, or the module has no main

66
: FILE.wil, or a compiled file for **run**, is missing or unreadable

70
: the compiled program could not be loaded

# VERBS

**compile** and **build**: 0, 2, 65 (refused, import missing or out of step,
no main for **build**), 66 (the source is missing), 70 (the files or the
directory could not be written).

**test**: 1 when a test failed, 2 when the run timed out and 65 when a module
or its tests do not compile; with several modules, the highest code.

**vet**: 1 when it reported a problem and 65 when a file cannot be read as wil
(unbalanced parentheses); with several files, the highest code.

**fmt**: 0 whether or not a file changed, and 65 when a file cannot be read as
wil (the file is left alone); with several files, the highest code.

# SEE ALSO

wil(1)
