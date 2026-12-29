# Stories told by numbers

12 December 2026, after the spec's batch 4.

## The problem

The user, 12 December 2026, naming app.rwa.xyz, ethbeat.org,
growthepie.com and defillama.com: "those types of dashboards and data
analytics websites" should be sources, with "readers and interpreters
or scrapers for the data in there", so the brief can tell "data-backed
stories" when it has room to fill. They are "not necessarily day
specific, so we can even keep a little backlog of interesting
data-driven stories for the week and mix it in with the other news", to
get "more verifiable news into the briefs". The data is judged by
whether "we even have a story here that needs to be told right now in
the context of Ethereum as a decentralized network and its own
historical context". Later that evening: "we don't have to
differentiate the types of stories because all we do is just news ...
underneath the plumbing might be a little different because data has to
be extracted and then maybe judged differently. But as far as the front
end is concerned, nothing changes."

The spec names DefiLlama as the seventh source, "an optional numbers
line", and `store.KindData` has stood unused since the first batch.

Read from the code on main at 56a1fb9, and from the APIs, called from a
cloud session on 12 December 2026:

- A reader gives `store.Item`s through `sources.Reader`, and the
  collection, `internal/collect`, is their one writer. An item has a
  URL, a title, a text and links. Nothing on it holds numbers.
- `collect.Collect` asks every due source from the start of the brief's
  window and drops every item whose ID it saw in the last 60 days,
  `collect.Kept`. An item never comes back into a later brief.
- `stories.group` joins items that point to the same page into one
  story, and a story's ID is a hash of its first item's page, so a story
  keeps its ID across briefs.
- The judge scores each story from 1 to 5 and reads what the last 7
  briefs that went out ran, `stories.Recent` and `stories.RanIn`, so a
  story a recent brief ran is not suggested again.
- The fill, `stories.fill`, takes open stories by votes until the brief
  holds as many as Settings asks for.
- `sources.Fetch` reads at most 4 MiB an answer, https only.
- DefiLlama, `api.llama.fi` and `stablecoins.llama.fi`, answers with no
  key: Ethereum's TVL daily since 2017 in 124 KB, stablecoins on
  Ethereum in 1.8 MB, DEX volume and fees.
- growthepie, `api.growthepie.com`, answers with no key and asks for
  fewer than 10 calls a minute. One metric of one chain, all of its days,
  is `/v1/metrics/chains/{chain}/{metric}.json`, about 180 KB, with
  `all_l2s` among the chains. The export of one metric for every chain
  is 8 MB, over what a source may answer.
- ETHBEAT, `api.ethbeat.org`, answers with no key since 27 November
  2026: `/v1/tvs` and `/v1/activity`, a year in 127 KB and 24 KB, and
  all of `/v1/tvs` since it began, `range=max`, in about 840 KB.
- rwa.xyz gives API keys only by hand, from its team. Its pages are
  drawn by JavaScript.

## Five simulations

### 1. Who may know about whom: a kind like any other

A data source is a source of `store.KindData`, one series each, read by
one package, `internal/sources/data`, through `sources.Fetch`. The
reader reads the whole series, finds what stands out in it by rules of
its own, and gives each finding as an item, with the series it was
found in on the item, `store.Item.Series`. The collection writes them
like every item. What a recent brief offered and nobody took is offered
again by the collection, which writes items.

- Layers: unchanged. A package under `internal/sources/`, a field on
  `store.Item`, a line in the table of kinds.
- Names that cross: `data.Reader`, `store.Series`, `Item.Series`, and
  the carry, a function of the collection. Which items of a brief that
  went out were used is the brief's to say, `store.Brief.Used`, so the
  collection reads no rule of the stories above it.
- Next changes: a new series is a line in the data package. A new rule
  is a function there, tested on a series made in the test.
- Cost: one package, a field, a step of the collection.

### 2. What changes together: the numbers judged where stories are judged

What stands out is judgement, so it lives with the judge. The reader
gives one item a day for each series, the day's value, and
`internal/stories` finds the records and the rare moves before it
judges.

- Layers: unchanged.
- Names that cross: `Item.Series`, a step of `stories`.
- Next changes: every grouping and every judging knows that some items
  are numbers and not news.
- Cost: an item a day for every series whatever it says, 20 series make
  20 items a brief that nobody would read, grouped and judged for
  nothing. The rules need the whole history, so each item would carry a
  year to say one number. And the rules are not the model's: they are
  plain arithmetic, which `stories`, the one writer of what the model
  said, should not own.

### 3. Where state lives: the app keeps the history

The app keeps each series in a file of its own in its folder,
`series/<source>.json`, and adds the new days at every collection. The
rules read the file.

- Layers: a new home for state, with its writer.
- Names that cross: a type for the file and its writer.
- Next changes: a series the user removes leaves a file behind. A day a
  site revises is wrong in the file for good.
- Cost: a copy of what every one of these APIs already gives whole in
  one call. The history would start the day the user added the source.
  Dropped.

### 4. What runs together: a run of its own for the numbers

A button of its own, Find data stories, reads the series and writes
what it finds to a backlog, `backlog.json`, which Today shows.

- Layers: a second run in the app, a new home for state.
- Names that cross: a run, its bindings, a file and its writer.
- Next changes: the backlog and the briefs hold stories in two places,
  and every act on Today asks which.
- Cost: a second button for something Collect already reads. The user
  asked that Collect start the chain, and that nothing run he did not
  press, which Collect holds. A data story would be judged apart from
  the day's news, and so never joined to the news it explains.

### 5. Who decides: the model reads every series and says what is news

No rules in Go. The reader gives one item a collection for each series,
a short summary of its year, a value a week, and the judge, which
already decides what is news, says whether a story stands in it.

- Layers: as 1, with no rules package.
- Names that cross: `Item.Series`, a summary per series.
- Next changes: a new series is a line, a new kind of story needs no
  code, only a better question to the model.
- Cost: every series judged every collection, 8 asks of about 400
  tokens each a run for nothing most days. A small local model is weak
  at arithmetic over 53 numbers, so it would see records that are not
  there, and the brief could say a number nobody can check against the
  page. The rules would still be needed to tell it what to look at.
  Dropped, but its point stays: the judge, not Go, decides what is a
  story, and Go only says what stands out.

## What converges

1, 2 and 5 keep the history the API's, read whole each time, and 3 alone
copies it. 1 and 3 keep the rules out of the model's package, and 5
has none. 1, 2, 3 and 5 read the numbers in Collect, with the news,
which 4 alone moves out, against the user's rule of one chain he
starts. From 2: the series travels with the item, since the judge
needs the history the finding is about. From 4: unused data stories
are offered again, but in the briefs, where every story is, not in a
file of their own. From 5: the judge decides what is a story, so Go's
rules only say what stands out, as a pure function apart from the
fetching, which a table test feeds made-up series.

Dropped: 2's item a day, 3's file of history, 4's run and backlog file,
5's series judged every collection with no rules.

## The decision

This was the first decision, of eight series chosen by hand. The user
found it too static the same evening, and the dashboards are now walked,
see [Later: the dashboards walked](#later-the-dashboards-walked). What
that changed is said there. What it did not change, the rules, the
judge's question, the carry and the quiet kind, holds as written here.
Since 16 December 2026 a story of findings alone is scored by their
history, not by the judge, see
[Numbers scored by their history](2026-12-16-numbers-scored-by-their-history.md).

```
internal/stories               judges a data story like any story, reading its series
        |
internal/collect               writes the findings as items, and offers again, in the
        |                      new brief, the data items of the last 7 briefs nobody took
internal/sources/data          Reader: each series read whole through Fetch, three APIs
        |                      Notable: the rules, a pure function over a series
internal/store                 KindData, Item.Series
```

- A series is a source, `store.KindData`, its address the API's own
  address of the series, which the reader knows by its host and path and
  refuses otherwise. Sources lists it by a name the data package gives,
  and its name opens the dashboard's page of the chart.
- The reader reads the whole series in one call, never by a cursor,
  since every one of these APIs gives the whole series or a year of it.
- A number counted anew each day, a volume, fees, transactions, is read
  by the week, its sum or its average a day over the last seven days,
  since a single day of it jumps by half from one day to the next.
- Four rules find what stands out. The newest day is never read, since
  a dashboard still revises it, and nothing is said of a series younger
  than a year:
  - Milestone: the first time over a round number, 1, 2 or 5 times a
    power of ten, or back under one it was over for 30 days, held for a
    second day.
  - Record: the highest or lowest value ever, the first in 30 days.
  - Rare move: a 7-day or 30-day change larger than 95 % of the
    series' own changes of that length in two years, and than 5 %, the
    first in a week.
  - Record of a year: the highest or lowest in a year, the first in 30
    days.
  A fifth, one name passing another in a ranking, needs a ranking, not
  a series, and waits for a later change.
- A finding is an item, of kind finding: its title says it in a line,
  its text says the numbers and what the history says of them, its URL
  is the dashboard's page, and its series is a year of the days, one
  value a day. Its ID is the series, the rule and the day, so the same finding is
  one item, and one series is one story, since its items share a page.
- The model never writes a number. It judges and words what Go found.
- The judge, and only the judge, reads the newest finding of a story
  with its series, one value a week up to the finding's day, and is
  asked, in the user's turn of a story with a
  finding only, whether it is a turn in Ethereum's own history, a first,
  a record that ends a long trend or a change the day's news explains,
  or the usual drift, which is a 1. A story without one reads as it did,
  so `judgeVersion` stays and no story is judged again for this.
- A finding no brief ran, that the user did not reject and that covers
  no story that ran, is offered again by the collection in the next
  brief, in at most 7 briefs, `collect.Carried`, as many as
  `stories.Recent`, the first one counted.
  It is grouped and judged again with that day's news. It leaves when a
  brief runs it, when it is rejected, or after the seventh. The log's
  line of a collection says how many came back, `carried`.
- Today, the pane and the email show a data story as any story, with no
  mark, tab or chart of its own, as the user asked.
- A series finds nothing most days and is well all the same. Its kind
  is quiet, `collect.Kind.Quiet`, so a read that worked counts as found
  for its health and Sources never lists it as Empty. It does not age
  by its yield either: its rules are made to say something about once
  a month, so a series in no brief for 40 briefs is well, and stays
  active until the user pauses or removes it.
- The starting sources of the data kind are added once, like the
  spec's free sources, so the first Collect after this change reads
  them. A source the user removed does not come back.
- A value dated after the day it is read fails the source, since one
  would stretch the series to its day and silence it.
- A finding offered in several briefs is one item on Sources.
- An older build of the app reads a brief with findings and drops
  their series when it writes the brief again. A finding without its
  series is no longer offered again, and the judge reads it without
  its year. Nothing breaks, and the next finding has its series.
- rwa.xyz waits for a key. Its site is not scraped.

## What follows

- It costs one package, a field on the item, a step of the collection
  and a few calls a Collect, at most about 20, all free.
- It buys stories nobody else's news has, each with a number that can
  be checked on the page its headline links to.
- It would be wrong if the rules found something every day: the judge
  would see a dozen data stories a brief and the user would reject them
  by hand. The decision log shows it, as the share of data stories
  rejected.

## Later: the dashboards walked

12 December 2026, the same evening, before the first decision was
merged.

### The problem

The user, on the eight series: "they have a lot of different stories to
tell. But now the pull request just selected 8 specific queries in a
way, and that is actually just one story each. And all it changes is
maybe the number associated to it ... Why is it so static and limited
now?" Then: "let's make it so that every day another aspect of the
network can be discovered. And we are not limited to just like a
specific API endpoint ... we want to build something that kind of grows
and learns." And on a draft that read the top lists of each site every
day: "there are potentially dozens or hundreds of shards on a website
... If it were a forest, then we would just go into some parts of the
forest today, and then the next day we would go into a different part of
the forest ... if the readers and scrapers can't see that or find them,
then I need that feedback too ... if we are just focusing on some top
list and we go for the, in quotes, like strongest contenders, then we
are probably just focusing on the same thing every day ... we don't,
again, have to do everything at once ... And it can be randomized." He
chose "Build it as the doc says" on the design doc's card.

Read from the APIs, from a cloud session on 12 December 2026:

- Each site has an index of its own parts. DefiLlama's fees and volume
  overviews of Ethereum, 1.6 MB and 0.4 MB, list every protocol with its
  slug, its category and its totals over 7 and 30 days and the spans
  before them. One protocol's history is `/summary/fees/{slug}`, about
  50 KB. Its list of every protocol, 9.9 MB, is over what a source may
  answer.
- growthepie's `master.json`, 156 KB, names every chain it follows, each
  fundamental with the chains that show it and its page, and its metrics
  of data availability and of apps.
- ETHBEAT's `/v1/projects`, 376 KB, lists every layer 2 and 3 with what
  it secures now and its change in 7 days. One project's history is
  `/v1/tvs/{id}` and `/v1/activity/{id}`. Its `/openapi` lists every
  part of its API with a summary.
- ethbeat.org and www.growthepie.com cannot be reached from a cloud
  session, so no page of ETHBEAT's could be checked.

### Five simulations

#### 1. A map and a walk

A source is a site. The reader keeps a map of the site's places, one
chart or one list each, read from the site's own index, and each
collection visits a few of them, one by pure chance and the rest drawn
from those not visited lately. What it cannot read, it says on the map.

- Layers: unchanged. A new home for state, the map, with the
  collection as its one writer. The collection names no kind: the
  table of kinds gives a kind's starting sources and which addresses
  its reader knows, `Kind.Starting` and `Kind.Knows`.
- Names that cross: `store.Map`, `sources.Request.Map` and `Result.Map`,
  `Item.Place`, and `store.PlaceCount`, which the store counts from its
  index of the briefs, where it already counts what ran per source.
- Next changes: a new kind of place is a line in the data package, a
  new site a table of kinds and an index parser.
- Cost: a file per site, and a remap every 20 briefs.

#### 1b. A walk with no map

Draw the places by chance from the index read at every Collect, and say
a place that failed in the source's health, with no file of its own.

- Layers: unchanged, no new state.
- Names that cross: none new.
- Next changes: none.
- Cost: the index read every Collect, about 2.0 MB for DefiLlama, 0.4 MB
  for ETHBEAT and 0.16 MB for growthepie, and no memory of what was
  visited, so chance alone decides and a place is seen again before the
  whole site was. What failed is one line of health, not a list. Dropped
  for the map, whose file is a small price for covering the site.

#### 2. Every place a source

Every chart becomes a source of its own, added by the index, and the
collection's own due rule spreads them over the days.

- Layers: unchanged.
- Names that cross: none new.
- Next changes: Sources lists 1,000 rows of numbers, and every rule of a
  source's life, probation, Empty and Costly, has to learn to leave
  them alone.
- Cost: Sources would stop being a page the user can read. Dropped.

#### 3. The top lists every day

Read each site's ranked lists every collection and report what moved
among the leaders.

- Layers: unchanged, no state.
- Names that cross: a board type.
- Next changes: none.
- Cost: the same leaders every day, megabytes read each time, and the
  parts of a site with no list never seen. It is what the user
  rejected. Its rules over a list stay, as one kind of place among the
  others.

#### 4. The model picks

The model reads the site's index and says which places to visit today.

- Layers: the collection waits on the model before it reads.
- Names that cross: a model job in `internal/collect`.
- Next changes: a prompt for every site.
- Cost: a model run before Collect can start, and no model in the
  tests. The variety the user asked for is what chance gives for free.
  Dropped.

#### 5. Crawl the pages

Read the sites' pages and follow their links to find the sections.

- Layers: a crawler under `internal/sources`.
- Names that cross: a page parser per site.
- Next changes: every redesign of a site breaks it.
- Cost: pages drawn by JavaScript show nothing to a plain read, and the
  APIs already list the parts. Dropped.

### What converges

1 and 2 both walk the whole site over the days, and 1 does it without
1,000 sources. From 3: a list is a place like a chart, read by the
leaders' rules. From 4: the walk learns, from what the user kept, not
from the model. From 5: the map comes from the site's own index, the
API's, never from its pages.

### The decision

```
internal/collect               reads and writes each site's map, keeps the 3 strongest
        |                      findings of a walk, asks the store what ran in 20 briefs
internal/sources/data          a site: kinds of place, fixed places, an index
        |                      Read: remap every 20 briefs, walk 4 places, visit each
internal/store                 maps/<source id>.json: Map, Place. PlaceCounts from its
                               index of the briefs
```

- A source of the kind `data` is a site, DefiLlama, growthepie or
  ETHBEAT, its address the site's own front page. The eight series of
  the first decision are removed when the app opens, and the three
  sites added while the app has none of them in any state.
- A place is one chart or list: a kind of place, which says how it is
  read, and a subject, a protocol's slug, a chain or a project, which
  the reader checks against a pattern before it builds an address from
  it, so no answer leads it to another host or path.
- The map is read from the site's index when there is none and every 20
  briefs, `remap`. DefiLlama's from its fees and volume overviews: the
  fees and volume of every protocol on Ethereum with a number in 30
  days, and the list of each category with at least 5 protocols, about
  660 places. growthepie's from `master.json`: each fundamental the
  reader reads on each chain that shows it, about 210. ETHBEAT's from
  its projects: the value secured and the activity of each layer 2 and
  3, and the lists of layer 2s and layer 3s, about 170.
- A walk visits 4 places, `walkSize`. The first is drawn by pure
  chance. The other three are drawn from the places never visited,
  three times as likely, and those not visited in the last 20 briefs,
  the likelier the longer ago, never two about one subject. When every
  place left was visited within 20 briefs, the one visited longest ago
  goes.
- The walk learns: each of those three draws is weighted by a lot of
  its kind of place, a draw from Beta(ran + 1, missed + 1) times two,
  counted over the findings of that kind the last 20 briefs offered and
  ran. A kind whose findings ran is drawn more, one whose never ran
  less, and every kind is still drawn.
- A chart is read by the four rules above, a list by the leaders'
  rules: a new leader, a newcomer to the top 10, a climb of 3 places or
  more, a share of the top 20 that moved by 5 points, and a week far
  apart from the rest of the top. A list of ETHBEAT's compares with a
  week before, the others with a month.
- A walk keeps at most its 3 strongest findings, `collect.Kind.Most`.
  A finding is about at least $100,000 a week, $1 million or 1,000 of a
  count, and a row of a list the same, so a protocol that earned $40 is
  no leader. A day or a total of fees below zero counts as none. 11th
  to 10th is no newcomer.
- Findings join a story only with the findings of their own place,
  `Item.Place`, never by their page, which many places share, nor by
  their words, which differ only in names and numbers. The judge asks
  its question of history of every story with a finding, from a chart
  or from a list.
- A place that cannot be read says why on the map, and the source fails
  only when every place of its walk failed. Its row on Sources says
  how many failed when some did, 2 failed, as the user asked on 21
  December 2026. A place the site says is not
  there, a 404, leaves the map. An index that cannot be read leaves the
  map as it was, says why on it, and fails the source only when there is
  no map yet. ETHBEAT's list of its API only names what no reader reads,
  and never fails a map. A place of a kind another build wrote is left
  out. The map is kept after a failed walk too.
- A map names what the site has that no reader reads: growthepie's
  fundamentals it leaves out, its app metrics,
  the parts of ETHBEAT's API, by their summaries, and DefiLlama's
  sections, from a list in the code, since it has no index of them.
  Sources shows a site's map under Places on its row, which stays in
  sight while a place or the index could not be read.
- A finding about one protocol, layer 2 or row links to the site's own
  page of it, DefiLlama's `/protocol/<slug>`, ETHBEAT's
  `/scaling/projects/<id>`, which the user found leads to its layer 2's
  page. A finding read again takes the page its reader gives now.
- A walk that finds nothing new, nothing standing out or only findings
  the collection already has, brings the largest move of a week it saw:
  the move of a chart over its last 7 days, to its last day but one,
  and among a list's top 20 the row whose week moved most, `RuleWeek`.
  A move under 1 % is none, and a move is held to the same floors. The
  judge is told such a number need not stand out and judges it as news
  or not. The user chose it on 13 December 2026, since walks that found
  nothing gave about 6 collections in 10 with no data story at all.
  Since 16 December 2026 it brings only a move that stands out at least
  as a filler, and a walk whose places told nothing visits 4 places
  more, twice at most, as the user chose then, see
  [Numbers scored by their history](2026-12-16-numbers-scored-by-their-history.md).
- The log says, for each place a walk visited, its name and what it
  gave, or why it could not be read, and for every source how many
  items it gave and how many of them the app had already, so a
  collection that brought nothing new can be told apart from one that
  read nothing.

### What follows

- It reads at most 4 places a site a collection, most under 0.5 MB, the
  largest 1.8 MB, the stablecoins on Ethereum, each address once a walk,
  and the index every 20 briefs, at most 2 MB a site.
- Each day looks at another part of each site, and the parts no reader
  reads are in sight, for the next change to read.
- What the walk learns is counted from the store's index of the briefs,
  which it keeps in memory, not from the briefs read again.
- Each site brings at least one item a collection while any place it
  visited moved 1 % in a week, so every collection has a number or
  three for the judge.
- A walk keeps up to 3 findings, so a collection up to 9, and each one
  no brief ran is offered again for 7 briefs. If that fills the judge
  with data stories, the floor and the rules are where to look.
- It would be wrong if a kind of place the user never keeps were still
  drawn as often after 20 briefs. The lots show it, in the counts of
  the briefs.

## Later: Ethproofs

On 15 December 2026 the user asked for Ethproofs, where teams prove
Ethereum's blocks with zkVMs, as a site like the three others, so a
story about proving can be told from its numbers now and then.

- Ethproofs documents an API, but it is for provers sending their
  proofs, and its lists of proofs need a key. Its pages read their
  charts from calls of their own, open to anyone, with no key. The
  reader reads one of them, the proofs each team made in the last 7
  days and in the last 14, as one list of teams by their week, at fixed
  addresses on ethproofs.org.
- The answer lists only the teams with proofs in its span, and its count
  of the span before only for those. So the week before is the 14 days
  less the 7, and a team that stopped still stands where it stood, so a
  new leader is said to pass the team that led. A list of 30 days would
  need 60 days, which Ethproofs takes over 30 seconds to answer, so the
  map names it as unread.
- A count is every proof a team's clusters made, several of a block
  where a team runs several, and each finding says so, so a draft does
  not turn it into blocks.
- Its other charts, the proofs a day, the cost of a proof and the
  proving time, reach back 90 days at most. The rules of a chart need a
  year, so they would only ever bring a week's move, and a finding's
  text would call a high of 90 days its record. The map names them as
  unread instead, for a change that reads a short chart.
- A list that compares a week with the week before, of a number
  counted over the week, reads a team from 1,000 proofs a week, the
  least of a week, not of 30 days.
- A site the reader knows, typed in Sources by its front page, is that
  site, so the app says it has it already rather than that it has no
  feed.

## Later: validatorqueue.com

The same evening the user asked for validatorqueue.com, which shows the
ETH waiting to enter and to leave staking.

- It has no API. Its page carries its whole history in a script, the
  first reading of each day since May 2025 and of each week before, as
  a JSON list its charts draw. The reader reads that list from the page,
  at one fixed address, and nothing else on it.
- Four places, every walk: the ETH waiting to enter staking, waiting to
  exit, staked, and staked by withdrawal credential. Its history is long enough for the rules of a
  chart, so a queue at its highest in a year is a finding like any
  other. ETH is counted as a number, with no unit of its own, so its
  names say ETH.
- The ETH staked by withdrawal credential is a second list on the same
  page, `historical_conversion_data`. It is read as a list of 0x00,
  0x01 and 0x02 on its newest day against a week before, so 0x02
  passing 0x01, a story the user asked for, is a new leader like any
  other.
- The waits in days, the share of the supply staked and the APR are
  below the least number a finding may be about, and the count of
  validators changed its meaning when validators could hold more than
  32 ETH. The map names them as unread.

## Later: the kinds of DEX

On 12 December 2026 the user asked the briefs to follow prop AMMs on
Ethereum. DefiLlama's overview of DEX volume calls every DEX
"Dexs" and names no prop AMM, so the walk knew single prop AMMs and
never the prop AMMs together.

- DefiLlama sorts its DEXs by tags, Prop AMM, CLMM, AMM and more, and
  only its list of every protocol, `/lite/protocols2`, carries them.
  On 17 December 2026 it tagged nine DEXs on Ethereum as prop AMMs,
  with $1.4 billion of volume in the last 7 days.
- That list is about 7 MB, over what a source may answer, so the reader
  asks it for up to 16 MB, and only for a map and for a visit of a list
  by tag, each of which reads it with the overview, an index and a kind
  of place of two answers. When it cannot be read, the map is made from
  the overview alone, without the lists by tag, so the rest of the map
  never waits on it.
- The walk drew the prop AMMs by chance, about 2.6 times a year in a
  simulation of the real walk on the live map. The user chose on 17
  December 2026 that they are read every Collect: a site names the
  places the user follows, `followed`, which every walk visits before
  it draws its own 4. DefiLlama follows the prop AMMs and the kinds of
  DEX.
- The user collects several times a day, and the tags change far more
  seldom, so the user asked on 17 December 2026 that the 7 MB list be
  read about once a day. A site names the answers it keeps, `kept`:
  each is read, cut to what the reader reads of it, the protocols with
  a tag, about 120 KB, and kept on the map, `store.Map.Kept`, for 20
  hours. A Collect in between reads it from the map. One that cannot be
  read again is the one kept, however old.
- A list of fewer than 20 rows says how many its top holds, "share of
  the top 9", where every list said "top 20" before.
- A DEX's kind is its first tag, found by its name, which both answers
  give the same. The map has the list of each kind with at least 5 DEXs
  on Ethereum, "Prop AMM volume on Ethereum" among them, and one list of
  the kinds, "DEX volume on Ethereum by kind of DEX", where the prop AMMs
  gaining a share of the volume is a finding. What the overview counts
  beside the DEXs, like a card's payments, is on neither.
- A finding about a DEX links to its page. One about a kind links to
  DefiLlama's page of DEX volume on Ethereum, since its pages of a tag
  could not be reached from a cloud session to be checked.
- A map says the version of its site's kinds of place it was made with,
  `store.Map.Version`, and DefiLlama's is now 1. A map of an older
  version is read again at the next walk, not 20 briefs later, so the
  prop AMMs are walked from the first Collect after the update. An index
  that cannot be read then is asked again at the next Collect.

## Later: Derive

On 17 December 2026 the user asked how the briefs can follow on-chain
options. Derive holds most of them on Ethereum and its layer 2s, 93 %
of the notional volume of the 30 days before. The user asked for
Derive first, its most important numbers, and only its most
significant moves, so the brief is not filled with options markets.
The other venues come later.

- Derive's own API answers what is open now, with no history, so the
  rules of a chart could not read it. DefiLlama keeps its history,
  with no key, at api.llama.fi, which the reader asks already. So
  Derive is a site of its own, named for Derive and linked to its
  front page, read through DefiLlama, and each finding links to
  Derive's page on DefiLlama.
- Two places, every walk: its weekly notional volume, the number its
  trading is quoted by, and its open interest, what is still open. Its
  premium follows the volume, so it would tell the same week twice,
  and the map names it as unread with its perpetuals, its open interest
  by market, its new markets and its vaults.
- DefiLlama keeps the open interest of V2, to 6 October 2026, and of
  V3, from that day, as two protocols. The reader adds the two answers
  day by day into one chart, a chart with a second address, the way a
  list already reads two.
- Its weekly volume swings by half from one week to the next, and the
  rules alone found 19 things in its last year. A kind of place may
  set a bar for how strongly a finding must stand out, the score of the
  16 December change. The volume's is 2.4: its records, the round
  numbers it passed for the first time and one it fell back under
  after a month are told, 6 in its last year, and none of its 10 moves
  stood out as much. The open interest moves less, and its bar of 2.0
  lets a round number it held a month and fell back under be told.
- A kind with a bar has no move a walk brings when nothing else stood
  out: in a surge that move is a new week every day, and in August 2026
  it would have been told on 6 days of one week.
- The other venues came the same day, see the next section.

## Later: the options venues

The user then asked for the next step, the venues beside Derive.

- DefiLlama's overview of options lists every venue it follows, 41 in
  December 2026, with its volume over the last week and the last 30
  days and the chains it runs on. Its overview of one chain counts only
  that chain, and Derive runs on a chain of its own, Derive V3, so the
  reader reads the overview of every chain and keeps the venues whose
  every chain is Ethereum or runs on it, by DefiLlama's index of chains.
  That index is the one the events reader reads, through the same
  parser, `sources.ParseChains`, about 9 MB, so the map keeps it cut to
  the chains on Ethereum and reads it again about once a day, as it
  does the tagged list.
- A venue on several chains, one of them not on Ethereum, is left out:
  DefiLlama does not split its week by chain, and Rysk V12, the largest
  such, does 99 % of its volume on Hyperliquid.
- The listings of one venue are one row, by DefiLlama's parent
  protocol, named for the listing with the most volume. DefiLlama lists
  Derive three times, V1, V2 and V3, and moved its volume from V2 to V3
  in October 2026, which read as one venue collapsing and another
  coming up from nowhere.
- They are one list, the options venues by notional volume, followed on
  every walk like the prop AMMs. Derive holds over 90 % of it, so the
  list's rules alone tell of venues of a few million dollars a month,
  or of Derive's share of what is left: replayed over the year to 17
  December 2026, from DefiLlama's daily volumes, they told 464 things,
  more than one a day. The list has a bar of 2 and brings no week's
  move. What passes it is a venue that passes Derive to lead, a share
  that moves by 30 points, and a jump: a venue whose week reaches $10
  million and five times its usual week, the 23 days before it. The
  user asked for the jump, since a venue going from $1 million to $20
  million is news. At the bar the year told four stories, CallPut's
  week jumping three times, once to $50.3 million, and Panoptic V2's
  once, to $11.3 million. Derive led every day. Derive's own volume and
  open interest stay on Derive's site, with their own bars, and the
  list repeats none of them.
- No venue's own chart is read, and no chart of all their volume
  either: the others did about $25 million a week or less each, and the
  sum would be Derive's chart again.
- Paradex, the second largest by premium, runs on its own chain, which
  DefiLlama does not tie to Ethereum, so it is not on the list.

## Later: five briefs, and what ran

- On 19 December 2026 the user asked, after the report of 18 December
  22:26, for a finding no brief ran to come back for 5 briefs rather
  than 7, since a number goes stale. `store.Carried` is 5, and
  `collect.Carried` is that number.
- On 21 December 2026 the user asked that nothing comes back after five
  days, whatever it is about. A finding whose numbers are
  `store.FreshDays` old, by the day it gives, is no longer carried,
  `store.Brief.Old`, even within its 5 briefs, and a data story that old
  goes back from Queued to Rejected after a Collect.
- On 22 December one took a place all the same: a round number is dated
  the day it was passed, the day before the one read, so Curve's of 17
  December was new on the 22nd and already too old for the brief, while
  newer findings waited. A site's reader is now told the first day whose
  news is still news, `sources.Request.Fresh`, and offers nothing before
  it.
- The same report showed a number of what a brief had just run come
  back as a story of its own: Aligned ran on 16 December, and its new
  week came in on the 17th at +437 %. A new finding of a place that a
  brief held in the 5 briefs before is scored 1, the
  least, by `stories.byNumbers`, from `Store.RanPlaces`, so it waits at
  the foot of the data stories and is never queued by itself, and
  `collect.carry` does not offer it again, nor a number of that place
  that came in in the 5 briefs after the run. A brief that did not go
  out counts as one that did. BOB and Derive were in the brief of 17
  December that Kit refused, and the user said: "What matters is
  what's in the brief on that day."
- This is no return of the check of repeats the user had taken out on
  14 December, see Later: no check of repeats, and a fact check of the
  model's drafts, in
  `2026-12-11-the-brief-and-publishing.md`. That check asked the model
  to guess whether news repeated a brief, and every mark the user looked
  at was wrong. This rule asks no model and guesses nothing: a finding
  carries the exact place it was read from, and a place either was in a
  brief or was not. Nothing is shown for it, and the
  number still stands in Rejected, at the foot, so a reversal can be
  seen.
- Prices are matched by their exact place, one exchange's pair. Every
  exchange read gives the same move of an asset on one day, and they
  group into one story, so a story with any place that ran is scored 1.
- The user chose on 19 December, on the same grounds, that a brief left
  behind no longer sends the stories it took in to the next brief as
  queued, which `store.carryQueued` had done since 18 December. Only
  what was queued carries. That is how BOB and Derive came back on the
  18th.

## Later: one span, and only numbers the page shows

The report of 18 December 2026, 22:26, held the story "Lending passes
Liquid Staking to lead fees paid on Ethereum". The user could not find
its numbers on the page it linked, and its drafts said Lending's fees
fell and grew.

- Lending's $111 million was the sum of every protocol DefiLlama calls
  Lending, made by the reader. The overview the page of fees on
  Ethereum is drawn from gives each protocol's totals and no total of a
  category, so no page the app could link was known to show it. The
  list of the categories is gone, and the list of each category's
  protocols stays, each row a protocol's own numbers. The page itself
  could not be reached from a cloud session to be checked.
- The list of the kinds of DEX sums its DEXs the same way, and stays,
  as the user chose on 17 December 2026, see the kinds of DEX above. A
  venue of options listed more than once is summed too, see the venues
  above. On 19 December 2026 the user chose that both stay and that
  their findings say the total is the app's own sum, a total the page
  does not show, the board's `Note`.
- A protocol's page on DefiLlama counts every chain it runs on, and a
  row of a list of Ethereum's alone is Ethereum's. A finding about such
  a row linked the protocol's page, where Aave V3's $111 million could
  not be found. It now links the list's page, which shows each
  protocol's numbers on Ethereum: the research in the report read
  "Weekly Change -48.26%" there, Aave V3's own week on Ethereum. The
  list of options venues still links a venue's page, since its numbers
  are counted on every chain the venue runs on.
- A finding of a list told the 30 days it is ranked by and the last
  week beside them, and the two can point opposite ways: Lending's 30
  days were up 58 % and its week down 64 %. A finding now tells one
  span, the one its rule reads, `board.item`. A new leader, a newcomer,
  a climb and a share tell the span the list is ranked by, with no week.
  A week apart from the rest and the week a walk brings tell the last
  7 days against the 7 before, and the top 5 over them. A jump tells
  its week and the 30 days that hold it.
- A finding states no number the app worked out from the site's: not a
  jump's usual week or how many times it, and not the median week of
  the top a week apart is far from. Its share of the top stays, and
  says it is worked out by the app. Since 28 December 2026 only a finding
  about a share tells it, as a sentence of its own that says of what: beside
  any other, drafts told it as a share of the protocols, not of their fees.
- On a list of five or fewer, nothing enters the top and no share is told,
  since 28 December 2026: a venue was new "in the top 10" of a list of two.
- No fees of DefiLlama's are told as paid, since the same day. It counts as fees
  what borrowers pay Aave, the staking rewards of Lido and the yield the holders of
  BUIDL receive. So its titles say "fees on Ethereum" and "Weekly fees of Aave V3",
  and a finding on a list of fees says what DefiLlama counts for that protocol, in
  its own words, `llamaCounted`. Of its 714 protocols that day 700 have some.
- A finding in a chart told its day against a week, 30 days and a year
  before, side by side, whatever its rule. A move now tells the one
  span it was measured over, and a record, a milestone and a year's
  high or low tell none, `Finding.text`. The angles drafts are written
  from name no span of their own either, `stories.Angles`.

## Later: drafted from every finding

- Since 19 December 2026 a data story is drafted and fact checked from
  all its findings, each with the day of its numbers, those of the place
  its headline names first and each the one that stands out most first,
  see `stories.numbersText`, and no longer from its newest finding alone.
  The user said a data story lives about 5 days, ranks by its most
  noteworthy change, and whether a newer number is told "has to be
  figured out on a case-by-case basis" by research and drafting. So
  `numbersRule` asks the model to choose, among the findings about the
  thing the story is about, the change that tells it best and say it
  with that finding's numbers and day, and the research file gives no
  core, which named one finding.
- Beside a research file each finding is read as the judge reads it.
  So the largest ask still fits the context the model is kept loaded
  with, the findings give way last of all, after the pages and the
  blurbs: all but the first, the last first, and then the first from its
  end, the page it links to before the change it states.
- Research itself is unchanged: its core is the title of the newest
  finding of the headline's place, and it reads one finding for each
  dashboard page a story's findings link to, the last of them.

## Later: a data story says what moved

- Since 22 December 2026 the first sentence of every draft of a data
  story says what the thing is before its number: its name, its kind and
  its chain, as the finding's list or the research names them. The user
  wrote of Goliath AMM that all the drafts should lead with it being a
  prop AMM, and explain what that is. Of 71 drafts of ten data stories on
  the briefs of 16 to 21 December, 7 said it.
- Drafts of one round may not echo each other, and these all open on the
  same words. So `echoed` compares the blurbs of a data story from their
  first number on, and `draftFormat` lets drafts share that sentence.
  Otherwise a draft would be left out and the model asked again for it.
- It is a line of `numbersRule`, and nothing is checked after. A draft
  that leaves it out is kept and never asked for again, as the user
  decided for drafting on 20 December.

## Later: the layers of data availability

- Since 20 December 2026 growthepie's map holds a place for each metric
  of data availability on each layer that shows it, about 16: the
  blobs, the data, the fees, the fees per MB and the chains posting, on
  Ethereum's blobs, Celestia and EigenDA, and the data on Ethereum's
  calldata. The user saw them named unread on 13 December 2026, and
  blobs came first, since they are Ethereum's own. Each
  is read like a chain's metric, from
  `/v1/metrics/data_availability/{layer}/{metric}.json`, the address
  growthepie's own site reads, `growthepieDA`.
- A kind of place may have a floor of its own, `kind.least`, in place
  of the one of its unit and flow. Ethereum's blobs cost $664 to
  $17,177 a week in the six weeks to 20 December 2026, far under the
  $100k of a chain's fees, so the fees paid for data hold to $100 a
  week. Data is said in gigabytes
  and terabytes, the unit `GB`.
- Ethereum's blobs are called Ethereum in a finding, and its calldata
  Ethereum's calldata, `growthepieLayers`, so a title reads "Weekly
  blobs posted to Ethereum".
- growthepie's other chain metrics and its apps are still named unread.

## Later: what each protocol holds, and what DefiLlama lists anew

- On 20 December 2026 the user found that Collect brings few stories of
  what happens on chain, and on 21 December chose to read two more
  parts of DefiLlama.
- What each protocol holds on Ethereum is a list of its own, `tvl-list`,
  "TVL on Ethereum by protocol", read from the list of every protocol the
  map already keeps for the kinds of DEX, `llamaTagged`, which gives each
  protocol's value on each chain now, a week and a month before. Its cut
  keeps the protocols that hold $1 million or more on Ethereum, 388 of
  9,137 on 21 December, beside the tagged ones, about 200 KB. An
  exchange's own wallets are left out, as DefiLlama's page of Ethereum
  leaves them out, and a finding links that page, since a protocol's own
  counts every chain. The walk visits it like any place, nobody follows
  it. It was named unread until then.
- An answer the map keeps carries the version of the site's kinds that
  cut it, `store.Kept.Version`, and one cut by another version is asked
  for again, so after an update, or a switch to main and back, the new
  list does not read a cut that lacks its numbers for a day.
- What DefiLlama lists anew is not a number that moves but an event, so
  it is a list of events, `https://defillama.com/recent`, beside the
  hacks, in `internal/sources/events`, and the app adds it by itself. It
  reads DefiLlama's list of every protocol, about 10 MB, which comes in
  no parts, so it is read once a day, not at each Collect, as the user
  asked on 21 December, `Relist`. It keeps a protocol listed in the
  window, or up to 7 days before it,
  that holds $10 million or more on Ethereum and the chains on it. Of 111
  protocols listed from 7 to 21 December 2026, two pass, Obex with $229
  million and Native's bridge with $12.5 million. A day of listing is
  DefiLlama's, not the protocol's: Obex ran from March.

## Later: blobs

- On 21 December 2026 the user asked for the blobs as a measure of what
  Ethereum is asked to do: how many are posted, the ETH their fees burn,
  how much of the room for them is used, and whether they go over it.
- Blobscan, which indexes every blob, answers all of it with no key, in
  one answer of every day since blobs began on 13 March 2024, about 70
  KB. Its three places, the blobs of a week, the ETH blob fees burned in
  a week, and the share of the target used as a week's average, are
  visited on every walk and read that answer once. A finding links its
  statistics page.
- growthepie reads Ethereum's blobs and their fees too, a week at a
  time, and both sites stay, as the user asked the same day: two sources
  saying the same number confirm it, and a model drafting the story has
  two to hold it to. Blobscan's places are named as growthepie's are,
  `da_blob_count` and `da_fees_paid` on `da_ethereum_blobs`, and a
  finding of a place of data availability joins the same place on any
  site, the key `measure:` in `internal/stories`, so the same week is
  one story with both numbers in it, the way a price joins on every
  exchange. A place of any other kind stays its own site's. For a few
  hours growthepie's two places were left to Blobscan instead, which
  growthepie's version 4 undoes.
- A kind of place may be read by rules of its own, `kind.rules`, and
  a walk brings no move of the week its rules would not measure. The
  ETH burned sat near a billionth of an ETH for months, so any week
  after was a rise of billions of percent: a move of it starts from
  half an ETH a week, `rules.from`, and its history counts only the
  moves from as much, at least 90 days of them, which its text says,
  "since December 2024, in the 281 days it started from 0.5 ETH or
  more". The share of the target halves the day a fork raises the
  target, and every low it set in the history came right after a fork,
  while the blobs a day held. So it is read by `shareRules`, only where
  it rose to, `rules.rises`: a record high, a year's high or a round
  number passed, never a move or a low. A week over 100 % after a year
  under it is its highest in a year.
- Over the 641 days the rules can read, the blobs tell 21 findings and
  the ETH burned 8, the rise to 10.9 ETH a week by 5 December 2026
  among them. The share of the target told none: it has not risen to a
  year's high since the forks.
- Blobscan serves the blobs of each rollup by the day for 180 days at
  most, too short for the rules of a chart, so the rollups are a board
  of the last 90 days, about 22 KB, the fourth place on every walk. A
  rollup's week swings by a third or more, so replayed over the 101
  days to 20 December 2026 the board's rules told 227 things, a share
  of the top on 35 of the days, the kind of story the user never takes
  into a brief. At its bar of 1.5 it tells about six stories in that time:
  Base passing Robinhood Chain to lead, and a rollup's week more than
  doubling far from the rest. A new rollup in the top 10 and a jump
  reach the bar too, a share only once it moves by 20 points, and the
  walk brings no rollup's week. The days of
  six rollups end weeks before 20 December 2026 with no word of why,
  and growthepie shows two of them, Soneium and Taiko, still posting
  that day, so the gap is Blobscan's: it knows a rollup by the
  addresses it posts from. A rollup whose days end before the newest
  is left off the board, since the board would tell its fall, and
  every finding says how Blobscan counts and the day its days end, since
  Blobscan's own page counts today too.
- growthepie's rollups by the data they posted are the same place on the
  second site, `da_consumers` on `da_ethereum_blobs`, since 23 December
  2026. It serves the seven that posted the most over each
  window, by the day, for every layer in one answer of 2 MB. The board
  reads the 90 days of Ethereum's blobs, visited on every walk, asked for
  once a day and kept cut to about 45 KB. A blob is the same amount
  of data on both, so the bar, the jump and the floor are Blobscan's, the
  last two in GB as growthepie counts them, 2^30 bytes.
- A finding joins the one of the other site by the rollup's name, so
  Blobscan's Optimism, UniChain and World are named as growthepie names
  them, OP Mainnet, Unichain and Worldchain.
- Replayed over the 119 days to 22 December 2026, growthepie tells the
  same two changes of the lead, Robinhood Chain's to 5 September and
  Base's from 7 October, three days after Blobscan's, and OP Mainnet's
  surges of September and November. One thing is growthepie's alone, a
  day of Ink. Three are Blobscan's alone: X Layer's surge, which was under
  growthepie's bar beside only six others, and Katana and Paradex, which
  growthepie does not list.
- It backs the large rollups and does not fill the gaps Blobscan has:
  Soneium and Taiko are too small for the seven of 90 days. In October
  both sites gave the same daily numbers for Soneium, so they may tie a
  blob to a rollup by the same addresses. They confirm the count, and
  not always whose blobs they are.

## Later: the base fee

- On 21 December 2026 the user asked for stories of the ETH burned and of
  gas spikes, and for the app to work out by itself why gas spiked. The
  first part is knowing that it spiked.
- ultrasound.money, which counts the ETH burned and issued, serves its
  page the base fee's average of every day since the burn began in
  August 2021, with no key and no documented API, about 0.9 MB. Its one
  place, the base fee on Ethereum as an average of the day, in gwei, is
  visited on every walk. A finding links the site.
- A spike is a day, so the base fee is read by `feeRules`: a move over a
  day too, every span weighed, `rules.everySpan`. Only a rise is news,
  `rules.rises`, since the fall after a spike is the spike passing, and
  a walk brings no move of its week, which is no spike either. A rise is
  news only to a fee among the highest tenth of the year before,
  `rules.top`, not from a floor in gwei: the base fee fell about 400
  times from December 2023 to December 2025, so a fixed floor would be
  too high one year and too low the next. 0.06 to 0.31 gwei on 13
  December 2026, a rise of 419 % to a fee paid on many days of that
  year, is no news.
- In the answer recorded on 21 December 2026, the spike of 3 to 5
  December is told on 4 December, the day before up 2425 % from 0.14
  gwei, and on 5 December, 9.64 gwei, the highest since October 2025.
  Read at noon every day from 1 January 2025 to 21 December 2026, keeping
  what was told, it tells 11 stories, each a spike. With a floor of 0.1
  gwei and the walk's move of a week it told 162, 98 of them that move,
  "up 4 % in a week" among them.
- ETH's supply at the end of each day rose a little every day of the
  1,100 to 20 December 2026, and the rules found nothing in it in two
  years. It is read later with the ETH burned, which the site serves
  only as the sums of the last hours and days, and the contracts that
  burned the most, which it serves only for the last day, week and
  month, so the app has to keep each Collect's.

## Later: ETH's supply

- On 21 December 2026 the user said a supply moving a few hundredths of a
  percent a week has no moves worth telling. Its level is the story: a
  new whole million of ETH, and the supply falling, a long burn that
  outruns what is issued, the "ultrasound money" of 2022 and 2023.
- ultrasound.money serves ETH's supply at the end of every day since the
  Merge, `since_merge`, 0.44 MB with its other lists, read once a day
  and kept cut to about 125 KB, as its base fee is, the two about 245 KB
  in all. Its `since_burn` holds a supply at some moment of each day,
  2,405 ETH over that midnight on 20 December 2026, which would date a
  whole million passed a day early, so it is read only for the year
  before the Merge, the history a record is held against. It is the
  site's second place, visited on every walk, and said to the whole ETH,
  `ETHWhole`, since three figures read the same a month apart.
- It is read by `supplyRules`, no move at all: a milestone at every
  whole million, `rules.round`, up the first time and back down after a
  month over it, saying when the million before was passed, and a turn,
  `rules.turn`, `RuleTurn`: the day it shrinks over 30 days after a
  month of growing over every 30 days, or grows again after a month of
  shrinking, so a supply that wavers around no change is told once a
  month at most. A turn of any size is told, since the side it turns to
  is the story, not how far. The rules every number has, a record and a
  year's high or low, tell too.
- Read at noon every day from 1 September 2022 to 21 December 2026, it
  tells 12 stories: 121 and 122 million passed, on 23 August 2025 and 31
  August 2026, a record over October 2022's high on 10 February 2025,
  three turns to shrinking and three back to growing from October 2022
  to April 2024, and three years' highs and lows.

## Later: small starts, one chain's charts, and a project's page

Three things the user met on 22 and 23 December 2026.

- **A move starts from no less than the chart's floor.** Phala's 8
  operations a week growing to 1,049 was queued as a rise of 13012 %.
  The floor held only the number a move ends on. `rules.start` now holds
  the number it starts from too. The history a move is held against
  keeps every move, so no other finding becomes rarer or more common.
  The queues of staking are left out, `kind.empties`: they stand near
  empty at times, and their filling is the news.
- **What one chain's charts say of one thing is one story.** Ink's
  transactions, operations and active addresses rose in one week and
  came as three stories, which the user merged by hand. `chainKeys` in
  `internal/stories/group.go` ties a chain's charts of its use, those of
  its token's worth and those of the value it secures, on growthepie
  and ETHBEAT alike, when each tells a week's move and they went the same
  way. A rise and a fall stay two stories, and so do a record and a fall
  over 30 days. What this left as two is in the next part.
- **ETHBEAT's page of a project is named by its slug.** World Chain's ID
  is `worldchain` and its page `/projects/world`, so its link led to a
  page that is not there. The map keeps the page by the slug on
  `store.Place.Page`. Seven of 88 projects had a wrong link. A map with
  a page missing, `pagesLost`, is read again at the next Collect, also
  when an older build the user went back to dropped it.

## Later: one chain by its name, and what is not offered again

The report of 27 December 2026. The user: "I had to merge stories manually
here again", and "why do we keep collecting stuff that was already told or
that was already rejected?"

- **A chain is known by its name too.** ZKsync Era is `zksync_era` on
  growthepie and `zksync2` on ETHBEAT, and five more chains have two IDs.
  A chart's finding keeps the name its site gives the chain,
  `store.Item.About`, and `chainKeys` ties by the ID or the name.
- **A number that says no week's move counts by the way it went.** Ink's
  transactions passing 20 million for the first time stood beside Ink's
  data up 111 % in a week. A record, a round number or a move over 30 days
  joins the chain's other numbers where its last week went the way it
  tells of, `wayOf`. The data a chain posts to Ethereum is one more number
  of how much it is used.
- **A new number of a place the user rejected still comes in.** There were
  5 such in these briefs, too few to tell which of them are news.

## Later: three days in place of five

The user on 27 December 2026, on that same report: "that 5-day rule, I think
I want the rule to be on 3 days", and "the app should not be relying on my
notes".

- **An old number never comes back on a new day.** Five briefs became three
  first, and then the user said: "what should not happen is that an old number
  is reported again on a new day". So a finding is in the brief it came in and
  in no other, and only a new reading of its place is news again. `carry`
  keeps the posts the user bookmarked alone. A finding in Queued goes along
  with its story, since it was put there to wait. What this costs: in the briefs of 12 to
  27 December old findings came back 435 times, and of those the user or the
  app took 11 into a brief and 13 into Queued, against 12 taken into the brief they came
  in.
- **The day of a number counts two days longer**, `store.DatedBehind`, and so
  does a hack's, since their sites list them that late. Three days from the
  day a number gives would have kept 31 of 186 findings from the user
  altogether.
- **What a brief ran stays away as long as before.** A place of a dashboard
  rests five briefs, `store.PlaceRests`, and news is held against what the
  briefs of five days told, `store.ToldDays`. Three there would bring more
  back, not less.
- **No rule goes by a note.** One was built that kept a number away once the
  user had written a note on it and left it out. It was taken out before it
  was merged: they do not always write one, and a rule they cannot see and
  did not ask for is no rule of theirs.

## Later: ETH held on exchanges

The user on 28 December 2026, on Coin Metrics' count: "If you can hopefully
verify and think this is reliable, then let's please build this."

- **It is right about the level and the month, not about a day.** Checked on
  28 December: every day since Ethereum began is there, 4,169 with no gap.
  Of the 2,918 days since 2019, what moved in less what moved out is off from
  the change of the day by over 1,000 ETH on 279, by over 5,000 on 11 and by
  over 50,000 on 3: 1 October, 27 October and 4 November 2026, the last by
  146,231 ETH. The gaps of 2026 add 202,212 ETH together, so they did not
  make its lows. CryptoQuant's own count stands 4.6 % lower and
  turns in the same months. DefiLlama's sum of 12 exchanges moves with it
  over 30 days, 0.82 of 1. Which addresses are an exchange's is each
  counter's own work, so two never give the same number, and Coin Metrics
  corrects its past as it finds more. Every finding says whose count it is.
- So it is read by `heldRules`: a whole million fallen under, a low or high
  of a year, and a move of 30 days seen at most twice in the two years
  before, `heldBar`. That is 7 times in 2026. Tried and left out: the week
  a walk brings, a day's coins in and out, and the day it grew over 30 days
  again, which came every second month and once for 1,687 ETH.
- **The whole history is read**, 0.76 MB, 0.14 MB compressed, once a day and
  kept at about 290 KB. Hardly any ETH was on exchanges in 2015. Read from
  2019, the 14.8 million of November 2026 would be the lowest ever told,
  where it was the lowest since February 2016.
- Less is no worse news than more, `kind.either`: it is ETH people took into
  their own hands or staked, so a low is never quiet.
- A finding links Coin Metrics' chart of the very number, which takes what to
  draw from the link. The link depends on version 7 of the chart's form. A
  form it no longer knows opens an empty chart, and the number stays right.
- The data is under CC BY-NC 4.0, free with its name on it for what earns no
  money.

## Later: tokens that swap places

The user on 28 December 2026: "It would be cool to keep a snapshot of the top
20 tokens by market cap and create data stories around the positional
changes", the first place above all, "then the flippening has concluded", and
"maybe different sources in order to double check so that the story is
actually legit". It is the site CoinGecko, `ranks.go`.

- **No snapshot is kept.** Coin Metrics has the market cap of nearly every
  large token at every close since June 2019, free and with no key, so each
  Collect works out who stood above whom on the 100 days before. A snapshot
  would have known nothing until months of it were there, and nothing of the
  days without a Collect.
- **Three sources have to agree.** CoinGecko's list gives the places, since it
  is the page a finding links. CoinMarketCap, which counts for itself, has to
  have the two tokens in the same order at that moment, and Coin Metrics at
  every close since the swap. Coin Metrics takes part of its supply from
  CoinGecko, so it is no second opinion alone. Two sites that are over 25 %
  apart on one token do not mean the same token, or one is wrong.
- **The order of two tokens is checked, not their place.** CoinMarketCap lists
  no USDS, WBT or tokenised funds, so ADA stood 19th on CoinGecko and 16th
  there on the same day. At the edge of the top 10 or 20 a token is held
  against the nearest on the other side that CoinMarketCap does list.
- **What is news:** one token passing another inside the top ten, and one that
  comes into the top 10 or 20 or falls out of it. Each is found by itself, so
  ADA dropping out is told whoever takes its place. Places 11 to 20 change
  among themselves all the time and are not told. The order must have stood
  the other way round for 90 days, 30 for the first three places.
- **It has to stand first:** three closes in the top ten or 5 % between the
  two, five closes or 10 % at the edge of the top 20, and one close for the
  first three places. A day or two ahead before that hides nothing. Replayed
  day by day from 8 April to 27 December 2026 with all three checks: 15
  stories, of which 9 still held on each of the next seven days. Waiting
  seven or eight closes was tried and told no fewer that turned.
- **One token is one story in these days.** BNB falling under XRP and SOL is
  told of the higher of them, and one that falls out of the top 10 and the top
  20 at once is told of the 10. Only the first three places are told whatever
  was told before.
- **How strongly:** the first place 4, the next two 3, a swap in the top ten
  with ETH or a token that lives on Ethereum in it 2, and every other 1.5, so
  ZEC passing HYPE does not go before Ethereum's own numbers.
- USDC passing BNB is told on 5 December 2026, with why: over 30 days BNB fell
  40 % and USDC did not grow. It was older than three days when this was
  built, so no brief tells it.
- **A token's first 90 days are left out.** Coin Metrics takes some in long
  after they began, RAIN on 21 May 2026, and that reads like an entry.
- **A token Coin Metrics does not have still holds its place,** Figure Heloc,
  8th, and WBT, 16th on 28 December. No swap of it is told. It stands at its
  market cap of now while the app looks for a swap, and once there is one its
  own past is read from CoinGecko and the order is worked out again.
- **It costs two calls a Collect**, about 110 KB as sent. While there is a swap
  to check it asks CoinMarketCap once, CoinGecko once for each token Coin
  Metrics does not have, two at present, and Coin Metrics once for each swap
  told. CoinMarketCap's list takes no key at the address used, `public-api`,
  and refuses calls that come fast. A swap that could not be checked is looked
  at again at the next Collect while it is news, three days, and the log says
  why it was not told. Coin Metrics' data is under CC BY-NC 4.0, as above.
