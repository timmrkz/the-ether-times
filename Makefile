# One command does everything:
#
#   make            install what is missing, build the app
#   make run        the same, then start the app
#
# That is the whole of it for everyday work. make installs the tools this
# machine lacks and builds the one program the app ships beside itself,
# llama-server, once, and after that it is an ordinary build. The models
# are not make's business: the app fetches the speech model and the
# language model itself, on first run.
#
# The rest, for when you want one part of it:
#
#   make motion     the controls and the marks of work in hand, in a browser
#   make app        the macOS bundle, The Ether Times.app, which make run starts
#   make install    the same, into /Applications, where it updates itself
#   make update-key make the key updates are signed with, once, see
#                   docs/UPDATES.md
#   make icon       the .icns, from build/icon.png. make app does it for you
#   make llama      build the llama-server we ship again, from scratch
#   make notices    write the licence notices again, from what the programs
#                   are built from
#   make test       all tests: lint, interface, unit and fuzz. CI
#                   runs each part in a job of its own, with the same
#                   command
#   make lint       gofmt, go vet, golangci-lint, that the scripts read by
#                   their shell, zizmor over the workflows, and the tests
#                   of the repository's rules
#   make unit       the Go tests, under the race detector except on a Mac.
#                   UNITSHARD=1/3 runs a third of them, as CI does, and
#                   the tests that took over SLOWEST, 5s, are named last
#   make fuzz       the fuzz targets, FUZZTIME executions each, or
#                   FUZZMINUTES for all of them together
#   make interface  the interface type check, its own tests, and that no
#                   interface test waits on the clock
#   make walks      the interface against the real Go side, in Playwright's
#                   Chromium, WALKBROWSER=webkit in its WebKit
#   make prompts    the prompts of this checkout against main's, asked of
#                   the language model on stories already decided about.
#                   PROMPT=judge, write or plan tests one, FROM=a report
#                   reads that in place of the app's folder and KEEP=a folder
#                   keeps the answers there, see The prompts in
#                   docs/TESTING.md
#   make check      what this machine still needs to run ethertimes
#   make published  this checkout's build check on main's newest build
#   make tools      install the missing tools and nothing else
#   make models     download the models for the command line, which has no
#                   window to ask in
#   make clean      remove what make built and downloaded into the project
#
# The programs land in bin/. Details are in docs/BUILD.md.

SHELL := /bin/sh

GO ?= go
NPM ?= npm
# The release tool, which make runs for the steps of the build around the
# compiler, see internal/appbuild. It needs no C, so it is built without
# cgo, and the toolchain check can say a C compiler is missing instead of
# failing to build itself for want of one.
RELEASE = CGO_ENABLED=0 $(GO) run ./cmd/ethertimes-release
# How much work each fuzz target does in make test, as a number of
# executions. A count and not a clock, so a run here and a run in CI do the
# same thing on a fast machine and a slow one. A duration like 30s also
# works, for a deep run by hand.
FUZZTIME ?= 10000x
# How many minutes the whole fuzzing may take, shared evenly between the
# targets, in place of FUZZTIME for each. For the night, whose job has a
# time limit: 30 seconds for each target outgrew it once there were 72.
FUZZMINUTES ?=
# Only these fuzz targets, by name and separated by spaces, or all of them.
FUZZTARGETS ?=
BIN := bin
STAMPS := .build
# The tests take llama-server from the PATH, and on a Mac make puts the
# one it built first, the one the app ships with and takes no other.
TOOLS_FIRST := $(PATH)
EXE :=
ifeq ($(OS),Windows_NT)
EXE := .exe
endif
UNAME := $(shell uname -s 2>/dev/null)

# Go 1.27 builds its own code for macOS 13, so everything else is built for
# the same version. Without this, clang builds C code for the running macOS
# and some libraries ask for 10.13, and the linker warns about the mismatch.
# The linker flag comes last on the command line, so it wins over the
# libraries' own.
MACOS_MIN := 13.0
LDFLAGS :=
# WERROR=1 fails the build on a warning, the way CI holds the Mac build to
# none: on a Mac clang's, with -Werror, and Apple's linker's, with
# -fatal_warnings, and everywhere the interface build's, Vite's,
# Rolldown's, Svelte's and Node's, through frontend/vite.config.ts. Each
# warning is still printed where it comes from. Go and make print few
# warnings of their own, and those are not counted. Off by default, so a
# warning on a Mac of one's own is read and not in the way. A failed
# interface build leaves no index.html, so the next make builds it again.
WERROR ?=
CWARNINGS := $(if $(filter 1,$(WERROR)),-Werror)
ifeq ($(UNAME),Darwin)
TOOLS_FIRST := $(CURDIR)/$(BIN):$(PATH)
export MACOSX_DEPLOYMENT_TARGET := $(MACOS_MIN)
export CGO_CFLAGS := -O2 -g -mmacosx-version-min=$(MACOS_MIN) $(CWARNINGS)
export CGO_CXXFLAGS := -O2 -g -mmacosx-version-min=$(MACOS_MIN) $(CWARNINGS)
# Go hands CGO_LDFLAGS to the linker of every program with C in it, which
# on a Mac is every program here. -headerpad_max_install_names leaves room
# in the program's header for the paths carry-libs adds, where it looks
# for the speech libraries. Go leaves that room by itself only while it
# keeps the debug information, which a shipped program no longer has, see
# SHIP_LDFLAGS: without it install_name_tool had no room, and the programs
# could not find their libraries.
# The comma in a linker flag would end make's $(if), so the flag is a
# variable of its own.
FATAL_LINK := -Wl,-fatal_warnings
export CGO_LDFLAGS := -O2 -g -Wl,-headerpad_max_install_names $(if $(filter 1,$(WERROR)),$(FATAL_LINK))
LDFLAGS := -extldflags=-mmacosx-version-min=$(MACOS_MIN)
endif

# The speech library is native code, so Go's C support must be on. Go never
# downloads another toolchain behind your back, unless GOTOOLCHAIN is set
# on purpose, as the cloud environment does.
export CGO_ENABLED := 1
GOTOOLCHAIN ?= local
export GOTOOLCHAIN

# TIDY=0 skips resolving the Go modules, for machines without network.
TIDY ?= 1

# Whether make may install what this machine is missing. On, because one
# command has to be enough to get from a fresh machine to a running app.
# Off wherever CI is set: a build runner installs its own packages from its
# own workflow, and handing it a Homebrew would be a different build from
# the one it was asked for.
INSTALL ?= $(if $(CI),0,1)

# What says which packages the interface is built with, and how npm installs
# them. The interface is built again when either changes, since a newer
# package that only another package brings changes the lock file alone. A
# copy that was built before, Build on this Mac's, kept the old one.
UI_PACKAGES := frontend/package-lock.json frontend/.npmrc
UI_SOURCES := $(shell find frontend/src -type f 2>/dev/null) frontend/index.html $(UI_PACKAGES) \
	frontend/package.json frontend/vite.config.ts frontend/svelte.config.js frontend/tsconfig.json
UI_BUILT := cmd/ethertimes-app/dist/app/index.html
LICENCES_BUILT := cmd/ethertimes-app/dist/licences.json

# What the build workflow says about a build of the app: its version, the
# channel it came from and the commit. A build made here leaves them empty,
# and follows no channel until one is picked in the app. BUILD_HERE=1 is
# the app's own build of a channel, Build on this Mac on Updates, which
# says the rest as the workflow would and that it was made on the Mac. See
# docs/UPDATES.md.
BUILD_VERSION ?=
BUILD_CHANNEL ?=
BUILD_COMMIT ?=
BUILD_HERE ?=
# The processor the app is built for, as Go names it, arm64 for Apple
# silicon. Empty builds for this machine. builds.yml builds the update on
# an Intel Mac, whose Macs start in seconds where GitHub's Apple silicon
# Macs kept a third of the jobs waiting five or ten minutes, and sets
# arm64. Only the app is built for it: what make runs on the way, go
# generate and the release tool, stays this machine's. llama-server is
# built for it by scripts/build-llama.sh, which reads it too.
BUILD_ARCH ?=
export BUILD_ARCH
# What every program that ships is built with. -s -w leaves out the symbol
# table and the debug information, 6.5 MB of the app's 14 MB in the zip an
# update downloads. Nobody reads them from a build: a panic and a hang dump
# still name every function and line, from the table Go keeps to run.
# -buildvcs=false leaves out the commit Go stamps in by itself, which made
# every program differ from the build before it even where its code did
# not, so an update could not tell what it already had. A build of the app
# still says its commit, in buildCommit below. See docs/UPDATES.md.
SHIP_FLAGS := -trimpath -buildvcs=false
SHIP_LDFLAGS := -s -w
APP_LDFLAGS := $(SHIP_LDFLAGS) $(LDFLAGS) -X main.buildVersion=$(BUILD_VERSION) -X main.buildChannel=$(BUILD_CHANNEL) -X main.buildCommit=$(BUILD_COMMIT) -X main.buildHere=$(BUILD_HERE)

PROGRAMS := $(BIN)/ethertimes-app$(EXE)

.PHONY: all run app install update-key icon motion llama notices deps tools-beside test unit fuzz interface walks lint golangci-lint zizmor check published tools models prompts prompts-model clean help toolchain has-go modules $(PROGRAMS)

all: deps toolchain $(PROGRAMS) tools-beside
	@echo "Ready: $(PROGRAMS)"
	@$(RELEASE) toolchain -running

# What this machine is missing, installed. Before the toolchain check,
# because the toolchain is one of the things it installs, and it costs
# nothing when there is nothing to do: every check inside it is a command -v
# or a file test.
deps:
ifeq ($(INSTALL),1)
	@sh scripts/tools.sh $(STAMPS)/llama
endif

# Our own llama-server goes beside the app, which is the only place the
# app takes it from, and only once it is checked to be the file whose sum
# was built into it, see scripts/tool-sums.sh.
#
# A tool that is not there stops make. NOTOOLS=1 builds the app without
# it, for a runner that only proves the app links, and it then runs no
# tool.
#
# Its licence text comes with it, because the release tool's bundle
# carries whatever LICENSE-* it finds here into the app.
NOTOOLS ?=
tools-beside:
ifneq ($(NOTOOLS),1)
	@if [ ! -x $(STAMPS)/llama/bin/llama-server ]; then \
		echo "$(STAMPS)/llama/bin/llama-server is missing, and the app runs no other. Build it with make llama."; \
		exit 1; \
	fi
	@mkdir -p $(BIN)
	@cp $(STAMPS)/llama/bin/llama-server $(BIN)/
	@echo "Using our own llama-server"
endif
	@if [ -f $(STAMPS)/llama/bin/LICENSE-llama.cpp ]; then cp $(STAMPS)/llama/bin/LICENSE-llama.cpp $(BIN)/; fi

# The comment at the top of this file, however long it grows.
help:
	@awk '!/^#/ { exit } { sub(/^# ?/, ""); print }' Makefile

# Go, a C compiler and the rest a build needs, checked before anything is
# built, by the release tool, see toolchain.go in internal/appbuild. Go
# itself is checked here, since without it the tool cannot run.
# go run keeps the tool it built, so a make with nothing to do pays for no
# build of it.
has-go:
	@command -v $(GO) >/dev/null 2>&1 || { \
		echo "missing  Go, $(if $(filter Darwin,$(UNAME)),brew install go,$(if $(EXE),winget install GoLang.Go,Go from https://go.dev/dl))"; exit 1; }

toolchain: has-go
	@$(RELEASE) toolchain

# The project's own Go packages. Checked by content on every run, because
# copied files keep old timestamps and would fool a time-based check.
# go.sum is rewritten to match go.mod, and the downloads are only shown when
# something fails. A build runner changes no file of the checkout, so in
# CI an untidy go.mod or go.sum fails instead, where a machine of one's
# own would tidy it quietly and it would be committed that way.
modules:
	@mkdir -p $(STAMPS)
ifeq ($(TIDY),1)
	@sum=$$(cat go.mod go.sum 2>/dev/null | cksum); \
	if [ "$$sum" != "$$(cat $(STAMPS)/modules 2>/dev/null)" ]; then \
		if [ -n '$(CI)' ]; then \
			out=$$($(GO) mod tidy -diff 2>&1) || { echo "go.mod and go.sum are not tidy, run go mod tidy:"; echo "$$out"; exit 1; }; \
		else \
			echo "Resolving Go modules"; \
			out=$$($(GO) mod tidy 2>&1) || { echo "$$out"; exit 1; }; \
		fi; \
		cat go.mod go.sum | cksum > $(STAMPS)/modules; \
	fi
endif

# The interface's packages, exactly as locked.
frontend/node_modules/.package-lock.json: $(UI_PACKAGES)
	@echo "Installing the interface packages"
	@out=$$(cd frontend && $(NPM) ci --no-audit --no-fund --loglevel=error 2>&1) || { echo "$$out"; exit 1; }

# The interface, built from frontend/ into cmd/ethertimes-app/dist/app/, which
# is not in the repository. It needs the Node major the CI image pins,
# which the release tool checks, see toolchain.go in internal/appbuild.
$(UI_BUILT): $(UI_SOURCES)
	@$(RELEASE) toolchain -interface
	@$(MAKE) -s --no-print-directory frontend/node_modules/.package-lock.json
	@echo "Building the interface"
	@cd frontend && WERROR='$(WERROR)' $(NPM) run --silent build -- --logLevel warn || { rm -f $@; exit 1; }

# The app is always handed to go build, which rebuilds only what changed
# and takes a moment otherwise. The speech library travels with the
# program rather than being found in the Go module cache, which exists on
# no machine but the one that built it. See carry.go in internal/appbuild.
# Done on every build rather than only when packaging, so what is run
# every day is what is shipped.
#
# The SHA-256 of the tool tools-beside puts beside the app is built into
# it, see scripts/tool-sums.sh. It is worked out as the app is built, not
# when this file is read, because make builds the tool after reading it.

# The licence of every Go module the programs compile on this system and
# of every package in the interface bundle, written by the build from what
# it really has and built into the app beside notices/. It is never in the
# repository, so a new version needs nothing written by hand. It stops the
# build on a licence that is not on the list in notices/licence. go
# generate runs it, from the directive beside the app's go:embed, which
# names this file, so the release tool sees the app is built with it.
$(LICENCES_BUILT): go.mod go.sum $(UI_BUILT)
	@echo "Writing the licences of the Go modules and the interface's packages"
	@$(GO) generate ./cmd/ethertimes-app

$(BIN)/ethertimes-app$(EXE): modules $(UI_BUILT) $(LICENCES_BUILT)
	@echo "Building $@"
	@sums=$$(sh scripts/tool-sums.sh $(STAMPS)) && \
		$(if $(BUILD_ARCH),GOARCH=$(BUILD_ARCH)) $(GO) build $(SHIP_FLAGS) -tags production -ldflags "$(APP_LDFLAGS) -X ethertimes/engine/tool.sums=$$sums" -o $@ ./cmd/ethertimes-app
	@$(RELEASE) carry-libs $@ $(BIN)/lib

# The bundle a customer gets, made out of what is already in bin/. It is
# not only for shipping: make run starts it, so the app run every day has
# the same Info.plist, the same privacy prompts and the same tools inside
# the same folder as the one a customer opens. See docs/PACKAGING.md.
#
# Only on macOS. A .app on another system would be a folder nothing reads.
app: all
ifeq ($(UNAME),Darwin)
	@$(RELEASE) bundle $(BIN) $(BIN)
endif

# The app where apps live, which is where it updates itself: from then on
# it is started like any other app and follows the channel picked in its
# settings. Built here, it carries no quarantine mark, so macOS opens it
# without asking. See docs/UPDATES.md.
install: app
ifeq ($(UNAME),Darwin)
	@rm -rf "/Applications/The Ether Times.app"
	@ditto "$(BIN)/The Ether Times.app" "/Applications/The Ether Times.app"
	@echo "Installed /Applications/The Ether Times.app"
else
	@echo "make install puts the Mac app in /Applications, and this is not a Mac."
endif

# The update key, made once, on Tim's Mac. The public half goes into
# cmd/ethertimes-app/update-key.txt and the private half to the clipboard,
# never to a file. See docs/UPDATES.md.
update-key: toolchain modules
	@$(RELEASE) key

# The icon on its own, for when build/icon.png changed and you want to see
# it without building everything. make app does this by itself.
icon:
	@sh scripts/make-icon.sh

# Started from inside the bundle rather than with open, so the log stays in
# this terminal. macOS reads the Info.plist either way, because it finds the
# bundle by walking up from the program, so the prompts are the real ones.
run: app
ifeq ($(UNAME),Darwin)
	@"$(BIN)/The Ether Times.app/Contents/MacOS/ethertimes-app"
else
	@$(BIN)/ethertimes-app$(EXE)
endif

# The llama-server we ship, so choosing a local model is not an instruction
# to go and install something. make builds it when it is not there or its
# script changed, see scripts/tools.sh. This builds it again whatever is
# there, for when the last one went wrong.
llama:
	@rm -rf $(STAMPS)/llama
	@sh scripts/build-tools.sh --then sh scripts/build-llama.sh $(STAMPS)/llama
	@sh scripts/build-llama.sh --recipe >$(STAMPS)/llama/built

# The licence of what the programs bring with them whose version is pinned
# by hand, and the text each asks to travel with every copy, into notices/,
# which the app shows under Licences: Go, llama-server with what is in
# it, the speech runtime, the fonts and the models. It reads the source
# tree llama-server is built from, so it builds everything first. The tests say when it is due:
# a pinned version that changed without it. The Go modules and the
# interface's packages are not in it, see $(LICENCES_BUILT).
notices: all
	@$(GO) run ./notices/gen
	@printf 'ok  \tnotices\n'

# Every way the app says work is in hand, on one page, in a browser. It is
# preview material and never goes into the app.
motion: frontend/node_modules/.package-lock.json
	@cd frontend && npx vite --config preview/motion.config.ts

# Everything, the quickest answer first. Each part stands alone as well,
# because none needs another, and CI runs each in jobs of its own.
test: lint interface unit fuzz walks

# The interface against the real Go side, see The walks in
# docs/TESTING.md: the interface built for the bridge, then TestWalks,
# which serves it with the app's own service and runs each walk in
# frontend/preview/walks with Node. It needs the Chromium the pinned
# Playwright drives, which CI's walks image holds, see
# docker/ci/Dockerfile, and WALKBROWSER=webkit its WebKit. Anywhere else
# make installs the browser the first time, with Playwright's own
# installer, where Playwright keeps its browsers, unless WALKEXECUTABLE
# names one. Whether it is there is a file test. A walk waits on what
# the page shows, so one that hangs is ended by go test after
# WALKTIMEOUT, which prints where it was.
WALKBROWSER ?=
WALKEXECUTABLE ?=
WALKTIMEOUT ?= 4m
walks: frontend/node_modules/.package-lock.json
	@if [ -z '$(WALKEXECUTABLE)' ] && [ '$(INSTALL)' = 1 ]; then \
		browser=$$(cd frontend && node -e "const p = require('playwright'); console.log(p['$(or $(WALKBROWSER),chromium)'].executablePath())") && \
		if [ ! -x "$$browser" ]; then \
			echo "Installing the browser the walks drive"; \
			out=$$(cd frontend && $(NPM) exec -- playwright install $(or $(WALKBROWSER),chromium) 2>&1) || { echo "$$out"; exit 1; }; \
		fi; \
	fi
	@cd frontend && $(NPM) exec -- vite build --config preview/bridge.config.ts --logLevel error
	@ETHERTIMES_WALKS=1 WALKBROWSER='$(WALKBROWSER)' WALKEXECUTABLE='$(WALKEXECUTABLE)' $(GO) test -count=1 -timeout $(WALKTIMEOUT) -run '^TestWalks$$' ./cmd/ethertimes-app

# The tests run with the race detector, because the app is a queue of jobs
# on their own goroutines and a window asking them things from another, and
# a race there is a bug that only shows up on someone else's machine.
#
# This also runs the seed corpus of every fuzz target, so a machine that
# only runs make unit still covers every case anyone has found so far. What
# it does not do is look for new ones.
#
# On a Mac without the race detector: the Go code is the same as on
# Linux, where it runs with it, and it makes the tests 1.7 times slower.
# And without the read of the workflows and the docs, which is the same on
# every machine. RACE= and UNITSKIP= say otherwise.
#
# And in CI on a Mac without Go's test cache, -count=1. To keep a result,
# go test checks again every file the tests read, and the app's and the
# engine's tests read files over 200000 times. On CI's Macs that took 24 s
# after the last test had passed, every run, and on Linux under a second.
# The two never came from the cache on a Mac in the runs on main from 14
# to 16 November, since a push that changes Go changes what they build on,
# and the small packages run again in seconds beside them.
#
# UNITSHARD=1/3 runs a third of the tests, by the first letters of their
# names, which is how CI spreads them over three machines, and 1/1 all of
# them, for a change that needs one machine. The patterns
# never change, because Go keys its test cache on them, and -skip takes
# exactly what the two -run leave. The engine's tests whose names start
# with A are a third of all the time, so they are split by their second
# letter. UNITFLAGS is one more flag for go test, passed as it is.
#
# UNITPKGS names the packages to test, every one unless it says.
#
# UNITTIMEOUT is how long one package's tests may take before go test
# ends them and prints every goroutine. A test waits on signals and never
# on the clock, so one whose signal never comes hangs until then. Go's own
# ten minutes here, and CI sets 4m, under its five-minute jobs.
#
# go test runs through gotestsum, the tool most Go projects use for
# this. It prints the lines go test prints, and at the end every test that
# failed again with what it printed, so a failure is the last thing in the
# log, in CI too. Then it names every test that took over SLOWEST, slowest
# first, so a slow test shows without a second run. Every test's time is
# kept in UNITJSON, for a closer look.
ifeq ($(UNAME),Darwin)
RACE ?=
UNITSKIP ?= $(LINTPKGS)
UNITCOUNT := $(if $(CI),-count=1)
else
RACE ?= -race
UNITSKIP ?= $(LINTPKGS)
endif
UNITSHARD ?=
ifeq ($(UNITSHARD),1/1)
UNITFLAGS ?=
else ifeq ($(UNITSHARD),1/3)
UNITFLAGS ?= -run=^Test(A[^S-Z]|[B-O])
else ifeq ($(UNITSHARD),2/3)
UNITFLAGS ?= -run=^Test(A[S-Z]|[P-S])
else ifeq ($(UNITSHARD),3/3)
UNITFLAGS ?= -skip=^Test(A[^S-Z]|[B-O])|^Test(A[S-Z]|[P-S])
else ifneq ($(UNITSHARD),)
$(error UNITSHARD is 1/1, 1/3, 2/3 or 3/3, not $(UNITSHARD))
endif
UNITFLAGS ?=
UNITPKGS ?= ./...
UNITTIMEOUT ?= 10m
SLOWEST ?= 5s
UNITJSON ?= $(STAMPS)/unit-tests.json
GOTESTSUM := gotest.tools/gotestsum@v1.13.0
unit: toolchain modules
	@pkgs=$$($(GO) list $(UNITPKGS)) || exit 1; \
	$(if $(UNITSKIP),pkgs=$$(printf '%s\n' "$$pkgs" | grep -vxF $(foreach p,$(UNITSKIP),-e $(p)));) \
	[ -n "$$pkgs" ] || { echo "no Go package to test"; exit 0; }; \
	mkdir -p $(dir $(UNITJSON)) && status=0 && \
	PATH="$(TOOLS_FIRST)" \
		$(GO) run $(GOTESTSUM) --format standard-quiet --hide-summary skipped --jsonfile $(UNITJSON) --raw-command -- \
		$(GO) test -json $(RACE) $(UNITCOUNT) -timeout $(UNITTIMEOUT) $(if $(UNITFLAGS),'$(UNITFLAGS)') \
		-ldflags '$(LDFLAGS)' $$pkgs || status=$$?; \
	slow=$$($(GO) run $(GOTESTSUM) tool slowest --jsonfile $(UNITJSON) --threshold $(SLOWEST)); \
	[ -z "$$slow" ] || printf 'The tests that took over $(SLOWEST), slowest first:\n%s\n' "$$slow"; \
	exit $$status

# The fuzzing runs without the race detector: it is the same code, many more
# times over.
#
# Every fuzz target does FUZZTIME executions, one worker each, as many
# targets at a time as the machine has cores: go test fuzzes one target at
# a time, and one worker on each core finds as much as one target on all
# of them. The targets are found in the source, by git grep: asking go
# test -list for them compiles the tests of every package first, two
# minutes of CI's fuzz job before anything is fuzzed. A new crasher is
# written to testdata/fuzz/ next to the code, where it stays as a seed.
# Shrinking a crasher gets a count too, so it cannot take the clock's
# minute go gives it by default.
CORES := $(shell getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)
fuzz: toolchain modules
	@mkdir -p $(STAMPS) && git grep -E '^func Fuzz[A-Za-z0-9_]*\(f \*testing\.F\)' -- '*_test.go' | \
		awk -F: -v only='$(strip $(FUZZTARGETS))' -v all='$(FUZZTIME)' \
		-v minutes='$(strip $(FUZZMINUTES))' -v cores='$(CORES)' ' \
		BEGIN { split(only, o, " "); for (i in o) want[o[i]] = 1 } \
		{ dir = $$1; sub(/\/[^\/]*$$/, "", dir); name = $$2; sub(/^func /, "", name); sub(/\(.*/, "", name); \
			delete want[name]; \
			if ((only == "" || index(" " only " ", " " name " ")) && all !~ /^0[xs]?$$/) run[++n] = "./" dir " " name } \
		END { if (minutes != "" && n) { s = int(minutes * 60 / int((n + cores - 1) / cores)); all = (s < 1 ? 1 : s) "s" } \
			for (i = 1; i <= n; i++) print run[i], all; \
			for (w in want) { print "there is no fuzz target called " w >"/dev/stderr"; bad = 1 } exit bad }' \
		>$(STAMPS)/fuzz-runs
	@PATH="$(TOOLS_FIRST)" xargs -r -P $(CORES) -n 3 sh -c \
		'out=$$($(GO) test -run "^$$" -fuzz "^$$1\$$" -fuzztime "$$2" -fuzzminimizetime 100x -parallel 1 "$$0" 2>&1) \
		&& case $$out in *"no fuzz tests"*) false ;; esac \
		&& printf "ok  \t%s %s\n" "$$1" "$$2" || { printf "FAIL\t%s\n%s\n" "$$1" "$$out"; exit 1; }' <$(STAMPS)/fuzz-runs

# The interface needs Node and nothing else, no Go and no system libraries,
# which is why it is worth having on its own: it answers in well under a
# minute while the Go work is still going.
interface:
	@command -v $(NPM) >/dev/null 2>&1 || { \
		echo "missing  npm, $(if $(filter Darwin,$(UNAME)),brew install node,$(if $(EXE),winget install OpenJS.NodeJS,it comes with Node from https://nodejs.org))"; exit 1; }
	@$(MAKE) -s --no-print-directory frontend/node_modules/.package-lock.json
	@out=$$(cd frontend && $(NPM) run --silent check 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tinterface types\n'
	@out=$$(cd frontend && $(NPM) run --silent test 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tinterface rules\n'
	@out=$$(cd frontend && $(NPM) run --silent lint 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tinterface waits on no clock\n'

# Everything that reads the code without running it, over the whole tree,
# the same here and in CI. gofmt and go vet. That ./... is our packages
# and nothing the interface's packages carry. That no Go test waits
# on the clock, see .golangci.yml. That no code only tests call is
# outside the tests, read without them. Every script read by the shell its
# first line names. And the tests of the repository's own rules,
# LINTPKGS, which read the docs, the workflows and the interface's code,
# and so run with lint on every pull request rather than with the Go tests.
# zizmor reads the workflows and the actions for the ways a run can be
# taken over or its token taken, a checkout that keeps its token first,
# and fails on anything .github/zizmor.yml or a comment on the line does
# not let through with its reason. Offline, so it asks GitHub nothing.
LINTPKGS := ethertimes/internal/workflows ethertimes/internal/naming
# golangci-lint is pinned once, by the CI image's FROM line, which
# Dependabot raises.
GOLANGCI_LINT_VERSION := $(shell sed -n 's/^FROM golangci\/golangci-lint:v\([0-9.]*\)-.*/\1/p' docker/ci/Dockerfile)
# In the CI image the checkers are there already, see
# docker/ci/Dockerfile and ETHERTIMES_CI_TOOLS there. CI fetches neither
# of the two below and fails on a version the image lacks, or on a job
# that runs outside the image, rather than fetch it.
CITOOLS := $(ETHERTIMES_CI_TOOLS)
GOLANGCI_LINT := $(or $(CITOOLS),$(STAMPS))/golangci-lint-$(GOLANGCI_LINT_VERSION)/golangci-lint
lint: toolchain modules golangci-lint zizmor frontend/node_modules/.package-lock.json
	@out=$$(gofmt -l $$(git ls-files '*.go')); [ -z "$$out" ] || { echo "gofmt -w these:"; echo "$$out"; exit 1; }
	@printf 'ok  \tgofmt\n'
	@$(GO) vet ./...
	@printf 'ok  \tgo vet\n'
	@! $(GO) list ./... | grep /node_modules/ || { echo "go list ./... takes in the packages above, see the ignore in go.mod"; exit 1; }
	@out=$$($(GOLANGCI_LINT) run ./... 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tGo tests wait on no clock\n'
	@out=$$($(GOLANGCI_LINT) run --tests=false --enable-only=unused ./... 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tno code only tests call\n'
	@for s in $$(git ls-files '*.sh'); do \
		case $$(head -n 1 "$$s") in *bash*) bash -n "$$s" ;; *) sh -n "$$s" ;; esac || exit 1; \
	done
	@printf 'ok  \tscripts read\n'
	@out=$$($(ZIZMOR) --offline --quiet --no-progress .github 2>&1) || { echo "$$out"; exit 1; }
	@printf 'ok  \tworkflows read by zizmor\n'
	@$(GO) test $(LINTPKGS)

# The release golangci-lint builds and checks against its own checksums,
# as its install.sh does. Not install.sh itself, which asks github.com's
# release page for the tag, a page a cloud session cannot reach. Fetched
# into the build folder, the way Go fetches a module: it installs
# nothing on the machine. CI takes it from its image, see above.
golangci-lint: $(GOLANGCI_LINT)
$(GOLANGCI_LINT):
	@if [ -n '$(CITOOLS)$(CI)' ]; then echo "golangci-lint $(GOLANGCI_LINT_VERSION) is not in the CI image, which docker/ci/Dockerfile takes it into"; exit 1; fi
	@echo "Fetching golangci-lint $(GOLANGCI_LINT_VERSION)"
	@name=golangci-lint-$(GOLANGCI_LINT_VERSION)-$$(uname -s | tr A-Z a-z)-$$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/'); \
		url=https://github.com/golangci/golangci-lint/releases/download/v$(GOLANGCI_LINT_VERSION); \
		tmp=$$(mktemp -d); \
		(cd $$tmp && curl -sSfLO $$url/$$name.tar.gz && curl -sSfLO $$url/golangci-lint-$(GOLANGCI_LINT_VERSION)-checksums.txt && \
			grep " $$name.tar.gz$$" golangci-lint-$(GOLANGCI_LINT_VERSION)-checksums.txt | shasum -a 256 -c - >/dev/null && \
			tar -xzf $$name.tar.gz) && mkdir -p $(@D) && mv $$tmp/$$name/golangci-lint $@; \
		status=$$?; rm -rf $$tmp; exit $$status

# zizmor is a Python package of requirements.txt, pinned there with the
# hashes of its files, so Dependabot raises it with cmake. Installed by
# scripts/build-tools.sh into a folder of its own in the build folder,
# named for its version, so a version raised installs anew. It needs a
# Python of 3.11 or newer. CI takes it from its image, see above.
ZIZMOR_VERSION := $(shell sed -n 's/^zizmor==\([0-9.]*\).*/\1/p' requirements.txt)
ZIZMOR := $(or $(CITOOLS),$(STAMPS))/zizmor-$(ZIZMOR_VERSION)/bin/zizmor
zizmor: $(ZIZMOR)
$(ZIZMOR):
	@if [ -n '$(CITOOLS)$(CI)' ]; then echo "zizmor $(ZIZMOR_VERSION) is not in the CI image, which installs what requirements.txt pins"; exit 1; fi
	@echo "Installing zizmor $(ZIZMOR_VERSION)"
	@sh scripts/build-tools.sh $(STAMPS)/zizmor-$(ZIZMOR_VERSION) zizmor

check: has-go
	@$(RELEASE) toolchain -all || true

# The check publish.yml runs before it signs a build, this checkout's, on
# the build main published last, downloaded and verified the way the app
# downloads it. CI runs it on a pull request that changes the release
# tool, see the job published in ci.yml.
published: has-go
	@$(RELEASE) check -channel main

tools:
	@sh scripts/tools.sh $(STAMPS)/llama

models: toolchain modules
	@$(GO) run ./scripts/models

# The test of the prompts, which the session that changes one runs, see The
# prompts in docs/TESTING.md. CI has no language model. A Mac has the model
# from the app and llama-server from its build. Anywhere else, a cloud
# session, both are made ready the first time.
PROMPT ?=
FROM ?=
BASE ?= origin/main
KEEP ?=
prompts: deps toolchain modules prompts-model
	@$(MAKE) -s --no-print-directory tools-beside
	@$(GO) run ./cmd/ethertimes-prompts -prompt "$(PROMPT)" -from "$(FROM)" -base "$(BASE)" -keep "$(KEEP)" $(PROMPTFLAGS)

prompts-model:
ifneq ($(UNAME),Darwin)
	@[ -x $(STAMPS)/llama/bin/llama-server ] || $(MAKE) --no-print-directory llama
	@$(GO) run ./scripts/models -language
endif

clean:
	@rm -rf $(BIN) $(STAMPS) frontend/node_modules frontend/preview/dist frontend/preview/dist-motion frontend/preview/dist-bridge
	@$(GO) clean -fuzzcache
	@echo "Removed bin/, .build/, frontend/node_modules/, the preview builds and the fuzz corpus"
