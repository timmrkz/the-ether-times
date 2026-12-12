# An engine that finds where news starts

12 December 2026, after the run of Find sources was merged.

## The problem

The user, 12 December 2026, on how Find sources searches: "I doubt that
this search query is remotely useful for what we actually want to
find. And maybe we should make more use of the intelligence layer here
that we have with the local language model. [...] Just some static
search query and then hoping Exa gives us what we want. Like, hope is
not a strategy here." Before that he asked how the searches are defined,
"in SpeakerTrail, we have a whole bunch of logic in order to define
those searches", and found them hidden.

This partly replaces [the run the user starts](2026-12-12-finding-sources-on-demand.md):
how a story's start is found. The run, its button, Suggested and Keep
stay as it decided.

Read from the code on main at 56a1fb9:

- `discover.toAsk` asks Exa about every story the user kept, once, with
  the story's own headline and blurb as the query, from three days
  before its first item to a day after, and `exa.Elsewhere` leaves out
  45 sites by name. The site of the earliest page is suggested.
- `discover.likeAsk` spends the room left on "Ethereum sources that
  publish first-hand news, like <page>".
- `discover.Candidates` counts the links of the stories of briefs that
  went out, not of today's stories, and never asks which of a story's
  links is where it started.
- Nothing says how much of the news the app already reads first-hand,
  so no change to the search can show it helped.

## Five simulations

The user read them in the design of 12 December 2026, and chose to
build it as it says.

### 1. Better questions

The local model writes the first lines the original page would open
with, in the voice of whoever made the news, and Exa searches with
those, since Exa matches pages by meaning and a summary finds
summaries. One change, the same cost. It still trusts whatever Exa
returns.

### 2. Follow the citations

Posts about one piece of news point at where it came from. A story's
start is the page most of its items are or link to, with no search. It
is free and carries its evidence. It finds only what someone the app
reads already linked to.

### 3. Follow the actors

The model names who made each story, and the app finds the blog, feed,
forum and GitHub of anyone in two or more stories. It finds a source
before its next news, and needs each actor's homepage first.

### 4. Search wide, judge hard

Exa returns more, and the model reads each page and keeps only those
written by whoever made the news. Few wrong suggestions, at the cost of
model time on the user's Mac.

### 5. Searches as sources

Every search is a row with its record, ported from Speaker Trail's
Searches screen, and runs take first the searches that led to sources
the user added. It learns, and the user sees it, after weeks of acts.

## What converges

They are stages, not rivals. 2 and 3 find candidates from what the app
holds, for free. 1 asks Exa only where the links run out. 4 judges every
candidate however it was found. 5 splits the budget and shows it all.
Every one wants a number that says whether it helped: the share of the
stories the user kept that started at a source the app reads.

## The decision

```
Find sources (the app's run)
  trace: where each kept story started, by its own links     (2)
  origins: Exa, only for stories whose links tell nothing    (1)
  judge: the model reads each page and site                  (4)
  homes: the sites of the actors of several stories          (3)
  searches: each with its record, ranked by what was added   (5)
store: FindEnd.Traced and Yours, the share read first-hand
```

Built in four pull requests, this record in the first:

1. The trace and the count. `discover.kept` is the stories the user
   kept, which the trace and Exa share. `discover.originOf` is where a
   story started by its items: the page most of them are or link to, an
   item the app read first of as many, then the earliest, and never a
   page of a site that retells news, `sources.Retold`, the list Exa
   leaves out moved there so both use one. A start the app reads, an
   item it read, a page of a site whose feed or forum it reads, a
   repository it reads, counts in `FindEnd.Yours`, of `FindEnd.Traced`
   stories whose start is known, said beside Find sources. A start it
   does not read is asked once like a site Exa found. Exa is asked only
   about the stories left.
2. The Searches tab, ported from Speaker Trail, showing every search
   and what it found.
3. The model writes the searches and judges pages and sites, shipped
   after a comparison on 20 of the user's stories.
4. Actors' homes, and runs that rank the searches by what was added.

## What follows

- It costs a pass over the kept stories' items each run, in memory,
  and fewer Exa searches, since a story its links explain is not asked.
- It buys a measure: if the share read first-hand does not rise as
  sources are added, the engine is finding the wrong ones.
- It would be wrong if a story's most cited link is mostly a page that
  retells it on a site not in the list. The model's judgement of a page,
  the third step, is where that is caught.
