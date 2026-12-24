# What is made of a brief, kept until it changes

23 December 2026. Found by the review of the index beside each
brief, see
[2026-12-22-the-index-kept-with-its-brief.md](2026-12-22-the-index-kept-with-its-brief.md).

## The problem

Finding sources after a Collect, the Searches page and the calendar each
read old briefs whole, every time, and kept nothing between runs.

- `Finder.briefs` in `internal/discover/` read the briefs of the last 30
  days for each run and each time Searches opened: 32 ms for 30 briefs of
  100 posts of 1,500 letters, six runs in a cloud session, in memory.
- `Review.Days` read every brief each time the calendar opened: 27 ms for
  60 briefs of 150 items, the same way, and one brief more every day.
- The calendar needs the day of each brief and how far publishing got.
  Finding sources needs the links and authors of every item, the stories,
  and the words of the few stories it may write a search from.

## Five designs

### 1. Where state lives: all of it in the index beside the brief

The index of each brief gains the links, authors and stories finding
sources reads, so nobody reads a brief whole.

- Layers: the store would write down what finding sources needs.
- Crossing names: a field of the index for each thing read.
- Next changes: each new thing a search is written from changes the file.
- Cost: the words of stories in a second file, which Forget then has to
  empty too, and an index several times as large for every count to read.

### 2. What changes together: each package keeps its own, by the writes

Finding sources keeps its briefs in memory by `Store.Writes`, with a copy
of what `research.Shelf` does. The calendar reads the index, which already
holds the end of each brief's window and gains its step.

- Layers: none new.
- Crossing names: `Store.BriefDays`.
- Next changes: the third package that wants it copies it again.
- Cost: two copies of the same rule, count the writes before the read, and
  a copy that gets it wrong shows an old brief now and then.

### 3. One primitive per thing: one keeper, used by both

What `research.Shelf` does, keep what is made of a brief until the brief is
written again, moves under the store's packages as `store.PerBrief`. The
shelf and the finder each say only what they make of a brief.

- Layers: none new, `store` gives a type both already may use.
- Crossing names: `store.PerBrief`, with `Of` and `Keep`.
- Next changes: a package that reads old briefs again and again says what
  it makes of one, in a line.
- Cost: a generic type of 60 lines, and the shelf loses as many.

### 4. Who may know about whom: the store keeps whole briefs

`Store.Brief` itself keeps the briefs it read, so every reader gains.

- Layers: none new.
- Crossing names: none.
- Next changes: every reader that changes the brief it was given would
  change everyone's, so each needs a copy first.
- Cost: every brief whole in memory, the words of 60 days, for readers that
  need a few fields.

### 5. Less work: finding sources reads fewer days

It reads whole only the briefs since its last run and keeps the tallies.

- Layers: none new.
- Crossing names: a file of tallies in the store.
- Next changes: a source added, removed or left out changes what every old
  link counts for, so the tallies are made again from the briefs.
- Cost: a new home for state, and a run that differs from a fresh one.

## What converges

- 2 and 3 keep by brief what is made of it, by the store's count of
  writes. 1 and 2 give the calendar the index, which costs one field.
- 4 and 5 fail on what the store promises, a brief of one's own to change,
  and on what finding sources promises, that every link is weighed by the
  sources as they are now.
- 3 is 2 without the copy.

## The decision

```
internal/research    Shelf: the parts of the archive of each brief
internal/discover    Finder: each brief of the month without most words
        |            each says what it makes of a brief
internal/store       PerBrief: kept until Store.Writes says it was written
internal/review      Days, the calendar
        |
internal/store       BriefDays: the index of each brief, which has its step
```

- `searched` in `internal/discover/` leaves out the email that went out,
  and the words and numbers of every item but those of a story a search
  may be written from, `keepable`, the same rule `kept` picks them by.
- The briefs it gives are shared by the runs and the page, so nothing in
  the package changes one.

## What follows

- Measured the same way after it, six runs: Searches opens in 15 ms where
  it took 32, and the calendar in 0.03 ms where it took 27. The first look
  after the app opens reads every brief once, as it did.
- The month stays in memory while the app runs, 7 MB of 30 briefs of 100
  posts, all of them in the brief's stories.
- Each index is made again once, since it says one thing more.
- It would be wrong if Searches said something else than a first look
  does. `TestABriefIsReadOnceForFindingSources` compares the two after each
  step.
