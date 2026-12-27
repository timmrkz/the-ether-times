# Sources read through one interface, and one collection writes them

9 December 2026, for the spec's batch 1, collecting.

## The problem

The user, 9 December 2026: "Please start an agent for batch number 2."
The user counts from 1, so this is the spec's batch 1, Collect: "feeds and
forums with ETag, GitHub releases, ethereum/pm, EIPs and ERCs, X accounts
with since_id and exclusions, Farcaster, the Exa scout, the Sources page
with health and cost per account, Collect, the budgets." It is done when
"a second collection finds nothing new, a 304 costs nothing, no post is
read twice, the budget stops calls, no token in the log."

The spec names the shape: "Many source kinds, each behind one interface
in `internal/sources/`." ARCHITECTURE.md already says a new kind is "one
implementation of the one interface sources are read through, in a
package of its own under `internal/`, and a kind in
`internal/store/sources.go`." What neither says is what crosses that
interface, who writes what a source gave, and where a collection runs.

Measured on main at 188a097:

- `internal/store/` already holds `Source` with a `Cursor` string, its
  `Kind` and `State`, `Item` inside `Brief`, and `Data.Spend`, which
  refuses a call a budget has no room for before it is made.
- `internal/keys/` holds the five keys. `Keys.Get` gives one.
- Nothing in the Go code reads the network but the model downloads, in
  `engine/`, and the updates, in `updates/`. Each makes its own
  `http.Client`.
- There is no job queue. The port left the video app's out, and the
  downloads of `models.go` run on a goroutine of their own each.
- Six kinds of source: feeds, forums, GitHub, X, Farcaster and the Exa
  scout. DefiLlama, the seventh in the spec, is an optional numbers line
  and not in batch 1.

## Five simulations

### 1. Who may know about whom: readers that know nothing of the store

Each kind is a package under `internal/sources/` with its own `Source`
and `Item` types. A collection in the app's Go side turns them into the
store's.

- Layers: the readers at the bottom with the small libraries, the
  collection in `cmd/ethertimes-app/`.
- Names that cross: `sources.Reader`, `sources.Request`,
  `sources.Result`, and a second `Item` and `Source`, 5.
- Next changes: a field on an item, the author's handle for example, is
  added twice and copied once.
- Cost: a copy of `store.Item`, which the rule of one primitive per thing
  forbids. Dropped for that.

### 2. What changes together: each kind owns its reading and its writing

A kind's package reads its source and writes the items into the brief
and the cursor into `ethertimes.json` itself.

- Layers: each reader over the store.
- Names that cross: `Store.UpdateBrief` and `Store.Update` from six
  packages.
- Next changes: dropping an item already seen, health and the budget are
  written six times, and drift.
- Cost: six writers of one file, where every piece of state has one.
  Dropped.

### 3. Where state lives: readers are pure, one collection writes

A reader takes the source as it stands and gives what it found and the
next cursor. It writes nothing. One collection, `internal/collect/`,
asks the readers, drops what was seen, and writes the items into the
open brief and each source's cursor and health into `ethertimes.json`,
through the store. A paid call is asked for through a function the
collection hands in, which spends from `Data.Spend` before the call.
A collection reads every due source a few at a time, each on a
goroutine behind a recover, and is stopped as one through its context.
A test of a reader serves a recorded answer from an `httptest` server,
so the base URL and the `http.Client` are handed in, never constants
inside a reader.

- Layers: `internal/sources/` and its kinds, then `internal/collect/`
  over them and the store, then the app's Go side over that.
- Names that cross into a reader: `sources.Reader`, `sources.Request`
  with the source, the key, the start of the window and the budget, and
  `sources.Result` with the items, the cursor and what it read, 3 names
  and `store.Item` and `store.Source`.
- Next changes: a new kind is a package and a line in the table of
  readers. Health, dropping what was seen and the budget are written once.
- Cost: two packages and their rows, and one interface.

### 4. What the shared types belong to: `Item` and `Source` under both

`Item` and `Source` move out of the store into a package of their own
under both the store and the sources, so a reader imports neither the
store nor anything over it, and the store keeps the two in its files.

- Layers: the item types with the small libraries, the store and the
  sources side by side over them, the collection over both.
- Names that cross into a reader: those of 3, with `item.Item` and
  `item.Source` in place of the store's.
- Next changes: none that 3 makes harder. A reader still holds the
  store's types, under another name.
- Cost: every use of `store.Item` and `store.Source` renamed, in the
  store, the app's Go side and the bindings the interface is made from,
  and `ErrOverBudget` moved with them. All of it buys one import fewer,
  and a reader that imports the store breaks no layer, since the store
  is under it. Dropped for now. Kept in mind if the store ever needs
  something of the sources.

### 5. What a stopped collection costs: a reader hands back as it goes

A reader is handed a function and calls it with what each page gave and
the cursor after it, and the collection writes each at once. A
collection stopped after three pages of an X account keeps the three,
and reading them again is never paid for.

- Layers: as in 3.
- Names that cross into a reader: those of 3, with a function in place
  of `Result`.
- Next changes: a reader of a paged API writes nothing itself, still.
  A feed or a forum is one page, so for them nothing changes.
- Cost: every reader takes a callback, and a brief is written once per
  page rather than once per source. What it saves is small: X counts a
  post read again within the same day, in UTC, once, see its pricing
  page, though it says that holds in most cases and not all. So a
  collection stopped and started again on one day costs nothing twice,
  most of the time. Dropped for now. Taken up if the Sources page shows
  X's spend doubling.

## What converges

Three is the design, and the others meet it from their sides. What
comes back in most:

- A reader writes nothing and gives what it found and the cursor to
  carry on from, 3, 5, and 2 by its failure.
- One collection is the one writer of items, cursors and health, and the
  one place an item seen before is dropped, 2 by its failure, 3, 5.
- A reader holds the store's `Item` and `Source`, not copies, 1 by its
  failure, 3, and 4, which only moves them.
- The URL and the client are handed in, and the collection is stopped
  through its context, 3.

Changed from three as it was first worked through: a paid API charges
for what a call returns, X for each post, so asking for a price before
the call means asking for a full page every time. A reader holds what a
full page would cost, asks for no more posts than what it was given
room for, and spends what came back, `sources.Budget`.

## The decision

```
the app's Go side    cmd/ethertimes-app/   Collect, the binding, and collecting as the app starts
the collection       internal/collect/     due sources, seen items dropped, items, cursors and health written
the sources          internal/sources/     Reader, Request, Result, Budget, Fetch
                     internal/sources/feed/, forum/, github/, x/, farcaster/, exa/
what the app keeps   internal/store/, internal/keys/
```

Each uses only the ones under it. A reader reads the outside through
`sources.Fetch`, which sends the cursor's ETag or Last-Modified date on
a GET, takes a 304 as nothing new, reads at most a few megabytes of an
answer, never follows a redirect off https, and never sends a key on to
another host. What it read is untrusted and goes through a parser made
for it, with a fuzz target, ARCHITECTURE.md's invariant 7. HTML is made
plain by a tokenizer made for HTML, `golang.org/x/net/html`, and a post
or a cast, which is plain text, is never read as HTML at all.

An item's ID is the kind and what the source calls it, a post's ID or a
feed entry's guid, so the collection knows it again in any later brief.

Batch 1 is built in pull requests of one part each: this record with the
interface first, then the feeds, then the collection, then Collect in
the app and the Sources page, then each other kind.

## What follows

- It costs two packages and their rows in ARCHITECTURE.md, and a
  constructor per kind.
- It buys health, the budget and dropping what was seen written once, a
  reader tested with nothing but a recorded answer, and a new kind that
  is one package.
- It would be wrong if a kind needs to write between two calls, which
  X's since_id does not: the cursor is written once the reader returns,
  so a collection stopped halfway reads the same posts again, which X
  charges for once a day in most cases, see 5. If that costs real
  money, the reader gains a way to hand back a cursor as it goes.

## Later: a forum read through its feed

From 24 to 27 December 2026 the Flashbots forum gave seven collections in a
row no answer in time, while about 40 other forums on the same software
answered. Until then a source that fails was only asked the same thing again.
The user asked: "What are we doing about this?"

- **The feed after two failures.** Every Discourse forum has its newest
  topics as a list, `/latest.json`, and as a feed, `/latest.rss`, which
  [Discourse documents](https://meta.discourse.org/t/finding-discourse-rss-feeds/264134).
  The reader in `internal/sources/forum` asks the other one after every two
  failures in a row, and stays with the one that answers. A topic has the
  same ID either way, so none comes twice.
- **What the feed lacks.** Tags and the posts of a topic, which cost a
  request each. A forum is read through it only while its list fails.
- **What the log says.** `by` is `feed` on the line `a source was read`. A
  source out of time says how far it came: it took no connection, it took it
  and did not answer, or it began its answer and did not finish it. One
  given up because every other source was read says so too.
- **It would be wrong** if the whole forum refuses the app, list and feed
  alike. Then only the forum can change that. The app keeps its own name in
  what it sends and never says it is a browser.
