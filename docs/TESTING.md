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
| the prompts | `make prompts`, run by the session that changes a prompt, never in CI | whether a prompt got better, on stories the user already decided about, see [The prompts](#the-prompts) |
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
| the bridge | `cmd/ethertimes-app/bridge_test.go`, `TestWalks` | the app's own Go side, with its store in memory, one source that gives the walk's items and a stand-in model whose answers follow the items' words, answering every call of the interface over HTTP and standing in for what reaches outside the app. The page and the store start at the same time of day, `testNow`, whatever the hour. The comment at the head of the file names each address it answers |
| the interface for the bridge | `frontend/preview/bridge.config.ts`, `frontend/preview/wails-bridge.ts` | the app's interface, built with the Wails runtime swapped for one that calls the bridge, into `frontend/preview/dist-bridge`. `window.__settled()` waits until no call is out and a frame has been painted, and `window.__hold(name)` holds a call on its way until `window.__release(name)` |
| the walks | `frontend/preview/walks/*.mjs` | one Node script for each screen, run by Playwright against a fresh app, each step saying what it checks in its `say` line, which is also what a walk that fails prints |

`make walks` builds the interface for the bridge and runs them, in
Chromium. `WALKBROWSER=webkit` walks in WebKit, the engine the app runs
in on a Mac. Every walk starts its browser through
`frontend/preview/walk-browser.mjs`, which has a whole Chrome treat the
email's frame as WebKit does. A walk waits only on what the page shows, never on the
clock, and one that fails prints the step it was at, what the page
showed then, and where it saved a picture of it.

`today.mjs` walks Today with every key and undo, and what Sources,
Searches and the shortcuts in Settings do to it. `brief.mjs` walks the
brief, its email, publishing through a Ghost stood in for, and the briefs
before it. `substack.mjs` walks a brief handed to Substack.
`settings.mjs` walks every page as its read fails, the keys, the budgets,
the search, the shortcuts and
the theme in Settings, and a Collect on Today with an X account to connect
again. `updates.mjs` walks Check and the channels on
Updates. `performance.mjs` walks Performance from nothing timed to a
Collect it ran, step by step, to the memory the app held meanwhile, to a
part that got faster with a newer build, and to its brief once that went out. `report.mjs` walks Report a Problem, from the first words to
the report made.

Every screen is walked but Acknowledgements, Sources from `today.mjs`,
so a fix to any of them comes with a step in its walk.

## The prompts

`make prompts` asks the language model the app's own questions again, by the
prompts of this checkout and by those of main, on stories the user already
decided about, and counts which version comes closer to what they did. It is
the way to know whether a change to a prompt is better: asked twice, the
model gives two answers, so one good draft proves nothing. Why it is built
this way is in
[its record](decisions/2026-12-25-the-prompts-are-tested-outside-the-app.md).

The session that changes a prompt runs it, in its own cloud session, before
its pull request is ready:

1. Take the user's newest report of a problem from the project's files. It
   holds their stories, what they did with each, and what they changed in
   Settings of what the language model is told.
2. Run `make prompts PROMPT=judge FROM="a report.zip" KEEP=a-folder`, or
   `PROMPT=write`, or `PROMPT=plan` for the questions research raises. The
   first time it builds llama-server, about 4 minutes, and
   fetches the language model, 14 GB. `KEEP` is a folder in the project's
   files, so what main answered is there for the next session too.
3. Run it in the background and go on with other work. A run that is stopped
   has kept every answer it got, and the same command goes on from there.
4. Read the sentence under the table, then the first row. Could be is how
   far the change may go either way with other days and stories. When it
   goes from below nothing to above it, the change is not proven.
5. A prompt made shorter and no better says Shorter, with how much less it
   reads and how much worse it could be by chance. For a change that set out
   to be shorter that is what it wanted: both numbers go in the pull request,
   and the user says whether the risk is worth it. When it could be more than
   10 % worse, ask about more stories first.

| Row | What it counts |
| --- | --- |
| A story you sent stands above one you left out | how much of what they left out that day a story they sent stands above, by the judge's answer in the order Today has, two alike counted as half. Chance alone gives 50 % |
| The same, for those you took in yourself | without the stories the app took into the brief by itself, by the decision log. Those were the old judge's pick, which the user only left in |
| The same, against those proposed that day | against those that stood in their way alone. It leans to a new prompt, since it is made of what the old one got wrong |
| Proposed now | how many stories the judge scores 4 or 5 and calls Ethereum's news, of those they sent, of those they left out that it proposed on the day, and of the rest |
| Scores another ask would change | how often the judge asked twice gives two scores |
| How near a draft comes to what you sent | the numbers, names and longer words that are in both, against all that are in either, so leaving something out and telling too much both cost. It compares two versions and is no mark for one draft, since the same news in other words shares fewer of them |
| What you sent that a draft tells | how many of what they sent are in a draft, whatever else is in it |
| Drafts with something red | how many have a number or a sentence the fact check leaves red |
| Questions a later page answered | of the questions the plan raises after a story's first turn of research, how many are answered by the facts its later turns found, and not by those it had |
| Questions whose answer it had read already | how many its own facts answer, which are asked for nothing |
| Letters it reads | how much is given to the model, so a shorter prompt shows |

Before it asks anything, a test of the judge prints how the judge did on the
days themselves, from the scores in the last seven briefs that went out: how
many stories it called good, how many of the user's own picks were among
them, and how many of those the app took in went out. It takes a second and
asks the language model nothing, so it is where to look first, to see what a
change has to make better.

What it cannot say:

- **Write's first row leans to the old prompt.** What was sent grew out of a
  draft the old prompt wrote, and most of its words often stand in that draft.
  So a Better is one, and a Worse may only be other words for the same.
- **The judge's first row leans to the old judge.** The app takes its best
  stories into the brief by itself, 11 of the 21 sent stories a first test
  asks about on the report of 25 December 2026. The second row leaves them
  out. Where the two rows disagree, the second is the user's own taste, and a
  Worse may only be another taste than the old judge's.
- **The plan's first row leans to the old prompt.** What was found later was
  read for the questions the old plan raised, so a question nobody looked for
  counts as not found, and the row is no share of what research will answer. A
  Better is one. Whether a fact answers a question is said by the app's own
  check at the end of a research, which is wrong at times, for both alike.
- **Trying ten versions makes one of them look better by chance.** Once one
  wins, ask about others before it is merged, `PROMPTFLAGS="-skip 60"` for the
  judge, `-skip 12` for Write and `-skip 20` for the plan. That leaves out the newest days, those a
  test of so many stories asks about, and takes the days before them. The
  report of 25 December 2026 has 41 more for the judge and 10 for Write.
- **Not every story is asked about.** Left out are the user's own stories, for
  the judge those told from a dashboard and changes to code, which it never
  reads, and what waited in Queued, and for Write what went out as the
  model wrote it. For the plan it is every story whose research found
  something after its first turn, sent or not, once each, on what that turn had
  read. The rest of research, grouping and the fact check alone are not tested
  yet.

A prompt the test does not have is added to it by the pull request that
changes it, so nobody tests it by hand again. It takes five things in
`internal/prompts`:

1. What is right. The answer has to be in the report already: what the user
   did, or what the app found out later. Without one there is nothing to
   count, the prompt is not added, and Proof says so and what was looked at in
   its place.
2. A constant for its name. In `cmd/ethertimes-prompts`, how many stories it is
   asked about, `defaults`, and its place among the names in `run`.
3. In `Folder.Pick`, a case with the stories that hold such an answer, a few from each
   day. A prompt with no case gets the judge's.
4. In `Runner.one`, a call of the app's own code that asks the prompt, never a
   copy of its words, and what it gave in `Answer`.
5. In `measures`, its rows, the first the one that says which version is
   better, and in the table above what each counts.

Everything else, the kept answers, the chance and the verdict, is there for
every prompt.

Main cannot ask a prompt it does not know, so the test goes in first, in a
commit that leaves the prompt as it is. The change comes after it, and
`make prompts PROMPT=its-name BASE=that-commit` compares the two.

`PROMPTFLAGS="-times 4"` asks about each story more often, and `BASE=v2`
compares with another version. `-show` prints every story with every answer.
That has the words of the briefs in it and stays on your own screen, while the
table has none and can go into a pull request.

A report by a build from before this test does not hold what Settings says to
the language model. The questions are then made of what the app comes with, and
the tool says so. Write is not tested on it, because the report does not say
how many words the user's blurbs have either. A newer one holds what the user
changed there and nothing they left, so a change to what the app comes with,
like the house style, shows in the table where it would reach them.

It reads the app's folder and writes nothing in it. The answers are kept in
`KEEP`, or in `~/Library/Caches/The Ether Times/prompts` without it, so main
is asked once however often the prompt is changed. They are told apart by the
question, the model and llama-server's version, so any checkout finds them.
Each run removes those older than 60 days and no other file, and the folder
can be removed at any time. They hold drafts and scores of the user's stories,
so `KEEP` is never in the checkout.

A cloud session has no graphics chip and 16 GB of memory, hardly more than the
model takes. So `Machine.ReadInPlace` has llama-server work from the weights
in their file, which is slow. On 25 December 2026
the judge took 4 minutes for the first story and then about 31 seconds each,
so about 35 minutes for the 60 it asks about, and Write about 11 minutes a
story, so about 2 hours for its 12. That is for one version, and main's is
asked only once.

The user can run it on their Mac when they want to, with the app quit, since
two copies of the language model do not fit in 32 GB. `make prompts` alone then
reads the app's own folder. No session asks them to.

## The testing skill in this project

The skill in `.claude/skills/testing/` is written for any project, so it
names nothing of ours. This is where its words meet this repository.

What the code takes from outside, so a test can drive it:

| What | Handed in as | Where |
| --- | --- | --- |
| the time of day | `now func() time.Time` | `Open` in `internal/store/store.go`, which a test always hands a clock: one it moves, see `internal/store/store_test.go`, or `testClock` in the app's tests, stopped at ten in the morning in Berlin |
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
`make lint` for the clock, for a context with a deadline, for a check
on how long something took and for the time of day in a Go test, ESLint
in `make interface` for the clock in an interface test, the race detector
on every Go test,
`internal/offdisk` for a test on the real disk, and `-timeout` from
`UNITTIMEOUT` in `make unit`, 4m in CI, which ends a test whose signal
never comes. What it does not hold yet, skipped tests, polls with a
deadline that use no clock call, mutation testing and a check a pull
request cannot weaken, is open work in the issues.
