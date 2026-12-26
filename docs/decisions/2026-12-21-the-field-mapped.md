Partly replaced by [searching the questions research leaves open](2026-12-24-searching-the-questions-left-open.md): Find sources searches for no gap any more, research asks for one question itself and reads the pages in the same run.

# The field mapped: the homes of Ethereum's biggest makers, added after each Collect

21 December 2026, after
[the engine for primary sources](2026-12-12-an-engine-for-primary-sources.md)
and [the homes of those who make the news](2026-12-14-the-homes-of-those-who-make-the-news.md).

## The problem

The user, 21 December 2026: "one big problem is that the app itself is not
good at finding new sources by itself. The app needs to be smarter, more
dynamic, and more autonomous in its own capabilities to find new
sources", and "we need more sources that we are not paying for".

Measured on the user's report of 21 December, 10:39 Berlin, the 12 briefs of
10 to 21 December, and every Find sources run in the user's reports since 12
December, 35 runs:

- Find sources suggested about 75 sources. Of the brief places their
  stories took, 28 of 34 came from four news wires. The rest of what it
  found fed 3 stories into a brief, once each.
- Every candidate is one link from what the app already reads, or an
  Exa search seeded by a story already kept. What the sources read never
  mention, it never sees, and what they mention is mostly wires, X and
  other chains.
- The sources that do work, 11 governance forums and 5 clients on 15
  December and 36 sources on 21 December, came from chat research over
  public lists of who exists in Ethereum, DefiLlama's above all, not
  from the app.
- It runs only when pressed: the last run was 19 December.

The design was put to the user in the doc "Make the app find new sources by
itself": map who exists from free lists, find their free homes, try
them, add what proves itself, a little after every Collect. The user chose it
on 21 December 2026 with one change: no hidden trial. "If it's already
collected, if it's already judged ... why not just try it and not hide
it? ... if I find the story and pick it, well, then we know it's good."
A home found is read from the next Collect on, on probation like every
source, and their picks for the brief are the test.

## Five simulations

### 1. Who may know about whom: the field in `internal/discover`

`discover` is already the one writer of a source the app finds, and has
what the field needs: `Finder.ask` turns a link into a feed or a forum
through each kind's probe, and `Finder.newest` reads a source once. A
file of its own, `field.go`, reads the list, picks the names, asks their
homes and writes each found source on probation. Names that cross a
line: `discover.FieldResult` to the app, which logs it, and
`store.Data.Looked` keys. Nothing new in `store`, `collect` or the
interface. Next changes, the people behind kept stories or rising
names, are more lists in the same file.

### 2. What changes together: the field as a kind of source

The list as a source in the table of kinds, whose reader gives sources
instead of items. It would be read with every collection, logged and
shown on Sources like any. But a reader gives items, everywhere else:
a reader that gives sources is a second meaning of the one primitive,
and every place that handles a source's items would need to know which
it has. Dropped.

### 3. Where state lives: the field kept in the store

`store.Data.Field`, the list of names with their homes and when each
was asked, kept in `ethertimes.json`. It would let Sources show the
field and what of it is read. But the interface rules say the
machinery is not shown, and the list changes every day, so a kept copy
is stale by the next Collect. What has to last is only when each name
was asked, a note in `Data.Looked`, which already notes when a site was
asked. The list read is kept in memory for a day, and read again after
a restart. Kept: the notes. Dropped: the copy.

### 4. What runs together: beside the work on the stories

The look could run in three places. The first is the Find sources run,
as everything that finds sources does now: no new trigger, and the run
already reads sites and has a Stop. But it runs only when the user
presses it, and the user asked that the app find sources by itself, so
it is not that. The second is after the work on the stories, the third
beside it. After the
stories, Collect would say it runs for up to a minute more. Beside them
it asks only the network, and the stories only the model, so Today waits
for none of it, and the collection ends once both are through, so
Sources lists what was added when Collect stops. A look that panics
ends with its reason in the log and the collection carries on, behind
a recover of its own. Kept: beside.

### 5. What a test has to build: one read of DefiLlama's list, shared

The data reader already reads DefiLlama's `/lite/protocols2` once in 20
hours, and keeps a cut of it without the sites. Sharing that read would
make the field read the data reader's private cache, or make the cut
keep every site, and a test of the field would build the data reader's
cache. The field's own read costs one more download a day, 1.45 MB as it
comes, 7.2 MB whole, measured on 21 December 2026, and a test builds a
store and a server. Kept: its own read, once in `FieldEvery`.

## What converges

The field lives in `discover`, which writes sources already (1, 2). It
keeps only notes, in `Data.Looked` (3). It runs beside the stories,
after a collection the user pressed Collect for, never on opening the app
(4). It reads the list itself, at most once a day (5).

## The decision

```
cmd/ethertimes-app   collecting.run: age, then field beside edit
        |
internal/discover    field.go: ParseField, Finder.Field, homePages
        |                uses Finder.ask, Finder.newest, kinds.known
internal/collect     the table of kinds: feed.Probe, forum.Probe, readers
        |
internal/store       Data.Looked notes "home of <domain>",
                     a found home is a Source on Probation, By "Field"
```

After each collection, the app reads, at most once in 20 hours,
DefiLlama's list of every protocol and takes the makers that hold
$10 million or more on Ethereum, the protocols of one maker together,
the biggest first: 182 names on 21 December 2026. Of those whose
domain the app has no source of, in any state, removed ones too, the
20 biggest not asked in 90 days are asked side by side, a batch at
every Collect from the first, as the user asked on 21 December 2026: their site's
page for the feed it names, their /blog and blog. host, and their
forum., gov., governance., research. and community. hosts for a
Discourse forum. Each source found that gave an item in the last 90
days is added on probation, with why, "Home of Lido Liquid Staking,
which holds $14.3 billion on Ethereum". X is never asked: it costs money.

## What follows

- The architecture stays the same: no new part, kind or home for
  state. `discover` gains one file and one more caller, the collection.
- A home the app added is retired when its stories are weak, not read
  as a wire, since it is a maker's own site the user never took in.
- It costs no money. It reads one list a day and asks up to 160 pages
  a Collect, beside the stories.
- The field fills in about 10 collections, 20 names each, a few days
  at several a day.
- Each source added is read by every Collect, so Today has more items.
  Its probation retires it after 20 briefs with none of its stories in
  one, and its stories are judged like every other's.
- It would be wrong if the homes it adds are mostly quiet or weak:
  then probation retires them and the log shows "a home on the field
  was added" with nothing in briefs after. The next step, if it works,
  is more lists: Snapshot's DAOs, ETHBEAT's layer 2s, and the people
  behind the stories the user keeps. GitHub organisations wait for a way to
  read an organisation's releases.

## Later: the questions research could not answer

The user asked on 21 December 2026 that research feed the sources: a
question the story raised that research asked and could not answer,
unfound when no page had a lead to it, dead when the pages read for it
gave nothing, is a source the app is known to lack. The questions of
Settings, like "Compared to what?", ask for context any page may give,
and those of the user's note stay on the Mac, so only the story's own
are gaps. Two steps take them up, each through what is there:

- The field asks first the makers research named on a story with a gap
  in the last `GapDays`, `gapsFirst` in `field.go`, before the biggest
  names. It reads those briefs only while more names are left than one
  look asks. It costs nothing.
- Find sources asks Exa for up to `MaxGaps` of them a run, after the
  user's own searches and within the run's `MaxOrigins`, so they take
  room the stories' own searches had, as a search of its own way,
  `store.SearchGap`, keyed by the story and the question's words,
  `gaps.go`. The model writes the opening of the page that would answer
  it, `stories.GapAsk`, or says no page would, an opinion or a guess,
  and that one is noted as asked and never paid for. What a search finds
  goes through every check of a find, and Searches lists the search,
  reading its words from the story as it does a story's.

No new state: a gap is read from the story's research each run, and
when it was asked is a note in `Data.Looked`, as every search's is.
Research reading the page a gap's search found, and data gaps listed as
wanted, came on 23 December 2026, see below.

## Later: a gap's page goes back to research

A gap's search found a page and suggested its site, and the page itself
was dropped, so research run again on the story still could not answer
the question. Since 23 December 2026:

- The search keeps the links of up to `gapPages` pages, `Search.Links`:
  the closest to the question first, by Exa's own order, each of a site
  of its own. The earliest was taken before, as for where a story
  started, which over a year is the oldest page and seldom the answer.
- The next Research of the story reads them, `discover.Leads` and
  `Run.Leads`, as leads for the question, before the links the run before
  left unread for it. One that was closed because its
  pages gave nothing opens again while a page found for it is not read
  yet. They pass the same checks as every page: read by the app's page
  reader, about the story, a fact only in the page's own words.
- Discover writes only its own search and research reads it, so a run of
  Find sources never writes into a story a research is changing. Writing
  the leads on the story's frontier at once was weighed: both would write
  one story, and the one that ended last would win.
- A question the model reads as asking for a number over time, a
  dashboard, is listed on Searches as Data, "Data wanted by research on"
  its story, in the question's own words, `Search.Data`, until research
  answers it. A click on Data lists all of them: what a reader of data
  would have to give next. It is searched for all the same, since a page
  may state the number.

## Later: Find sources after each Collect

Find sources ran only when pressed, and the user pressed it 3 times in
the 16 Collects of 17 to 21 December 2026, so the gaps above waited for
a press. A press took 155 and 102 seconds on the user's Mac on 19
December, most of it the model reading pages. The plan of this record
runs the finding a bit at every Collect, as the user chose on 21
December 2026. Five ways were weighed:

1. Who may know about whom: the collection tells the runner of Find
   sources to start a batch, a function handed to it in `main`, so
   neither runner names the other. Cost: one field each.
2. What changes together: the batch a stage of Collect, as Find was
   before 12 December. Collect would say Finding, Continue would mean
   either, and a stopped find would stop the collection, which is why
   the record of 12 December took it out.
3. Where state lives: a record of its own for the batches, beside
   `Data.Found`, so a press's line is never replaced by a batch's. Two
   records of one run that differ by a number drift, and Suggested would
   say which of two runs ended last. One `FindEnd` with `After` says it
   in the line, "after Collect", instead.
4. What runs together: the batch asks the model when it likes, and
   holds one of llama-server's two slots for a minute or more just as
   the research of the stories taken in begins. Or it asks in the line
   the app's own research waits in, `turn.takeBehind`, taking it for one
   question and handing it on with the answer, so research waits at
   most a question, and the user's work goes ahead of both. Since 26
   December 2026 it waits for its first turn before it begins,
   `finding.line`. Begun before, it said Finding for the 21 minutes the
   research of six stories took, with 90 seconds of work in them, and a
   press of Find sources stopped it rather than finding any. A press
   while it waits covers it.
5. How big a batch is: a whole run with fewer Exa searches keeps the
   model work of a press after every Collect. A quarter of a run, two
   trail pages, two sites asked, two sources read past those Exa named
   and 3 Exa searches, paced to the day's share of the Exa month as the
   collection's reads are, does a share each Collect and leaves the rest
   to the next.

They converge on 1, 4 and 5 with the state of 3's second half: the
same run of Find sources, `Finder.find`, with a `room`, `pressed` or
`batch`, started by `collecting.find` once the stories are judged,
asking the model through `Finder.Behind`. Both ask in one order, the
gaps first, then the user's own searches, so Searches' Next is the
press and the batch takes its first `AfterSearches`. A run going is
never stopped for a batch, Continue after a stopped batch carries on
the batch, and Sources neither pulses for one nor shows it over how the
collection went, since only Today pulses for a Collect. Sources found
still wait on Suggested.
