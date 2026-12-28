# Building with make

One command, from the top of the repository:

```
make
```

It builds the app into `bin/`, `bin/ethertimes-app`, with llama-server
beside it. That works on a fresh copy of the repository, too.

## What make does

1. Installs what this machine is missing. On macOS that is Homebrew doing
   Go, Node.js and a Python of 3.11 or newer, and
   `scripts/build-tools.sh` putting the tool that builds llama.cpp,
   cmake, in `.build/tools` at the versions
   `requirements.txt` pins as each build starts. Elsewhere it says what
   to install, because those need administrator rights.
2. Builds llama-server, the one program the app ships beside itself, if
   it is not there yet or what its build script does has changed since,
   which is what raising a pin is. A changed comment is no change, see
   `--recipe` in `scripts/build-llama.sh`. Several minutes, once for each
   version. One that did not build stops make, and the next make tries it
   again. Every
   build after this one copies it beside the app, so the app runs a local
   model through the exact llama-server a customer gets. It is the only
   one the app runs: nothing comes from the search path. Every source it
   is built from is fetched and checked against its pinned SHA-256 or
   commit on every build, and the SHA-256 of the finished tool is built
   into the app, which runs it only when it matches, see
   `scripts/tool-sums.sh` and `Find` in `engine/tool/find.go`.
   `NOTOOLS=1` builds the app without it, for a runner that only proves
   the app links, and that app then runs no tool.
3. Checks for Go 1.27 or newer and a C compiler, and stops with the install
   command if one is still missing.
4. Resolves the project's Go modules and writes `go.sum`. This needs the
   network the first time.
5. Installs the interface's packages into `frontend/node_modules`, exactly as
   locked in `package-lock.json`, but only when the interface has to be built.
   `go.mod` ignores that folder, because some of them ship Go code of their
   own, and `./...` names only our packages.
6. Builds the interface into `cmd/ethertimes-app/dist/app/`, when it is missing
   or something in `frontend/` changed. This needs Node.js. The built
   interface is not in the repository.
7. Builds the app, and puts the speech library beside it in `bin/lib`:
   sherpa-onnx's release without speech synthesis, fetched once, 8 to 9
   MB, because the one in the Go module carries espeak-ng, which is GPL 3.
   See [THIRD_PARTY.md](THIRD_PARTY.md#the-speech-library-without-speech-synthesis).
8. Lists anything this machine still needs to run it.

Steps 1 and 2 cost nothing when there is nothing to do: each one is a
`command -v` or a file test, and no package manager is started unless
something is actually missing. Module resolution and the interface only run
when their inputs changed, and Go rebuilds only what changed, so a second
`make` takes a moment. Output from Go and npm is only shown when
something fails.

**The models are not make's business.** The app fetches the speech model
and the language model itself, from Settings. `make models` fetches them
from a terminal.

**A build runner never installs anything.** `CI` in the environment turns
step 1 and step 2 off, so what CI builds is what its own workflow asked for
and nothing else. `make INSTALL=0` does the same by hand.

## Targets

| Command | What it does |
| --- | --- |
| `make` | everything above |
| `make run` | the same, then starts the app. On macOS that is the bundle, from inside it, so the log stays in the terminal and the privacy prompts are the real ones. While the app is open it brings that one forward and ends, so quit it first |
| `make app` | assembles `bin/The Ether Times.app` out of what is already in `bin/`. macOS only, and `make run` does it for you |
| `make install` | `make app`, then copies the app to `/Applications`, where it updates itself from the channel picked on Updates. macOS only. See [UPDATES.md](UPDATES.md#end-to-end) |
| `make update-key` | makes the key the builds to update to are signed with, once, on the user's Mac: the public half into `cmd/ethertimes-app/update-key.txt`, the private half to the clipboard. See [UPDATES.md](UPDATES.md#the-keys) |
| `make motion` | opens every way the app shows work in hand on one page in the browser. Preview material, never in the app |
| `make icon` | builds the `.icns` from `build/icon.png`. `make app` does it for you |
| `make llama` | builds the llama-server the app ships again, from scratch. `make` builds it by itself when it is missing or `scripts/build-llama.sh` builds something else, so this is for when the one there is wrong |
| `make notices` | writes the licence notices in `notices/` again, for what is pinned by hand: Go, the source tree llama-server is built from, the speech runtime and the models. The Go modules and the interface's packages need nothing: every build writes theirs. See [THIRD_PARTY.md](THIRD_PARTY.md) |
| `make test` | everything below: `lint`, `interface`, `unit`, `fuzz` and `walks`, which is what CI runs, see [One way to test](#one-way-to-test) |
| `make lint` | everything that reads the code without running it: `gofmt`, `go vet`, golangci-lint, see [No test waits on the clock](#no-test-waits-on-the-clock) and [No code nothing calls](#no-code-nothing-calls), every script read by its shell, zizmor, see [Keeping up](#keeping-up), and the tests of the repository's own rules, `internal/workflows` and `internal/naming`. The comment over `lint` in the Makefile says the rest |
| `make unit` | every Go test under the race detector, the fuzz seeds included, on a Mac without it, through [gotestsum](https://github.com/gotestyourself/gotestsum), which prints at the end every test that failed. `UNITSHARD`, `UNITFLAGS`, `UNITPKGS`, `UNITTIMEOUT` and `SLOWEST` are said in the comment over `unit` in the Makefile |
| `make fuzz` | every fuzz target, `FUZZTIME` executions each, looking for new cases. `FUZZTARGETS` names some, `CORES` how many run at once |
| `make interface` | a type check of the interface, its own tests, and ESLint. Needs only Node, and fails without npm |
| `make walks` | the walks: the interface built for the bridge, then every walk in `frontend/preview/walks` in Chromium against the real Go side, see [The walks](TESTING.md#the-walks). `WALKBROWSER=webkit` walks in WebKit, `WALKEXECUTABLE` names a browser of another Playwright build, and without it `make walks` installs Playwright's browser the first time, `WALKTIMEOUT` is how long the walks may take, 4m |
| `make check` | what this machine has and what it still needs, with the command for each |
| `make published` | this checkout's build check, the one `publish.yml` runs before it signs, on the build main published last, see [Updates](UPDATES.md) |
| `make tools` | the installing part of `make` and nothing else |
| `make models` | downloads the speech model and the language model into `~/.ethertimes/models`, through the engine's own installers, so each is held to its pinned size and SHA-256 |
| `make prompts` | tests the prompts of this checkout against main's on stories already decided, only when the user asks for it, see [The prompts](TESTING.md#the-prompts) |
| `make clean` | removes `bin/`, `.build/`, `frontend/node_modules/` and the preview builds |
| `make help` | this list |

`make TIDY=0` skips step 4, for a machine without network whose modules are
already in place.

`make app BUILD_ARCH=arm64` builds the app and llama-server for Apple
silicon on an Intel Mac, which is how `builds.yml` builds the update.
Empty, the default, builds for the machine make runs on.

## One way to test

`make test` runs every test there is, in five parts, `make lint`, `make
interface`, `make unit`, `make fuzz` and `make walks`, and each part runs on its own
too. CI runs the same parts with the same commands, a job for each, see
[CI](#ci), so a test runs the same on a Mac, in a cloud session and in
CI. No script picks, runs or reports a test. One job runs no part of
it, `published`, which reads main's build from the network and so is no
test, see [CI](#ci).

Every pull request runs `make lint` and the build, in the job `build`,
whatever it changed, because the repository's own rules read the docs
and the workflows too. Beyond that, a pull request starts only the jobs
whose code it changed, by the filters of the job `changes` in `ci.yml`:

| Changed | Starts |
| --- | --- |
| Go: any file outside `frontend/`, the docs and `.claude/`, a script, the Makefile and the workflows among them, and the files of `frontend/` a Go test reads, the filter `goread` | `linux` and `fuzz` |
| code only a Mac builds, a `*_darwin*.go` file, or `go.mod` or `go.sum`, which bring the modules' own, the filter `mac` | `macos` too |
| the interface: `frontend/`, the Makefile, `.github/workflows/`, `.github/actions/` and `docker/ci/Dockerfile`, which pins Node | `interface` |
| Go or the interface | `walks` |
| the release tool or the updates it reads with, `cmd/ethertimes-release/` and `updates/`, the filter `release` | `published` |
| only the docs, `docs/`, any `.md`, `.claude/` | only `build` |

Whether a push to a pull request needs a build to update to is worked
out of the code by `ethertimes-release`: the app is every package of
ours it imports, by every file but the tests, and every program of ours
its `go generate` runs, like `notices/gen`. So code the app does not
ship takes no Mac. See
[the decision record](decisions/2026-11-25-the-release-tool-knows-what-the-app-is-built-from.md).

A push to main starts every job but `macos`, which runs on main every
night instead, see [On a Mac](#on-a-mac), and `published`, since
`publish.yml` runs main's check on every build of main anyway. Inside a Go job Go's own test
cache picks the packages: CI restores it from main, so `go test ./...`
runs again only the packages whose code or test files changed since, and
says `(cached)` for the rest. The Mac's Go job keeps no results,
`-count=1` in `make unit`.

A filter that missed a file would show as a test that passes on its
pull request and fails on main. So `internal/workflows` reads every Go
test for the files of `frontend/` and `docs/` it names: a file of the
interface a Go test reads has to be in `goread`, and only the tests
`make lint` runs may read the docs.

A cloud session runs the tests of what it changed before a push and
leaves the rest to CI, see the tests rule in CLAUDE.md.

## Tests

`make test` runs every Go test under the race detector, type checks the
interface and runs the interface's own tests with Vitest,
`frontend/src/**/*.test.ts`. The app answers the window from several
goroutines at once, and the store is written from all of them, so the
tests of anything asynchronous use it from several goroutines at once
and let `-race` judge. The fuzzing runs without the detector: it is the
same code, many more times over. It all needs no model, no network and
no API key, see [TESTING.md](TESTING.md).

What reads bytes from outside has a fuzz target, named `Fuzz...` next to
the ordinary tests, and `make test` fuzzes every one of them. `make
fuzz` finds them in the source, with `git grep`, rather than asking go
test, which compiled the tests of every package first.

The work is a number of executions, `FUZZTIME`, 10000 per target, and not a
number of seconds. A count means the same thing on a fast machine and a slow
one, so a run here and a run in CI do the same work. Go fuzzes one target per
process, so `make fuzz` runs as many targets side by side as the
machine has cores, with one worker each. An input that reaches new code
is shrunk before it is kept, and Go shrinks for up to a minute by the
clock, so `make fuzz` gives the shrinking a count too, 100 executions.

`FUZZTIME` also takes a duration, for a deep run by hand:

```
make test                       # 10000 executions per target
make test FUZZTIME=2000x        # quicker, while working on something else
make fuzz FUZZTIME=2m           # two minutes per target, on its own
make fuzz FUZZMINUTES=6         # six minutes in all, shared between the targets
make fuzz CORES=2               # leave some cores alone
make fuzz FUZZTARGETS='FuzzSafeChild FuzzParse'   # only these
```

Every run keeps the inputs it found interesting, in Go's build cache, and
replays them before it starts fuzzing. `go clean -fuzzcache`, which
`make clean` also does, puts it back to the seeds. CI keeps that cache
too, in the Actions cache under `fuzz-v3-`, on a Mac `fuzz-v2-`. A push to main
and the nightly run save it, on a Mac the nightly run alone, and every
pull request starts from the newest, so a run goes on from where the last
one stopped. Should the replay ever take longer than the fuzzing, raise
the number in `ci.yml` and `fuzz-nightly.yml`, which starts the cache over
from the seeds.

`.github/workflows/fuzz-nightly.yml` is the long fuzzing, at night on
main and by hand from the Actions tab, and fuzzes the path target,
`FuzzSafeChild`, on a Mac too, since the Mac's disk takes names in
either case and `/var` is a link there. On Linux it shares
`FUZZMINUTES` between the targets, so a new one never takes the job past
its time limit. A crash fails the run and leaves
the input as an artifact called `crashers`. A failing input is written
to the target's `testdata/fuzz/`. Keep it, it is the test case for the
bug, and it becomes a seed for every later run.

Nobody waits on a run at night, so one that fails on main tells of
itself. Every workflow on a schedule, but for `publish.yml`, whose next
hour does what the last one left, ends with a job `tell`, which runs
only when another of its jobs failed on main and calls `tell.yml`, where
`ethertimes-release failed` opens an issue labelled `tests` and
`priority/critical`. While that issue is open, every night that fails
again adds a line to it. It is closed by the fix, never by a night that
passes. A job no runner took, which GitHub calls cancelled when it has
no arm64 Mac, is no failure of ours: when that is all that went wrong,
`again.yml` runs the run's failed jobs again as it ends, up to five tries
in all, about an hour and a quarter, and when the last finds no runner
either, tells of it in the same issue, with the commit the workflow last
passed on. GitHub skips `tell` for such a
run, so `tell` cannot. A job its time limit ended is told by its name
on the first try, since another would only run out of time again. An
issue about a missing runner has no fix of ours and is closed
by hand once a night passes on a Mac again. See
[2026-11-21-a-failed-night-tells-of-itself.md](decisions/2026-11-21-a-failed-night-tells-of-itself.md).

### No code nothing calls

golangci-lint's `unused`, in `make lint` with forbidigo, fails on a
function, a type, a constant or a variable nothing calls, not even a
test. A second run reads the code without the tests, so code only a
test calls fails too, and lives in a `_test.go` file beside the test.
Code only one system calls, like the keychain on a Mac, lives in that
system's own file, so the run on Linux reads none of it.

### No test waits on the clock

A test never waits, and never on the clock, see CLAUDE.md and the
testing skill in `.claude/skills/testing/`, and two linters hold every
test to the part about the clock:

- golangci-lint, `make lint`, with forbidigo, here only on test files,
  see `.golangci.yml`. It refuses `time.Sleep`, `time.After`, `time.Tick`,
  `time.NewTimer`, `time.NewTicker` and `time.AfterFunc`, a context with
  a deadline, `context.WithTimeout` and `context.WithDeadline`, and a
  check on how long something took, `time.Since` and `time.Until`, by
  type, so `time` under another name is caught too. The few lines that
  keep the real clock on purpose say why on the line, with
  `//nolint:forbidigo // why`. The version is the one `docker/ci/Dockerfile`
  pins, which make fetches into `.build/` and checks against the
  release's checksums.
- ESLint, in `make interface`, see `frontend/eslint.config.js`:
  `setTimeout`, `setInterval`, `Date.now`, `performance.now` and a
  `timeout` or `polling` handed to a wait, and `vi.waitFor` and
  `vi.waitUntil`, in `frontend/src/**/*.test.ts`. What is left is
  counted in `frontend/eslint-suppressions.json`, ESLint's own list.

A clock the test controls is not refused: Vitest's `vi.useFakeTimers`,
and a `time.Sleep` in a `testing/synctest` bubble, whose line says
`//nolint:forbidigo // synctest bubble`.

Tests live next to what they test, so `store.go` is tested by
`store_test.go`.

## CI

`.github/workflows/ci.yml` runs on every pull request and on every push
to main. Its first job, `changes`, reads which files the pull request
changed, and every other job starts only when what it tests changed, see
[One way to test](#one-way-to-test). A push to main starts all but
`macos` and `published`. The jobs run all at once, after `image`, which
the jobs in the CI image wait for. A job is its machine, the checkout,
the setup every job shares, `.github/actions/prepare`, and one make
command, the one a person runs. Only `caches`, on a push to main, comes
after the others and tests nothing:

| Job | Machine | Starts for | What it runs |
| --- | --- | --- | --- |
| `changes` | Linux | a pull request | `dorny/paths-filter`, which reads the files GitHub lists for the pull request |
| `image` | Linux | Go or the interface | the CI image `build`, `linux` and `fuzz` run in, see [The CI image](#the-ci-image), by `.github/workflows/ci-image.yml`. Builds and pushes it only when the registry lacks the image for this commit's recipe |
| `interface` | Linux | the interface | `make interface`. Needs only Node, so it is first back by a long way |
| `build` | Linux, in the CI image | Go or the interface | `make lint`, then `make NOTOOLS=1`, which proves the app and the interface still link. In CI `make` fails on a `go.mod` that is not tidy |
| `linux (1/3)` to `linux (3/3)` | Linux, in the CI image | Go | `make unit UNITSHARD=1/3` to `3/3`, a third of the tests each by the first letters of their names |
| `fuzz` | Linux, in the CI image | Go | `make fuzz`, from the fuzz cache main left, see [Tests](#tests) |
| `walks` | Linux, in the CI image with Chromium | Go or the interface | `make walks`, see [The walks](TESTING.md#the-walks) |
| `published` | Linux, in the CI image | the release tool | `make published`, the pull request's build check on main's newest build, since `publish.yml` runs main's check and one made stricter would refuse every build after its merge |
| `macos` | macOS | code only a Mac builds | `make unit`, without the race detector, which Linux runs |
| `caches` | Linux | a push to main, after the jobs that save a cache | `ethertimes-release tidy-caches`, which takes away the old copies of main's caches |

### On a Mac

A Mac is for what is different on a Mac, and the account runs five Mac
jobs at once, for every branch together. What a Mac does differently is
in files named for it, `*_darwin.go` and `*_darwin_test.go`, which
`internal/maccode` holds every file to: a file only a Mac builds is named
so, and no other file uses `runtime.GOOS` in a way that could tell a Mac
from Linux. Code only a Mac builds also comes from the modules, so a
change to `go.mod` or `go.sum` counts too. A pull request that changes
none of these runs no Go test on a Mac, and one that does runs them all
in `macos`.

What no file says is the Mac's, its disk, which takes names in either
case, and the bundle with the hardened runtime, runs every night on main
in `mac-nightly.yml`, two jobs: `unit`, `make unit` as `macos` runs it,
and `app`, `make app WERROR=1` and the tests of the hardened runtime on
the bundle it made. It runs on any branch too, from Run workflow on its
Actions page or through the API, and a session starts it on its branch
when its change touches the bundle, `bundle.go` in `internal/appbuild`,
or how a build is signed, `devid.go` or `rcodesign.go` in
`cmd/ethertimes-release`, since only a Mac's codesign says that macOS
takes what rcodesign wrote.
See the decision record
[2026-11-20-a-mac-only-for-mac-code.md](decisions/2026-11-20-a-mac-only-for-mac-code.md).

Every job but `interface` starts from Go's build cache as main left it
after its last push, one cache for each job and for each machine of
`linux`, saved by main through `.github/actions/save`. It saves only
what the job used: `.github/actions/prepare` makes every entry old when
it restores the cache, Go marks what it reads, and what is still old at
the end goes. The build to update to in `builds.yml` keeps a cache of
its own, `go-v2-app`, by the Mac's processor: it builds on an Intel Mac
for Apple silicon, see The Developer ID in
[UPDATES.md](UPDATES.md#the-developer-id), and the nightly `app` keeps
the one for Apple silicon.

GitHub keeps 10 GB of caches for the whole repository, and beyond that
takes away the one read longest ago. Every push to main saves about 1 GB,
so the job `caches`, last on a push to main, takes away all but the newest
three of each kind with `ethertimes-release tidy-caches`. Without it the
caches of a day of merges pushed out the ones the nightly runs on a Mac
save and read once a day. A key that ends in the commit or the night that
saved it is of a kind. Any other key names what its cache holds, and
that cache stays, so a new cache saved on every push ends its key in
`github.sha`, or `caches` never finds it.

When a Go test fails, gotestsum prints it again at the end of the log
with what it printed, under `=== Failed`, so the failure is the last
thing on the check. The jobs of the Go tests stop after 15 minutes. go
test ends a package that runs over `UNITTIMEOUT`, 4m in CI, and prints
every goroutine, so the limit only ever ends a run that even go test
could not end. No job may take over five minutes, see Keeping the tests
quick in CLAUDE.md. A job that grows past it is split over machines, the
way `linux` is. Every job names its `timeout-minutes`, at most 30, so
one that hangs ends long before GitHub's 360. `internal/workflows`
holds it.

The Go tests are split by patterns that never change, never by a list of
test names, because Go keys its test cache on `-run`. `-skip` takes
exactly what the two `-run` leave, so every test runs once.

A push takes two Mac jobs at most at once, `macos` in `ci.yml` when the
Mac's code changed and `build` in `builds.yml` when it changed what the
app is built from. When the cache has no llama-server for the build,
`llama` in `builds.yml` builds and keeps it before `build` starts. A build that is published takes none more: `publish` in
`publish.yml` signs it with the Developer ID on Linux, with rcodesign,
see [UPDATES.md](UPDATES.md#the-developer-id).

No branch rule requires a check today. The Updates page does not read CI
at all: it follows the builds of `builds.yml`, see
[UPDATES.md](UPDATES.md). A second push to a branch cancels the run the
first one started, and on main only the newest commit is tested.

**A test goes to the real disk only when it says why.** Our own files,
the settings, the briefs, the decision log and the keys, are read and
written through an `afero.Fs`, see `engine/files.go`, and a test hands it
memory. A test that cannot, because another program reads its files, or
because a link or a lock on the disk is what it tests, says so in a
comment that starts with "On the real disk", on the function itself.
`TestTestsStayOffTheDisk` in `internal/offdisk` reads every test file
and fails on a function that calls `t.TempDir`, a file function of `os`,
`afero.NewOsFs` or the engine's `disk` without one.

**A program a test writes is written through `standin.Write`.** A
stand-in for llama-server is a shell script the test writes and then
runs. Linux refuses to run a file that is open for writing, "text file
busy", and a fork made by another test while the script was being
written kept it open in the child. `standin.Write` in `internal/standin`
holds `syscall.ForkLock` for reading while the file is open, so no child
is created while it is.
`TestEveryProgramATestWritesIsWrittenThroughStandin` in
`internal/offdisk` fails on an `os.WriteFile`, `os.OpenFile` or
`os.Chmod` whose mode lets the file run.

**No Linux job of CI installs a system package.** Every one that
compiles Go runs in the CI image below, which has everything they use,
because the runners' Ubuntu mirror has crawled for minutes at a time.

### The CI image

`build`, `linux`, `fuzz`, `walks`, the nightly fuzzing and govulncheck
run in a container, the CI image, built from `docker/ci/Dockerfile`: Ubuntu
24.04, the runners' own system, with every package the Go side compiles
against, cmake and patchelf beside them, and Go, the version `go.mod`
names. A second image of the same file adds the checkers,
golangci-lint, out of its maker's image pinned by digest, osv-scanner,
checked against its sha256, and zizmor, installed from `requirements.txt` with its hashes and tagged by
that file too, for the two jobs that run them, `build` and govulncheck's. A third adds
Chromium's headless shell, of the Playwright version
`frontend/package-lock.json` pins, with the libraries and fonts it
needs, for `walks`.
`ETHERTIMES_CI_TOOLS` in it says where they are, and `internal/workflows`
fails when the image carries another version than the Makefile and
`security.yml` name, or another Go than `go.mod`. The archive of the
speech library without speech synthesis is there too, so the build
fetches none. A Mac runs in no image, so a Mac job that builds the app
asks `.github/actions/prepare` for `speech: true`, which keeps the
archive in the Actions cache. Node is in none: setup-node finds it in
the runner's tool cache at once. The walks' image only borrows Node to
install Chromium, from the `node` image the Dockerfile pins, the one
pin of Node.

`.github/workflows/ci-image.yml` names the image by a sum of the
Dockerfile, as `ghcr.io/timmrkz/the-ether-times-ci:<sum>`, and the one
with the checkers as `<sum>-checkers`. The one with Chromium is named by
a sum of the Dockerfile and the Playwright version, as `<sum>-walks`, so
a new Playwright builds that one alone. When the
registry has every tag,
the job is done in seconds, and when it does not, which is only when the
Dockerfile changed, it builds the images and pushes them. Workflows one
push starts at once take turns at it, so the first builds and the others
find the image there. Every image
the Dockerfile starts from is pinned to a digest, and Dependabot moves
them once a week. A file the Dockerfile comes to read joins the sum and
the job's sparse checkout, or a change to it would reuse the old image.
The package is private, so every job that runs in it logs in with its own
`GITHUB_TOKEN`, and the workflows ask for `packages: read`.

The jobs run in it as root, which is how GitHub runs a container. The
ones that run tests have an init process, which reaps what a test leaves
behind. A container runs a step with `sh`, so each job in the image sets
`bash -e {0}`, and tells git the checkout is safe to read, since `go
build` asks git for the commit it stamps.

## Keeping up

What the app is made of and did not write is watched four ways, because a
scan made once is out of date the week after.

- **Dependabot**, `.github/dependabot.yml`, opens a pull request once a
  week when a Go module, a package of the interface, an action or a
  Python package in `requirements.txt` has a newer version, and when the
  Ubuntu image the CI image starts from has a newer build of 24.04, the
  runners' own system, which it stays on. Nothing it moves but the
  actions lies under `.github/`, because GitHub refuses its pull request
  for a file there from any other ecosystem, which is how the CI image's
  Dockerfile, under `.github/` until then, got no update for a month.
  `internal/workflows` fails on such a directory. A new
  version waits seven days before Dependabot takes it, `cooldown` on
  every ecosystem, so a hijacked release is usually found and pulled by
  then. GitHub's own wait is three days.
  Minor and patch versions come together, one pull request
  for the Go modules and one for the interface, and a new major version
  comes in a pull request of its own, so a major that breaks the build
  holds back nothing else. The Go modules include the ones `go.mod`
  marks indirect, `allow: dependency-type: all`, because Dependabot
  leaves those alone otherwise, and `golang.org/x/text` kept a known
  flaw for months that way. The actions come in one pull request, majors
  included. Every action is pinned to a commit, because a tag can be
  moved to other code and a commit cannot, and the comment beside it
  names the full version that commit is, `# v7.0.2` and never `# v7`.
  Dependabot moves the comment with the commit, so a bump shows which
  release it goes to. `internal/workflows` checks both, in `make unit`,
  and that Dependabot's settings name every folder in `.github/actions`,
  since it reads no other. A fix to a known vulnerability comes with the
  week's others, since Dependabot security updates are off, see GitHub's
  own alerts below.
  Wails comes in a pull request of its own, the Go module and
  `@wailsio/runtime` together, through one group that spans Go and npm,
  because the build fails when the two differ. It was left out before in the video app this
  one began as, and sat on a beta with published security advisories
  for two months.
  The speech library's Go module is left out, because it moves
  with a pin Dependabot cannot change. TypeScript stays below 7 until
  svelte-check, which checks the interface's types, accepts 7. An update
  needs no licence notice written, because the build writes the notices
  of the modules and packages it has. It stops only on a licence nobody
  allowed yet, see [THIRD_PARTY.md](THIRD_PARTY.md).
- **govulncheck** and **npm audit**, `.github/workflows/security.yml`, on
  every pull request that changes the Go modules, the interface's
  packages or the Python packages, and on main every Monday. govulncheck
  reports only what the code really calls, so a module that is listed
  and never compiled in, of which Wails brings several, is not a finding.
  govulncheck itself is a `tool` line of `go.mod`, so Dependabot raises
  it with the Go modules. None of the app's packages imports it. npm audit runs through
  audit-ci, one of the interface's own packages, so
  `frontend/package-lock.json` locks it with everything it brings and
  Dependabot keeps it current like the rest. It fails on every warning, low ones too, in what ships and
  in the build tools, but for those `frontend/audit-ci.jsonc` lets through
  by number and by the path it comes in on, each with why: a warning with
  no fix yet in a tool that never ships, like a build or test tool.
  A warning that has a fix the package bringing it
  does not accept yet is fixed instead, by pinning the fixed version in
  `overrides` in `frontend/package.json`, and the pin is taken out once
  that package accepts the fix.
  osv-scanner reads both after them, in the same job as govulncheck,
  against OSV's database, and fails only on a package known to be
  malicious, a MAL entry, which the two others do not read. A flaw stays
  theirs to judge, so a warning `audit-ci.jsonc` lets through is not
  failed again. The Python packages in `requirements.txt`, cmake among
  them, have no other judge, so a second osv-scanner step reads them and
  fails on any finding, a known flaw or a malicious release. A change to
  `requirements.txt` starts the check too, so such a release cannot be
  merged, though the build of its pull request may already have run it
  on a Mac. `internal/workflows` fails when Dependabot moves packages
  the check does not read. osv-scanner's version is pinned in the CI
  image with the sha256 of its release, since Dependabot does not move
  it, and the workflow names the same version and fails when the image
  lacks it. Any of them
  failing is a red check.
- **The workflows keep no token on disk and are read by a linter.**
  Every checkout says `persist-credentials: false`, so a later step, a
  build of code a bump just brought in among them, finds no token in the
  checkout to take. zizmor, in `make lint`, reads the workflows and the
  actions for this and for the other ways a run can be taken over: text
  pasted into a shell, a dangerous event, a cooldown missing. What it
  finds fails the lint, but for what `.github/zizmor.yml` lets through,
  or a `zizmor: ignore` comment on the line, each with why. It is a
  package of `requirements.txt`, so Dependabot raises it.
- **No install scripts.** `frontend/.npmrc` says `ignore-scripts=true`,
  so no package of the interface runs code of its own while it is
  installed, in make, in CI or by hand. A hijacked release that runs on
  install is how the npm worms of 2026 spread, and it would run on the user's
  Mac and in a session that can push before anybody had read it. None of
  our packages needs its script. `npm run` still runs the scripts in
  `package.json`, only their `pre` and `post` steps are skipped.
  `internal/workflows` fails when the setting is gone.
- **The key's tools come signed, not from a cache.** A job that holds
  a key, a secret or a token that writes, the job that signs updates
  first of all, restores no cache. Every run on main can write the
  caches main's runs share, a run that builds a dependency nobody has run
  before too, and Go trusts what it finds in its build cache without
  checking it again. Such a job runs `ethertimes-release`, which
  `.github/actions/release-tool` brings: main's own build of it, made by
  `release-tool.yml` on main, signed with a build attestation and kept
  as the asset `ethertimes-release` of the release `release-tool`. The
  build carries the key of what it was built from, which the tool works
  out itself from its own imports, so no workflow lists its folders. The
  action checks the attestation before the tool runs, that main's
  `release-tool.yml` signed it on GitHub's own runner, and then asks it,
  `ethertimes-release fits`, whether the checkout is still what it was
  built from. When it is not, right after a change to the tool or for an
  older commit, it builds the tool itself with no cache,
  `ethertimes-release self`, which stamps the key in. The job of
  `release-tool.yml` that signs as main never runs a downloaded build:
  `builds.yml`'s job `which`, with a token that only reads, asks it on
  every push, and only on a push to main where it had to build the tool
  does `builds.yml` call `release-tool.yml`, whose
  `ethertimes-release keep` puts the new build in the release. An older
  build main signed stays signed and could be put back by anyone who may
  write to the release, so what guards a job is `fits`: any build main
  signed runs only on the code it was built from, and every other answer
  ends in a build of the checkout. Should one ever be found wrong,
  renaming `release-tool.yml`, and the signer the action checks, retires
  every build signed before.
  `internal/workflows` fails on a job with an environment, a secret or a
  write permission that restores a cache or builds the tool any other
  way, on a downloaded tool run before its check or in a job that can
  sign, on a release changed other than by `keep`, and on a workflow
  that lists what the tool is built from. This
  keeps the key's own
  tools clean. The build they sign is made in `builds.yml` from main's
  shared cache still, which saves minutes on every build to update to.
  See
  [2026-11-24-the-release-tool-built-once.md](decisions/2026-11-24-the-release-tool-built-once.md)
  and
  [2026-11-25-the-release-tool-keys-itself.md](decisions/2026-11-25-the-release-tool-keys-itself.md).
- **The tools we build ourselves**, and the pins Dependabot cannot move,
  which nothing else watches: `scripts/upstream.sh` compares llama.cpp, the speech library,
  osv-scanner, whose image is on GitHub's registry alone, which does not
  tell Dependabot when a release came out, and rcodesign, which signs every published
  build and is pinned in `cmd/ethertimes-release/rcodesign.go` by its
  SHA-256, with their newest releases, and
  the same workflow keeps one issue open while anything is behind and
  closes it once everything is current, through `ethertimes-release
  behind`, which reads how `upstream.sh` ended. A pin is raised only
  to a release a week old, the week Dependabot waits, so a release
  younger than that waits in the issue. llama.cpp makes about thirty
  builds a day, so it counts only once it is 900 builds, about a month,
  behind.
- **One pin for each tool CI installs.** golangci-lint is the `FROM
  golangci/golangci-lint:` line of `docker/ci/Dockerfile`, which the
  Makefile reads and Dependabot moves. Node is the `FROM node:` line
  of `docker/ci/Dockerfile`, which every job takes through
  `.github/actions/node`. Dependabot moves it within its major, and a
  new major is raised there by hand once it is the long-term support
  line. `scripts/cloud-setup.sh` keeps a release of the same major with
  its sum, and `internal/workflows` fails when the majors differ or a
  workflow sets up Node another way. `.node-version` was the pin until
  21 December 2026, which Dependabot cannot move. make
  builds the interface only with that major, `toolchain -interface`, so
  a Mac builds the app with the Node it was tested with. The CI
  image's packages come from Ubuntu's archive of the day it is built,
  and the image is kept in the registry under the sum of its Dockerfile,
  so the jobs run the same packages until the Dockerfile changes.
  Dependabot moves its base images once a week, which builds it again
  with that day's security fixes. Ubuntu's snapshot service pinned them
  to a day before, and answered 500 to 503 for most of an hour on 11
  November, which held every change to the image. The
  Python packages CI and make install are in `requirements.txt`, each
  with the hashes of its files, and Dependabot moves them: cmake, which builds
  llama-server on a Mac, and zizmor, which `make lint` runs. Homebrew installs only its newest
  version, so those came from it as they were on the day, and now
  `scripts/build-tools.sh` puts them in an environment of their own.
- **GitHub's own alerts**: secret scanning with push protection is on
  in the settings. Dependabot alerts, its security updates and private
  vulnerability reporting are off, and the user left them so on 24
  December 2026. A known vulnerability in a package is found by
  `security.yml`, every Monday and on a pull request that changes the
  packages.

An issue or a pull request is what reaches the user, because GitHub tells
whoever watches the repository. Nothing here polls or writes a message
when nothing is wrong.

## No build warnings on macOS

Go 1.27 builds its own code for macOS 13. Without further settings, clang
builds the C code of some libraries for the macOS that is running, and Wails
asks for macOS 10.13. The linker then warns that parts were built for
different versions. make sets one version for everything:

- `MACOSX_DEPLOYMENT_TARGET=13.0`
- `CGO_CFLAGS` and `CGO_CXXFLAGS` with `-mmacosx-version-min=13.0`, for C
  code that names no version itself
- `-ldflags=-extldflags=-mmacosx-version-min=13.0`, which Go puts last on the
  linker command line, so it wins over the older version Wails asks for

It also sets `CGO_ENABLED=1`, which the speech library needs, and
`GOTOOLCHAIN=local`, so Go never downloads another version of itself. A
`GOTOOLCHAIN` already set in the environment wins, which the cloud
environment in [WORKFLOW.md](WORKFLOW.md) uses.

CI checks the same. The build to update to in `builds.yml` builds with
`WERROR=1` on every push that changes the app, and so does `app` in
`mac-nightly.yml` every night, and then a warning fails the build where it comes from:
clang's, with `-Werror` in `CGO_CFLAGS` and `CGO_CXXFLAGS`, Apple's
linker's, with `-Wl,-fatal_warnings` in `CGO_LDFLAGS`, and the interface
build's, Vite's, Rolldown's, Svelte's and Node's, through
`frontend/vite.config.ts`, which counts every warning printed. Each is
printed as always. The few lines Go and make print as warnings of their
own are not counted. Rolldown's note that plugins took most of a build's
time is off, because it depends on how fast the machine is. Without
`WERROR` a warning is only printed, so a Mac of one's own builds on.

The programs therefore need macOS 13 Ventura or newer, which Go 1.27 needs
anyway.

## Without make

The commands make runs, for building by hand:

```
go mod tidy
(cd frontend && npm ci && npm run build)
go build -tags production -o bin/ethertimes-app ./cmd/ethertimes-app
go run ./cmd/ethertimes-release carry-libs bin/ethertimes-app bin/lib
```

The app is built with the `production` tag, which is what makes it a
release build to Wails. Without it, it is a debug build, where the
webview offers its own menu on every right click, with Reload and
Inspect Element.

The carry-libs line matters. Without it the app looks for the speech
library in the Go module cache of the machine that built it, because
that is where the cgo directive points, and it runs nowhere else. See
[PACKAGING.md](PACKAGING.md).

On macOS, put the settings above in front to avoid the warnings:

```
export MACOSX_DEPLOYMENT_TARGET=13.0
export CGO_CFLAGS="-O2 -g -mmacosx-version-min=13.0"
go build -ldflags=-extldflags=-mmacosx-version-min=13.0 -o bin/ethertimes-app ./cmd/ethertimes-app
```
