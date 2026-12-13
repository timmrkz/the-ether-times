# Architecture

Where each kind of thing belongs in The Ether Times, and what must stay true.
Read it before a change, and put the change where it says. It says
nothing about how a part works inside, that is the part's own doc. Its
shape is [matklad's ARCHITECTURE.md](https://matklad.github.io/2021/02/06/ARCHITECTURE.md.html),
short and only about what rarely changes.

A line is added only for a new kind of thing: a new part, a new home for
state, a new boundary. Such a change is simulated five times first, see
Changing the architecture at the end. A pull request that fixes
code listed under Not to copy removes its line there and rewrites the
rows that name it. `internal/naming` checks that every path the file names exists.

The app began as a copy of another app of the user's, with its video
work taken out and the keys, budgets and files of a daily brief put in.
What came over, what was left out and every difference are in
[the decision record](decisions/2026-12-09-the-scaffold-ported.md).

## Bird's eye view

A part may use the parts under it and knows nothing of the parts over
it. That direction is the architecture: it decides where a piece of code
goes. A rule about a story, a source or a brief belongs as low as it can
go, where every screen and every test reaches it. A rule found higher up,
in a binding or in the interface, is in the wrong place.

![The app in layers: each part uses only the parts under it](diagrams/app.svg)

An act takes one path through the layers: the interface asks, a binding
passes it on, the store or the engine works out the answer and saves it,
and Go tells the interface what changed.

The drawing is plain SVG in `docs/diagrams/`, a box a `rect` with its
texts and a chip a small `rect` with its text, and it follows the
reader's light or dark theme, on a background of its own. A change that
adds a part, moves a box, or changes what a box holds changes the
drawing in the same pull request, as the line it changes in this file
does. `internal/naming` checks that every path the drawing names exists,
written from the top of the repository.

## Code map

One row for each box of the drawing that holds code, from the top.

| Layer | Code | Owns | Never holds |
| --- | --- | --- | --- |
| 1 the interface | `frontend/src/App.svelte`, started by `frontend/src/main.ts` | the rail and which screen shows: Today, Sources and Searches at the top, Settings, Bugs and Updates at the foot | a screen's own layout |
| 1 | `frontend/src/screens/`, `frontend/src/components/` | layout and wiring | logic worth a test, which goes in `frontend/src/lib/` |
| 1 | `frontend/src/lib/` | what the interface keeps of what Go sent and of what the hand is doing, tested with Vitest, and `frontend/src/lib/api.ts`, the one door to Go | a rule about a story, a source or a brief |
| 2 the app's Go side | `cmd/ethertimes-app/` | the bindings on `*EtherTimes`, the window and its title bar, settings and keys, updates, Report a Problem, dictation, the app's log | a rule of the store or the engine. A binding asks and passes the answer on |
| 3 publishing | `internal/publish/` | sending a brief through the newsletter service, `Service`: its draft there made once and found again when an answer was lost, the test email, and the send or the schedule of the very version the user confirmed, asked for once and read back rather than asked again, so nothing is sent twice. The one writer of a brief's post, its step, its link and when it goes out. See [the decision record](decisions/2026-12-11-the-brief-and-publishing.md) | a call of one service's own, which is its file under it, or a rule about what the brief says |
| 3 | `internal/publish/kit/` | Kit's API v4 behind `Service`: broadcasts made, changed, read and sent, public on Kit's page of past briefs, the test sent to a tag of its own, and Kit's answers read as untrusted | a step of publishing, which is `internal/publish/`'s |
| 3 the stories, the brief and the review | `internal/stories/` | what the model makes of a brief's items, after each collection: the items grouped into stories, each judged once, whether it is about Ethereum included, the stories that tell the same news in other words then joined, one the user has not touched into another, once the model says so of the list the editors read and again of the pair, see [the decision record](decisions/2026-12-13-stories-that-tell-the-same-news.md), a story about what a sent brief already had marked covered, with how that was found, or an update, the simulations through their lenses, the votes that give the default selection, filled up by votes from the close calls to the fewest stories Settings asks for, the close calls and the agreement with what went out, and the drafts of each story in the brief, added in rounds, but for a story of the user's own, which is never judged or voted on and is drafted only by Draft, from its note, a redraft as a round of its own, of any story, in the brief or not, with the pages the links of the user's note lead to, read through `Editor.Pages`, and which of them could not be read. The one writer of what the model said of a story. The model is a function it is handed, `engine.Ask` in the app, and so is the reader of a note's links, `collect.Looker` in the app, see [the decision record](decisions/2026-12-12-the-pages-a-note-links-to.md). See [the decision record](decisions/2026-12-10-stories-and-review.md), and for the drafts [the brief's](decisions/2026-12-11-the-brief-and-publishing.md) | a person's act, or a call to llama-server of its own |
| 3 | `internal/brief/` | the brief as it goes out, worked out from the stored brief: its subject, the day's brief, and a heading at the top and the line under it when Settings has them, all three from Settings, and its entries in the user's order, each headline linking to the story's main source, `Main`, its reading time, the Markdown and the email's HTML made from it, `Email`, in one centred column, so the preview shows the email Kit sends, drawn to fit the pane, the version that names what it says, and the checks before publishing, its links asked for on the internet only, `LinkWorks`. The one writer of the checks' results | a click, or a call to a newsletter service |
| 3 | `internal/review/` | what the user does on Today: add and remove a story of their own, accept, reject, move, place and note a story, pick a draft, word it by hand, ask for a redraft, retitle the brief, each a line in the decision log with what the model proposed, Undo and Redo read back from the log, and the brief as Today and the preview show it, `Today` with the briefs before and after it, `Story` with its checks, `Preview`, and `Days` for the calendar in the head of Today. The one writer of a story's state, its note, the draft picked and the user's own wording, of a story of the user's own, `Add`, with no items, its links those of its note, and taken back when it is left empty, `Leave`, of the brief's title and note, and of where the user puts a story in the brief's order. See [the decision record](decisions/2026-12-13-a-story-of-your-own.md). The rule of the order is `stories.Order`, which a vote applies too, only adding at the end and taking out | a rule about what the model says, which is the stories' |
| 3 the collection and the sources | `internal/collect/` | the collection: every due source asked through its reader a few at a time, each behind a recover, what was seen before dropped, the new items written into the open brief, with the findings of the last briefs no brief ran offered again, see [their record](decisions/2026-12-12-stories-told-by-numbers.md), and with what their links lead to read through the kinds that follow them, each link once a brief, see [the decision record](decisions/2026-12-11-what-a-link-leads-to.md), and each source's cursor and health into `ethertimes.json`, with how the collection ended, which Collect says again after a restart, and a paid API's month held for its readers by `Budgets`, the app's one holder, made once in `main` and shared with Find sources, so two runs never both spend its last. `Looker`, which reads a link the user gives in a note through the kind that knows it, `Kind.Given` before `Kind.Follow`, and any other page through `internal/sources/page/`, writing nothing. The one writer of items, cursors and health, and of the maps of the sites the kind `data` walks, each read for its reader and kept as it gave it back. `AddStarting` adds the starting sources each kind's table line names and removes a source whose kind's reader no longer knows its address, `Kind.Starting` and `Kind.Knows` | a reader of its own, a rule about one kind of source, which its package gives through the table of kinds, or a story, which comes after it |
| 3 | `internal/discover/` | the sources the app finds when Find sources is pressed, and never otherwise: where the stories of the last month's briefs started, those a brief ran and those still in the brief or Undecided of one that did not go out, by Today's groups, `review.Group`, first by their own links, the page most of a story's items are or link to, and how many of those the user chose started at a source the app read itself, `FindEnd.Yours`, then for the stories left, and in the room left, sites like the free sources the app reads, asked of the kinds that can tell, `collect.Kinds.Origins`, Exa today, with the app's one `collect.Budgets`, the other sources of the people behind those the app reads, `collect.Kinds.Related`, GitHub today, and what those stories link to and were posted by, each read through the table of kinds, the sites among them asked through `sources.PublicClient` once a month, `Data.Looked`, each read once through its reader on `sources.PublicClient` and written as suggested with why, how it was found, the search that found it and its newest item only when it gave one, and how the run ended, `Data.Found`. Every search it asks Exa is kept with what it gave, `store.Search`, a story's without the story's words, which its brief keeps, a search paused on Searches is left out, the user's own searches are asked first, then the ones the app comes with, `BuiltIn`, then the stories, and the Searches page, every search in the order the next run takes them with what each found and the sites left out, is `Finder.Searches`, worked out by the plan a run uses. After each collection, every source moved on by its yield, `store.Data.Age`. The one writer of a suggested source and of the app's own moves of a source's life. See [the decision record](decisions/2026-12-11-finding-new-sources.md), [the run the user starts](decisions/2026-12-12-finding-sources-on-demand.md) and [the engine that finds where news starts](decisions/2026-12-12-an-engine-for-primary-sources.md) | a rule about one kind of source, which the table of kinds gives, `Suggest`, `Candidate`, `Origins` and `Related`, or the user's act on a source, which is a binding's through `store.Data.Live`, the rules of which act each state takes being the store's |
| 3 | `internal/sources/` | the one interface every kind of source is read through, `Reader`, and what the kinds share: one call to a source, `Fetch`, held to a size and to https, that never sends a key on to another host and costs nothing when nothing changed, the budget of a paid API, text made plain, `Follower`, which a kind that knows a site gives to read what a link there leads to from its own API, never from the link, but for `internal/sources/page/`, which reads a page the user links to itself, `PublicClient`, through which the brief's links are asked for, reaching only the internet, never the Mac or its network, and `Retold`, whether a link is of a site left out, the built-in `Retellers`, the sites where news is retold rather than started, but those the user removed, and the user's own, `store.Exclusions`, which a search for a story's start and its own links both leave out. Each kind is a package under it. A dashboard is the kind `data`, a site the reader walks a few places of at a time, a chart or a list, by a map it keeps of them, and gives only what stands out in them, worked out in Go, see [its record](decisions/2026-12-12-stories-told-by-numbers.md). See [the decision record](decisions/2026-12-09-sources-read-through-one-interface.md) | a write of any file. A reader gives what it found and the cursor to carry on from, and the collection writes them |
| 3 | `internal/sources/page/` | any web page read with no model, `Reader`, a `sources.Follower` on `sources.PublicClient`: its title, its description and its readable text, from its article, its main or its body, without navigation, header, footer, asides and buttons, held to `page.MaxText`, for the links the user gives in a note. See [the decision record](decisions/2026-12-12-the-pages-a-note-links-to.md) | a rule about one site, which its kind gives, or a link on the page it read |
| 4 what the app keeps | `internal/store/` | `ethertimes.json` with the settings, the shortcuts chosen, the sources, what each paid API spent, the searches of Find sources and the sites they leave out, one folder for each brief, and the decision log, `decisions.jsonl`, see the package's own comment | anything about the screen or a binding |
| 4 | `internal/keys/` | the five API keys, each in a file of its own of mode 0600 | a key in the log, the settings or the keychain |
| 4 | `updates/`, `notices/` | finding, checking and fetching a newer build, see [UPDATES.md](UPDATES.md), and the licences of what the app is made of | a second check of trust beside Wails' |
| 5 the engine | `engine/` | the models: the speech model that dictation hears with, through `asr/`, and the local language model, run by llama-server and kept loaded, with their downloads and checks | anything about the screen, a binding or a click |
| 5 | `engine.Machine` | what a program keeps for its whole life: the files, the clock, the running servers, what was learned about the machine, made once in `main` | what belongs to one call, and a rule of its own |
| 6 small libraries | `engine/fileio/` | a path and a file in whatever `afero.Fs` it is handed: where a path really leads, `SafeChild`, a file replaced in one step, one edit of a file at a time | anything about a brief |
| 6 | `internal/browser/` | the browser profile a link opens in: the profiles of Chrome, Brave, Edge, Vivaldi and Chromium read from each one's `Local State`, names only, and a link opened in one of them with `open`, ported from Speaker Trail. See [the decision record](decisions/2026-12-11-the-brief-and-publishing.md#later-links-open-in-one-browser-profile) | a profile folder it did not read, which the browser would make anew, or a link that is not https |
| 6 | `engine/runlog/`, `engine/tool/`, `engine/num/`, `engine/runes/`, `engine/timed/`, `internal/wake/` | the log of a run, finding and running llama-server, numbers and text the same on every platform, the times of what was said, how a waiter hears that something changed | a rule of a feature |

Layer 7, at the edge, holds no code of ours: llama-server, the models,
the app's folder, and the feeds and the paid and free APIs the sources
are read from.

Outside the picture, not shipped in the app: `frontend/preview/` holds
the harness the interface is looked at in without the app,
`cmd/ethertimes-release/` signs and publishes builds and answers what
the workflows ask of GitHub, `internal/appbuild/` runs for `make` the
steps of the build around the compiler, and the rest of `internal/`
holds the checks and stand-ins the tests share.

## Where state lives

Every piece of state has one home and one writer. A second copy is a bug
waiting for the day the two disagree.

| State | Home | Writer |
| --- | --- | --- |
| the settings, the shortcuts chosen, the sources, what each paid API spent this month, the searches of Find sources and the sites they leave out | `ethertimes.json` in the app's folder, `~/Library/Application Support/The Ether Times` on a Mac, written whole to a file beside it that then takes its place | `internal/store/`, under one lock, `Store.Update`. A source's cursor and health and how the last collection ended, only from the collection, `internal/collect/`, but for how long its steps took, `Took`, which the app's run writes as its stages end, and what a paid API spent only through `collect.Budgets`. A suggested source, the app's own moves of a source's life, the sites asked and how the last search for sources ended, only from `internal/discover/`, but for the starting sources added and a source its reader no longer knows removed, from `collect.AddStarting` as the app opens, and the user's acts on a source only from the bindings, through `store.Data.Live`, `store.Store.UndoLife` and `store.Data.RemoveSource`, which hold the rules. A search as it was asked only from `internal/discover/`, `store.Data.Asked`, and the user's acts on a search and on the sites left out only from the bindings, `cmd/ethertimes-app/searches.go`, through `store.Data.AddSearch`, `PauseSearch`, `RemoveSearch`, `PutBackSearch`, `AddExcluded`, `RemoveExcluded` and `PutBackExcluded`, which hold the rules. Searches the runs made are let go of by `store.Data.ForgetSearches` |
| one brief, with its items, stories and simulations | `briefs/<id>/brief.json` in the app's folder, see `internal/store/briefs.go` | `internal/store/`, `Store.UpdateBrief`, and `Store.UpdateOpen` for every change of the work on a brief, which refuses a brief that went out and one that is not the newest, with `Store.Newest` for an act logged without a change. Its items only from the collection, `internal/collect/`, what the model said of a story, its drafts and the simulations only from `internal/stories/`, a story's state, its note, the draft picked, the user's own wording, a story of the user's own, the brief's title and order only from `internal/review/`, but for a vote adding to the order at its end and taking out what is in the brief no more, and for a story nobody touched joining another that tells the same news, which only `internal/stories/` takes out of the brief, and only when `store.Brief.Touched` and `store.Log.Named` both say no act of the user's names it, so Undo always finds the story it takes back, the checks only from `internal/brief/`, and the post in the newsletter service, how far publishing got, the link, when it goes out and the email as it went out, with the reading time cap it went out under, only from `internal/publish/` |
| every act on a story, a draft, a source or a search, and every undo of one | `decisions.jsonl` in the app's folder, only ever appended to. An undo is a line of its own that names the line it takes back | `internal/store/decisions.go`, `Log.Append`, `Log.Undo` and `Log.Redo`. The acts on a story, a draft and the brief only from `internal/review/`, and publish with the Markdown that went out only from `internal/publish/` |
| the map of a site the app walks, its places and when each was visited | `maps/<source id>.json` in the app's folder, written whole, see `internal/store/maps.go` | only the collection, `internal/collect/`, from what the reader of the kind gave back, `sources.Result.Map` |
| the five API keys | one file each in the app's folder, mode 0600. A key in the environment stands in while none is saved | `internal/keys/` |
| the models the app runs, which models are installed | the models picked in `ethertimes.json`, and the models themselves in `~/.ethertimes/models` | `internal/store/` for the pick, the engine for the downloads |
| what Updates follows, and when each build it saw was made | `updates.json` and `update-order.json` in the app's folder, written whole | the app's Go side, `cmd/ethertimes-app/updates.go` |
| an update on trial: the build before it, and the build that last did not start | the folder `update-before` and the file `update-failed.json` in the app's folder, see [2026-11-28-a-build-that-does-not-start-is-undone.md](decisions/2026-11-28-a-build-that-does-not-start-is-undone.md) | the step that puts a build in place, `install.go`, and the build on trial as it starts and says it started, `trial.go` |
| the app's log | the log folder, rotated, see [LOGGING.md](LOGGING.md) | `cmd/ethertimes-app/applog.go` |
| which brief Today shows, when it is an earlier one chosen by the arrows or the calendar | memory, in the app's Go side, kept for as long as the app is open and ended by a newer brief, so the app opens on the newest | `cmd/ethertimes-app/today.go`, `ShowBrief`. What takes work is the store's rule, not this choice's, see [the brief's record](decisions/2026-12-11-the-brief-and-publishing.md#later-the-arrows-and-the-calendar-in-the-title-bar) |
| what is on screen | the interface's stores in `frontend/src/lib/` | from what Go sends, and nothing else |

## The programs that run

One app process holds the interface in the webview, WebKit on a Mac, and
the Go side, with the speech model in the same process. A panic on a
goroutine nothing recovers ends all of it. Wails recovers its callbacks,
and the app's `PanicHandler` logs them. The engine starts llama-server
for the local model and keeps it loaded. The speech model is no program
of its own: it is loaded into the app and kept loaded the same way,
`engine/speechhost.go`. The app's Go side starts a few programs of its
own, for a recording, a report, showing a file in Finder and opening a
link in the chosen browser profile, `/usr/bin/open` in
`internal/browser`.

## Where does it go?

- A new screen: `frontend/src/screens/`, a row in the rail in
  `frontend/src/App.svelte`, and the bindings it needs on `*EtherTimes`,
  named in `frontend/src/lib/api.ts` and answered in
  `frontend/preview/wails-stub.ts` for the harness.
- A new setting: a `Default` in `internal/store/settings.go`, in the
  group of Settings it belongs to. Settings shows it by itself.
- A new shortcut: an act in `SHORTCUTS` in `frontend/src/lib/shortcuts.ts`,
  with its area, name and key, and its case where its screen hears
  the act. Settings shows its tile by itself, and the store keeps a key
  chosen for it with no change.
- A new API key: a kind in `internal/keys/keys.go`, with its name and
  where it is made. Settings shows its row by itself.
- A new kind of source: one implementation of `sources.Reader`, in a
  package of its own under `internal/sources/`, with its answers
  recorded in a `testdata` folder of its own and a fuzz target for its parser, and a
  kind in `internal/store/sources.go`. It reads through `sources.Fetch`
  and writes nothing. The same package says how what the user types becomes
  one of its sources, `Recognise` or `Probe`, and how Sources names it,
  `Title`, knowing its site by `sources.Site`. Then one line in the
  table of kinds, `collect.Readers`, and nothing else in the app names
  the kind.
- Something a person does that the brief learns from: a line in the
  decision log through `Log.Append`, never a file of its own.
- A file of the app's folder: through the store's `afero.Fs`, never
  through `os`, so its tests stay off the disk.

## Invariants

What must stay true, and what holds it: a check in CI, or the review,
which reads this file.

1. A part knows nothing of the parts over it. `engine/` and
   `internal/store/` import nothing from `cmd/`, which Go refuses
   anyway, and the small libraries nothing of the rest of the engine.
   Held by Go's imports, which refuse a cycle, and by the review for the
   rest.
2. The files in the app's folder are the truth, and Go is the one that
   reads them. The interface shows what Go sends and keeps nothing of
   its own beyond what the hand is doing. Held by the review.
3. Plain files, no database. Every file but the decision log is written
   whole and replaced in one step, so a crash leaves the last good file.
   The log is only appended to, and nothing rewrites a line of it. Held
   by the tests in `internal/store/`, which write and read every file
   from several goroutines at once.
4. A key is read by `internal/keys/` alone, kept in a file only the
   user's account can read, and never logged. Held by its tests, which
   check the mode, and by the review.
5. A call that goes wrong fails itself, not the app. Held by a recover
   at each place work comes into the Go side, and by the app's
   `PanicHandler` for the callbacks of Wails.
6. Every path is judged by where it really leads, inside the app's
   folder. Held by `SafeChild` in `engine/fileio/` and its tests and
   fuzz target. The one read outside it is each browser's `Local
   State`, for the names of its profiles, by `internal/browser/`.
7. What comes from outside is read by code made for it, never parsed on
   the way: a model answer, an API answer, a feed, a path. Held by their
   fuzz targets, and from the feeds on, `FuzzParse` of each kind of
   source among them.
8. A test waits on a signal, never on the clock, and stays off the disk.
   Held by forbidigo in `make lint` and by `internal/offdisk`.
9. A decision is Go, never shell. A workflow step runs a command or two,
   and what it decides is a command of the Go program that owns it,
   tested with `go test`. Held by `TestNoNewShellScript` and
   `TestNoWorkflowStepIsAScript` in `internal/workflows`, see
   [2026-11-14-update-decisions-in-go.md](decisions/2026-11-14-update-decisions-in-go.md).
10. What a Mac does differently is in a file named for the Mac,
    `*_darwin.go` or `*_darwin_test.go`, with its counterpart in a file
    built for the other systems. Held by `internal/maccode`, see
    [2026-11-20-a-mac-only-for-mac-code.md](decisions/2026-11-20-a-mac-only-for-mac-code.md).

## Boundaries

Where one layer meets another. A change to one of these changes what the
other side relies on, and the pull request says so.

- The bindings on `*EtherTimes` and `frontend/src/lib/api.ts`.
- The events in `cmd/ethertimes-app/events.go`, which `api.ts` hears by
  the same names.
- The files of the app's folder, which an older
  and a newer build both read.
- The update feed, which the builds people run read.

## Not to copy

Code that breaks this map today. Each has an open issue, found by
searching the issues for its path. A session copies what it finds
nearby, so these are not the pattern for new code.

None today.

## Changing the architecture

A change to how the code is organised or designed is worked through five
times before any code, and the five converge on one. It is a change that
decides something this file records: a package, a layer, a home for
state or a boundary added, removed, split or joined, or a type moved
between packages. Rewording a row is not one. Carrying out a design a
decision record already holds is not one either, it names that record.
When in doubt, do the five.

1. **Five simulations.** Each is a candidate design from a principle of
   its own, worked through on the code as it is, as if it were built: the
   layers it gives, what moves where, the names that would cross each new
   boundary, counted from the code and not guessed, the next likely
   changes and what they would touch, and the cost in files and pull
   requests. Five variations of one idea are one simulation. Five
   principles make a good start: who may know about whom, what changes
   together, where state lives, what runs together, and what a test has
   to build.
2. **They converge.** What comes back in most of them is kept, what only
   one needs is dropped or kept for a reason that is said. The final
   candidate is drawn as layers, each using only the ones under it, the
   way `docs/diagrams/` draws them.
3. **It is written down** as a decision record in `docs/decisions/`,
   pushed with the first code of the change, see
   [decisions/README.md](decisions/README.md). A change made over several
   pull requests has one record, in the first, and the others name it.
4. **The review agent gets the record** and reasons through the five
   itself before it reads the verdict, see the review skill.
