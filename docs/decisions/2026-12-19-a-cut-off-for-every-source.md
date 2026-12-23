# A cut-off for every source

19 December 2026, for the user's ask for a circuit breaker on what the
sources read and cost.

## The problem

The user, 19 December 2026, 14:25 Berlin: "we somehow need a circuit
breaker where we should never read and then in turn pay for
substantially more than is usual. So if the average Twitter account
gives us 3 or 4 tweets a day or per collect or whatever, then we should
never just rip through the budget and just fetch 100 of the latest
tweets." And then: "let's make this a general thing", for every source
the app reads or pays for. On the design the user chose a cut-off for
each source plus a daily pace for each paid API.

What the code did on main at c429ade:

- Every limit was the same for every source of a kind. X: as many
  posts as the month's budget had room for, 100 a page, paged back as
  far as the start of the brief's window. Farcaster 100 casts,
  feeds 200 entries, forums 30 topics, sites 10 articles, dashboards 3
  findings. None knew what one source usually gives.
- Only X charges per item, half a cent a post, and only lets the app
  choose how many of the newest to ask for, 5 to 100. Exa charges per
  search and always returns 10 results.
- Every source keeps its last 10 collections in its health, with when
  each ran, how many new items it gave and what it cost. That is
  enough to say what it usually gives without a number set by hand.

## Five designs

1. **Who may know about whom: each reader cuts itself.** The readers
   are handed the source with its health already, so each could work
   out its own cut-off. The same rule would be copied into ten
   readers, and a free reader would cut what the collection had seen
   before, since only the collection knows that. Rejected.
2. **What changes together: the collection cuts.** The rule lives once
   in `internal/collect`, beside `Budgets`, after a read: the writer
   keeps no more than the cut-off of the new items, the newest. Simple,
   but X has paid by then, so a burst still costs the full page.
3. **Where state lives: the store says what is usual.** `store.Source`
   gains a method for its cut-off. The store would then hold a rule of
   the collection, and the kind's usual, which needs every source, is
   not one source's to say. The state it needs, one count more for each
   collection, does belong there.
4. **What runs together: the cut-off goes into the read.** X must know
   the cut-off before it pays, so it travels in `sources.Request` as
   `Most`, and X asks for no more and stops paging. Every other reader
   may ignore it, and the collection trims what any reader gives.
5. **What a test has to build: a function of a history.** The cut-off
   is a pure function of a source's health, its kind's, the window and
   the time, tested with made-up histories and no store, and the trim a
   function of a result.

## What converges

The rule is worked out in the collection (2, 4, 5), from the health the
store keeps (3), which gains `Cut` and `More` for each collection, so
Sources says what was left out and a cut read never raises the usual.
It is handed to the read as `sources.Request.Most` (4), honoured by the
one reader that pays per item, and the collection trims every reader's
new items to it before their links are followed (2). Only design 1 put
the rule in the readers, and it is dropped.

The daily pace is a field of the one budget there is, not a second
holder: a collection's reads hold against the day's share as well as
the month, `store.Data.Share`, and Find sources and Publish are not
held to it.

## The decision

```
internal/collect   cutoff, trim, the day's share held   (Budgets)
        |  sources.Request.Most        ^  sources.Result.More
internal/sources/x asks for no more than Most, the newest
        |
internal/store     Collection.Cut and More, Spend.Day, Data.Share
```

- **Usual.** New items an hour over the reads that worked and were not
  cut, leaning on the kind's rate as if the source had read one window
  at it, so a new source is held to its kind. How much the reads vary
  is each source's own, around its own rate, and a kind's is that of
  its sources, so busy and quiet sources of one kind do not make it
  look bursty.
- **Cut-off.** The count that usual, over the hours since the last read
  and at most since the moment it is asked from, goes past with a chance under one
  in 1,000 times the sources the Collect reads, a Poisson count, or a
  negative binomial one when the source's reads vary more than chance.
  So a Collect where every source gives what it usually gives cuts any
  of them less than once in 1,000 Collects, however many sources there
  are. Never below the most one read gave, the fewest its API sells
  (X's 5, a search's 10), or one.
- **Paging.** A reader that pages back to its cursor, a forum, a
  repository or a Farcaster channel, stops once it holds `Most` new
  items, `sources.Back`, keeps the newest and says `More`, so a burst
  costs no more pages. Within its cut-off it still loses nothing.
- **Not cut by its items.** A kind that keeps its few strongest already,
  `Kind.Most`, the dashboards, since its items come strongest first and
  the newest are not the strongest.
- **Kept.** The newest. The cursor moves past the rest, so it is never
  read or paid for, and the next read carries on as usual. A source
  that gives all it has since then on every read, a feed, gives the rest
  again: what is no newer than the oldest item kept stays out for the
  rest of the brief, `Collection.Kept`.
- **Pace.** On a day in Berlin a collection spends at most what the
  month has left but for what the collections spent that day, over the
  days left with it, less what they spent. Find sources and Publish are
  not paced, and what they spend comes off the days to come. A reader
  holds only what its ask may cost, so X holds 5 posts for a cut-off of
  5, not a page of 100. A source the pace stops waits for the next day,
  and its row says so.

## What follows

- A burst of 100 posts on an X account that posts about once a day
  costs about 8 posts, 4 cents, with 150 sources read, where it cost
  $0.50. A new account is held to what X accounts give, which is looser
  for a kind of busy accounts.
- A build from before this one, taken from Updates, writes
  `ethertimes.json` without `cut`, `more`, `kept`, `day` and
  `day_micros`. The cut reads then count in the usual again and the
  day's spend starts from nothing, until this build runs again.
- On a real news day an account's posts past its cut-off are not read.
  Its row on Sources says Cut with how many were kept, so the user can
  see it. Keeping the rest to read on demand was offered and not
  chosen.
- A source that grows busier for good is held at its cut-off until its
  ten kept collections are all cut, then to its kind's usual. If that
  proves too tight, the history kept is what to change, not the odds.
- It would be wrong if Sources shows Cut on sources the user wanted
  read whole, more than once a month.

## Later: a cut-off on calls

22 December 2026. The kind `data` had no cut-off at all: its items say
nothing of what a read asks, since a read of a hundred calls gives three
items at the most. Nothing it reads costs money, but a read that asks
far more than usual holds the Collect and spends an exchange's limit of
requests.

- **What is held to it** is the exchanges, and the gaps between them: an
  asset that lacks many days asks many calls. A dashboard is not. Its
  walk is its bound, the places followed and at most three rounds of
  four, about 14 calls where 4 are usual, which no cut-off worked out
  from them would ever cut.
- **What is counted** is the calls to the network, `calls` in
  `internal/sources/data/calls.go`, kept with each collection as
  `Collection.Calls`. Bytes are bounded for each answer already,
  `sources.MaxAnswer`. The site's index is not counted: it is read every
  20 briefs, longer apart than the 10 collections kept, so it would look
  like a burst each time, and a map half read is no map. Nor is the
  history filled in the room, which is time the slowest source takes
  anyway. Held to the cut-off, a fill of one Collect took four, and
  counted it raised what the exchange usually asks.
- **The cut-off** is `callsCutoff`, handed over as
  `sources.Request.Calls`: the most one of the reads kept asked, and as
  far over it as a site that always asked that many would go once in
  1,000 times the sources read. With 150 sources, 60 calls allow 97 and
  5 allow 17. By the read and not by the hour, since an exchange asks as
  much after an hour as after a day.
  The spread of the items' cut-off was tried and dropped: an exchange
  asks a call an asset at the first Collect of a day and none at the
  next, which reads as bursty and allowed 454 calls where 61 is the
  most.
- **Never under the upkeep.** The reader raises it to what the site
  takes on an ordinary day: a call for each asset of an exchange, or for
  each asset on each exchange compared. So a few quiet Collects never
  cut a day's own work. The hours Kraken would soon no longer give,
  `venue.keep`, are counted too, but read after what the cut-off is on,
  so they are never cut.
- **What is left** is whole assets, never half of one: an asset begun is
  read to its end, so a read may go past its cut-off by the few assets
  read at once. Ether is read first and the rest in the order of the
  map, so which are left is no chance. The gaps, asked all at once, plan
  each asset's calls before the first. An asset left keeps what it had,
  fails nothing, and the next Collect goes on with it. The row on
  Sources says Cut, and the log how many calls and places it read.
- It trips after about two weeks with no Collect, when every asset of an
  exchange lacks several calls of hours. With fewer than three reads
  kept there is no cut-off yet.
