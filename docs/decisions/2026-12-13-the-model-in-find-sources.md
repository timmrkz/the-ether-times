# The local model in Find sources

13 December 2026, the third step of
[the engine that finds where news starts](2026-12-12-an-engine-for-primary-sources.md).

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
one model. 3 is kept because the design promised evidence on every
suggestion, and a verdict nobody keeps is a model call paid again
every run, but only what a person reads: the verdict, who wrote it and
its sentence, never the page's text. 4 is dropped: it slows Collect,
which the user waits on.

```
cmd/ethertimes-app   Finder.Model = the model the Editor uses, or nil
internal/discover    Find: opening -> Exa -> each page judged -> site judged -> suggested
                     keeps each verdict on its search, Data.Asked
internal/stories     OpeningAsk, OriginAsk, FitAsk, their schemas, parsers, fuzz targets
internal/store       Search.Judged: link, verdict, by, sentence
```

## The decision

- `stories.OpeningAsk` reads a story's items, as the judge does, and
  answers who made the news, the kind of page that would have said it
  first, and the first two sentences of that page in its maker's
  voice. Exa is asked with the sentences, in the same window as today.
- `stories.OriginAsk` reads one page Exa gave, its address, title, date
  and first 1,500 characters, beside the story's headline, and answers
  origin, retelling or unrelated, who wrote it and the sentence that
  shows it. Of the pages judged origin, the earliest is the start. Only
  an origin's site is suggested. A retelling's site is left out of that
  search's suggestions, never added to `sources.Retold` by itself: what
  the user leaves out stays the user's.
- `stories.FitAsk` reads a site the run would suggest, its newest titles
  from the reader that read it once, and answers the five tests, each
  yes or no with the title that shows it. A site that fails first-hand
  or about Ethereum is not suggested. Its why is put together from the
  verdicts, never written freely by the model.
- The wider search asks with an opening written the same way, for the
  kind of page a source like the one it starts from publishes.
- With no model, a run asks as it does today, and says so where the
  run's end is said.
- Each verdict is kept on its search. The page's text is not.

## The comparison

The user marks 20 stories before it ships. How the marks are made is
asked of the user, since it is their time and Exa's money: the run
asks both ways for 20 stories, about 40 searches, near 40 cents, and
the suggestions of each way are shown side by side for the user to
keep or remove, which Searches already counts as the added share of
each way.

## What follows

- A run asks the model up to 1 + 10 + 1 times a search, at most 12
  searches: about 144 questions, a few minutes on the user's Mac, timed
  there by the run's own steps, `Took`, since the cloud has no model.
- Money stays the same: as many searches as before, the page texts in
  their price.
- A prompt can be wrong in ways no test shows. The verdicts kept and
  the comparison are where that is seen, and a prompt is one file to
  change.
