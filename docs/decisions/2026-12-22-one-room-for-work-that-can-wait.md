# One room for work that can wait, and the links left over read first

22 December 2026, after
[a cut-off for every source](2026-12-19-a-cut-off-for-every-source.md) and
the exchanges' history read a little at a time in
[prices read from exchanges](2026-12-18-prices-read-from-exchanges.md).

## The problem

The user, 19 December 2026: "everything should fill gradually, if possible
and if it makes sense. It's just part of better software design. Batching
as a primitive." Two days later the app had the rule and no primitive.

Measured on the user's reports of 21 December, 16:45 and 23:25 Berlin:

- Collect took 19.4, 20.3, 20.6 and 19.5 s on 20 and 21 December. The
  slowest source that is no exchange, a feed, read in a median of 2.9 s,
  and a Collect of 18 December, before the exchanges, took 4.4 s.
- In those four, Coinbase read for 16.2 to 20.3 s, Binance for 9.3 to
  20.2 s, Kraken's prices for 1.1 to 20.1 s and its gaps, which wait a
  second between two calls, for 9.0 to 15.7 s. Most of it was history.
- Each exchange's room was the usual time of the slowest source on
  another host. That time held what the other exchange had filled its own
  room with. So they gave each other the time the first long read had
  set, and no Collect could be shorter than the ones before it, however
  little there was to do. The rule that history never holds a collection
  up was kept by each source and broken by the four together.
- Room reached only the kinds that walk a site, and only the prices used
  it, with a clock, an error and a count of calls of their own.
- A link past the most a collection follows, 120, was dropped for good,
  since the item it is in is seen by the next one. None was dropped in
  the Collects of these reports, which followed 0 to 3 links each. A
  first Collect after some days away, or one without a GitHub key, whose
  most is 8, drops them.

## Five simulations

Each works the exchanges' history and the links left over through one
principle.

### 1. Who may know about whom: a planner in `internal/collect`

The collection keeps one list of all work that can wait, each piece with
its cost and its use, and gives the seconds left to the best. It would
fill the best way there is. But the collection would have to know what a
call for Uniswap's hours on Kraken is worth against a repository's README,
and `plan` in `internal/sources/data/fill.go` weighs that from closes and
ranges only the reader has. Names that would cross: a piece, its key, its
use, its cost, for every reader. Dropped: the collection knows time, the
reader knows its work.

### 2. What changes together: a queue of batches kept in the store

A `store.Backlog` with a row for each piece left, whatever its kind, read
and emptied by one runner. One place shows all that waits. But the
history has its place already, the map of its source, and an item its
own, the item. A row would say the same a second time, and a source
removed or an item forgotten would leave rows behind that somebody has to
clear. The kinds have different life cycles: an item's links are worth
reading for the brief it is in, a close for a year. Dropped for a second
copy of state.

### 3. Where state lives: the work stays where it carries on from

What is left is kept with the thing it is about: a source's cursor, its
map, `Item.Later`. What the collection has to know of it is one number
for each source, how much of its time went into work that could wait,
`Collection.Filled` in the health it keeps anyway. With it the usual time
of a source is what it has to take, and two that fill give each other
nothing. An item forgotten takes its links with it. Kept.

### 4. What runs together: time handed out as a thing, not a number

Today a reader gets a duration, notes when it began and does the sum
itself. Three readers would do it three ways, and none would say how much
it used. Handed a `Room` instead, it asks `Take` before each piece, and
`Fill` times them. The clock is the store's, so a test steps it. The
first piece may always begin, so a collection whose sources are all quick
still gets the work on. The links left over are read beside the sources,
in the time the slowest of them usually has to take, by as many readers
as a host allows, so no reading of a source waits for one. Kept.

### 5. What a test has to build: a Collect of three exchanges

The fault is one of several sources over several collections, which no
test of one reader shows. With the usual time a function of the health,
`usualTook`, and rooms of the round, a test needs three sources with a
history that never ends, starting from 20 s, and five rounds of
arithmetic, no reader and no network. It fails on the code before with 20
s each time. With 1 or 2 it would need the planner's or the backlog's
rows. Kept, as the check on 3 and 4.

## What converges

- The time is the collection's and the work is the reader's (1, 3, 4).
- What is left is kept with what it is about, never in a list of its own
  (2, 3).
- A source's usual time is what it has to take, without what it filled
  (3, 5).
- One type hands out the time and counts it, for every reader and for the
  links (4).
- 3, 4 and 5 are the field, the type and the check of one design, and all
  three are kept. 1 and 2 are the two it was chosen over.

None of the five asks about work that can wait only until a date, and the
review of this change found where that breaks. Kraken gives an hour for
30 days. Its room is what the slowest source elsewhere has to take less
what the gaps, on the same host, do, and by the new rule that is 0 s. At
one call a Collect, played forward over 90 days with 61 assets and two
Collects a day, 33 assets lose hours that can never be read again. So
work with a date is upkeep, not work that can wait: the reader does it
before `Fill`, as late as it can be done in time, `venue.keep`.

## The decision

```text
collect    rooms, usualTook     what each source has to take, and so how
  |                             long the others may fill
  |        followLate           the links left over, in a room of their own
  v
sources    Room                 Take before each piece, Fill around them,
  |                             Filled for the collection
  v
data       venue.keep           the hours that would be lost, no room asked
           venue.plan           which calls are worth most, as before
  |
  v
store      Collection.Filled    in each source's health
           Item.Later, Map      what is left, where it carries on from
```

- `sources.Request.Room` is a `*sources.Room` for every kind, not only
  those that walk a site.
- A reader does what keeps its source up to date first, outside `Fill`,
  and so what can be done only until a date.
- Kraken's hours are read once in 23 days an asset, a week before they
  would be lost, 3 assets a day of 61, and at most 6 at once after days
  with no Collect. Once 90 days are kept, in March, up to 3 a Collect
  that could hold news come with them, the most first.
- A link is left over when the most of a collection was read, when
  GitHub said its limit is spent, or when Stop cut it. One that cannot be
  read is not asked again. The next collection reads those left first,
  the newest item's before the rest, within the same most, whose reads
  for them are set aside before the first source is read. So a day with
  many links never asks GitHub for more than before.
- An item in a brief that is over and whose story was not carried loses
  its links left over, since nobody reads them there.
- A story judged before one of its links was read keeps its score, so a
  link read late costs no turn of the model. Research and Draft read the
  item as it is by then, with what the link leads to.

## What follows

- **It buys** a reading of the sources as long as what they have to read.
  For the user's sources that is Kraken's gaps, 9.0 s at least in these
  reports, at a call a second. The reading is the first of a Collect's
  steps: grouping and judging took another minute.
- **It costs** time until the history is whole: Coinbase and Binance have
  about half the seconds a Collect they had, so what is missing of their
  hours takes about twice as many Collects. Kraken's oldest hours cost up
  to 3 s in the first Collect of a day, since they share its pace with
  the gaps.
- A piece begun as the room ends is finished, so a link can hold a
  Collect up by its own read, at most the 30 s a request may take.
- Health kept before this change does not say what was filled, so the
  usual times come down over the first Collects. Played forward on the
  health of the report of 21 December, reading stays at 16.4 s with the
  rule before and is 9.0 s from the fifth Collect on with this one, 12 s
  with Kraken's oldest hours. That is worked out, not timed.
- **It would be wrong** if Collecting stayed at 20 s after five Collects,
  or if a source's `filled_ms` in the log were 0 for days while its
  history is not whole. Then what it has to do is what is long, and how
  much a data source may read is where to look.
- The next work of this kind, an index of the briefs built a few at a
  time among them, asks for a `Room` rather than a clock.
