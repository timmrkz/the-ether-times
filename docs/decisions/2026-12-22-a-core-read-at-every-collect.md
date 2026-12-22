# A core read at every Collect

22 December 2026, after the walk in
[stories told by numbers](2026-12-12-stories-told-by-numbers.md) and
[one room for work that can wait](2026-12-22-one-room-for-work-that-can-wait.md).

## The problem

The user, 22 December 2026: "read transaction data or gas data for the top
10 L2s every time, plus the random walk", so "we focus on the metrics that
should be stories in the first place" and "still keep the random walk in
order to see, okay, maybe somewhere else there's something interesting".
Shown two sizes, they chose eight numbers: active addresses, transactions,
fees, app revenue, value secured, stablecoins, transaction costs and
throughput.

Measured on the report of 21 December, 23:25 Berlin, and on growthepie's
answers of 22 December:

- A Collect opened about 6 of growthepie's 257 charts, and 95 different
  ones in 16 Collects over 5 days. A finding is fresh for about 3 days.
- By the app's own rules 31 charts moved strongly from 11 to 19 December.
  The app told 10. Base's active addresses rose from 375,000 to 1.47
  million on 15 December, and that chart was never opened.
- The eight numbers of Ethereum and the ten largest layer 2s are 86
  charts, about a third of the site.
- growthepie asks for fewer than 10 calls a minute, so 86 charts cannot be
  read one by one at each Collect.
- It serves two answers in bulk with the same numbers as its charts, day
  for day: `fundamentals_7d.json`, every metric of every chain for the
  last days, 32 KB compressed, and `export/{metric}.json`, one metric of
  every chain since it began, 0.2 to 10 MB as sent.
- The rules need a year of history to say anything, and two to say how
  rare a move is.

## Five simulations

### 1. Who may know about whom: the walk draws the core more often

The core's places get a higher lot in `walk`, and nothing else changes. No
new name crosses a boundary. But a walk opens 4 to 12 places, so 86 of
them still wait a week or more for a turn, longer than a finding is fresh.
Opening them all is 86 calls. Dropped: chance is what missed them.

### 2. What changes together: the core as places followed

`site.followed` already names places visited on every walk, DefiLlama's
prop AMMs. The core would be 86 more, each read from its own chart. It is
one line, and wrong by the number of calls: 86 a Collect, over growthepie's
limit nine times. The idea stays, places read every time beside the ones
drawn. The way they are read does not.

### 3. Where state lives: nothing kept, every history read each time

The eight exports read at each Collect, or once a day like
`site.kept`. No state to grow, and no hole to mind. It is 14 MB a time,
for 7 new values a chart, and the user called 1 MB a Collect excessive on
21 December. Dropped for its cost, but the exports are the cheapest way to
a history: 8 calls in place of 86.

### 4. What runs together: a source of its own for the core

The core as a second source beside growthepie, with its own reader, map
and row on Sources. It could fail and be paused alone. But one chart would
then be a place of two sources, and a finding of it two items, since a
place is told apart by its source. What it finds would also have its own 3
a Collect beside the walk's. Dropped: two copies of one site.

### 5. What a test has to build: the history grown on the map

The map keeps the days of each place of the core, as it keeps an
exchange's prices, `store.Map.Series`. A Collect asks one small answer and
puts it after them. What has no history yet is read from the exports
inside `sources.Request.Room`, a number at a time. A test hands in two
answers, a room and a time. It needs one new thing in the store, a mark on
a place. Kept.

## What converges

- Which places are the core is on the map, worked out with it from the
  site's own numbers, never a list in the code: 1, 2 and 5.
- A place of the core is the same place the walk would visit, with the
  same address, rules and item ID, so nothing is told twice: 1, 2, 3
  and 5.
- One answer for all of them: 3 and 5.
- The walk goes on beside it, through the rest: all but 4.

## The decision

    internal/collect      takes the first 3 findings it has not
          |
    internal/sources/data a site's core, read before its walk
          |               one answer of the last days, histories in Room
    internal/sources      Fetch, Room
          |
    internal/store        Place.Core, Map.Series

- **The top list.** The index of growthepie reads its fundamentals of 90
  days too. The ten layer 2s with the best place on the average in value
  secured, transactions and fees, over the newest 30 days, are marked
  `Place.Core` with Ethereum. It is worked out again with the map, every
  20 briefs.
- **The last days** are asked at every Collect, one call, and grow the
  series kept. After a pause longer than they reach back, the history is
  read again.
- **The history** is work that can wait: one number of every chain a
  call, active addresses first. It is read once more each time the map
  is, in the same way, since growthepie corrects days long past.
- **A bar.** A finding of the core stands out at least 1.2, a score of 3.
  The core is read whole each time, so weaker ones would fill every
  Collect.
- **Turns.** A site still gives at most 3 findings a Collect. The core's
  strongest comes first, then the walk's, then the core's next, so the
  walk keeps a place whenever it has something new. While the core has
  news, a week's move the walk brings with no rule behind it is held to
  the core's bar too, so a small one takes no finding's place.
- **What fails, fails alone.** With the last days down, the walk draws
  from every place, as before. With a history down, only its number
  waits. With the fundamentals of 90 days down, a map keeps the core it
  had, and a new one is walked without and tried again at the next
  Collect.
- **An older build** the user goes back to for a while writes the map
  without the marks, since it does not know them, and keeps the
  histories. A map of a site with a core that marks no place of it is
  read again at once, so the core is back at the first Collect, and no
  history is read twice.

The core is a part of a site like its index, `site.core`, so another site
gets one by naming its answers and marking its places.

## What follows

- Replayed over 11 to 20 December, 3 Collects a day and 3 different draws,
  growthepie's strong findings go from 11 or 12 to 24 or 25, and all its
  findings from between 27 and 30 to 36 or 37. The replay was a script
  run once. The histories it needs are 50 MB, too much for a test.
- Filling the histories is 14 MB, once, and again about every 20 briefs.
  On 22 December all eight took 1.6 s from a cloud session. That one
  Collect asks growthepie 15 to 23 times, over its 10 a minute, and it
  refused none. Every other asks it 5 to 13 times, where it was 4 to 12.
- The map of growthepie grows from under 0.1 MB to 2.5 MB. The one of an
  exchange is of the same kind.
- Should growthepie stop serving one of these answers, Sources says so,
  and the walk goes on over the map there is.
- It would be wrong if the brief filled with one chain's numbers. The
  counts of what ran, by kind of place, show it.

## Later: DefiLlama's largest protocols

The same day. The user's pick held for DefiLlama too: its 20
largest protocols by fees and 20 by volume. Which they are is in the two
overviews its index reads already, the sums on Ethereum over 30 days, so
marking them asks nothing more. Ethereum itself, which the fees list as a
chain, is left out.

How their days are read was open. DefiLlama's bulk answers were thought
to count only Ethereum, while a protocol's chart counts every chain, so the
core would need places of its own. Measured on 22 December:

| Way | As sent (MB) | What speaks against it |
| --- | ---: | --- |
| the overviews of Ethereum, with every day | 2.5 | another number than the chart, so a second place for one protocol |
| the overviews of every chain, without days | 1.9 | one value a protocol, with no date on it |
| the 40 charts | 0.5 | 40 calls |

The 40 charts are the places the walk visits, so they need no new kind of
place, address or parser. This is simulation 2 above, which failed on
growthepie's 10 calls a minute. DefiLlama names no limit for its free
answers in what a search found, and it refused none of 640 charts asked
in 70 seconds.

- **From its own chart.** A core that names no answer of the last days is
  read from the chart of each place, 8 at a time, `coreAtOnce`.
- **Once a day.** A chart gets one new day a day and comes only whole, so
  each is kept on the map for 20 hours, as `site.kept` keeps DefiLlama's
  list of every protocol. Every Collect tells from what is kept, so what
  did not fit in one Collect's 3 findings has its turn at the next. One
  that is down serves as it was kept for 3 days. Then nothing in it is
  fresh, and Places says it cannot be read.
- The bar and the turns are those above.

Replayed over 11 to 20 December, 3 Collects a day and 3 different draws,
the protocols' strong findings go from 7, 13 and 14 to 23, 25 and 28, and
all their findings from 28 or 29 to between 35 and 40. The map grows from
0.2 to 1.1 MB.

One day that moves the whole market moves many of the 40. From 4 to 10
December, when ETH fell and trading surged, they hold 29 strong findings
of 18 protocols, five of them of Curve. At most 3 come a Collect, so they
would have filled a few days with one event. It would be wrong if the
user met such a week as a list of the same story.

## Later: Sources reads the places alone

The same evening. The two cores made the two maps grow from 0.3 to 3 MB
together, and Sources, open while a Collect runs, would go through both
at every ask for its list, over 100 times. `store.MapPlaces` now reads a map only as far
as its places, which stand before what the map keeps, 0.7 ms and 0.4 ms
in a cloud session where it was 10 ms and 11 ms. And Sources asks once at
a time, `frontend/src/lib/asking.ts`, and for the news of a run no sooner
than half a second after the last answer.
