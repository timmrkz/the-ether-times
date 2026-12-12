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
