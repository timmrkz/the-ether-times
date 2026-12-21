# Finding sources is a run the user starts

Partly replaced by [an engine that finds where news starts](2026-12-12-an-engine-for-primary-sources.md): how a story's start is found.

Partly replaced by [posts on X are where news can start](2026-12-16-posts-on-x-where-news-starts.md): an account on X is suggested again, held to its budget.

Partly replaced by [the field of Ethereum's makers, mapped](2026-12-21-the-field-mapped.md): after each collection the app adds the free homes of the biggest makers on Ethereum by itself, on probation, without Find sources. And Find sources runs a batch of a few searches by itself after each collection.

12 December 2026, after the spec's batch 4.

## The problem

The user, 12 December 2026: finding new sources should be "a separate
process that can be triggered manually on demand", it should "make use
of EXA and other means", and it should find "actual sources that tend to
be the real source of news" and that cost nothing to read. "On Twitter,
we're rarely at the source." He removed the Farcaster channel, since its
links never opened a cast. On 11 December he asked that nothing runs
that he did not start, so a log is the log of a run he pressed.

This partly replaces [the record of 11 December](2026-12-11-finding-new-sources.md):
finding after each collection, and suggesting the X accounts the
followed ones name. How sources live by their yield stays as it decided.

Read from the code on main at cdff26b:

- `discover.Finder.Find` runs at the end of every collection, as a
  stage of Collect, `collecting.find` in the app. It first moves every
  source on by its yield, `Data.Age`, then suggests what the briefs that
  went out link to and posted, and the X accounts the followed ones name
  in the week, `Mentions`, and probes at most 8 sites for a feed.
- It reads no API: only the briefs on disk and the sites, through
  `sources.PublicClient`. So it never spends, and the rule that only the
  collection writes what a paid API spent holds by itself.
- The month of a paid API is held by `collect.budget`, made anew for
  each collection. Two holders made apart would each see the whole room
  left.
- `exa.Reader` asks Exa's `/search` with page texts, a search held at 1
  cent. Exa answers with each result's `publishedDate` and its cost.
- `github.Candidate` tells a repository from a link. GitHub's API is
  free with the user's token, 5000 calls an hour.

## Five simulations

### 1. Who may know about whom: a run of its own, the kinds asked through their table

The app gets a second run beside the collection, `finding.go`, with
its own state, `Finding`, and its own bindings, `FindSources`,
`StopFinding` and `Finding`. Collect stops calling the finder. What the
finder asks of Exa and GitHub it asks through the table of kinds, two
new fields, so `internal/discover` still names no kind: `Origins`, the
pages published about some words in a window of time, earliest first,
which Exa gives, and `Related`, the other sources of the same people as
one source, which GitHub gives. The month of a paid API is held by one
holder for the whole app, made once in `main` and handed to both runs,
`collect.Budgets`.

- Layers: unchanged. The app over discover, discover over collect and
  the kinds' packages.
- Names that cross: `Finding`, three bindings, `Kind.Origins`,
  `Kind.Related`, `collect.Budgets`, `Source.By`, `Source.Newest`,
  `Data.Found`.
- Next changes: a new way in is a field a kind fills, or one rule in
  discover.
- Cost: a second run in the app, about the size of a binding file.

### 2. What changes together: a kind of run of the collection

The collection's runner already starts, stops, recovers and tells. Find
is a mode of it, `Collecting.Kind`, and Collect and Find share its one
state.

- Layers: unchanged.
- Names that cross: a field on `Collecting`.
- Next changes: every change to how a collection ends knows of a run
  that collects nothing. Continue, Stopped in, the work redone after
  an act on Today, all now ask which run it was.
- Cost: one run at a time. A draft asked for on Today while a find runs
  waits for Exa and the sites, or stops the find the user started. And
  `Collecting.Last` would hold either a collection or a find, so Collect
  says "6 found" where it said what was collected.

### 3. Where state lives: what a run found in a file of its own

A run writes its finds to `found.json`, with why and the newest post,
and only Add makes them sources.

- Layers: a new home for state.
- Names that cross: a type for a find and its file.
- Next changes: a source the user removed must be known in both files
  so it is never found again. This was simulation 3 of 11 December too,
  and dropped for the same reason: a second copy of every suggestion.
- Cost: two homes for one thing.

### 4. What runs together: where a story started, read in the collection

Exa's search of where a story started is a source of its own, read at
every collection like the Exa news scout, and the pages it finds are
items. The finder then only reads the briefs, as now.

- Layers: unchanged, a new kind.
- Names that cross: a kind.
- Next changes: none in discover.
- Cost: searches at every collection for stories not yet judged, so
  the money is spent before anybody knows which stories matter. It
  spends at Collect, which the user presses for the news, not for
  sources. And its items would be retold news in the brief twice.

### 5. When the evidence is new: find when a brief goes out

A brief going out is when the stories that point at sources change. The
app could find after Publish, or offer to.

- Layers: publishing would know the finder.
- Names that cross: the finder into the app's Publish binding.
- Next changes: a change to sending touches finding.
- Cost: something runs that the user did not press, which he asked
  against on 11 December, and network calls to strangers' sites ride
  on the one step that must never send twice.

## What converges

1, 3 and 5 keep finding out of the collection, and 2 and 4 put it back
in, where the user asked it not to be. 1, 2 and 4 keep the suggested
source a `store.Source`, one list. 1 is the only one where a draft asked
for on Today never waits on a find and a find is never stopped by one.
From 4: the money is only spent on stories that went out, which is the
evidence. From 2: the run machinery is not copied. One `runner` in
`cmd/ethertimes-app/runner.go` starts a run, stops it behind a cancel
and tells its state, for Collect and Find sources each with a state of
its own, and one `Run.svelte` draws both buttons with their `Rule`. The
review of the pull request named this sixth way, one runner with two
states, which takes from 2 what it got right without its shared state.

Dropped: 2's shared state, 3's file, 4's kind, 5's trigger.

## The decision

```
the app (cmd/ethertimes-app)   Find sources: its own run, FindSources, StopFinding, Finding
        |                      Collect moves sources on by their yield, Age, and finds nothing
internal/discover              Find: briefs' links, where each story started, the same teams
        |                      Age: every source moved on by its yield
internal/collect (Kinds)       Origins (Exa), Related (GitHub), Budgets for the whole app
        |
internal/sources/*             exa.Origins, github.Related
        |
internal/store                 Source.By, Source.Newest, Data.Found
```

- Find runs only when Find sources is pressed, never after a
  collection, at start, or on a timer. Pressed again it stops, and what
  it found is kept. Collect still moves the sources on by their yield,
  since that reads only the briefs and spends nothing.
- It looks in three ways, each with a name the source keeps, `By`:
  - Briefs: what the stories of briefs that went out in the last 30 days
    link to and were posted by, as before. In a story of several items,
    a link in the first, the one that told it first, counts double.
  - Exa: where each story of the briefs that went out started. One
    search for the words of it that went out, headline and blurb, since
    a headline is a couple of words, from three days before its first
    item to a day after, with X, Farcaster and the sites that retell news left
    out, without page texts. The earliest page's site is a candidate
    pointed at enough to probe. At most 12 searches a run, the newest
    stories first, and a story is asked once.
  - GitHub: the repositories of the same owner as a repository the app
    reads or suggests, pushed in the last 30 days, neither a fork nor
    archived, at most five of each owner. At most 20 repositories are
    asked a run, each once a month, since the table of kinds knows a
    source and not its owner. One with no release gives no item when it
    is read, so it is not suggested.
- The accounts the followed X accounts name are no longer suggested,
  nor is any source of a paid kind: everything found is free to read.
  Nor is a Farcaster channel, while its links do not open a cast.
- A run that could not ask Exa, with no key or the month spent, says
  so beside the button.
- A source found is read once before it is suggested, through its own
  reader, from 90 days back, and kept only if it gave an item. Its
  newest item's title, time and link are its `Newest`, so Sources can
  show what it says as a link to the post.
- The Suggested tab shows no cost, since a source found has cost
  nothing yet. Its columns are the source, with its kind and how it
  was found under the name, why it is suggested in words, the headline
  of the story it started or the source of the team it belongs to, and
  its latest post, opened in the browser, with how long ago.
- A site Exa named, and a source it found, are always asked and read,
  outside the caps of a run, since each was paid for. Exa's searches
  are held to 12 a run, which holds them. A way in that failed, Exa or
  GitHub, is said beside the button with why, and asked again by the
  next run.
- GitHub is asked for the team behind a source the app reads, never one
  only suggested, so a suggestion brings no more before the user took
  it in.
- Not only the stories of briefs that went out are asked where they
  started, but also those in the brief or in Undecided of a brief that
  did not, Today's, so every collection brings stories to ask, as the
  user asked when a run with one brief sent found nothing. A rejected
  story, or one the votes left out, is not asked. A run with nothing
  new to ask says Nothing new to ask, not None found.
- What room a run has left of its 12 searches after the stories goes
  to a wider search, as the user chose: Exa is asked for sites like
  each free source the app reads, one search each, once a month, and up
  to 3 sites of each answer are suggested, "Like ethresear.ch, which you
  read". So a run with an Exa key and the month not spent almost always
  has something to ask, at up to about 8 cents a run.
- The rule of Collect and of Find sources fills once over the whole
  run, each step by the share of the time it took the last run, kept
  with how the run ended, `Took` on `Data.Collected` and `Data.Found`,
  as the user chose. discover writes the times of Find. The app writes
  those of Collect, since its stages run after the collection has
  written how it ended.
- On every suggestion the trash can removes the suggestion, and the
  button in words acts on the source: Add on a source found, Remove on
  a paid source the app suggests removing for its cost. Its suggestion
  removed, that source stays and is not suggested for removal again
  for 20 briefs, `Source.Kept`, the briefs of a probation, so the app
  keeps one length of time for both.
- A paid source is judged for its cost in briefs too, as the user asked:
  read for 20 briefs, and in none of the last 20, `store.Proven`, where
  it was read for 30 days and in no brief in 30 days before. Its row
  says "Costs $X this month, in none of the last 20 briefs".
- The month of Exa is held by one holder for the app, so a find and a
  collection running together never both spend the last of it. What a
  find spent is the app's count against Exa's price list, said where
  Find was pressed, and is kept with how it ended, `Data.Found`.

## What follows

- It costs a second run in the app, two fields on the table of kinds,
  two on a source, and at most 12 Exa searches a run, 0.7 cents each,
  about 8 cents a run. Exa has charged the same with or without the
  texts of ten results since March 2026, so leaving them out saves
  only bytes.
- It buys sources found where the news starts, without a search typed
  by hand, and Collect back to collecting.
- It would be wrong if Exa's earliest page is mostly a site that
  retells: the decision log holds every add and remove of a suggestion
  with its `By`, so the share of each way is there to read.
