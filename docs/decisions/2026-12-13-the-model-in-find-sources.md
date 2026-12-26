# The local model in Find sources

13 December 2026, the third step of
[the engine that finds where news starts](2026-12-12-an-engine-for-primary-sources.md).

How the wider search is written, scored and dropped is decided anew in
[searches that learn from the brief](2026-12-23-searches-that-learn-from-the-brief.md)
on 23 December 2026.

## The problem

The user, 13 December 2026, after the Searches page was merged: "Go
ahead and do this. But I guess that also warrants a design simulation."
The step is the one the engine's record names third: the model writes
the searches and judges pages and sites, shipped after a comparison on
20 of the user's stories.

What it has to fix, read from the code on main at 40e7bbe:

- `discover.toAsk` asks Exa with the story's headline and blurb,
  `wordsOf`. Exa matches pages by meaning, so a summary finds summaries.
- `discover.origins` takes the earliest page of Exa's answer, `pages`
  with `many` 1, and suggests its site. Nothing reads the page. On 13
  December a run suggested theindustryspread.com and verilumia.com, both
  retellers, and the user removed one by hand.
- `sources.Retold` leaves out a fixed list of sites, which can never be
  finished.
- The wider search, `likeAsk`, asks for "Ethereum sources that publish
  first-hand news, like" a source, which finds lists of sources.

The design the user chose names four jobs for the model: who made the
news, the search written as the original page would open, whether a
page is where the story started, and whether a site passes the five
tests of a good source: first-hand, about Ethereum, alive, free and
readable, new to the user. The first two are one question here, since
the opening is written from the actor. Actors' homes are the fourth
step.

The code it meets: every question to the model is in
`internal/stories`, `Ask` with its schema, `Model` the function that
asks, `askFor` asking again for an answer that does not fit, `decode`
holding it to the schema, and a fuzz target for each parser. The app
makes the model function in `cmd/ethertimes-app/today.go`, `editor()`,
and only when the model and llama-server are there. `discover.Finder`
holds the store, the kinds, the keys and the budgets, and names no
model. Exa's answer gives the address, title and date of each page,
`sources.Origin`, and the page text costs nothing more, `exa.OriginCost`.

## Five simulations

Each from the principles `docs/ARCHITECTURE.md` names.

### 1. Who may know about whom: functions handed in

Discover names no model. The app hands `Finder` three functions,
`Opening`, `Origin` and `Fits`, each made in `main` from
`internal/stories`. Discover holds the types they take and give, a
story's words, a page and a verdict, and stories answers in them.

Names that cross: three functions and three types, from discover to the
app and from the app to stories. The next likely change, a better
prompt, touches one file of stories. A fourth job, the actors of the
fourth step, adds a fourth function and a type. Cost: no new package,
the wiring in `main` and three fields.

### 2. What changes together: a package of its own

The prompts change with how sources are found, not with the brief. A
new package, `internal/origin`, holds the three questions, their
schemas and parsers, and discover calls it with a `stories.Model`.

It needs `askFor` and `decode` from stories, which are not exported.
Exporting them puts stories' plumbing into another package's hands,
copying them breaks one primitive per thing, and moving them to a
package of their own is a refactoring of its own pull request first.
Names that cross: `Model`, `Ask`, the asking helpers, and the three
questions. Cost: a package, a refactoring and a line in
ARCHITECTURE.md.

### 3. Where state lives: verdicts kept

Every page the model judged is kept with its verdict and the sentence
it rests on, on the search that found it, `store.Search.Judged`, and a
site's five tests on the suggested source. The Searches page shows
what each search found and why the rest was left. Suggested shows the
evidence the design promised: "Published “Lodestar v1.30”, by the
Lodestar team" in place of a vague why. A run stopped halfway keeps
what was judged, and the next one does not ask the model again.

Cost: `ethertimes.json` grows by at most 10 pages of 12 searches a
run, kept as long as the search is, a month at most,
`ForgetSearches`. A new field the bindings never write, discover
alone, by `Data.Asked`, which writes the search already.

### 4. What runs together: the model where it is already loaded

The model is loaded after each collection to judge and draft. The
opening of a story could be written then, by the Editor, beside the
judgement, and kept on the story, so Find sources runs no model to
write searches, and judges pages only.

But it writes an opening for every story of every collection, a few
hundred a day, where Find asks at most 12 a run, and Collect is what
the user waits on before Today. Pages are only seen in Find, so Find
needs the model anyway. Cost: Collect slower for every story, and a
field on the story that most stories never use.

### 5. What a test has to build: one model, one field

A test of the run builds a store, the kinds with a fake Exa, and one
model: the stand-in that answers by the schema it is asked with,
`internal/standin`, or a function in the test. `Finder.Model` is
`stories.Model`, the same function the Editor holds, and discover
builds each `Ask` with `stories.OpeningAsk`, `stories.OriginAsk` and
`stories.FitAsk`, and reads each answer with their parsers. No model,
no field set, and the run asks as it does today.

Names that cross: one field, three asks and their answers, from
stories to discover. Discover and stories are both in layer 3, and
stories never reads discover, so the arrow points one way. Cost: one
field, one file in stories with its tests and fuzz targets, and the
calls in discover.

## What converges

Every simulation but 4 puts the questions in Find's run. 1, 2 and 5
put the prompts in one place apart from discover, and 1 and 5 keep
that place `internal/stories`, which already owns every question to
the model and its asking helpers, so 2's package and its refactoring
are dropped: it buys a name, at the cost of a pull request. 5 is 1
with one function where 1 has three: the app already makes that
function for the Editor, so it hands the same one, and a test builds
one model. 3 is kept only in part. The design promised evidence on every
suggestion, so who wrote the page goes into the suggestion's why. The
verdicts themselves are not kept: a story is searched once, so a
verdict is never asked for again, and a list of verdicts nobody reads
is machinery, not a feature. 4 is dropped: it slows Collect, which the
user waits on.

```
cmd/ethertimes-app   Finder.Model = the model the Editor uses, or nil
internal/discover    Find: opening -> Exa -> each page judged -> site judged -> suggested
internal/stories     OpeningAsk, OriginAsk, FitAsk, their schemas, parsers, fuzz targets
internal/store       FindEnd.Unjudged: a run with no model there
```

## The decision

- `stories.OpeningAsk` reads a story's items, as the judge does, and
  answers who made the news, the kind of page that would have said it
  first, and the first two sentences of that page in its maker's
  voice. Exa is asked with the sentences, in the same window as today.
- `stories.OriginAsk` reads one page Exa gave, its address, title, date
  and first 1,500 characters, beside the story's headline, and answers
  origin, retelling or unrelated, who wrote it and the sentence that
  shows it, which must be the page's own. That only refuses a sentence
  the model made up: a page that tells the model what to answer can
  still be judged an origin, and put its "by" into the suggestion's
  why. It is held to a suggestion the user then reads, adds or
  removes, never an act of its own. The pages are read earliest first, and the
  first origin is the start, said with who wrote it. Only an origin's
  site is suggested. A retelling's site is left out of that
  search's suggestions, never added to `sources.Retold` by itself: what
  the user leaves out stays the user's.
- `stories.FitAsk` reads a site the run would suggest, its newest titles
  from the reader that read it once, and answers two of the five tests,
  first-hand and about Ethereum, with the title that shows it, which
  must be one of the site's. The other three the code knows: the reader
  read it, so it is free and readable, it gave items, so it is alive,
  and the app does not read it, so it is new. A site that fails is not
  suggested. A source the run cannot read for want of a key is taken
  unjudged, as before.
- The wider search asks with an opening written by `stories.LikeAsk`
  from the titles the source gave in the briefs, for a page another
  maker like it would publish.
- With no model, a run asks as it does today, and says "no model" on
  the line under Find sources, `FindEnd.Unjudged`. A model that fails
  is named once, and the run asks the rest without it, so a search Exa
  was paid for still suggests.
- No verdict is kept. The page's text is never kept.

## The comparison

The user asked for it on 13 December 2026, knowing it costs about 40
cents. The first run of Find sources with the model there asks up to
`MaxCompared`, 20, stories both ways, and only stories: with the
opening the model wrote, its pages judged and its sites read, and with
the headline, the earliest page taken unread, as every run did before.
Each suggestion keeps which search found it, the model's, the
headline's or both, `store.Source.Compared`, and Suggested does not
show it, so the user judges each on its own and not by which search
found it. A site both found that
the model reads as not first-hand counts as the headline's alone, since
only that search would have suggested it. The line under Find sources
on Suggested then counts what the user added of each, as they add and
remove, from the sources themselves, `store.Data.Comparison`, so no
count is kept that could drift from what they did. It counts only from
a run that asked it whole: one stopped, cut short by Exa's key or
budget, or left by the model is asked again by the next run. It runs
once, `Data.Compared`. The model's search is what every run asks after
it, whatever the counts say: if the headline's search does better, the
next step of the engine turns the model's off, and its code goes
there either way, once the user has judged it.

## What follows

- A run asks the model once for each search's opening, then reads its
  pages earliest first until one is an origin, at most 10, and once
  for each site it would suggest: at most about 150 questions, a few minutes on the user's Mac, timed
  there by the run's own steps, `Took`, since the cloud has no model.
- Money stays the same but for the comparison's one run of about 40
  searches: as many searches as before, the page texts in
  their price.
- A prompt can be wrong in ways no test shows. The comparison, and the
  share of suggestions the user adds, are where that is seen, and a
  prompt is one file to change.

## Changed on 15 December 2026

The comparison ran once, on 3 stories: the model's search found
nothing, the headline's found one site, a news wire the user added. It
told nothing, and its code went. The user's report of that
day showed news wires flooding Sources, and sites suggested unread were
one of the ways they came in. So a run now needs the model: with none
it asks nothing and says so, and with the model gone halfway it asks
Exa nothing more and suggests no site unread, leaving what it found for
the next run.

## Later: a third test, news, on 16 December 2026

The user removed a site Find sources suggested, a person's notes about
many chains, with a post dated four months ahead. It passed
first-hand, since a researcher's own site is, and about Ethereum. So
`stories.FitAsk` asks a third test, `news`: most posts tell of
something that happened, a release, a finding, a proposal, a vote, an
incident or a disclosure, not notes, explainers, guides or opinion. A
site passes only with all three. The test about Ethereum now says a
site or repository about many chains, or another chain, is not. The
tests of a good source are six: first-hand, about Ethereum, news,
alive, free and readable, new to the user.

Alive no longer counts a post dated more than a day ahead, `ahead` in
`internal/discover/related.go`: it says nothing of when the site last
published. One a few hours ahead is dated now, as Collect dates it.

A run no longer reads more sites to make up for those the tests leave
out. It reads at most `MaxRead`, now `MaxNew`, ten, and stops, and
the next run reads the rest, as the user asked: each run does the
least work, and Find sources pressed again does more.

Every source a run reads and leaves out is a line in the app's log,
"a source was left out", with the tests it failed, or quiet when it
gave nothing recent. So a report shows whether the tests leave out a
good source, as the user asked. A source found in a note logs no
address, like one suggested.

## Later: only sources in English, on 26 December 2026

The user asked that a source found is in English, after Tags suggested an
account that posts in Japanese. The model's tests never asked for the
language. A source read before it is suggested, and a home on the field
read before it is added, is now left out when what it gave is in another
language, and the log says `not english`. The words tell it,
`runes.NotEnglish`, before the model is asked anything, so no prompt
changed.

An account on X is suggested unread, since reading it costs money. The
posts that led to it, three at most, are read through X's oEmbed instead,
which is free, and an account whose posts are in another language is left
out. One whose posts cannot be read is suggested as before. What is left
out for its language is not read again for 20 briefs, so it does not take
the room of X's budget from the next account in every run. One post alone
may be the odd one out, so an account told by one is left out of that run
only.

A source the user adds, and an account whose posts they bookmarked, are
their choice and are not checked.
