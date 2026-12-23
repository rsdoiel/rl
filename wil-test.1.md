---
title: wil-test
section: 1
header: user manual
footer: version 0.0.1 b442be7
date: 2026-12-21
author: R. S. Doiel
---

# NAME

wil-test - run the tests in Name_test.wil files

# SYNOPSIS

wil test [-v] [-run PATTERN] [-timeout DURATION] [PATH ...]

# DESCRIPTION

**test** runs the tests of each module that has a Name_test.wil beside its
Name.wil. PATH is a file, a directory (its own .wil files) or DIR/... (the
directory and those below it); with none it is the current directory.

The test file is one (module Name (import Test) ...) form with no export
clause; each (define (test-NAME t) ...) in it is a test, and t is a Test.T
record for the procedures of the Test module: error, fatal, log, fail,
fail-now, failed? and skip. The test file is compiled together with its module,
so tests reach its private definitions, and is never part of **compile**,
**build** or **run**.

Output follows go test: "ok  <TAB>Name<TAB>0.003s", or "--- FAIL: test-NAME"
with the lines the test recorded, then FAIL. A module with no tests prints
"[no test files]".

# OPTIONS

-v, -verbose
: list every test

-run PATTERN
: run only the tests whose names match PATTERN, a Go regular expression,
  unanchored

-timeout DURATION
: bound the whole run (default 10m, 0 for none)

-h, -help
: display this page

# EXIT STATUS

0
: every test passed

1
: a test failed

2
: the command line is wrong, or the run timed out

65
: a module or its tests do not compile

With several modules, the highest code.

# SEE ALSO

wil(1), wil-vet(1), wil-fmt(1)
