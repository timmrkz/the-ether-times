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
| the walks | `make walks`, Playwright against the real Go side | what a person does on a screen and what they see after it, every key and every undo on Today, see [The walks](#the-walks) |
| the preview | `frontend/preview/`, by hand and in a session's screenshots | the layout, a picture of any state, see [INTERFACE.md](INTERFACE.md) |

The preview answers every call the interface makes to the Go side from
`frontend/preview/wails-stub.ts`, a stand-in written in TypeScript. It is
quick and can be made to show anything, but it is a second Go side, and
it drifts from the first. So anything about what the Go side answers is
a Go test, and the stand-in only gives the interface something to draw.

## The walks

A walk drives the interface in a browser against the real Go side, the
way a person would, and checks what the page shows after each step. It
is the test a fix to the interface brings when the fix is about what the
Go side answers, and it is how every key and every undo on Today is
known to work.

| Part | Where | What it does |
| --- | --- | --- |
| the bridge | `cmd/ethertimes-app/bridge_test.go`, `TestWalks` | the app's own Go side, with its store in memory, one source that gives the walk's items and a stand-in model whose answers follow the items' words. It answers every call of the interface on `POST /call` by the method's name, sends every event the app would send on `GET /events`, and stands in for what reaches outside the app: the microphone, which hears one sentence, the browser, Report a Problem and the updates. `POST /menu/undo` and `/menu/redo` are the Edit menu, `POST /brief/new` opens a brief after the newest, with the stories of the one before, so the newest is an earlier brief that never went out, and `GET /outside` lists what was asked of the outside |
| the interface for the bridge | `frontend/preview/bridge.config.ts`, `frontend/preview/wails-bridge.ts` | the app's interface, built with the Wails runtime swapped for one that calls the bridge, into `frontend/preview/dist-bridge`. `window.__settled()` waits until no call is out and a frame has been painted, and `window.__hold(name)` holds every call of that name on its way until `window.__release(name)`, so a walk can read the frames an answer takes |
| the walks | `frontend/preview/walks/*.mjs` | one Node script for each screen, run by Playwright against a fresh app for each. `today.mjs` walks the sidebar's head, with its button alone, Collect on Sources, J and K, with the pane going from one story whole to the next in one frame while the story is held on its way, read every frame, and from the preview too, A taking a story in not done, X, Shift K and Shift J, the drag in the brief and in Undecided, with the story held lifted as a card over the tinted room it lands in, Remove and Add in the pane, Remove keeping the pane's head until the story that takes its place has come, a story of your own chosen and left before it came taken back, N and the note, the list's head level with the story's, the space bar for Done and again to leave a story in the brief not done, M held for Dictate, the slash into the search on Today and Sources, the drafts' V, a click on a card, E and the words typed into it, R with the note, R with a link in the note that could not be read, said under the note until Z, R beside the card typed into, which stays as it was among as many cards as before, R on a story not in the brief and its sources as links, and its mark drafting, filling with its bounce and back at rest, a headline too long for its row on one line and faded, with no grip on any row, the story open told apart from the rest with the line under it given way, the row under the pointer a shade apart with no dark line, and the line under the tabs while the list is scrolled under them, Escape, a source removed on Sources and put back with Undo, Find sources on Suggested, the Searches page with Return in its empty field adding nothing, a search found and added from its one field, the same words offering nothing, Escape, the add row in Next under its head with no strip over its highlight, its lists each a card under its head, Pause and Resume, the trash can and Undo, and a site left out removed and put back in its place, and a site left out from the same field, and takes every act back with Z, the Edit menu's Undo and Redo, and Shift Z, and a key chosen in Settings heard on Today in place of the one it came with, and its arrow giving back the key it came with. `brief.mjs` walks the date between its arrows first in the head of Today's list, as tall as the search beside it and with nothing in the title bar, the date the button of the calendar, which hangs from their left edge, P and the email with its headlines linked and the reading time in its head and nothing over it but the subject, the reading time's cap changed in Settings and said back in that head at once, up and down again, with no act on a story, the email a page of the pane with no edge round it, the pane's colour under it, its words where the subject's start, the room under its last words the pane keeps at its sides, and its headlines in Libre Caslon Text at the rows' size, its frame held to our one script by a content security policy, drawn dark in the dark theme, its words in the app's ink in both, since the email names no colour of its own, the subject as text typed into and emptied back to the one Settings makes, Publish as one split button, Send a test at first and sent at once with its rule along both halves, Publish picked on its arrow and kept, Publish asked first, naming the stories whose checks fail and fitting a short window, cancelled, every button inside the box, then sent once and never offered again, the sent brief left on Today read only, with Sent alone and On the web in place of Publish, its time in the head of the preview, and no act by button or key, the email as it went sent to the test tag twice, then the next collection and a brief opened after it, the arrow left of the date to the brief that never went out, read only, Not sent and no act by key or note, again to the brief that went out, the calendar offering exactly the days with a brief, keeping the keys pressed in it and going to the newest brief from its day, Today in the sidebar bringing back the newest after the arrow back, H and L stepping to the brief before and after and stopping at the newest, T back to the newest, and stepping keeping the tab, a story open at its place in its list and the preview, against a Kit stood in for in memory |

`make walks` builds the interface for the bridge and runs them, in
Chromium. `WALKBROWSER=webkit` walks in WebKit, the engine the app runs
in on a Mac. A walk waits only on what the page shows, never on the
clock, and one that fails prints the step it was at, what the page
showed then, and where it saved a picture of it.

The walks came from the video app this one began as. Today's are the
first. Settings, Sources, Updates and Report a Problem are not walked
yet. Until a screen is, a fix to it comes with a Vitest test of what it
changed.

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
