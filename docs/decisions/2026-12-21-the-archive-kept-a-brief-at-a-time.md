# The archive kept a brief at a time

21 December 2026. Research searches every item the app keeps
and the stories of the last 30 briefs that ran any, see
[2026-12-16-research-searches-the-archive.md](2026-12-16-research-searches-the-archive.md).

## The problem

The user asked on 21 December 2026 that big work be spread over the
runs, and that what is kept be added to, not built again, see Work that
runs again in the maintenance skill. The session that wrote the rule
found that each Research read every brief folder from disk twice,
`earlierStories` and `archive` in `cmd/ethertimes-app/researching.go`,
and indexed every kept item from scratch, `research.ArchiveFrom`. The
cost grows with each brief.

Measured on the code as it is:

- The user's log of 21 December 2026: the index alone took 126 to 194 ms a
  run, 3,912 pages, with the reads of the earlier stories before it.
  Research runs about 250 s, so this is under 0.2 % of a run today.
- `BenchmarkArchiveFrom`, 60 days of 250 items and 360 earlier stories,
  the most the app keeps: 440 ms a run in a cloud session, five runs.
- Of all the briefs, only the open one changes while the user works. The
  others change only when Forget empties their items, once each after
  60 days, or when a story of a sent brief is queued after the send.

## Five designs

### 1. Where state lives: an index file beside the briefs

The archive is a file in the app's folder, `archive.bin`, written by the
store as each brief is written, read once at launch.

- Layers: the store would index words, `stories.Terms`, a layer over it,
  so the store learns about research. Or research writes the file, and
  a second writer of the app's folder appears.
- Crossing names: a file format, its version, its writer.
- Next changes: every change to what a page holds changes the format.
- Cost: a new home on disk, a format and its fuzz target. The first run
  after a launch is quick, the only gain over the others.

### 2. What changes together: a part for each brief, kept in memory

Each brief's items and the stories it ran are indexed apart, a `Part`,
and kept between runs by brief. A run joins the parts with its own
brief, read and indexed again. A part is made again when its brief was
written since, by a count the store keeps for each brief. The store
gives the count and research decides what to remake, so nobody tells
anybody: the reader asks.

- Layers: research holds the parts and the join, `Shelf`. The store
  gives one number, `Store.Writes`. The app holds one `Shelf`.
- Crossing names: `research.Shelf.For`, `research.Briefs`,
  `Store.Writes`.
- Next changes: a page of another kind is a part of its own.
- Cost: the search walks several parts instead of one map, and the
  parts stay in memory while the app runs, 43 MB for 60 days of 250
  items and none of the stories they ran in `BenchmarkShelfFor`, about
  11 MB scaled to the 3,912 pages
  of the user's log.
- Kept whole instead, one archive built again when any brief changed,
  it would save nothing: the open brief changes at every Collect and
  every Research. So the run's own brief is always apart.

### 3. What runs together: Collect grows the archive

After each Collect the chain adds its new items to one kept archive,
and Forget takes them out.

- Layers: the collection would know research's index, and Forget
  would tell research what it emptied.
- Crossing names: an add and a remove on the archive, called from the
  collection and from the store.
- Next changes: every writer of a brief, merges, splits, the queue
  after a send, would have to tell the archive too, or it drifts.
- Cost: an index that removes pages, which BM25's counts make awkward,
  and a second record of what a brief holds.

### 4. One primitive per thing: the store's own index of each brief

The store already keeps an index of each brief in memory, `briefIndex`,
made by `keepIndex` whenever a brief is written, for the counts of the
sources and for Forget. Research's words of a brief would hang on it,
or its pointer would be the stamp a part is kept by.

- Layers: the store would hold research's words, `stories.Terms`, a
  layer over it, or hand out a pointer to its own state for others to
  compare.
- Crossing names: the index type, or a pointer that means "written
  since" only by accident of how the store replaces it.
- Next changes: every change to the store's index, its words already
  cut for Forget, would move research's search with it.
- Cost: the least memory, one index, but the store learns what research
  needs, and the pointer is a stamp nobody promised to keep.

### 5. Less work, not kept work: search less of the archive

Research searches only the briefs a question can need, the last few, or
those whose tags match the story's, and builds that small archive at
every run.

- Layers: none new.
- Crossing names: none new.
- Next changes: every story that needs an older page finds nothing,
  which the research record chose against: research searches every
  item the app keeps.
- Cost: the least code, and a research that finds less, which the user
  would see in the drafts.

## What converges

- 1 and 3 add a writer of the app's folder or a second record of a
  brief, which the architecture forbids.
- 4 is 2's boundary drawn inside the store, and it makes the store learn
  research's words, so the store gives a count and nothing more.
- 5 trades what research finds for time, where 2 keeps both.
- From 1, only the quick first run after a launch, dropped: it is a
  few hundred ms once, against a file format kept for good.

## The decision

```
cmd/ethertimes-app   one research.Shelf, For(store, brief) at each run
        |
internal/research    Shelf: a Part of each brief but the run's, kept by
                     its writes. Join(parts) searched as ArchiveFrom was
        |
internal/store       Store.Writes(id), counted in writeBrief
```

A run asks the shelf for the earlier stories and the archive. The
shelf reads the run's own brief, and any other brief written since its
part was made, and joins the parts in the order `ArchiveFrom` read
them: the stories of the 30 briefs before that ran any, then the items
of every brief, the newest first. Each link is searched once, as the
first part that has it kept it, so a run finds the same pages in the
same order as one that read every brief again, which the tests check
search by search.

## What follows

- A Research reads one brief from disk where it read every brief twice.
  With the parts of 60 days kept, a run took 6.7 ms in
  `BenchmarkShelfFor` where `BenchmarkArchiveFrom` took 339 ms, five
  runs each in one cloud session.
- The first Research after a launch reads every brief once, as before.
- The parts stay in memory while the app runs, about 11 MB today and
  43 MB at the most the app keeps, where a run used to make 258 MB of
  garbage and free it.
- It was wrong if a search finds a page Forget emptied, or misses one a
  Collect added: `TestARunReadsOnlyItsOwnBrief` checks both.
