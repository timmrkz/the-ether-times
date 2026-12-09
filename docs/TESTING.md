# Testing

What runs where, and how the interface is seen without a screen. How
the tests are run, by `make test` and by CI, is in
[BUILD.md](BUILD.md#one-way-to-test).

## What runs where

| | Runs | For |
| --- | --- | --- |
| Go tests | `make unit`, every package under the race detector | every rule that can be said without a page: what the store writes, what a key file holds, how an update is put together, what a dictation does to the text |
| fuzz targets | `make fuzz` | what reads bytes from outside: a path, the update feed, a patch, a model answer, and from batch 1 on every API answer and feed |
| interface tests | `make interface`, Vitest, svelte-check and ESLint | the code in `frontend/src/lib/`: where an arrow key takes the cursor, how a toast runs down, what undo takes back |
| the preview | `frontend/preview/`, by hand and in a session's screenshots | the layout, a picture of any state, see [INTERFACE.md](INTERFACE.md) |

The preview answers every call the interface makes to the Go side from
`frontend/preview/wails-stub.ts`, a stand-in written in TypeScript. It is
quick and can be made to show anything, but it is a second Go side, and
it drifts from the first. So anything about what the Go side answers is
a Go test, and the stand-in only gives the interface something to draw.

## The walks, to come back

The video app this one began as walked its interface against the real
Go side, through a bridge, in Chromium on every push and in WebKit at
night. The walks tested the video workspace and were left out of the
port, see [the decision record](decisions/2026-12-09-the-scaffold-ported.md).
They come back for this app's screens, with Today in batch 2, so every
key and every undo there is walked. Until then a fix to the interface
comes with a Vitest test of what it changed.

## The testing skill in this project

The skill in `.claude/skills/testing/` is written for any project, so it
names nothing of ours. This is where its words meet this repository.

What the code takes from outside, so a test can drive it:

| What | Handed in as | Where |
| --- | --- | --- |
| the time of day | `now func() time.Time` | `Open` in `internal/store/store.go`, which a test hands a clock it moves, see `internal/store/store_test.go` |
| a wait the app sets between two things it does | a function that gives the channel the wait ends on | `after` on the updates in `cmd/ethertimes-app/updates.go`, and `idle` on the model host of `engine.Machine`, `engine/modelhost.go`, how long a model nobody holds is kept |
| another program saying it hangs | a channel | `standin.Hangs` in `internal/standin/hangs_unix.go`, a named pipe a stand-in writes `hangs` into |
| the two clocks of a recording, its level readings and its passes | channels | `beats` on the listening in `cmd/ethertimes-app/listen.go` |
| a loading llama-server saying it is up | its output | `engine/local.go`, and `lookAgain` on the machine's link to llama-server, the look every half second for a server that says nothing |
| the network | an `http.Client` with a transport of the test's | the machine's link to llama-server in `engine/local.go`, and the network the updates use, `cmd/ethertimes-app/updates.go` |
| timers inside goroutines | `testing/synctest` around the test | the dictation tests in `cmd/ethertimes-app/listen_test.go`, and the tests of a model that keeps talking in `engine/local_test.go` |
| the machine's memory and which other llama-servers run | functions on the machine | `free` and `servers` on `engine.Machine` |
| the disk | `afero.Fs` | `engine/files.go`, `internal/store/` and `internal/keys/` |
| a key from the environment | the environment of the test | `internal/keys/keys.go`, see its tests |
| a program we run | its path | the stand-ins `internal/standin` writes |
| asking another program to stop | a function | `interrupt` on the machine's notes of its servers, `engine/leftover.go` |
| a lock that has to wait | `waits(path)`, called as the lock of a file starts to wait | `engine/fileio/lock.go`, waited on in `engine/fileio/lock_test.go` |
| the end of work | a callback, a channel closed at every change, or a channel closed when the work ends | `changed` on the updates in `cmd/ethertimes-app/updates.go`, `Arrived` in `updates/fetch.go`, `news` on the model host in `engine/modelhost.go`, waited on by `untilHost` |

The fake clocks: `testing/synctest` in Go, whose `time.Sleep` line says
`//nolint:forbidigo // synctest bubble`, and Vitest's fake timers in the
interface tests.

Test data lives in a folder named `testdata`, Go's own name for it,
beside the tests that read it, and nowhere else. The cases both Go and
the interface read are in `frontend/src/lib/testdata/`.

A bubble fails its test with a deadlock when a goroutine started in it is
still blocked as the test ends. lumberjack, which keeps the app's log,
starts one with the first line it writes, and it never ends, so a test in
a bubble that reads the app's log opens it outside the bubble and writes
its first line there, `bubbleLog` in `cmd/ethertimes-app/listen_test.go`.

The skill's "run only what a change reaches" is the two filters of CI's
job `changes` here, and Go's own test cache inside a Go job: a pull
request starts the jobs whose code it changed, those run the packages
that changed, and main runs all of them, see
[One way to test](BUILD.md#one-way-to-test).

What CI holds of the skill's rules today: golangci-lint's `forbidigo` in
`make lint` for the clock, for a context with a deadline and for a check
on how long something took in a Go test, ESLint in `make interface` for
the clock in an interface test, the race detector on every Go test,
`internal/offdisk` for a test on the real disk, and `-timeout` from
`UNITTIMEOUT` in `make unit`, 4m in CI, which ends a test whose signal
never comes. What it does not hold yet, skipped tests, polls with a
deadline that use no clock call, mutation testing and a check a pull
request cannot weaken, is open work in the issues.
