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

One row for each box of the drawing that holds code, from the top. A
row says what the code owns, and the package's own comment says the
rest.

| Layer | Code | Owns | Never holds |
| --- | --- | --- | --- |
| 1 the interface | `frontend/src/App.svelte`, started by `frontend/src/main.ts` | the rail and which screen shows: Today, Sources, Searches, Tags and Memory at the top, Settings, Performance, the Laboratory in a build with tests, Bugs and Updates at the foot | a screen's own layout |
| 1 | `frontend/src/screens/`, `frontend/src/components/` | layout and wiring | logic worth a test, which goes in `frontend/src/lib/` |
| 1 | `frontend/src/lib/` | what the interface keeps of what Go sent and of what the hand is doing, tested with Vitest, `frontend/src/lib/api.ts`, the one door to Go, and `frontend/src/lib/calls.ts`, what each call through it is to the app's log | a rule about a story, a source or a brief, but for a copy held to Go's by shared cases, like `internal/review/testdata/typed.json` |
| 2 the app's Go side | `cmd/ethertimes-app/` | the bindings on `*EtherTimes`, the window and its title bar, settings and keys, updates, Report a Problem, dictation, the app's log | a rule of the store or the engine. A binding asks and passes the answer on |
| 3 publishing | `internal/publish/` | sending a brief through the newsletter service, `Service`, so nothing is sent twice, or handing it to Substack, and then posting it as a thread on a social network, `Network`. The one writer of a brief's post, step, link, send time and threads, and on Mark sent of the stories it held. See [the decision record](decisions/2026-12-11-the-brief-and-publishing.md) | a call of one service's own, which is its file under it, or a rule about what the brief says |
| 3 | `internal/publish/ghost/` | Ghost's Admin API behind `Service`: the brief a post on the user's site, made as a draft, changed, published and emailed in one call, a test emailed the same way to one subscriber alone and followed to the inbox, and Ghost's answers read as untrusted. See [the decision record](decisions/2026-12-24-the-brief-goes-out-through-ghost.md) | a step of publishing, which is `internal/publish/`'s |
| 3 | `internal/publish/substack/` | the publication's public feed on Substack, `Feed`, where Mark sent finds the brief the user sent from Substack, its page and its time, behind `publish.Finder`. Substack lets no app post, see [the decision record](decisions/2026-12-17-publishing-on-substack.md) | a step of publishing, which is `internal/publish/`'s, or a call to Substack's private API |
| 3 | `internal/publish/farcaster/` | Neynar's API v2 casting for the Farcaster account whose signer the user approved: the first cast into a channel, each reply to the cast before, one found again after its answer was lost. See [the decision record](decisions/2026-12-19-each-brief-a-thread-on-farcaster.md) | the words of the thread, which are `internal/brief/`'s, a step of publishing, or reading casts as a source, which is `internal/sources/farcaster/`'s |
| 3 | `internal/publish/x/` | X's API v2 for the account the user signed in with, by OAuth 2.0 with PKCE: a post, a reply to the post before, one found again among the account's own after its answer was lost, a text counted and cut as X counts, and X's answers read as untrusted. See [the decision record](decisions/2026-12-18-each-brief-a-thread-on-x.md) | the words of the thread, which are `internal/brief/`'s, or a step of publishing |
| 3 the stories, the brief and the review | `internal/stories/` | what the model makes of a brief's items: set aside, [grouped stories](decisions/2026-12-15-stories-grouped-by-ties.md), judged [by their biggest event](decisions/2026-12-23-a-story-tells-its-biggest-event.md), [foreign facts](decisions/2026-12-27-facts-of-other-stories.md), the drafts, checked. The writer of a score. [Its record](decisions/2026-12-10-stories-and-review.md) | a person's act, or a call to llama-server of its own |
| 3 | `internal/research/` | a story's research, [one cycle](decisions/2026-12-15-research-on-a-story.md) of pages, each asked [why it happened](decisions/2026-12-24-why-a-story-happened.md), led on by links, [the web](decisions/2026-12-25-where-research-asks.md), [the archive](decisions/2026-12-16-research-searches-the-archive.md) or [tools](decisions/2026-12-29-research-asks-tools.md) | a fact no page states, a tool the model picks, a path for one kind of story, the brief itself |
| 3 | `internal/brief/` | the brief as it goes out, worked out from the stored brief: its subject, its entries in the user's order, its reading time, its Markdown and the email's HTML, `Email`, the thread on X, `Thread`, and the checks before publishing. The one writer of the checks' results | a click, or a call to a newsletter service |
| 3 | `internal/review/` | what the user does on Today, and the stories the app queues after a Collect, each act a line of the decision log, Undo and Redo read back from it, the brief as Today shows it. The one writer of a story's state, note, draft picked, the user's own wording, a story of the user's own, a source split out, a story merged in, a link fixed, what research found, and the brief's title, note and order, but on Mark sent | a rule about what the model says, which is the stories' |
| 3 | `internal/timings/` | how the app does, read back from `timings.log`: what each run took its time for, what is usual, [what the app takes of the Mac](decisions/2026-12-26-the-mac-is-read-as-work-begins-and-ends.md) and [which build moved a time](decisions/2026-12-26-a-build-is-named-where-a-time-moved.md), for the Performance page. See [the decision record](decisions/2026-12-25-the-performance-page-reads-the-timings.md) | a file it opens itself, or what a source or a story is called |
| 3 | `internal/quality/` | how good the briefs that went out are, counted from the briefs as they are kept: their areas, their mix, whom they told of before, their sources, what the user changed and what the fact check put right, for the Performance page. See [the decision record](decisions/2026-12-26-how-good-the-briefs-are-is-counted-from-them.md) | a number written down, a verdict on what is good, or a rule of the judge or the fact check |
| 3 | `internal/lab/` | the tests a build brings for the user to run on their Mac, where the model, the keys and the connection are: a new way of working, tried on past stories, and what came of each. A test goes once it is answered. See [the decision record](decisions/2026-12-27-a-laboratory-in-the-app.md) | a word of a brief, a write to a story, or a copy of what it tries |
| 3 | `internal/graph/` | what the app knows and how it hangs together: a text taken apart, `Take` and `Ask`, those like one, `Find`, what two say of each other, `Compare`, whom one has it from, `Source`, and what a story leaves open, `Gaps`. Research asks here, what else asks if the app knows something is to, see [the decision record](decisions/2026-12-30-one-graph-asked-by-every-part.md) | a file, since the briefs hold the facts, a call to a model, or what an answer means to who asked |
| 3 | `internal/memory/` | what the app learns from [its own choices](decisions/2026-12-29-one-memory-that-learns.md) and [the user's](decisions/2026-12-29-the-user-guides-the-memory.md), and the posts and pages of all stories as [one web of words](decisions/2027-01-01-one-memory-of-words.md), `Information` | a write to a story or what a press makes of it, which are `internal/review/`'s, a guess kept as a link, or a prompt, which is `internal/stories/`'s |
| 3 the collection and the sources | `internal/collect/` | the collection: every due source asked through its reader up to its cut-off, what was seen dropped, the new items written into the open brief, `Looker` for a note's links and `Budgets`, the one holder of a paid API's month and day. The writer of items collected, cursors, health, and the maps and Ethereum's shares the kind `data` gives | a reader of its own, a rule about one kind of source, or a story, which comes after it |
| 3 | `internal/discover/` | the sources the app finds when Find is pressed or after each collection, the page research asks for, the homes of the biggest makers it adds, the field, its searches, and every source moved on by its yield after each collection. The one writer of a suggested source and of the app's own moves of a source's life | a rule about one kind of source, which the table of kinds gives, or the user's act on a source, which is a binding's through `store.Data.Live` |
| 3 | `internal/sources/` | the one interface every kind of source is read through, `Reader`, and what the kinds share: `Fetch`, a paid API's budget, `Follower`, `Group`, `PublicClient`, for the internet alone, and `Retold` and `Official`, which know a site. Each kind is a package under it. See [the decision record](decisions/2026-12-09-sources-read-through-one-interface.md) | a write of any file. A reader gives what it found and the cursor to carry on from, and the collection writes them |
| 3 | `internal/sources/data/` | the dashboards and the chains: the numbers a Collect reads, and the tools research asks, `Tool`, each about a chain, an app, an address or a transaction, with the names that say which one a text means. See [the decision record](decisions/2026-12-29-research-asks-tools.md) | which tool answers what, which research learns, or a tool for one kind of story |
| 3 | `internal/sources/x/` | X's API v2 read for posts, on the client it is handed: the accounts, a post an item or a note links to, and the bookmarks of the account signed in, each post one the user picked for the brief, with the post it answers. See [the decision record](decisions/2026-12-22-a-bookmark-on-x-is-a-pick.md) | the sign-in, which `cmd/ethertimes-app/` hands it from `internal/publish/x/`, or a post made |
| 3 | `internal/sources/page/` | any web page read with no model, `Reader`, a `sources.Follower` on the client it is handed: its title, description, readable text, publishing day and the accounts it links to, for the links of a note and a regulator's news, on `sources.PublicClient`, and the articles of the kind `site`. See [the decision record](decisions/2026-12-12-the-pages-a-note-links-to.md) | a rule about one site, which its kind gives, or a link on the page but an account's |
| 4 what the app keeps | `internal/store/` | `ethertimes.json` with the settings, the shortcuts chosen, the sources, what each paid API spent, the searches of Find and the sites they leave out, the tags and what was typed over a suggested one, which stories of different days the user said are one, one folder for each brief, and the decision log, `decisions.jsonl`, see the package's own comment | anything about the screen or a binding |
| 4 | `internal/keys/` | the API keys, and the sign-in to X, each in a file of its own of mode 0600 | a key in the log, the settings or the keychain |
| 4 | `updates/`, `notices/` | finding, checking and fetching a newer build, see [UPDATES.md](UPDATES.md), and the licences of what the app is made of | a second check of trust beside Wails' |
| 4 | `updates/build/` | a build of a channel's newest commit made on the Mac, with git and make, for Build on this Mac on Updates. See [the decision record](decisions/2026-12-17-a-build-made-on-the-mac.md) | anything about the app, the page or Wails' updater |
| 4 | `updates/github/` | what is happening on GitHub, from its API with the token from Settings, in one client the app owns for both ways of updating: the open pull requests, what became of each, whether a channel's newest commit is being built, and how long that still takes. See [the decision record](decisions/2026-12-18-the-app-asks-github.md) | what may be installed, which only a signed build says |
| 5 the engine | `engine/` | the models: the speech model that dictation hears with, through `asr/`, the local language model, run by llama-server and kept loaded, and the embedding model and [the reading model](decisions/2026-12-30-a-small-model-that-reads.md), each in a llama-server of its own while anyone needs it, one for all, with their downloads and checks | anything about the screen, a binding or a click |
| 5 | `engine.Machine` | what a program keeps for its whole life: the files, the clock, the running servers, what was learned about the machine, made once in `main` | what belongs to one call, and a rule of its own |
| 5 | `internal/gather/` | the bubbles of every size the words of the web gather into, and the sides a word has | a story, a file, a list of words |
| 5 | `internal/lens/` | how a story's light goes through the web of words by the questions they open, what that learns from the stories sent, the first blurb and the picture of it, tried in the Laboratory and watched on Light of Memory, `cmd/ethertimes-app/shining.go`. See [the decision record](decisions/2027-01-01-one-memory-of-words.md#the-light-in-its-rough-shape) | a file, a prompt, or a word of a story kept |
| 6 small libraries | `engine/fileio/` | a path and a file in whatever `afero.Fs` it is handed: where a path really leads, `SafeChild`, a file replaced in one step | anything about a brief |
| 6 | `internal/browser/` | the browser profile a link opens in: the Profile Path of Chrome, Brave, Edge, Vivaldi or Chromium taken apart, and a link opened in that profile with `open`, ported from Speaker Trail. See [the decision record](decisions/2026-12-11-the-brief-and-publishing.md#later-the-browser-profile-is-pasted-never-read) | a read of anything of a browser's, or a link that is not https |
| 6 | `internal/weigh/` | what each of a few hints is worth, learned from cases whose outcome is known, held to where it starts. See [the decision record](decisions/2026-12-29-one-memory-that-learns.md) | what a hint means, which cases count, or whether what it learned is used, all of which the caller says |
| 6 | `internal/holds/` | how many bytes of memory a value holds, with all it leads to, what is shared counted once, `Of` | what the value is, or what the whole app holds, which `engine/trace` and the log have |
| 6 | `internal/bubbles/` | a web of words that whole sentences are poured into, each word once, a sentence what connects its words, and nothing cut or left out, `Space`. See [the decision record](decisions/2027-01-01-one-memory-of-words.md) | a text, a file, or anything about news, grammar or what a word means |
| 6 | `internal/core/` | the memory itself, tried in the Laboratory alone: words as nodes, what happened as bubbles that tie them, its own reading with the grammar as teacher, and lines said from the web alone. See [what happened is a bubble](decisions/2027-01-02-what-happened-is-a-bubble.md) and [one part says what fits](decisions/2027-01-02-one-part-says-what-fits.md) | a kept sentence, a brief, a day, the store, or the grammar where it tells |
| 6 | `internal/grammar/` | a sentence taken apart in Go, no model asked: its facts, a question as a fact with a place empty and back, the words that answer it, whether two verbs mean one act, and whether two places of facts are one, and how sure each is. `internal/grammar/teach/` makes its weights. See [the decision record](decisions/2026-12-29-sentences-taken-apart-in-go.md) | which questions are worth asking, whether a sentence answers one, whether two names are one thing, or what is kept |
| 6 | `engine/trace/` | how long a piece of work took and what it was part of, carried in the context, a span, and who hears of it. See [the decision record](decisions/2026-12-25-every-step-of-a-run-is-timed.md) | a name or a word of an item, a story or a note, an address or an error |
| 6 | `engine/runlog/`, `engine/tool/`, `engine/num/`, `engine/runes/`, `engine/timed/`, `internal/wake/` | the log of a run, finding and running llama-server, numbers and text the same on every platform, the times of what was said, how a waiter hears that something changed | a rule of a feature |

Layer 7, at the edge, holds no code of ours: llama-server, the models,
the app's folder, and the feeds and the paid and free APIs the sources
are read from.

Outside the picture, not shipped in the app: `frontend/preview/` holds
the harness the interface is looked at in without the app,
`cmd/ethertimes-release/` signs and publishes builds and answers what
the workflows ask of GitHub, `internal/appbuild/` runs for `make` the
steps of the build around the compiler, `cmd/ethertimes-prompts/` over
`internal/prompts/` tests the prompts on stories already decided, through
`internal/stories/` and `internal/research/` and on a copy of the app's folder in memory, see
[the decision record](decisions/2026-12-25-the-prompts-are-tested-outside-the-app.md),
and the rest of `internal/`
holds the checks and stand-ins the tests share.

## Where state lives

Every piece of state has one home and one writer. A second copy is a bug
waiting for the day the two disagree.

| State | Home | Writer |
| --- | --- | --- |
| the settings, the shortcuts chosen, the sources, what each paid API spent this month, the searches of Find and for open questions and the sites they leave out, the tags, the suggestions typed over, how far rereading is | `ethertimes.json` in the app's folder, `~/Library/Application Support/The Ether Times` on a Mac, written whole beside it, then put in its place | `internal/store/`, under one lock, `Store.Update`. Which package writes which part is in the comment of `internal/store/store.go` |
| one brief, with its items and stories | `briefs/<id>/brief.json` in the app's folder, see `internal/store/briefs.go` | `internal/store/`, by `Store.UpdateBrief` and, for the work on a brief, the three that refuse what may not change any more: `UpdateOpen`, `UpdateUnsent`, which [keeps what went out](decisions/2026-12-15-queue-after-publish.md), and `UpdateWork`, which [follows a story](decisions/2026-12-23-work-follows-its-story.md). Who writes which part is in the comment of `store.go` |
| every act on a story, a draft, a source or a search, and every undo of one | `decisions.jsonl` in the app's folder, only ever appended to. An undo is a line of its own that names the line it takes back | `internal/store/decisions.go`, `Log.Append`, `Log.Undo` and `Log.Redo`. The acts on a story, a draft and the brief only from `internal/review/`, and publish with the Markdown that went out only from `internal/publish/`. A press on Memory only from `internal/memory/` |
| what the embedding model said of the open brief's texts, so a Collect after a restart asks it only about new items, [then the next brief's](decisions/2026-12-22-news-of-a-recent-brief-comes-back.md) | `briefs/<id>/points.bin` beside the brief, written whole and unflushed, see `internal/store/points.go` and [its record](decisions/2026-12-16-points-kept-with-their-brief.md) | only `internal/stories/`, as it groups and as a Collect reads, `stories.Ahead`. The next brief takes it over |
| what the counts and the calendar read of a brief, the source, time and place of its items, which stories ran and how far publishing got, so an app just opened reads no old brief whole for them | `briefs/<id>/index.json` beside the brief, believed only for the brief of that size and time, see `internal/store/index.go` and [its record](decisions/2026-12-22-the-index-kept-with-its-brief.md) | only `internal/store/`, as it counts a brief it had to read whole, and as a brief goes out |
| a brief that is no JSON any more, set aside so the rest of the app goes on without it | `briefs/<id>/brief.damaged.json`, the bytes as they were found, see `internal/store/damaged.go` and [its record](decisions/2026-12-24-a-damaged-file-is-set-aside.md) | only `internal/store/`, as it reads one, `Store.passOver`. Forget leaves it alone |
| the small facts the app was given whole, whose, what is said, what that is, for which days: "Ink runs on Ethereum" as well as a dashboard's $1.28 million | beside the words made of them, on an item, a page behind one, a tool's sentence, and each fact that quotes one, `Fact.Given`, see `internal/store/given.go` and [its record](decisions/2026-12-30-what-the-app-was-given.md) | `internal/sources/data/` and `internal/sources/events/`, in the step that writes the words. Research copies them |
| which stories of earlier briefs research found a story goes on from, and the ten closest | with what its research found, in its brief, by the IDs of both and never on the earlier story, see [its record](decisions/2026-12-27-a-story-goes-on.md) | only `cmd/ethertimes-app/` at the end of a research, through `review.GoesOn`, as `memory.From` works them out from the links |
| the choices the app made for a brief, like which two posts tell one event, what each option had going for it and who chose | `briefs/<id>/choices.json` beside the brief, IDs and numbers only, see [its](decisions/2026-12-29-one-memory-that-learns.md) and [the questions'](decisions/2026-12-30-the-best-of-six-questions-is-asked.md) records | `internal/memory/`, and `cmd/ethertimes-app/` for what research chose, `Store.AddChoices`. What the user chose is in the decision log, and stands over it |
| the pages research gave the model for a story, [which every story is written from](decisions/2026-12-28-a-story-is-written-from-its-pages.md), and a way of asking can be tried again on | `briefs/<id>/pages/<story>.json` beside the brief, written unflushed, see `internal/store/pages.go` and [its record](decisions/2026-12-20-research-keeps-the-pages-it-read.md) | only `cmd/ethertimes-app/` from `research.Run.KeepPages`, `Store.AddPages`. Forget removes those of a story in no brief |
| every text a source gave, whole, and as it was sent where that is not a web page: posts, articles and the pages read | `briefs/<id>/texts.jsonl.zst` beside the brief, packed, only ever appended to and never removed, see `internal/store/texts.go` and [its record](decisions/2027-01-02-the-whole-text-of-a-source-is-kept.md) | `internal/collect/`, before the brief they came for, `cmd/ethertimes-app/` for the pages research read, and `internal/stories/` for those a note links to, `Store.AddTexts` |
| the words research searches of each brief but the one researched, [the questions it had answered](decisions/2026-12-30-a-question-leads-to-its-answer.md), and [which pages paid off in it](decisions/2026-12-25-research-learns-which-pages-pay-off.md) | memory, a part of each brief made again when it changed, `store.PerBrief`, see [its record](decisions/2026-12-21-the-archive-kept-a-brief-at-a-time.md) | only `internal/research/`, `research.Shelf`, held by `cmd/ethertimes-app/` |
| the posts and pages the app keeps, as one web of their words for all stories | memory, made from the briefs in the Laboratory and on Light of Memory, and let go of after, see [its record](decisions/2027-01-01-one-memory-of-words.md). What Forget took out of the briefs goes with it | only `internal/memory/`, `Information.Pour` |
| that web as it stood on the day of a story, and what its light learned from the briefs before | memory, about 200 MB, made when a story is picked on Light of Memory or the Laboratory runs, and let go of when the tab is left or the run ends | `memory.Lenses`, held by `cmd/ethertimes-app/shining.go` and by a run of the Laboratory |
| how long each kind of run usually takes, for the time left in the sidebar and on Today's tabs | memory, in the app's Go side, read from the runs in `timings.log` once Today is on the screen and from each run that is done since, see [its record](decisions/2026-12-29-nothing-works-unseen.md#one-time-left) | only `internal/timings/`, `timings.Usual`, held by `cmd/ethertimes-app/working.go`, which tells the window with the runs at work |
| DefiLlama's lists of projects and of hacks, as research looks a name up in them | memory, in the app's Go side, each read by the first story that needs it and again a day later, see [its record](decisions/2026-12-26-what-a-thing-is.md) | only `internal/sources/events/`, `events.Index`, held by `cmd/ethertimes-app/` |
| the briefs of the last month as finding sources and the Searches page read them, most words left out | memory, in the app's Go side, each made again when the store wrote it since, `store.PerBrief`, see [its record](decisions/2026-12-23-what-is-made-of-a-brief-kept-until-it-changes.md) | only `internal/discover/`, `discover.Finder` |
| what each brief of the last month counts for the tab Briefs of Performance | memory, in the app's Go side, each made again when the store wrote it since, `store.PerBrief`, see [its record](decisions/2026-12-26-how-good-the-briefs-are-is-counted-from-them.md) | only `internal/quality/`, `quality.Counts`, held by `cmd/ethertimes-app/` |
| what came of the last runs of the Laboratory's tests | `laboratory.json` in the app's folder, written whole after each case, see `internal/store/lab.go` and [its record](decisions/2026-12-27-a-laboratory-in-the-app.md) | only `internal/lab/`, `Lab.Run`. Forget removes it with the words of the briefs' items |
| the links between stories the Laboratory had the language model make on 29 December 2026, before links were choices | `memory.json` in the app's folder, IDs only, see `store.MemoryName` | nobody any more. `internal/memory/` reads it beside the choices |
| the map of a site the app walks, its places and when each was visited, an exchange's daily and hourly prices of each asset, and the daily numbers of the places a site has read [at every Collect](decisions/2026-12-22-a-core-read-at-every-collect.md) | `maps/<source id>.json` in the app's folder, written whole, see `internal/store/maps.go` | only the collection, `internal/collect/`, from what the reader of the kind gave back, `sources.Result.Map` |
| the API keys and the sign-in to X | one file each in the app's folder, mode 0600. A key in the environment stands in while none is saved. The sign-in to X is made by Connect in Settings, not pasted | `internal/keys/` |
| which stories of different days the user said are one, or are not | `ethertimes.json`, pair by pair, `Data.Connected`. The running stories are worked out from it and what research found each time and kept nowhere, see [the record](decisions/2026-12-27-connected-by-hand.md) | only `internal/review/`, `Connect`, `Disconnect`, `SayGoesOn` for a press on Memory, Undo and Redo |
| what the user answered of two stories in the Laboratory on 29 December 2026 | `ethertimes.json`, `Data.Judged` | nobody any more. `internal/memory/` reads it under what they said on Today, which is `Data.Connected` |
| the models the app runs, which models are installed | the models picked in `ethertimes.json`, and the models themselves in `~/.ethertimes/models` | `internal/store/` for the pick, the engine for the downloads |
| what Updates follows and how a build comes, the open pull requests GitHub named last, and when each build it saw was made | `updates.json` and `update-order.json` in the app's folder, written whole | the app's Go side, `cmd/ethertimes-app/updates.go` and `building.go` |
| the copy of the code Build on this Mac builds from | `~/Library/Caches/The Ether Times/source`, outside the app's folder, since it can always be fetched again | `updates/build`, through git |
| an update on trial: the build before it, the build that last did not start, and how the last step that puts one in ended | the folder `update-before` and the files `update-failed.json` and `update-ended.json` in the app's folder, see [2026-11-28-a-build-that-does-not-start-is-undone.md](decisions/2026-11-28-a-build-that-does-not-start-is-undone.md) | the step that puts a build in place, `install.go`, and the build on trial as it starts and says it started, `trial.go` |
| the answers the test of the prompts got, so a version is asked once | `~/Library/Caches/The Ether Times/prompts`, or the folder `KEEP` names, outside the app's folder, a file each, those older than 60 days removed at each run | `internal/prompts/`, `Runner`, never the app |
| who holds the app's folder, an open copy of the app, one on its way out or a build going in, so nobody else touches it or the bundle | a lock on `open.lock` in the folder, held by the system until the process ends, and in the file what holds it, see [its record](decisions/2026-12-24-one-copy-of-the-app-on-its-folder.md) | the app as it starts, before anything else in the folder, and the step that moves the bundle, both through `cmd/ethertimes-app/running.go` |
| the app's log | the log folder, rotated, see [LOGGING.md](LOGGING.md) | `cmd/ethertimes-app/applog.go` |
| how long each step of a run took, and what the app held of the Mac then | `timings.log` beside the app's log, rotated, see [its record](decisions/2026-12-25-every-step-of-a-run-is-timed.md) | `cmd/ethertimes-app/timings.go`, from the spans of `engine/trace/` |
| what the app works on now, whatever it is, so [nothing works unseen](decisions/2026-12-29-nothing-works-unseen.md) | memory, in the app's Go side, the runs that began and did not end, and the last two of each kind that ended | `cmd/ethertimes-app/working.go`, from the runs of `engine/trace/` |
| what is still to be set up, so Settings, the dot on it and the buttons that wait never say different things | worked out from the models, the keys, the sources and the settings, and in memory only what the window was told last. The research that waits for it is marked in the brief, `Story.Resume`, see [its record](decisions/2026-12-30-the-app-works-once-it-is-set-up.md) | `cmd/ethertimes-app/setup.go`, which also starts what waited once nothing the app needs is missing |
| which brief Today shows, when it is an earlier one chosen by the arrows or the calendar | memory, in the app's Go side, kept for as long as the app is open and ended by a newer brief, so the app opens on the newest | `cmd/ethertimes-app/today.go`, `ShowBrief`. What takes work is the store's rule, not this choice's, see [the brief's record](decisions/2026-12-11-the-brief-and-publishing.md#later-the-arrows-and-the-calendar-in-the-title-bar) |
| the last test email sent, to whom, and what Ghost heard of it | memory, in the app's Go side, gone when the app closes, since the inbox says what became of an old one | `cmd/ethertimes-app/mailtest.go` |
| what is on screen | the interface's stores in `frontend/src/lib/` | from what Go sends, and over it [what the hand is typing into a story](decisions/2026-12-24-what-is-typed-lies-over-today.md), until Go has it |
| words typed on Today that are not saved yet | memory, in the window, with the call that saves them, until it went through or nothing takes them any more, see [its record](decisions/2026-12-24-typed-words-wait-until-they-are-saved.md) | the fields of Today, through `today.saves`, `frontend/src/lib/saves.svelte.ts` |
| a Publish that waits out the seconds it can be taken back in | memory, in the window, gone when the app closes. The brief it is of is in the webview's own storage, so the app says as it opens that nothing was sent, see [its record](decisions/2026-12-11-the-brief-and-publishing.md#later-publish-is-taken-back-rather-than-asked-about) | `frontend/src/lib/preview.svelte.ts` |
| the pass the app's own page shows with every call to Go | memory, in the app's Go side, made at each start and written into the page alone, see [its record](decisions/2026-12-24-only-the-apps-page-calls-the-app.md) | `cmd/ethertimes-app/ourcalls.go` |

## The programs that run

One copy of the app runs on the app's folder at a time. A second one
brings the first forward and ends, `onlyCopy` in
`cmd/ethertimes-app/running.go`.

One app process holds the interface in the webview, WebKit on a Mac, and
the Go side, with the speech model in the same process. A panic on a
goroutine nothing recovers ends all of it. Wails recovers its callbacks,
and the app's `PanicHandler` logs them. The engine starts llama-server
for the local model and keeps it loaded, and one more for the embedding
model and for the reading model, each for as long as one call takes, a Collect reads its
sources or a story is researched, one for all who need it at the same time,
`modelHost.embed` in `engine/embed.go`. Quitting stops them all, `Machine.CloseModels`. The speech model is no program
of its own: it is loaded into the app and kept loaded the same way,
`engine/speechhost.go`, afresh after every Dictate, since only closing it gives
back the memory a Dictate took. The app's Go side starts a few programs of its
own, for a recording, a report, showing a file in Finder and opening a
link in the chosen browser profile, `/usr/bin/open` in
`internal/browser`, and git and make for Build on this Mac, in
`updates/build`. It starts itself a second time for each PDF it reads,
`page.Apart`, and ends that process when it takes too much time or
memory, since the parser is somebody else's code on a stranger's file,
see [the decision record](decisions/2026-12-23-a-pdf-read-in-a-process-of-its-own.md).

The app serves one address of its own, and only while Connect in
Settings waits for X: `x.Callback`, port 47817 on the Mac's loopback
alone, for at most ten minutes, where X sends the browser back with the
sign-in, `Connect` in `internal/publish/x`. It takes the first answer
carrying the sign-in's own state and closes.

## Where does it go?

- A new screen: `frontend/src/screens/`, a row in the rail in
  `frontend/src/App.svelte`, and the bindings it needs on `*EtherTimes`,
  named in `frontend/src/lib/api.ts` and answered in
  `frontend/preview/wails-stub.ts` for the harness.
- A new call to Go: its line in `frontend/src/lib/calls.ts` too, which
  says what the app's log hears of it. `api.ts` takes no method that has
  none there.
- A new button, field or row: named for the app's log by its label, or
  by `data-log` where nothing else needs one, see Acts in
  [LOGGING.md](LOGGING.md#acts).
- A new setting: a `Default` in `internal/store/settings.go`, in the
  group of Settings it belongs to. Settings shows it by itself.
- A new shortcut: an act in `SHORTCUTS` in `frontend/src/lib/shortcuts.ts`,
  with its area, name and key, and its case where its screen hears
  the act. Settings shows its tile by itself, and the store keeps a key
  chosen for it with no change.
- A new API key: a kind in `internal/keys/keys.go`, with its name and
  where it is made. Settings shows its row by itself.
- A new model, key or program the work needs: a need in
  `cmd/ethertimes-app/setup.go`, red where a step of making the brief
  cannot run without it, and amber where every step runs and only does
  less, or something beside the brief waits. Its row, the dot on Settings
  and the buttons that wait show it by themselves, see
  [its record](decisions/2026-12-30-the-app-works-once-it-is-set-up.md).
- A new kind of source: one implementation of `sources.Reader`, in a
  package of its own under `internal/sources/`, with its answers
  recorded in a `testdata` folder of its own and a fuzz target for its parser, and a
  kind in `internal/store/sources.go`. It reads through `sources.Fetch`
  and writes nothing, no more than its cut-off, `sources.Request.Most`,
  and does work that can wait inside its room, `sources.Request.Room`.
  What does not fit there, or in the calls of its walk,
  `sources.Request.Calls`, is left to the next collection, see Big work is done a bit at every Collect in
  `CLAUDE.md`. The same package says how what the user types becomes
  one of its sources, `Recognise` or `Probe`, and how Sources names it,
  `Title`, knowing its site by `sources.Site`, and gives a link as the
  address, see invariant 11. Then one line in the
  table of kinds, `collect.Readers`, and nothing else in the app names
  the kind.
- Something a person does that the brief learns from: a line in the
  decision log through `Log.Append`, never a file of its own.
- A new field typed into on Today: saved and logged through
  `today.saves`, so every act and Publish wait for it, and words that
  could not be saved stay.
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
   its own beyond what the hand is doing. What is typed into a story
   lies over what Go sent, `typing` in `frontend/src/lib/today.svelte.ts`,
   until Go's answer to the last of it takes its place, see
   [2026-12-24-what-is-typed-lies-over-today.md](decisions/2026-12-24-what-is-typed-lies-over-today.md).
   Held by the review.
3. Plain files, no database. Every file but the decision log is written
   whole and replaced in one step, so a crash leaves the last good file.
   The log is only appended to, and nothing rewrites a line of it. A
   brief or a line of the log that is damaged all the same costs what was
   in it and nothing else, and its bytes are kept, see
   `internal/store/damaged.go`. Held by the tests in `internal/store/`,
   which write and read every file from several goroutines at once.
4. A key is read by `internal/keys/` alone, kept in a file only the
   user's account can read, and never logged. Held by its tests, which
   check the mode, and by the review.
5. A call that goes wrong fails itself, not the app. Held by a recover
   at each place work comes into the Go side, and by the app's
   `PanicHandler` for the callbacks of Wails. A recover holds for its own
   goroutine alone, so work side by side runs in a `sources.Group`, which
   raises a fault where the work was started, or recovers by itself, in
   the app through `behind` in `cmd/ethertimes-app/behind.go`, which logs
   the fault and tells whoever waits. Held by
   `TestNoGoroutineTakesTheAppDown` in `internal/sources` for
   `internal/`, `updates/`, `engine/` and `cmd/ethertimes-app/`, where a
   goroutine without a recover says why it needs none.
6. Every path is judged by where it really leads, inside the app's
   folder. Held by `SafeChild` in `engine/fileio/` and its tests and
   fuzz target. The updates write outside it, each to a place of its
   own: a build to go in is staged beside the app, and a build made on
   the Mac keeps its copy of the code in the caches folder, by
   `updates/build/`, whose paths are made from no outside input.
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
11. A source's address is a link, its page, written one way, never a
    site's own way of naming it, like @name or /channel, as the user
    asked on 17 December 2026. A search's words are the one address that
    is no link. An address an older build kept otherwise is written as
    its link when the app opens. Held by `TestWhatIsTypedToAddASource`
    and `TestAnAccountKeptAsAnHandleBecomesItsLink` in `internal/collect`,
    see [2026-12-17-a-source-is-its-link.md](decisions/2026-12-17-a-source-is-its-link.md).
12. The app's log tells what the user did and what came of it, and never
    the text of an item, a story, a note or a draft. Every control has a
    name in it, held by `frontend/src/components/named.test.ts`, every
    call to Go says what it is to it, held by the type of `call` in
    `api.ts`, and a call marked as one the decision log takes does leave
    its line, held by
    `TestEveryCallMarkedKeptLeavesTheLineOfItsDecision`, see
    [2026-12-22-the-log-hears-an-act-where-every-act-passes.md](decisions/2026-12-22-the-log-hears-an-act-where-every-act-passes.md).
13. No reason and no sentence of a draft gives somebody what only a
    page that never names them tells, of an earlier story too: a sentence from
    before is handed on only off a page that names whom the later story is about,
    `research.NamesAll`. A fact keeps whom its page leaves out, and Go
    holds the words to it before the model is asked, by `Lent` in
    `internal/stories/`. A page known to leave somebody out is not read whole
    for the drafts either, however close it lies. Held by
    `TestASentenceLentFromAPageOnAnotherGoes`,
    `TestAReasonGivesNobodyWhatAPageTellsOfAnother`,
    `TestAStoryIsHandedWhatWasKnownBefore` and
    `TestAPageOnAnotherIsNoPageOfTheStory`, see
    [2026-12-27-a-sentence-is-traced-to-its-page.md](decisions/2026-12-27-a-sentence-is-traced-to-its-page.md).
14. No sentence the language model wrote about a story reaches Write or the
    fact check, its drafts before only where the user changed the note since, to have
    them changed. They read what the story starts from, its items, its number or
    the user's note, the pages that tell of it, whole, and at most one sentence of
    an earlier story, word for word with its page and day. That is one way
    for every story. Held by `TestEveryStoryIsDraftedFromItsStartAndItsPages`
    and `TestTheDraftsAfterResearchFollowTheNote`,
    see
    [2026-12-28-a-story-is-written-from-its-pages.md](decisions/2026-12-28-a-story-is-written-from-its-pages.md).
15. The news of a story is one sentence somebody wrote. The model points at it by its
    number, `stories.Settle` keeps it on the story, and `stories.News` is the one place
    that says it. Research looks for it and every asking for drafts holds it. A page is
    read whole for the drafts only if it tells the same event as the items that
    sentence stands in, and a draft is shown only if it tells what those items or
    pages open on. Which side of the story a draft tells is free. No step names the news by itself. Held by
    `TestTheNewsIsPointedAtOnce`, `TestTheCoreIsTheNewsAsItsSourceSaysIt`,
    `TestThePagesThatTellTheNewsArePicked` and
    `TestEveryDraftingLeavesOutADraftOffTheNews`, see
    [2026-12-28-the-news-is-settled-once.md](decisions/2026-12-28-the-news-is-settled-once.md).

## Boundaries

Where one layer meets another. A change to one of these changes what the
other side relies on, and the pull request says so.

- The bindings on `*EtherTimes` and `frontend/src/lib/api.ts`. Words
  typed name the brief they were typed on, `writtenOn` in `today.go`.
- The pass of the app's own page, `ourcalls.go` and
  `frontend/src/lib/pass.ts`, without which no call is answered.
- The events in `cmd/ethertimes-app/events.go`, which `api.ts` hears by
  the same names.
- The files of the app's folder, which an older
  and a newer build both read. What a build does not know in
  `ethertimes.json` it writes back as it was, `store.Newer`.
- The update feed, which the builds people run read.
- The flags, `prompts.Set` and `prompts.Answer`, which the test of the
  prompts hands from this checkout to the version it compares with, so a
  merged version reads them for good. Held by the recorded files in
  `internal/prompts/testdata/`.
- What a report of a problem holds, which `prompts.Read` reads.
- The names and fields of `timings.log`, see Timings in
  [LOGGING.md](LOGGING.md#timings). Lines of older builds stay for weeks, so
  a step renamed is two steps to whatever reads them, the Performance page
  first, `internal/timings/`.
- `x.Callback`, the address X sends the browser back to, which is
  written into the app's settings in console.x.com by the user's hand,
  so a change to it signs nobody in until they change it there too.

## Not to copy

Code that breaks this map today. Each has an open issue, found by
searching the issues for its path. A session copies what it finds
nearby, so these are not the pattern for new code.

- `Lookups.Breakdown`, `internal/sources/data/breakdown.go`: it looks things up for
  a finding of a dashboard and gives nothing for any other story. What research
  is to look up is a `Tool` in `internal/sources/data/tools.go`.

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
   together, where state lives and how long, what runs together, and
   what a test has to build.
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
