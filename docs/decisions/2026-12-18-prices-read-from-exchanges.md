# Prices read from exchanges

18 December 2026, for the user's idea of 17 December: "if there are
assets in the Ethereum ecosystem or ETH itself ... massive price
movements that are super rare ... double-digit daily moves ... Maybe we
should report on that." On 18 December he asked for several venues
side by side, "so that we can make sure multiple venues report the same
prices roundabout ... if there are dislocations, that's probably a news
item in itself", for spans from an hour to a quarter, for rises and
falls told apart, "a move is not a move, because price goes either up
or down", for the tokens DefiLlama counts as Ethereum's, and for the
history to be fetched once and kept, "with every new day and every new
collect, we more and more start to just cover the deltas". He picked
Coinbase, Kraken and Binance. The proposal is the Claude Doc
[Rare price moves as stories](https://claude.ai/artifact/HhifveckjDPq3CZcrrkJoH).

## What was there

Measured on main at 47b4002:

- `internal/sources/data` reads dashboards as sites of places, walks a
  few places of each a collection, and gives what stands out as
  findings, `Finding`, scored from their own series by `stands`, with
  no model, see [Numbers scored by their history](2026-12-16-numbers-scored-by-their-history.md).
  A move is measured over 7 and 30 days, its size as a share, its rises
  and falls counted together.
- A site's map, `maps/<source id>.json`, keeps its places and the
  answers it asks for about once a day, `Map.Kept`, each replaced whole
  when read again. Nothing keeps a series and adds to it.
- A finding groups only with the findings of its own place on its own
  source, `stories.keys`.
- Coinbase answers every product's last 24 hours in one call,
  `/products/stats`, 106 KB, and a product's candles 300 at a time back
  to its listing. Kraken answers every pair's ticker in one call, 0.1 s,
  and a pair's newest 720 candles, no older. Binance's main host answers
  451 to the cloud's location. Coinbase gave 21 products' hourly candles
  in 0.5 s, 4 at a time, measured three times from the cloud.
- Of the 89 assets DefiLlama counts as Ethereum's, ETH, the tokens of
  apps with $100M or more mostly on Ethereum and its L2s, and the tokens
  of L2s, Coinbase lists 43 against the dollar, Kraken 61, both 40, and
  25 neither.
- On Coinbase's daily closes of ETH and 20 tokens over two years, days
  of a 10 % rise came 475 times and of a 10 % fall 383, of 20 % 60 and
  24 times. Falls are the rarer, so told apart they score higher.

## Five simulations

### 1. Who may know about whom: a site per exchange

Each exchange is a site of `internal/sources/data`, a source of its
own on Sources, its places the assets it lists. Nothing new crosses a
layer: the collection already writes a site's map. Only stories learn
that two findings of one asset on two sources are one story, a key of
their own in `stories.keys`. An exchange that fails says so on its own
row. Next changes, another span or another exchange, touch only the
package. Cost: one site file a venue, a key in stories.

### 2. What changes together: one site of all prices

One site, Prices, reads every venue inside one reader, so a move and a
gap between venues are found in one pass and the stories need no new
key. A venue that fails fails part of one source, which Sources cannot
show by venue, and the site has no page of its own to be its address,
which a source must be. The next venue changes one reader that already
knows the others. Cost: one larger file, no change outside.

### 3. Where state lives: a file of prices

A new home, `prices/<venue>/<asset>.bin`, closes as numbers, written by
the collection, read by the reader. Two years of hourly closes for 80
assets fit in about 6 MB. It is a new home of state, a new writer, a
new file an older build must leave alone, for what the map file can
hold in daily closes, about 0.5 MB a venue.

### 4. What runs together: a reader of prices beside the collection

A package of its own, `internal/sources/prices`, a new kind,
`store.KindPrices`, with the 24 hours read from each venue's one-call
answer and the history kept by the collection. It copies what `data`
already has, the rules, `stands`, the findings, the maps, or exports
them across a package line that was inside one.

### 5. What a test has to build: the venue as a function, the gap as a source

Start from the tests. A venue is a function from the series kept and
the recorded answers to the series grown, `grow`, and the rules run on
what it gives, so a test hands in a kept series and an answer and
checks the finding, with no reader around it. The gap between venues
is tested the same way, so it is a function of the venues' prices at
one moment, not of their maps: a reader sees only its own map, and a
gap read from two venues' maps would need the collection to hand a
reader another source's map, a new boundary. So the gap is a site of
its own, Venues, whose places are the assets two venues or more list,
and which asks each venue's one-call answer of every product's last
price, Coinbase's `/products/stats` and Kraken's `Ticker`, at the same
moment, keeps the day's gap of each asset on its own map as a series,
and tells a gap rare in its own history by the same rules. Cost: a
second pair of one-call answers each Collect, about 0.2 s side by
side, and the asset list read once a venue and once for Venues.

## What converges

- The rules and the score are the dashboards', `Finding` and `stands`,
  in four of five. Three additions only, for a kind that asks for
  them: the moves of one day, rises and falls counted apart, and every
  span of a day weighed rather than the longest taken.
- A venue is a site of `data`, in three of five: each is its own source
  and its own row, fails alone, and has its front page as its address.
- The history lives on the venue's map, `Map.Series`, by place, grown
  by the days it lacks, in four of five. A file of its own is kept for
  the hourly closes, if they outgrow the map, when the hours come.
- One story for one move on several venues is one key in
  `stories.keys`, by the asset, not the source. It comes with the second
  venue, see Later: Kraken.
- The gap between venues is found by a site of its own, Venues, from
  each venue's one-call answer of every last price at the same moment,
  its history on its own map (5). No reader reads another's map.
- DefiLlama's protocols and index are read and kept once a venue, cut
  to about 170 KB on each map, every remap briefs: 10 MB and 9 MB a
  venue every 20 briefs. Sharing them would cross maps for a saving
  of a few seconds every 20 briefs.
- Dropped: one site of all prices (2), which a source's address and
  Sources' rows cannot hold, and a package of its own (4), which would
  copy `data`.

## The decision

![The layers: stories over the collection, over the data reader and its venue sites, over the store](../diagrams/app.svg)

- `internal/sources/data` gains a venue, a site whose places are every
  asset it lists that DefiLlama counts as Ethereum's, read every
  collection rather than walked, its daily closes kept on its map,
  `store.Map.Series`, from listing on, and only the days it lacks asked
  for after the first time. Its kind of place counts rises and falls
  apart and measures moves of a day beside the week and the 30 days.
- The assets are read with the map, every remap briefs: DefiLlama's
  protocols and parents with $100M or more locked, most of it on
  Ethereum and the chains on it, its chains on Ethereum with a token,
  and ETH. A venue's ticker of the same symbol is the asset only when
  its price is within a fifth of DefiLlama's, so a token that shares a
  symbol with another is never told for it.
- Coinbase first. Kraken, then the gap between venues as the site
  Venues, then the hours,
  then the months and quarters, each a pull request naming this record.
  Binance last, once its answers can be recorded.

## What follows

- A Collect reads one more source, side by side with the rest: one
  call an asset for the day it lacks, none when it has them all. Calls
  keep 1/8 s apart, since Coinbase allows 10 a second from one address
  and refused every call when 4 were asked at once with no pause. On 18
  December 2026, from the cloud, 43 assets took 5.3 s each of three
  reads, and the first read, the history since listing at 300 days a
  call, 28.3 s, once.
- What stands out is the asset's strongest finding on a day of the
  window not told already, not its newest: a day closed on an exchange
  is final, so a fall three days back is told even when a smaller move
  came after. On one day each span is weighed, and the one that stands
  out most is told, where a dashboard takes the longest, so a day's
  crash is not hidden by a 30 days' fall told a few days before.
- An app's token is no bridge's, exchange's or chain's: DefiLlama's
  categories CEX, Chain, Bridge, Canonical Bridge and Cross Chain
  Bridge are left out.
- The map of a venue is about 0.6 MB, 49,341 days for 43 assets and
  the cut answers of DefiLlama, written whole each Collect.
- It would be wrong if a venue's prices disagree with the others for
  days at a time, if the map grows past a few MB, or if price stories
  crowd Today: about one in two days was measured on 20 assets at a
  score of 2.5.

## Later: Kraken

Built after Coinbase merged, on 18 December 2026.

- Kraken is a second venue, `kraken.go`, with no change to the design.
  It lists 53 of the assets. It gives an asset's newest 720 daily
  candles and nothing older, so its history starts two years back.
- Its ticker says, for many pairs in one call, the price each opened at
  today, the first trade after midnight UTC, which is yesterday's close
  to within a trade: ETH's opened at $1,435.43 on 18 December after
  closing at $1,435.42. Only ETH was checked so. A Collect a day after
  the last takes the day it lacks from that one call, `venue.opens`,
  and asks for no candles. An asset that lacks more days, or a ticker
  that fails, asks for its candles as on Coinbase, a second apart, since
  Kraken names no limit and its own guide waits a second between calls.
- Kraken refuses the whole ticker call for one pair it no longer knows,
  `EQuery:Unknown asset pair`, checked on 18 December 2026. The assets
  then ask for their candles that once, and the map is read again at
  the next Collect, which leaves the pair out, so a pair gone from
  Kraken slows one Collect, not every Collect until the next remap.
- A product is named the same way on every venue, ETH-USD, Kraken's
  ETH/USD read and asked under it, so an asset is one subject
  everywhere, `store.PlaceAbout`.
- A price's finding joins the same asset's on every exchange, by that
  subject, `"price:" + store.PlaceAbout`, a key of `stories.keys`: a
  fall Coinbase and Kraken both show is one story with both findings.
  Not by the span and the day: a venue tells at most one finding of an
  asset a Collect, and a place's findings already join across days by
  the place's own key.
- Measured from the cloud on 18 December 2026, Kraken alone, the calls
  to Kraken counted, one run each but where said:

  | read of Kraken, 53 assets | calls | time (s) |
  | --- | ---: | ---: |
  | first, the whole history | 55 | 53.6 |
  | the same day again | 0 | 0.0 |
  | a day after the last, three runs | 1 | 0.15, 0.03, 0.03 |
  | two days after the last | 53 | 52.1 |

  An earlier first read took 64.5 s. A Collect after a day with none
  waits about a second for every asset Kraken lists, since only the
  newest day comes in one call.

## Later: the gap between exchanges

Built after Kraken merged, on 19 December 2026.

- The gap is a site of its own, as (5) chose, named Coinbase and Kraken
  compared: its own row on Sources, failing alone, read side by side
  with the exchanges. Its reason in (5), that no reader reads another
  reader's map, no longer binds, since it keeps no prices, but the row
  of its own still does. Like the one site of all prices (2) dropped, a
  comparison has no front page, so its address is Kraken's page of every
  price, the nearest there is. Its places are the assets both exchanges
  list, read with the map by both venues' own rules, a third read of
  DefiLlama's lists every 20 briefs, about 10 MB.
- It is read from both exchanges' hourly closes, not from one snapshot
  of the last prices each Collect, as (5) had it and as the proposal's
  plan said, "at same hourly close". A snapshot sees only the moment of
  the Collect, so a gap that held overnight and closed by 13:00 is
  missed, and it cannot be checked later on either exchange. An hourly
  close can.
- Only an asset that traded $1M or more in the last 24 hours on each
  is read, from one call to each, Coinbase's stats and Kraken's ticker
  of the pairs. A thin pair's last trade can be hours old: in the 30
  days to 19 December 2026, hourly closes of the 37 assets stood 1 % or
  more apart for two hours or more over and over on thin pairs, LINEA
  46 % for four hours, and never on the six that traded $1M a day on
  each, ETH, UNI, ENA, AAVE, WLD and STRK. Kraken refuses that ticker
  whole for one pair it no longer knows, so the map is read again at
  the next Collect, as Kraken's own site does.
- A gap is two hours running or more with the closes 1 % or more apart
  of their middle. One hour alone is a trade gone stale.
- No history is kept yet. Each Collect reads the newest 720 hours of
  each asset, Kraken's most, one call, and Coinbase's same hours, three
  calls of 300. Only a gap wider than every gap before it in those
  hours is told, scored in powers of ten of one in how many hours it
  came, the first in 715 hours 2.85, and its width adds itself as a
  move's does. That says at most once in 30 days, where a price's bar
  of 2.5 means about once a year: the 30 days are what Kraken gives.
  Keeping the hours, and asking only the new ones, comes with the
  hours, as said above, and lets a gap's rarity grow past 30 days.
- A gap joins the same asset's price findings in one story, by the key
  of the asset, since a crash and a gap beside it are one event.
- What a gap tells is what a reader can check: the hours, both prices
  at the widest hour, and that no gap as wide came in the 30 days
  before. Its address is Coinbase's page of the asset and its link
  Kraken's. Whether those pages show the hourly closes was not checked
  from the cloud.
- Each exchange is asked at one pace by every site that asks it, a
  pacer for each host shared by the reader's sites, so the gaps and the
  exchange's own site read side by side keep to its limit together.
- Measured from the cloud on 19 December 2026, Coinbase, Kraken and the
  gaps read side by side a day after their last read, as a Collect
  reads them, three runs each:

  | read side by side | before (s) | after (s) | change |
  | --- | ---: | ---: | --- |
  | Coinbase and Kraken, before without the gaps, after with them | 4.84 | 7.25 | 50 % slower, ± 1 % |

  Kraken's second between calls and Coinbase's eight a second set it,
  a call to Kraken and three to Coinbase for each asset traded enough.
  Six today, up to all 37 on a day everything trades, about 38 s then.

## Later: the hours

Built after the gaps merged, on 19 December 2026, for the spans of an
hour and of 4 hours. Calendar months and quarters come next.

What was measured first, from the cloud on 19 December 2026: Coinbase's
hourly candles of the 39 assets it lists, a year back, 1,081 calls of
300 hours in 303 s one at a time. A move of 5 % or more over an hour or
4 hours, scored as below, cleared the bar of 2.5 on 56 asset-days of the
90 days to 19 December, 0.6 a day, on 22 days of the 90, and 3 on 2.
Most came on days everything fell, 26 of them on 4 and 5 December.

### Five simulations

1. **One primitive extended: the hours on the venue's map.** A series
   gains a step, an hour, and the venue's map keeps a year of each
   asset's hourly closes beside its daily closes, by the key
   `hours:` and the asset's. Nothing new crosses a layer. Cost: the
   map grows from 0.5 MB to 2.7 MB, read and written whole each
   Collect.
2. **Where state lives: a file of its own.** The hours as numbers in a
   binary file beside the map, 1.4 MB, as the decision above said
   might come "if they outgrow the map". A new home, a new writer and a
   second file a Collect must write in step with the map: after a crash
   between the two, the days and the hours disagree. Twice as small,
   for a map that is still a few MB.
3. **What runs least: the day's low and high.** Coinbase's daily
   candle already holds the day's low and high, so a fall within a day
   that came back by its close is seen with no new call and two numbers
   a day kept. But it says "within the day", never "in an hour", tells
   no 4 hours from 20, and the user asked for hours.
4. **Smallest state: a tally of past moves.** Only how many hourly
   moves of each size came, up and down, and the last 4 hours, a few KB.
   A reader cannot check a tally, a change of the rule needs the hours
   read again, and it is a second way of counting rarity beside
   `times`.
5. **What the reader can check on two venues: hours from Kraken too.**
   Kraken gives only its newest 720 hours, one call an asset, at a
   second between calls: about 53 s each Collect for 53 assets, and no
   year to count rarity in. Coinbase's hours are kept, Kraken's are not.

### What converges

- The hours live on the venue's map as a series with a step (1), in
  three of five, and only where the venue gives a year of them in calls
  it makes anyway: Coinbase (5). Kraken keeps its one call a day.
- The call that brings a day's new hours brings the day's close too,
  the close of its 23:00 hour, so the daily closes take it from the
  hours and Coinbase makes one call an asset a day, as before. In the
  29 days to 18 December that close was Coinbase's daily close on every
  day for ETH, on 28 for UNI and LINEA, the other day 0.04 % and 0.4 %
  off, and on 24 for a thin pair, BOBA, a tick off on the rest. A
  Collect later the same day asks nothing, as before.
- A year and a day of hours is kept, 8,784 an asset, the first read 30
  calls of 300 hours an asset, once.
- A move over 1 or 4 hours, 5 % or more, is told when it stands out by
  the gaps' measure in days rather than hours: the powers of ten of one
  in how many days of the year before a move as large came the same
  way, counting this one, so the first in a year stands 2.56, and the
  move adds itself. A move's own hours are none of its past. Rises and
  falls are counted apart. The bar is a price's, 2.5. Counted in hours,
  the bar would mean once in 13 days an asset, 2.7 stories a day.
- A fall or a rise is news once, at its largest: a move with a larger
  one of the same span and way within a day of it, or one as large
  before it, is part of that one. Without that, the 4 hours of one
  crash were told again at each Collect, one window after the other.
- The moves looked at end after Since's hour, or after the end of the
  hours kept when that is earlier, by a day at most. The hours grow only
  at a day's first Collect, so the hours after it are looked at by the
  next day's.
- An asset gives one finding a Collect, the day's or the hours',
  whichever stands out more, so one asset never takes two of the three
  a read may bring. Both are joined in one story by the asset's key
  anyway. An hour's finding keeps the asset's daily closes up to the
  day before, so research reads days as it does for every finding.
- Hours that cannot be read leave the day to its own call, and the
  hours read before the failure are kept, the next read going on from
  them. The kept hours end at the last hour Coinbase gave, so an hour
  it had not given yet is asked again rather than kept as the one
  before.
- What it tells is what a reader can check on Coinbase's page: both
  prices, the hours to their UTC end, and on how many days of the year
  before a move as large came.
- Dropped: a file of its own (2) while the map is a few MB, the day's
  low and high (3), which tell no hours, a tally (4), which no reader
  can check, and Kraken's hours (5), which cost 53 s a Collect.

### What follows

Measured from the cloud on 19 December 2026, Coinbase read alone as a
Collect reads it, a day after its last read, three runs each, and the
first read once each:

| Coinbase read | before (s) | after (s) | change |
| --- | ---: | ---: | --- |
| a day after the last read | 4.87 | 4.84 | 1 % faster, ± 1 % |
| the first read | 25.1 | 171.4 | 583 % slower, one run each |

The first read of a year of hours comes once, the first Collect after
the update, where the daily closes are kept already: about 146 s then,
Coinbase's eight calls a second over 1,170 calls. The map read and
written whole, Go's JSON on the cloud's 4 cores, five runs each:

| map of Coinbase | before (ms) | after (ms) | change |
| --- | ---: | ---: | --- |
| read and written once | 18.8 | 125.2 | 566 % slower, ± 11 % |

About a tenth of a second more each Collect. Sources shows only a
map's places, so it reads them alone, `store.MapPlaces`, skipping the
prices. Coinbase's map as Sources reads it, five runs each:

| Coinbase's map on Sources | before (ms) | after (ms) | change |
| --- | ---: | ---: | --- |
| read once | 9.2 | 24.2 | 164 % slower, ± 10 % |

Read whole, as before, it would have been 60 ms. A build without the
hours removes them from the map, so going to such a build on Updates
and back reads the year of hours again.

## Later: Kraken's hours

Asked for on 19 December 2026, after the hours of Coinbase: the user
asked why Kraken gives no hours, and pointed out that Collect runs
several times a day, every day, so Kraken's hours can be kept as they
come, a few a Collect, rather than all of them at one.

- Kraken gives only its newest 720 hours, 30 days, one call an asset
  at a second apart, 53 assets. Its ticker, one call for every pair,
  gives each pair's lowest and highest price of the last 24 hours,
  checked on 19 December 2026, `l` and `h`, the second of each.
- A move of an hour or 4 hours is no larger than the range of the 24
  hours it lies in, and as rare at most as a move as large was in the
  hours kept. Measured on 39 assets both exchanges list, every 6 hours
  over the 29 days to 19 December 2026, 117 times, with a year of
  Binance's hours, since Coinbase was down for maintenance that hour:

  | assets of 39 a Collect could ask | mean | most |
  | --- | ---: | ---: |
  | a range of 5 % or more | 24.7 | 37 |
  | a range that could hold a move standing 2.5 | 10.7 | 29 |

### Five simulations

1. **Fewest calls: one asset a Collect, the oldest.** The hours stay
   whole, about a call a Collect, but a move is read up to a month
   after it, long after the brief it was news for.
2. **Freshest: every asset every Collect.** Every move is read the
   Collect after it, at 53 s a Collect, what the user asked to avoid.
3. **The ticker's range: assets that moved 5 %.** One call more, the
   ticker, tells which assets could hold a move, but 25 of 39 do on a
   usual day, so it saves half the calls.
4. **The ticker's range against each asset's own year.** Only assets
   whose range could hold a move rare for them ask, about 11 of 39,
   each once a day, as Coinbase's hours come once a day. As many ask a
   Collect as fit in the time the slowest source on another host takes,
   less what the other sources on Kraken's host take, the room, and the
   rest at the next Collects.
5. **Shared with the gap between exchanges.** That site reads Kraken's
   newest 720 hours of the 6 assets traded enough each Collect already.
   Its hours would cost nothing more, but two sites would write one
   map, and only 6 of 53 assets have them.

### What converges

- (4), with the hours kept whole by (1). Each Collect reads Kraken's
  ticker for every asset, and keeps on the map each asset's lowest and
  highest price since its hours end, `store.Map.Ranges`, so a move is
  seen though it left the ticker's 24 hours before its hours are read.
  A range that does not reach back to the hours' end, after a day with
  no Collect, could hold anything. Reading the hours starts the range
  again.
- An asset's hours are asked, in this order: when they would lose an
  hour if not asked now, when its range with its last 4 closes could
  hold a move that stands out, the most first, when they would lose an
  hour within a week, when none are kept, and, only with room left,
  when they end before today, the oldest first. `hoursDue` in
  `hours.go`, `venue.recent` on Kraken.
- The room is the collection's to know, `sources.Request.Room`, from
  the times its health keeps, the median of each source's, so one
  first read does not widen it: the slowest source on another host,
  less the other sources on its own host, whose calls are paced
  together, less the time the round has run when the source starts.
  One call at least of the first four, so the hours fill when there is
  no room. Not a number of calls written in the code.
- Hours kept that end before Kraken's newest 720 are left, since the
  hour after the gap would read as a move. Kraken gives a candle for
  every hour, one with no trade too, checked on 19 December 2026.
- Kraken's hours tell nothing until 90 days are kept, as for every
  price, and count fully after a year. The first fill takes about 52
  Collects at one call each, fewer with room, well inside those 90 days.
- Dropped: (1) alone and (2), by their own measure, (3), which saves too
  little, and (5), which shares state between sites for 6 assets.

### What follows

Measured from the cloud on 19 December 2026, Kraken read as a Collect
reads it, one after another, the calls to Kraken counted, one run each:

| Kraken read, 52 assets | calls | time (s) |
| --- | ---: | ---: |
| first, the whole history | 56 | 56.4 |
| again, no room | 2 | 2.0 |
| again, 4 s of room | 4 | 4.0 |
| again, 16 s of room | 16 | 16.0 |

With nothing due it is the ticker alone, one call. Before, a Collect
the same day asked Kraken nothing, and a day after the last one call,
0.03 to 0.15 s, see Later: Kraken. A Collect waits no longer when
Kraken's host has room. With none, the one call of hours lands beside
the gap between exchanges on the same host, about 1 to 2 s more. In
the report of 18 December 2026 the slowest source read in a median of
16.3 s, Ethproofs, so there is room on the user's Mac.

Kraken's map read and written whole, Go's JSON on the cloud's 4 cores,
52 assets with made-up prices of full precision, so an upper end, five
runs each:

| Kraken's map | before (ms) | after (ms) | change |
| --- | ---: | ---: | --- |
| 30 days of hours, 1.3 MB | 13.2 | 24.5 | 85 % slower, ± 9 % |
| a year of hours, 8.7 MB | 13.2 | 166.4 | 1161 % slower, ± 9 % |

About a tenth of a second more each Collect after a year, inside
Kraken's own read.

## Later: the months and quarters

Built after Kraken's hours merged, on 19 December 2026, for the longest
spans the user asked for on 18 December 2026, "to a quarter". A move of
a day, a week and 30 days is told already, by the rolling spans. A
rolling span tells a slide on the day it first becomes rare, at that
day's size, and holds back while the slide goes on, so how far a slow
slide went over its month or quarter is told nowhere.

### Five simulations

1. **Fewest new rules: a rolling 90 days beside 1, 7 and 30.** One
   number in `prices.spans`. But a reader says "in the third quarter",
   not "in the 90 days to 17 September", and a rolling span is told
   once, the day it first becomes rare, at that day's size.
2. **The calendar against the calendar.** On the last day of a month
   or quarter, its move from the close of the last day of the one
   before, as rare as the share of the months, or quarters, of the 730
   days before that moved as much. A rarity of its own beside `times`,
   and a looser one: the largest of 24 months comes once in about 25 by
   chance, where a rolling move scored the same is the largest of every
   span of its days in 730.
3. **The calendar as the frame, the rolling count as its rarity.** As
   (2), but the move is held against every span of its days in the 730
   days before, by `times`, the way a rolling move is. One count of
   rarity for every move, and a month scores what a rolling move of the
   same size and rarity scores.
4. **A series of its own: monthly closes on the map.** The month's
   close kept by the key `months:`, as the hours are by `hours:`. The
   daily closes hold them already, so it is a copy that can drift.
5. **Context only: the month said in a day's text.** "ETH is down 28 %
   since October began" beside a day's move. Nothing new is told, so a
   slow slide still goes untold at its whole size.

### What converges

- (3). The rule lives where the rolling spans live, `moveOn` in
  `notable.go`, under `rules.calendar`, on prices only, and is scored
  by the same lines of `stands` as a rolling move. A dashboard keeps its
  rules.
- (2) was built first and measured, see below: it told six times as
  many as (3), up to 18 assets at one quarter's end, so it was dropped
  for (3) in review. (1) tells no calendar period, (4) is a copy of the
  daily closes and (5) tells nothing new.
- The title says the period as a reader says it, "ETH down 32 % in
  February 2025", and the text the day the period is measured from,
  "On 31 January 2025, the end of January 2025", and its close, so both
  closes are found on the exchange's chart.
- A month told as a rolling move inside it can be told again at its
  end. It came in 4 of the 38 calendar findings below, so no rule keeps
  them apart.

### What follows

Measured on Coinbase's daily closes of the 39 assets it lists, every
asset's whole history as read on 19 December 2026, each month's and
quarter's last day scored by the rules, one run. The closes were read
live and are not kept in the repository:

| calendar findings over the bar | (2) | (3) | change |
| --- | ---: | ---: | --- |
| whole history | 153 | 38 | 75 % fewer |
| the 24 months to November 2026 | 82 | 14 | 83 % fewer |
| the most in one month of those 24 | 18 | 4 | 78 % fewer |

ETH's rise of 71 % in the third quarter of 2026, the most of any of its
calendar quarters, is no longer told: ETH rose 137 % over the 92 days
to 22 July 2025. The findings left still come together when everything
fell or rose at once, 4 at the end of the first quarter of 2025, like a
market-wide day.

The rules on ETH's recorded days, the strongest of its last 30, five
runs each in one benchmark run on the cloud's 4 cores,
`BenchmarkPriceFindings`, without the calendar and with it:

| ETH's last 30 days | before (ms) | after (ms) | change |
| --- | ---: | ---: | --- |
| strongest finding | 4.05 | 4.21 | 4 % slower, ± 5 % |

Inside the noise. Only the last day of a month is weighed more.

## Later: history read a little at a time

Asked for on 19 December 2026, after the first read of Kraken's history
held a Collect on the user's Mac up for 79.5 s, and Coinbase's year of
hours was due to do the same the next day: "everything should fill
gradually, if possible and if it makes sense. It's just part of better
software design. Batching as a primitive."

### Five simulations

1. **One big first read, as before.** Simple, and the history tells
   from the first Collect. But every new venue, and every asset a venue
   lists anew, holds one Collect up for a minute or more, the very thing
   the user asked to stop.
2. **A fixed number of calls a Collect.** Say 10 calls a venue. Easy to
   reason about, but a number written in the code, too few on a Collect
   that waits for a slow source anyway, and too many on one that does
   not, against the rule that limits come from what the machine and the
   run offer.
3. **The room, planned by what is at stake.** Each venue gets as many
   calls as fit in its room, `sources.Request.Room`, beside what keeps
   every asset up to date. They go first to the hours at risk of being
   lost, then to the daily closes, an asset at a time, then to the
   hours. With no room, one call. A round of calls is planned again with
   what it left, since an asset's history may end before its calls do.
4. **A serial fill for a time.** Read history until a deadline, one
   call after another. As fast as (3) when there is room, but a deadline
   is a clock in the code and a test, and the reads of four assets at
   once, which the pacer allows, are lost.
5. **A filler of its own, outside the Collect.** A job that reads
   history between Collects. Nothing waits on it, but the app runs
   nothing the user did not start, as they asked on 11 December 2026,
   and it would be a second writer of the map.

### What converges

- (3), in `fill.go`: `venue.plan` and `venue.room`, one primitive for
  every exchange read, Coinbase, Kraken and those to come. The room is
  the collection's, the one primitive every reader already has.
- A series read back to its start says so, `store.Series.Whole`, and
  the next Collect goes on back from the first day of one that is not.
  Its days tell nothing until it is whole, since a record or a round
  number on part of a history would be false. Its hours tell from 90
  days, as before.
- The mark says whole, not in part, because a build from before it, the
  build of any other pull request too, drops a field it does not know
  when it writes the map back. A history it wrote is then read back
  once more, one call, and known whole again, where a mark of read in
  part would have been lost and the history taken as whole for good.
- An asset is read whole before the next one is begun, the most read
  first, so it tells as soon as it can. A call that fails, or reads
  nothing new, is not asked again at the same Collect, and an asset
  whose last read failed comes after the rest, so an asset the
  exchange has no candles of never takes the others' calls.
- The room comes from the lower median of at least three kept times of
  each source, so a first read, which can be long, widens no other
  source's room. Before, a source with one time kept gave that time.
- Dropped: (1), what the user asked to stop, (2), a number in the code,
  (4), which reads one asset at a time where the pacer allows four, and
  (5), a run the user did not start.

### What follows

Measured from the cloud on 19 December 2026, each venue read from
nothing kept, one Collect after another with the room given, its real
API, one run each:

| Coinbase, 39 assets, 16 s of room | before | after | change |
| --- | ---: | ---: | --- |
| first Collect (s) | 171.0 | 18.7 | 89 % faster |
| each Collect after, until whole (s) | 0.0 | 16.0 | 16 s more each |
| Collects until whole | 1 | 10 | 9 more |

| Kraken, 52 assets, first Collect | before | after | change |
| --- | ---: | ---: | --- |
| no room (s) | 56.4 | 2.7 | 95 % faster |
| 8 s of room (s) | 56.4 | 8.0 | 86 % faster |

With no room, one call a Collect, a year of Coinbase's hours takes
39 times 30 Collects, so the room is what makes it quick, and the room
comes from the user's own Collects. A call that fails costs one call,
as before.

A Collect with every asset up to date asks what it asked before.
`BenchmarkAnUpToDateRead`, a venue's read of an up-to-date map with no
room against the recorded APIs, on the cloud's 4 cores, main and this
change run in turn, twelve runs each:

| a read up to date | before (ms) | after (ms) | change |
| --- | ---: | ---: | --- |
| Coinbase | 39.6 | 40.2 | 2 % slower, ± 13 % |
| Kraken | 54.6 | 53.2 | 3 % faster, ± 16 % |

## Later: Binance

The third exchange the user asked for on 18 December 2026, beside
Coinbase and Kraken, and built on 20 December 2026 on the history read
a little at a time, as the user asked the day before.

- Binance's public market data is served from `data-api.binance.vision`,
  which needs no key. `api.binance.com` answers 451 from the cloud,
  checked on 18 December 2026, as it does in some countries, and the
  user allowed the market data host the same day.
- Binance trades no asset against the dollar. Of 3,776 products on 20
  December 2026, 542 against Tether's USDT traded that day, and 256
  against USDC. Its candles go back to each listing, 1000
  a call, ETH to 17 August 2017. `ticker/tradingDay` gives what up to
  100 products opened at today, midnight UTC, which is yesterday's
  close, checked against the daily candle the same hour. A call of
  candles weighs 2 of the 6000 a minute it allows one address.

### Five simulations

1. **`api.binance.com`, its main host.** The host its guide names
   first, but it turns the cloud away, so nothing could be checked or
   recorded from here, and a Mac in a country it turns away would read
   nothing either.
2. **Against USDC, a coin held at a dollar like USDT.** Fewer products
   and thinner books, so fewer of Ethereum's assets and noisier closes.
3. **Against USDT, each asset named as on the other exchanges,
   ETH-USD.** One subject on every exchange, so a move on three
   exchanges is one story. A move in percent holds Tether's peg only
   when the peg breaks, and then every asset moves at once.
4. **The day from the 24-hour ticker.** One call, but its 24 hours roll
   with the hour asked, so its open is no day's close, and the days
   would not line up with the other exchanges'.
5. **No call of opens, the hours give the day.** Binance keeps a year
   of an asset's hours, and the hours since the last kept end at
   midnight UTC, so they hold yesterday's close, the one its chart
   shows. One call of hours an asset a day, but no second call, and the
   day and its hours never disagree.

### What converges

- (3), in `binance.go`, its prices said in USDT, never with a dollar
  sign. Its history is read a little at each Collect, `venue.plan`.
- (5) once an asset's hours are kept: its new hours come with the day
  the daily closes lack, as Coinbase's do, and give that day's close.
  An asset with no hours kept yet takes it from `ticker/tradingDay`,
  one call for up to 100 assets, `venue.opened`, in place of the 24
  hours of (4), which roll with the hour asked. That call counts in the
  room once, and each asset whose hours it asks for once more.
- The link of a finding is Binance's chart of the product against
  USDT, `binance.com/en/trade/ETH_USDT`, where both closes a finding
  names can be read.
- With more than 100 assets the call of opens is refused, and each
  asset asks for its own candles that day. 40 of Ethereum's assets
  match on the recorded answers, 43 live.
- The fill ends once the room is over. An asset's calls are asked one
  after another, so with few assets left they take the time Binance
  takes to answer, about 0.17 s, not its pace of 0.05 s, and the first
  Collect ran 6 s past its room until it did.
- Dropped: (1), which turns the cloud away, (2), thinner, and (4),
  whose days would not line up. Binance in the gap between exchanges
  waits for a change of its own, since a gap there would hold Tether's
  own distance from the dollar beside the exchange's.

### What follows

Binance read live from the cloud on 20 December 2026, from nothing
kept, one Collect after another with the room given, one run each:

| Binance, 43 assets | first Collect (s) | second Collect (s) | whole after |
| --- | ---: | ---: | ---: |
| no room, first run | 3.6 | 0.5 | about 470 Collects |
| no room, second run | 0.9 | 0.2 | about 470 Collects |
| 16 s of room, first run | 16.2 | 11.8 | 2 Collects |
| 16 s of room, second run | 16.1 | 9.9 | 2 Collects |

The first Collect reads DefiLlama's assets and Binance's ticker too,
up to 3.5 s, and that counts in its room. Once whole, a later Collect
the same day asks Binance nothing, and the first of a day one call of
hours an asset, about 2 s at its pace, beside the slowest other
source. `BenchmarkAnUpToDateRead` times a read up to date against the
recorded answers on the cloud's 4 cores, between 38 and 54 ms over
runs, as for Coinbase.

## Later: Binance in the gap

Built on 20 December 2026, once Binance was read, as the user said to go
ahead with the next step.

- Binance prices every asset in Tether's USDT, which closed between
  0.9976 and 0.9998 dollars an hour on Coinbase in the month to 20
  December 2026. Coinbase gives USDT's hours against the dollar,
  `USDT-USD`, 300 a call, and Kraken its pair `USDTZUSD`, 720 a call.
- The gap read before only the assets both Coinbase and Kraken list,
  and asked Kraken's ticker for those pairs alone, which Kraken refuses
  whole for one pair it no longer knows.
- With three exchanges, one exchange apart from the other two stands
  apart from each of them for hours that need not be the same, so a gap
  read for each two would be told twice.

### Five simulations

1. **Each two exchanges, Binance in USDT as it is.** No call more, but
   a gap holds Tether's own distance from the dollar, and one event is
   a gap of two pairs, each with its first hour and its own rarity.
2. **Each two exchanges, Binance turned into dollars by Coinbase's
   USDT.** Three calls a Collect at Coinbase's eight a second, but one
   event is still two gaps, and a thin hour of USDT on Coinbase makes
   every asset on Binance stand apart at once.
3. **One exchange against the middle of the others.** Each exchange's
   distance from the median of the rest, an event per exchange apart.
   With two exchanges the median is the other one, so each stands apart
   from the other, and the same hours are told twice.
4. **Binance's dollar from Binance's own markets.** Each hour the
   middle, over the assets, of their dollar close elsewhere against
   their close in USDT. No call, and a move of USDT never reads as a
   gap, but an asset compared alone on Binance and one other exchange
   is its own rate, so its gap cancels itself.
5. **The cheapest and the dearest close of each hour, in dollars.**
   One spread an asset an hour, over every exchange that closed, with
   Binance turned by Coinbase's USDT. One event is one run of hours,
   named by its first, its rarity counted over all of them, and told
   with the two exchanges that stood furthest apart at its widest hour.

### What converges

- (5), in the one gap site, now named Coinbase, Kraken and Binance
  compared, with the check of (4): an hour in which Binance's own
  markets, over three assets or more, put USDT 1 % or more from
  Coinbase's close of it leaves Binance's closes out of that hour. Such
  an hour is news of Tether or of Binance, not of every asset at once.
- Its places are the assets two or more of the exchanges took in by
  their own rules, each with the exchanges that did, `store.Place`'s
  `Sites`, read again once, as the version of its map is raised. An
  asset is compared on an exchange only when that exchange took it in,
  so a token that shares a symbol with another is never compared.
- Each asset is compared on every exchange it trades $1M or more a day
  on, from each exchange's ticker of every product. Kraken's needs its
  list of pairs beside it, kept about once a day, so a pair Kraken no
  longer knows no longer refuses the ticker.
- A finding with Binance says its price in dollars, in USDT, and the
  rate, and links Binance's chart and Coinbase's page of USDT.
- An exchange that cannot be read, at the remap, at its ticker, or for
  one asset's hours, is left out and the others are still compared. The
  asset's row on Sources says which and why.
- Dropped: (1) and (2), one event told twice, (3), wrong for two
  exchanges, and (4) alone, which hides an asset on two exchanges.

### What follows

The rule over the 30 days to 20 December 2026, live, on the 7 assets
traded $1M a day on two or more: one gap, STRK, two hours from midnight
on 6 December, Kraken 1.08 % under Coinbase while Binance stood
between. Read without Binance, none. Not one hour of USDT was left out.

The gap read live from the cloud, main against this change, one after
the other, four reads each, the first with the map read again:

| gap read, cloud | before (s) | after (s) | change |
| --- | ---: | ---: | ---: |
| first read, map read again | 6.91 | 10.23 | 48 % slower, one run |
| later reads, mean of 3 | 6.00 | 6.98 | 16 % slower, ± 0 % |

The later reads were 5.99, 6.01 and 5.99 s before, 6.97, 6.96 and 7.01
s after. It compares 7 assets where it compared 5, on 44 places where
there were 37. Kraken's pace of a second a call sets its time,
reasoned from the code, not timed. On a day every asset trades $1M on
Kraken, it asks Kraken for 44 assets where it asked for 37, about 45 s
where it was about 38 s, reasoned the same way. It runs beside the
other sources, as before.

## Later: ETH against bitcoin

Built on 20 December 2026, as the user asked on 18 December, "The ETH
BTC pair is also super interesting".

- Each exchange trades the pair: Coinbase `ETH-BTC`, back to 2016,
  Kraken `ETH/BTC`, which it takes for its own `ETH/XBT` and answers
  under the name asked, and Binance `ETHBTC`, checked from the cloud on
  20 December 2026. Kraken refuses `ETH/XBT` by that name.
- ETH closed at 0.0421 bitcoin at most in the two years to 17 December
  2026 on Coinbase, on 24 August 2025, and rose 10 % on 19 August 2026,
  from 0.02963 to 0.03250, a rise in a day seen about once a year.

### Five simulations

1. **A kind of its own, cross, read by the same code, its unit from
   the kind.** The read, the hours, the fill and the rules stay one, as
   for the coins off their peg below, and a build that knows no kind
   cross drops the place from its map. A copy of `readPrices` for it
   would drift from the first.
2. **A place of the kind price on every exchange, its unit by its
   product.** One kind fewer, but the unit is parsed from the name of
   the product, and a build without that parsing, moving between
   builds on Updates, reads ETH/BTC as an asset in dollars: it asks
   Kraken for `ETH-BTC/USD` and Binance for `ETH-BTCUSDT`, which fail
   their whole tickers, and tells ETH's moves against bitcoin in
   dollars.
3. **Worked out from ETH's and BTC's dollar closes.** No new product,
   but BTC is no asset of Ethereum's, so its history would be kept for
   this alone, and the ratio of two closes differs from the traded pair
   in a thin hour.
4. **From DefiLlama's daily prices.** One source and one call, but no
   hours and none of the exchanges the user asked for.
5. **Coinbase alone.** The longest history and the fewest calls, but a
   move the three exchanges show is one story anyway, and one exchange
   down would hide it.

### What converges

- (1): `crosses` in `prices.go` lists the products against bitcoin,
  `ETH-BTC` named ETH/BTC, places of the kind cross added to every
  exchange's map after its assets. `exchangeKinds` gives each exchange
  its kinds, the cross the exchange's own with the unit `PriceBTC`,
  said "0.03250 BTC". `krakenPair`, `binanceSymbol` and each exchange's page
  name a pair by both its sides, and the tickers of Kraken and Binance
  give a cross its open like any asset's.
- The same product on every exchange is one story, `price:eth-btc`,
  apart from ETH's in dollars, `price:eth-usd`.
- A gap between exchanges is in dollars, so a cross is no gap's asset.
- Dropped: (2), which an older build reads in dollars, (3), a ratio
  no exchange traded, (4), no hours, and (5), one exchange.

## Later: a coin off its peg

Built on 20 December 2026, as the user asked on 18 December, "let's
also get an issue for stablecoin DPEGs".

- A coin held at a dollar hardly moves, so no move of it clears the
  5 % a move needs, and a break from its peg was never told. What is
  news is its distance from the dollar, rare by its own history.
- Coinbase trades USDT, USDS and USD1 against the dollar, Kraken those,
  USDC, DAI, PYUSD, RLUSD and USDe, checked on 20 December 2026.
  Binance trades every coin against USDT, itself held at a dollar.
- USDT closed at $1.0078 on Coinbase on 12 March 2023, as dollars ran
  from USDC, which had lost its peg, farther over its dollar than on any
  day of the year before. In the year to 19 December 2026 no hour of it
  closed 0.4 % off.
- No exchange of the three trades stETH against ETH: Coinbase's cbETH
  against ETH grows by design. So staked ETH is left for later, see
  Later: staked ETH off its peg.

### Five simulations

1. **The rules of prices, a move of the coin.** Nothing new, but a coin
   that drifts 1 % off over a week and stays there is told once, on the
   day of its move, and never as off.
2. **DefiLlama's price of each stablecoin.** One call for all of them,
   but one price an hour at most, from its own sources, and none of the
   exchanges the user asked for.
3. **A place of its own kind, peg, read as an asset is, told by its
   distance from the dollar.** The days, the hours and the fill stay
   one, and the rule is a few lines beside the moves'.
4. **Distance against a fixed bar, 1 % off.** Plain, but a coin that
   often trades 1 % off, as a young one does, is told every day, and
   one that never leaves a tenth of a cent is told only once it is far
   gone.
5. **Binance too, each coin against USDT.** More venues, but a close
   there is two pegs at once, and when USDT is the one off, every coin
   seems off with it.

### What converges

- (3), in `pegs.go`: the coins DefiLlama counts as held at the dollar
  with $500 million or more on Ethereum, `pegSupply`, each a place of
  the kind peg on Coinbase and Kraken where the exchange trades it
  against the dollar within 20 % of a dollar, `pegPlaces`, named as its
  issuer writes it, USDe. A coin already on the map stays however far
  off it trades, since that is the news. Without DefiLlama's list the
  exchange still maps its assets and keeps the coins it had. Its days
  and hours are kept and read as an asset's.
- A close 0.5 % or more from the dollar, `pegLeast`, the farthest of
  its day, stands by how rare it is in the year before, as an hour's
  move does: the powers of ten of one in how many days a close came as
  far off the same way, so the first in a year stands 2.56 and clears
  the bar of prices. An hour is counted against the closes of the days
  while they cover more of the year than the hours, since Kraken gives
  a month of hours and keeps a year of them only after a year. With
  fewer than 90 days of either, its distance alone counts and nothing
  is told. One day off is one item, by its days or its hours, until it
  is twice as far off, when it is told again. It is said to the
  hundredth of a cent, $1.0078, in what research reads of it too.
- A coin is one story on every exchange, `price:usdt-usd`, and no gap.
- Dropped: (1), which never says off, (2), no exchange, (4), a bar
  that fits no coin, and (5), two pegs at once.

## Later: the gaps keep their hours

Built on 21 December 2026, after the batching rule of the maintenance
skill.

- Each Collect asked every exchange for all 720 hours of each asset
  again, three calls to Coinbase an asset and one each to Kraken and
  Binance, and USDT's three. Now the gaps' map keeps each exchange's
  hours of each asset it compared, `store.Map.Series` under
  `hours:<product> <exchange>`, `keptCloses` in `venues.go`, and asks
  only those after the last kept: one call to Coinbase, Kraken by
  `since`, Binance from its start. A Collect in the same hour asks
  none.
- The hours are its own, not the exchanges' sites': those fill an
  hour with no trade with the close before, which a gap must not
  compare, and no reader reads another's map. An hour with no trade is
  kept as 0. The window stays the 720 hours before the open one, so a
  gap's rarity still counts 30 days.
- What is kept is the hours of the exchanges asked this time. One
  whose call for an asset's hours failed keeps those it had for the
  next. One not asked, since it no longer lists the asset or trades too
  little of it, or an asset no longer traded enough on two, is dropped,
  and read whole if it comes back.
- The last hour kept is not asked again. Only closed hours are kept,
  those before the open one, and asking it again would make every
  Collect in the same hour ask all the calls it saves.
- Kraken's second between calls still sets the read, one call an
  asset, so the gaps take as long alone. The calls to Coinbase, a
  third, leave its pace to Coinbase's own site read beside them.

## Later: the market's fall is one story

Built on 22 December 2026, as the user asked: on a day the whole market
falls, every token's fall was a story of its own.

Measured from the cloud on Coinbase's own candles, 38 assets, each day
of the 90 to 21 December 2026 read once by the rules as they were: 112
findings, 26 of them on 4 December and 15 on 5 December. Four ways to
take the market out, over the same days:

| Way | 90 days | 4 December | 5 December |
| --- | ---: | ---: | ---: |
| as it was | 112 | 26 | 15 |
| the price in ETH must stand out too | 42 | 4 | 3 |
| the price in the median asset must stand out too | 38 | 2 | 2 |
| what is left of a move must stand out in the token's dollar past | 26 | 1 | 3 |
| most of the move is the token's own, built | 46 | 1 | 3 |

- Built, in `market.go`: a token's finding is told only when the market
  moved less than half as much over the same time, as growth, or the
  other way. The market is the median of the exchange's assets, ten at
  least, over the days or hours of the move, and over 30 days for a
  record, a year's high or low or a round number, which name no span,
  or over the last day when the token moved 5 % or more in it: a crash
  alone to a record low is its own news after a month the market fell.
  It keeps no series of its own and asks nothing more.
- On 4 December that leaves ETH. On 5 December, ETH, COMP, which fell
  47 % in 4 hours, and STRK, up 110 % in a week. The first two ways let
  through falls that were mostly the market's, APE's and ZK's. The
  fourth lost a token's own news, SYRUP down 56 % in a month in which
  the market fell 30 %.
- ETH is told by its own price, whatever the market did, and every price
  finding says how the median moved over the same time, so a draft of
  ETH's fall can say it was the whole market's.
- Titles keep dollars, which the linked page shows.
- On a day the market explains away the findings of three tokens or
  more, ETH's own is told though it is less rare than a price's story
  must be: on 20 November 2026 seven tokens fell to a record low, and
  ETH, down 7 % in 4 hours, tells it. It happened once in the 90 days. No
  page shows a median, so a finding of its own would have nothing to
  check it on. On 8 October five tokens fell with the market and ETH did
  not fall by 5 %, so nothing is told of it but CVX's own fall.
- Kraken's hours are read for a few assets at a Collect. With fewer than
  ten the move of hours is held against the days it was in, today's by
  the exchange's last prices.

## Later: staked ETH off its peg

Built on 23 December 2026, for the half of the issue about pegs that the
stablecoins left open: a staked ETH token like stETH that trades away
from its peg beyond what its own history makes usual.

- No exchange the app reads trades a staked ETH token against ETH.
- One stETH is one ETH. One weETH or rETH stands for more ETH each day,
  as the staking rewards come in, so its price in ETH alone says nothing
  about its peg.
- Three tokens have $500 million or more behind them and a price of
  their own in ETH on Chainlink: stETH with $14.6 billion, weETH with
  $3.0 billion and rETH with $0.7 billion. Binance's WBETH, with $5.6
  billion, has no such price.

### Five simulations

1. **DefiLlama's price of the token over its price of ETH.** One call and
   nothing new to read, but the two prices are given minutes apart, so
   the ratio swings by up to 0.6 % on quiet days, more than `pegLeast`.
2. **A pool the token trades in, asked on Ethereum.** The price itself,
   but each pool has its own way to be asked, the largest pool moves from
   one exchange to the next over the years, and its past is only had by
   asking the node for the state of every day.
3. **Its own usual price as the peg.** The median of its last months
   needs no contract, but weETH and rETH grow, so a token at rest is
   always a little over its median, and one that stays off becomes its
   own peg.
4. **An exchange's staked token in dollars over ETH in dollars.** Coinbase
   trades cbETH in dollars, but none of the three, and the two closes of
   an hour are not of the same second.
5. **Chainlink's prices, read from Ethereum, over what the token's own
   contract says is behind it.** Each price is kept on Ethereum with its
   time, one a day at least and one for every move of 0.5 % at stETH and
   weETH. The contract is the peg itself, now and on any day before. What is
   new is reading contracts, which the trace of a gas spike already asks
   the same two nodes about.

### What converges

- (5), as a site of its own, Chainlink, whose three places are fixed,
  `staked.go`, and what a contract is asked and answers in `node.go`.
  It asks the two public nodes of `trace.go`, the second when the first
  fails, with no key.
- A collection makes two asks: one for the ETH behind each token now,
  190 days and 380 days ago and the newest price of each, one for the
  last 64 prices of each. The first collection, and one after a gap,
  reads the last 500, more than 380 days. Checked against the nodes from
  the cloud on 23 December 2026, one read each: the first in 0.7 s, the
  next in 0.2 s.
- What stood behind a token on a day between is taken from the line
  between the three. Against the contracts' own answers over the year it
  was within 0.05 %, a tenth of `pegLeast`. So a finding is said to a
  tenth of a percent.
- The day's price farthest from the ETH behind the token stands by the
  rule of the coins, `strongestOff` in `pegs.go`, `pegLeast` and rarity
  over the year before. Run over the year to 23 December 2026 it tells
  three things, one a token: on 4 December stETH 1.4 % and weETH 1.7 %
  under, and on 5 December rETH 6.6 % under, the two days the market
  fell.
- The three are one story, `price:staked-eth`, since they leave their
  pegs together, and apart from ETH's own fall.
- The map keeps what one ETH staked traded at on each of 380 days, as an
  exchange's site keeps its closes.
- Dropped: (1), too noisy, (2), a reader for every pool, (3), a peg that
  follows the price, and (4), not the tokens.
- What is left open: an answer of a node is believed as it is, as the
  trace believes it. A price that is not a number above zero, or one
  dated after today, fails that token alone, and a block dated after
  today fails the reading.

## Later: each asset's page on CoinGecko

The user found on 22 December 2026 that neither page of a story on RARI
opened. Kraken's answered 410, gone, and an exchange's page is an odd
source for a reader: "I'm not sure why we would link some weird exchange
page in a news article if somewhat more neutral price feeds are
available". They named CoinGecko.

- A finding of a price, a cross, a peg and a gap links CoinGecko's page
  of its asset, `geckoPage`. The map keeps it on the place,
  `store.Place.Page`, from the CoinGecko ID DefiLlama gives with each
  asset and stablecoin.
- The finding's text still names the exchange its closes are from, and
  its ID is still made from the exchange's page, so nothing told before
  is told again.
- A gap links one page rather than two, since CoinGecko's lists the
  price on every exchange. A map from before has no pages and is read
  again at the next Collect, `pagesLost`. When that fails, a price and a
  gap link the exchange as they did.
- The brief credits such a link to coingecko.com, not to the exchange,
  `credit` in `internal/brief/`. So is a finding on Derive, which links
  DefiLlama, credited to defillama.com.
- CoinGecko's pages have a word of their own, `web_slug`, which can
  differ from the ID: USDC's page is `usdc` and its ID `usd-coin`,
  COMP's `compound` and `compound-governance-token`. The user opened the
  address with the ID on 24 December 2026, saw it lead to the other and
  asked for the one CoinGecko prefers. DefiLlama gives no such word, so
  CoinGecko's API is asked for it, `ownPages` in `gecko.go`, with no key.
- It lets one address ask about 5 times a minute, so an asset is asked
  for only when a finding about it is kept, once while the app runs and
  for every exchange together. When it does not answer, the link keeps
  the ID's address, which leads to the same page, the log says why as
  `unnamed`, and nothing is asked for a minute.
- CoinGecko stands behind Cloudflare, which may ask whoever comes to
  prove they are a person. It says so in the header `Cf-Mitigated`, and
  the check of a brief's links takes that as no verdict on the link.

## Later: a second price, and layer 2s that are ones

26 December 2026. Two of the data stories on Today were not true. "USDS
at $1.0290, 2.90 % over its dollar peg", of which the user said: "There
are stories about stablecoin depegs … That's not true." And "MOVE up 42 %
in 4 hours" of a chain that is no part of Ethereum: "Nothing should be
ranked high or even collected in the first place that is not about
Ethereum".

- No decimal was lost. Kraken closed USDS at $1.0290 in one hour, on a
  market few trade on. All markets together had it at $1.0000 then.
- So what an exchange's closes say is told only when the price of all
  markets says it too: at least three quarters of the move, the same way,
  or a price within 2 % where only the price is told, `prove` in
  `proof.go`. A coin is 3 % off its dollar over all markets as well.
  DefiLlama keeps that price for every hour and gives any number of coins
  and moments in one call, so an exchange with findings asks once more,
  and one without asks nothing. The text says that price.
- When it cannot be read, or knows no price then, the finding is not told
  and the log says why, `unproved`. The next Collect asks again.
- A coin held at a dollar is news from 3 % off, `pegLeast`, and no longer
  from 0.5 %. DAI on 11 March 2023 is still told, 3.2 % under. ETH staked
  as a token stays at 0.5 % of the ETH behind it, `stakedLeast`.
- A chain's token is read only when ETHBEAT lists the chain as a layer 2
  or 3 that still runs, and the token as its own, `layerTokens`.
  DefiLlama still has Movement as a layer 2. Coinbase's list goes from 39
  assets to 37 and Binance's from 41 to 38, in the recorded answers.
- `sources.ParseChains` leaves Movement out too, `notOnEthereum`, so no
  hack, options venue or share counts it. Of the 17 chains DefiLlama had
  on Ethereum and ETHBEAT did not list, the others were layer 2s too small
  for it, and the two spell Arbitrum, Base and Optimism apart, so the names
  are not held against each other there.
- A token's price is told to stand out by 0.85 less, `tokenOver`: its
  rarity is counted in days and a dashboard's in weeks. The bar a price
  must pass is the same. See the queue's record of 16 December.
- Dropped: comparing two exchanges, since most of these coins trade on
  one of ours alone, and a floor on the trades of an hour, which each
  exchange counts in its own way.
- Wrong if real news of a price goes missing: the log says each one left
  out, and why.

## Later: a third node for what stands now

On 27 December 2026 every price of staked ETH was lost: eth.drpc.org had its
limit spent and rpc.mevblocker.io did not answer, one ask after both had. What
stands at the newest block is now asked of PublicNode too, between the two,
`newestNodes` in `staked.go`. It keeps no old blocks for a caller with no
token, so asks about earlier days go to the two alone.
