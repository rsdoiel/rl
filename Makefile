# Hand-maintained (scaffolded-once file). See README.md.

PROJECT = wil

PROGRAMS = wil

VERSION = $(shell grep '"version":' codemeta.json | cut -d\"  -f 4)

BRANCH = $(shell git branch --show-current)

# Where install puts bin/wil and the man pages, and uninstall removes them:
# make install PREFIX=/usr/local
PREFIX ?= $(HOME)

# The help topics, as `wil help index` lists them (a test checks this): the
# verbs are section 1 pages (wil-TOPIC.1.md), the concepts section 7
# (wil-TOPIC.7.md). make man-pages writes them from `wil help TOPIC`.
TOPICS_1 = compile build run test vet fmt
TOPICS_7 = imports modules exit-status

MAN_PAGES_1 = wil.1 $(addprefix wil-,$(addsuffix .1,$(TOPICS_1)))
MAN_PAGES_7 = $(addprefix wil-,$(addsuffix .7,$(TOPICS_7)))

# The man pages as Markdown, copied into each release archive.
DOCS = $(wildcard *.?.md)

# tools/build-wasm writes runtime.wasm beside this one
WASM = internal/host/wasm/compiler.wasm

.PHONY: all seed wil compiler test check-wasmtime corpus gate measure self fixpoint clean generate man man-pages install uninstall website publish status refresh save \
	setup_dist distribute_docs check-go-version check-committed check-release check-dist release

all: seed wil

# The two modules the wil command embeds; not committed (needs wat2wasm and
# wasmtime, takes over a minute).
$(WASM): seed/units/*.wat compiler/*.wil tools/build-wasm tools/build-compiler tools/build-seed tools/expand-driver.wil
	tools/build-wasm

# The standalone command: bin/wil
wil: $(WASM)
	go build -o bin/wil ./cmd/wil

# Files generated from codemeta.json by cmt (CMTools); never edit them by hand.
generate:
	cmt codemeta.json version.go
	cmt codemeta.json CITATION.cff
	cmt codemeta.json about.md
	cmt codemeta.json installer.sh
	cmt codemeta.json installer.ps1

# man-pages writes the man pages' Markdown from the program's own help: wil.1.md
# from `wil -help` and one page per topic from `wil help TOPIC`. They are
# committed; a test fails when one is out of date.
man-pages: wil
	./bin/wil -help >wil.1.md
	@for T in $(TOPICS_1); do ./bin/wil help $$T >wil-$$T.1.md; done
	@for T in $(TOPICS_7); do ./bin/wil help $$T >wil-$$T.7.md; done

# man renders the pages with pandoc into man/man1 and man/man7.
man: man-pages
	@mkdir -p man/man1 man/man7
	@for P in $(MAN_PAGES_1); do pandoc $$P.md --from markdown --to man -s >man/man1/$$P; done
	@for P in $(MAN_PAGES_7); do pandoc $$P.md --from markdown --to man -s >man/man7/$$P; done

# install copies bin/wil to $(PREFIX)/bin and the man pages to $(PREFIX)/man;
# uninstall removes the same files and nothing else.
install: wil man
	@echo "Installing programs in $(PREFIX)/bin"
	@mkdir -p "$(PREFIX)/bin" "$(PREFIX)/man/man1" "$(PREFIX)/man/man7"
	@for FNAME in $(PROGRAMS); do cp -v "./bin/$${FNAME}" "$(PREFIX)/bin/$${FNAME}"; done
	@echo "Installing man pages in $(PREFIX)/man"
	@for FNAME in $(MAN_PAGES_1); do cp -v "./man/man1/$${FNAME}" "$(PREFIX)/man/man1/$${FNAME}"; done
	@for FNAME in $(MAN_PAGES_7); do cp -v "./man/man7/$${FNAME}" "$(PREFIX)/man/man7/$${FNAME}"; done
	@echo ""
	@echo "Make sure $(PREFIX)/bin is in your PATH and $(PREFIX)/man in your MANPATH"

uninstall: .FORCE
	@echo "Removing programs in $(PREFIX)/bin"
	@for FNAME in $(PROGRAMS); do if [ -f "$(PREFIX)/bin/$${FNAME}" ]; then rm -v "$(PREFIX)/bin/$${FNAME}"; fi; done
	@echo "Removing man pages in $(PREFIX)/man"
	@for FNAME in $(MAN_PAGES_1); do if [ -f "$(PREFIX)/man/man1/$${FNAME}" ]; then rm -v "$(PREFIX)/man/man1/$${FNAME}"; fi; done
	@for FNAME in $(MAN_PAGES_7); do if [ -f "$(PREFIX)/man/man7/$${FNAME}" ]; then rm -v "$(PREFIX)/man/man7/$${FNAME}"; fi; done

# Assemble build/seed.wasm from seed/units/*.wat (needs wat2wasm: apt install wabt).
seed:
	tools/build-seed

# The compiler's source with its macros expanded: build/compiler-expanded.wil
compiler:
	tools/build-compiler

# Go tests (harness, assembler helper, wazero probes), then the gate over every seed unit.
test: $(WASM)
	go test ./...
	python3 -m unittest discover -s tools
	tools/wilgate 999
	tools/check-wasmtime

# The seed under a second WASI host, if wasmtime is installed.
check-wasmtime:
	tools/check-wasmtime

# The reference corpus, from the units once the gate passes: build/corpus.jsonl
corpus:
	python3 tools/corpus.py

# One unit's gate: make gate N=30
gate:
	tools/wilgate $(N)

# Heap bytes and time of each compiler pass over the compiler's own source.
measure:
	WIL_MEASURE=1 go test -count=1 -run TestCompilerCost -v .

# The compiler, encoded and compiled by itself, gives what it gives on the seed (slow).
self:
	WIL_SELF=1 go test -count=1 -timeout 60m -run TestCompilerSelf -v .

# compiler.wasm and the module it builds from the same source are identical
# (slow, needs wasmtime).
fixpoint:
	tools/fixpoint

clean:
	rm -rf build bin testout internal/host/wasm dist

# The website (website.mak): an HTML page beside each Markdown page, index.md
# and /.well-known/toc.opml, all committed. Run make man-pages first if the
# help text changed. publish pushes main and merges it into gh-pages
# (publish.bash), so commit the built pages first: it commits only tracked files.
website: .FORCE
	$(MAKE) -f website.mak clean
	$(MAKE) -f website.mak

publish: website .FORCE
	./publish.bash

status:
	git status

refresh:
	git fetch origin
	git pull origin $(BRANCH)

# save commits the tracked changes and pushes the branch: make save msg="..."
save:
	@if [ "$(msg)" != "" ]; then git commit -am "$(msg)"; else git commit -am "Quick Save"; fi
	git push origin $(BRANCH)

# Release, ported from knowledge. The flow:
# edit and commit codemeta.json and the sources, push, make generate, commit the
# generated files, push, then make check-release, make release,
# ./release.bash --dry-run and ./release.bash. Nothing here commits or pushes.

setup_dist: .FORCE
	@mkdir -p dist
	@rm -fR dist/

# Each archive holds the wil command for one platform. The command embeds the
# seed and the compiler ($(WASM)), so the cross builds need them built first.
dist/Linux-x86_64: $(WASM)
	@mkdir -p dist/bin
	@for FNAME in $(PROGRAMS); do env GOOS=linux GOARCH=amd64 go build -o "dist/bin/$${FNAME}" ./cmd/$${FNAME}; done
	@cd dist && zip -r $(PROJECT)-v$(VERSION)-Linux-x86_64.zip LICENSE codemeta.json CITATION.cff *.md bin/* man/*
	@rm -fR dist/bin

dist/Linux-aarch64: $(WASM)
	@mkdir -p dist/bin
	@for FNAME in $(PROGRAMS); do env GOOS=linux GOARCH=arm64 go build -o "dist/bin/$${FNAME}" ./cmd/$${FNAME}; done
	@cd dist && zip -r $(PROJECT)-v$(VERSION)-Linux-aarch64.zip LICENSE codemeta.json CITATION.cff *.md bin/* man/*
	@rm -fR dist/bin

dist/macOS-x86_64: $(WASM)
	@mkdir -p dist/bin
	@for FNAME in $(PROGRAMS); do env GOOS=darwin GOARCH=amd64 go build -o "dist/bin/$${FNAME}" ./cmd/$${FNAME}; done
	@cd dist && zip -r $(PROJECT)-v$(VERSION)-macOS-x86_64.zip LICENSE codemeta.json CITATION.cff *.md bin/* man/*
	@rm -fR dist/bin

dist/macOS-arm64: $(WASM)
	@mkdir -p dist/bin
	@for FNAME in $(PROGRAMS); do env GOOS=darwin GOARCH=arm64 go build -o "dist/bin/$${FNAME}" ./cmd/$${FNAME}; done
	@cd dist && zip -r $(PROJECT)-v$(VERSION)-macOS-arm64.zip LICENSE codemeta.json CITATION.cff *.md bin/* man/*
	@rm -fR dist/bin

dist/Windows-x86_64: $(WASM)
	@mkdir -p dist/bin
	@for FNAME in $(PROGRAMS); do env GOOS=windows GOARCH=amd64 go build -o "dist/bin/$${FNAME}.exe" ./cmd/$${FNAME}; done
	@cd dist && zip -r $(PROJECT)-v$(VERSION)-Windows-x86_64.zip LICENSE codemeta.json CITATION.cff *.md bin/* man/*
	@rm -fR dist/bin

dist/Windows-arm64: $(WASM)
	@mkdir -p dist/bin
	@for FNAME in $(PROGRAMS); do env GOOS=windows GOARCH=arm64 go build -o "dist/bin/$${FNAME}.exe" ./cmd/$${FNAME}; done
	@cd dist && zip -r $(PROJECT)-v$(VERSION)-Windows-arm64.zip LICENSE codemeta.json CITATION.cff *.md bin/* man/*
	@rm -fR dist/bin

distribute_docs:
	@mkdir -p dist/
	@cp -v codemeta.json dist/
	@cp -v CITATION.cff dist/
	@cp -v README.md dist/
	@cp -v LICENSE dist/
	@cp -v CHANGES.md dist/
	@cp -v INSTALL.md dist/
	@cp -vR man dist/
	@for DNAME in $(DOCS); do cp -vR $$DNAME dist/; done

# check-go-version enforces the Go version policy: the minimum Go is the highest
# version the release was built with, and every file that states it agrees. It
# writes nothing. It fails when
#   - the go line of go.mod is lower than the Go in use (go env GOVERSION),
#   - the "Go >= " line of codemeta.json is not the go line of go.mod.
# A go line without a patch ("1.27") is read as 1.27.0. check-release runs it.
check-go-version: .FORCE
	@FAIL=0; \
	bad() { echo "check-go-version: $$1"; FAIL=1; }; \
	full() { case "$$1" in *.*.*) echo "$$1";; *) echo "$$1.0";; esac; }; \
	TC="$$(go env GOVERSION | sed 's/^go//')"; \
	case "$$TC" in [0-9]*.[0-9]*) ;; *) TC="";; esac; \
	case "$$TC" in *[!0-9.]*) TC="";; esac; \
	if [ -z "$$TC" ]; then bad "cannot read the Go version from go env GOVERSION (a release is built with a tagged Go)"; \
	else \
		TC="$$(full "$$TC")"; \
		GM="$$(full "$$(sed -n 's/^go \([0-9.]*\).*/\1/p' go.mod | head -1)")"; \
		LOW="$$(printf '%s\n%s\n' "$$GM" "$$TC" | sort -V | head -1)"; \
		[ "$$GM" = "$$TC" ] || [ "$$LOW" != "$$GM" ] || bad "go.mod says go $$GM, the Go in use is $$TC: the minimum is the highest version the release is built with"; \
		CM="$$(jq -r '[.softwareRequirements[]? | select(startswith("Go >= "))][0] // empty | sub("Go >= "; "")' codemeta.json)"; \
		[ -n "$$CM" ] || bad "codemeta.json has no \"Go >= \" line in softwareRequirements"; \
		[ -z "$$CM" ] || [ "$$(full "$$CM")" = "$$GM" ] || bad "codemeta.json says Go >= $$CM, go.mod says go $$GM"; \
	fi; \
	if [ $$FAIL -ne 0 ]; then exit 1; fi; \
	echo "check-go-version: Go $$GM is consistent"

# check-committed makes a release come from one known commit:
# it fails when tracked files have uncommitted changes, or when HEAD is not the
# tip of the branch on origin (unpushed, or behind). Untracked files (bin/, dist/,
# man/) are ignored, as git ignores them. It writes nothing.
check-committed: .FORCE
	@FAIL=0; \
	bad() { echo "check-committed: $$1"; FAIL=1; }; \
	DIRTY="$$(git status --porcelain --untracked-files=no)"; \
	[ -z "$$DIRTY" ] || { bad "tracked files have uncommitted changes (commit and push them):"; echo "$$DIRTY"; }; \
	REMOTE="$$(git ls-remote origin "refs/heads/$(BRANCH)" 2>/dev/null | cut -f1)"; \
	[ -n "$$REMOTE" ] || bad "cannot find branch $(BRANCH) on origin (push it)"; \
	[ -z "$$REMOTE" ] || [ "$$REMOTE" = "$$(git rev-parse HEAD)" ] || bad "HEAD is not the tip of origin/$(BRANCH) (push, or pull first)"; \
	if [ $$FAIL -ne 0 ]; then exit 1; fi; \
	echo "check-committed: $$(git rev-parse --short HEAD) is committed and pushed"

# check-release reads the files a release is cut from and fails when they
# disagree; it writes nothing. Run it before `make release` (the release target
# runs it too). It fails when
#   - version.go, CITATION.cff or an installer carries a version other than codemeta.json's,
#     or CITATION.cff's date-released is not datePublished (run `make generate`),
#   - datePublished is not today's date, the release day,
#   - v$(VERSION) is already tagged here or on origin (codemeta.json was not bumped),
#   - releaseNotes are the same as the last tag's (not written for this release),
#   - softwareRequirements names a github.com/rsdoiel module at a version go.mod does not require,
#   - the Go version policy fails (check-go-version),
#   - the tree is not committed and pushed (check-committed).
check-release: .FORCE
	@FAIL=0; V="$(VERSION)"; TODAY="$$(date +%Y-%m-%d)"; \
	bad() { echo "check-release: $$1"; FAIL=1; }; \
	[ -n "$$V" ] || bad "codemeta.json has no version"; \
	GOV="$$(sed -n 's/^ *Version = "\(.*\)".*/\1/p' version.go | head -1)"; \
	[ "$$GOV" = "$$V" ] || bad "version.go has '$$GOV', codemeta.json has '$$V' (run make generate)"; \
	CFF="$$(sed -n 's/^version: *//p' CITATION.cff | head -1)"; \
	[ "$$CFF" = "$$V" ] || bad "CITATION.cff has '$$CFF', codemeta.json has '$$V' (run make generate)"; \
	DR="$$(sed -n 's/^date-released: *//p' CITATION.cff | head -1)"; \
	PUB="$$(jq -r '.datePublished // empty' codemeta.json)"; \
	[ "$$DR" = "$$PUB" ] || bad "CITATION.cff date-released is '$$DR', datePublished is '$$PUB' (run make generate)"; \
	[ "$$PUB" = "$$TODAY" ] || bad "datePublished is '$$PUB', today is '$$TODAY': set datePublished and dateModified to the release day"; \
	for F in installer.sh installer.ps1; do \
		[ -f "$$F" ] || continue; \
		IV="$$(grep -m1 'VERSION *= *"' "$$F" | sed 's/.*VERSION *= *"\([^"]*\)".*/\1/')"; \
		[ "$$IV" = "$$V" ] || bad "$$F has '$$IV', codemeta.json has '$$V' (run make generate)"; \
	done; \
	if git rev-parse -q --verify "refs/tags/v$$V" >/dev/null; then bad "v$$V is already tagged here: codemeta.json was not bumped"; fi; \
	if git ls-remote --exit-code --tags origin "refs/tags/v$$V" >/dev/null 2>&1; then bad "v$$V is already tagged on origin: codemeta.json was not bumped"; fi; \
	NEW="$$(jq -r '.releaseNotes // empty' codemeta.json)"; \
	[ -n "$$NEW" ] || bad "codemeta.json has no releaseNotes"; \
	LAST="$$(git tag --list 'v*' --sort=-v:refname | head -1)"; \
	if [ -n "$$LAST" ] && [ "$$LAST" != "v$$V" ]; then \
		OLD="$$(git show "$$LAST:codemeta.json" 2>/dev/null | jq -r '.releaseNotes // empty')"; \
		[ "$$NEW" != "$$OLD" ] || bad "releaseNotes are the same as $$LAST's: write them for v$$V"; \
	fi; \
	for REQ in $$(jq -r '.softwareRequirements[]? | select(startswith("github.com/rsdoiel/")) | gsub(" "; "@")' codemeta.json); do \
		M="$${REQ%%@*}"; MIN="$${REQ##*@}"; \
		GM="$$(grep -o "$$M v[^ ]*" go.mod | head -1 | sed 's/.* v//')"; \
		[ -n "$$GM" ] || { bad "softwareRequirements names $$M, which go.mod does not require"; continue; }; \
		[ "$$GM" = "$$MIN" ] || bad "softwareRequirements says $$M >= $$MIN, go.mod requires v$$GM"; \
	done; \
	$(MAKE) -s check-go-version || FAIL=1; \
	$(MAKE) -s check-committed || FAIL=1; \
	if [ $$FAIL -ne 0 ]; then echo "check-release: v$$V is NOT ready to release"; exit 1; fi; \
	echo "check-release: v$$V is consistent"

# DIST_ALLOWED matches every path a release archive may hold: the program, the
# manual page (rendered and as Markdown) and the project's own documents.
# Anything else is a stray.
DIST_ALLOWED = ^(LICENSE|codemeta\.json|CITATION\.cff|README\.md|CHANGES\.md|INSTALL\.md|[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*\.[0-9]\.md|bin/|bin/[A-Za-z0-9_-]+(\.exe)?|man/|man/man[0-9]/|man/man[0-9]/[A-Za-z0-9_-]+(\.[A-Za-z0-9_-]+)*\.[0-9])$$

# check-dist fails when a zip in dist/ holds a file outside DIST_ALLOWED, and when
# there is no zip to check. The release target runs it before it says it is ready.
check-dist: .FORCE
	@FAIL=0; N=0; for Z in dist/*.zip; do \
		[ -f "$$Z" ] || continue; N=$$((N+1)); \
		BAD=$$(unzip -Z1 "$$Z" | grep -Ev '$(DIST_ALLOWED)' || true); \
		if [ -n "$$BAD" ]; then echo "check-dist: $$Z holds files that are not part of a release:" >&2; echo "$$BAD" | sed 's/^/  /' >&2; FAIL=1; fi; \
	done; \
	if [ $$N -eq 0 ]; then echo "check-dist: no zip in dist/ to check" >&2; exit 1; fi; \
	if [ $$FAIL -ne 0 ]; then exit 1; fi; \
	echo "check-dist: $$N archives hold only release files"

# release builds the archives from the committed, pushed tree. It does not run
# generate: generate, commit and push first.
release: check-release man setup_dist distribute_docs dist/Linux-x86_64 dist/Linux-aarch64 dist/macOS-x86_64 dist/macOS-arm64 dist/Windows-x86_64 dist/Windows-arm64
	@$(MAKE) -s check-dist
	@$(MAKE) -s check-committed
	@printf "\nready to run\n\n\trelease.bash\n\n"

.FORCE:
