# An engine that finds where news starts

12 December 2026, after the run of Find sources was merged.

How the wider search is written, scored and dropped is decided anew in
[searches that learn from the brief](2026-12-23-searches-that-learn-from-the-brief.md)
on 23 December 2026.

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
- Only posts of X and Farcaster carry links, `Item.Links`, set in
  `internal/sources/x` and `internal/sources/farcaster`. An item of a
  feed, a forum or GitHub shows a story's start by being it.

## Five simulations

The user read them in the design of 12 December 2026, and chose to
build it as it says.

### 1. Better questions

The local model writes the first lines the original page would open
with, in the voice of whoever made the news, and Exa searches with
those, since Exa matches pages by meaning and a summary finds
summaries. One change, the same cost. It still trusts whatever Exa
returns.

In the code: a prompt and a schema in `internal/stories`, which owns
every question to the model, called by discover through a function the
app hands it, so discover names no model. What crosses is the story's
items in and two sentences out. The next change, a better prompt,
touches one file. Cost: a model call a story, minutes on the Mac.

### 2. Follow the citations

Posts about one piece of news point at where it came from. A story's
start is the page most of its items are or link to, with no search. It
is free and carries its evidence. It finds only what someone the app
reads already linked to, and in practice what posts on X and
Farcaster link to, else the item itself.

In the code: `discover`, beside `Candidates`, reading the briefs it
already reads. Nothing crosses a package line but `sources.Retold`, the
list Exa leaves out, moved from `exa` to `sources` so both use one,
since `exa` cannot import `discover`. A count on `store.FindEnd`,
written only by discover. Cost: a pass over the items in memory.

A variant counts starts by site across stories, as `Candidates` counts
links, so a site that started three stories outweighs a one-off link.
It is taken in part: a start's weight is how many posts point at it,
and starts join the briefs' sites by weight.

### 3. Follow the actors

The model names who made each story, and the app finds the blog, feed,
forum and GitHub of anyone in two or more stories. It finds a source
before its next news, and needs each actor's homepage first.

In the code: the actor is the model's answer, from `internal/stories`,
and the homepage is read through `sources.PublicClient` by `discover`,
whose probes already find a feed or a forum on a site. What crosses is
a name and a link. Cost: a model call a story and a page a new actor.

### 4. Search wide, judge hard

Exa returns more, and the model reads each page and keeps only those
written by whoever made the news. Few wrong suggestions, at the cost of
model time on the user's Mac.

In the code: the page's text comes with Exa's answer, `exa.ParseOrigins`
gains it, and the judgement is a prompt in `internal/stories` with a
schema and a fuzz target, like the judge of stories. What crosses is a
page in and a verdict with its sentence out. Cost: up to 10 model calls
a search.

### 5. Searches as sources

Every search is a row with its record, ported from Speaker Trail's
Searches screen, and runs take first the searches that led to sources
the user added. It learns, and the user sees it, after weeks of acts.

In the code: a search is kept in `ethertimes.json` through
`internal/store`, written by `discover` as it asks and by the bindings
for the user's acts, and shown by a tab of `Sources.svelte`. What
crosses is the search's row. Cost: a new kind of thing kept, and a
screen.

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
   item the app read itself first of as many, then the earliest, and
   never a page of a site that retells news, `sources.Retold`. An item
   is the app's own only when a free source it reads gave it, not a
   paid search, whose results are anybody's pages. A start is sure when
   the app read it itself or more than one post points at it. One link
   of one post may be a transaction or a gist, so that story is left to
   Exa. Of the sure starts of the stories the user chose, in a brief
   that went out or in Today's, `FindEnd.Traced`, those the app read
   itself are `FindEnd.Yours`, said beside Find sources. A source added
   later does not change what the app read then, so the share is not
   raised by the act of adding. A start it does not read weighs as many
   as the posts pointing at it, and joins the briefs' sites by weight.
   `kinds.start` turns a start into a source or a site, for Exa's finds
   and the trace alike.
2. The Searches page, ported from Speaker Trail, showing every search
   and what it found.
3. The model writes the searches and judges pages and sites, shipped
   after a comparison on 20 of the user's stories.
4. Actors' homes, and runs that rank the searches by what was added.

## What follows

- It costs a pass over the kept stories' items each run, in memory. The
  Exa searches a story its links explain does not take go to the wider
  search in the room left, so a run makes as many searches as before
  while those are due, and fewer once they are asked for the month.
- It buys a measure: if the share the app read first-hand does not rise
  in the weeks after sources are added, the engine is finding the wrong
  ones.
- It would be wrong if a story's most cited link is mostly a page that
  retells it on a site not in the list. The model's judgement of a page,
  the third step, is where that is caught.

## Later: the Searches page

The second step, ported from Speaker Trail's Searches screen as the
user asks of a screen that is already there. A search is kept in
`ethertimes.json`, `store.Search`, keyed as `Data.Looked` names it,
`store.LookedKey`, so when it was last asked has one home, Looked. A
story's search keeps no words: the story's brief keeps them, and the
tab reads them from there, so a story's text is kept in one place and
goes when its brief goes. A source a search found names it,
`store.Source.Search`, so what each search found and how many of
those the user added are counted from the sources, never kept twice.

A row the runs made goes once nothing would ask it again: a story's
when Looked forgets it, a wider one when the source it was like is
gone. A paused or failed one stays a month after it was first kept,
and the user's own stay until they remove them,
`store.Data.ForgetSearches`.

The page is `Finder.Searches`, worked out by the same plan a run uses,
so the page's order cannot drift from the run's. The user's own
searches are asked first, then the app's own, then the stories, then the sites like those
read: what the user asked for comes before what the app guessed, and
a search of theirs never waits on a month of stories. A search of the
user's and a wider one are asked again once 20 briefs went out since,
`again`, never by the days gone, since every wait in the app counts in
briefs, as the user asked. The wider search waited a month before.
Looked keeps when they were asked, however long ago, so the briefs
decide.

Only the user's own searches are removed. The runs made the others,
and Pause is what leaves one out, a story the next run would ask
included, which is then kept so the pause holds.

The sites left out are the built-in `sources.Retellers`, but those
the user removed, and the user's own, `store.Exclusions`. Keeping only
the changes, never a copy of the whole list, lets a site a later
version adds to the built-in list reach the user too. A site removed
and put back with Undo stands where it stood, and the putting back is
logged as the undo of the removal. Exa is told to leave them out, so
what it left out is never seen. What a site left out is counted where
the app sees it, in the stories of the run whose own posts link to
it, once a story, and kept with how the run ended, `FindEnd.Left`.

Searches was first a tab of Sources. On 13 December 2026 the user
asked for it as a page of its own in the sidebar, as in Speaker Trail,
since it is a thing of its own: four tabs, a field and Find crowded
Sources' bar until its buttons were cut off. The page has Speaker
Trail's field and Add at the top, the field that finds a search past
eight of them, and "0 of 11 searches" over a search that finds none.
The rows come in groups, each under its head, Next run, Asked,
Waiting and Paused, so the order says itself: the user did not
understand it when a run moved the rows while another tab was open.

The app comes with searches of its own, `discover.BuiltIn`, on the
subjects the user asked the briefs to follow on 12 and 13 December
2026: prop AMMs, a security researcher's own disclosure, the clients'
releases, data dashboards, real-world assets and protocol research.
They are asked after the user's own and before the stories, ten of
them, so a first run keeps room for two stories, and once asked each
waits 20 briefs. Like the sites left out, only what the user changes
is kept, a pause or a removal, so the words may be bettered in a later
version and reach them.

Where the page differs from Speaker Trail's: the trash can of a
search of the user's or the app's shows on hover as on Sources, and
the number beside a site counts stories, not Exa's results, since Exa
never shows what it left out.

The user then tried Add on an empty field, got an error under the bar
they could not leave, and asked for one field in place of two, and for
the run's words out of the bar. Of the mockup's two answers they
picked one field that finds and adds,
[the canvas](https://claude.ai/artifact/MTakZiqm7S2h8NWb3JqAs4), as
Sources' field both searches and adds. What is typed narrows the
list, and the rows over it act on it, `offers` in
`frontend/src/lib/searches.ts`: a site is offered first to leave out,
then the words as a search of the user's, unless a search asks them
already, which then shows in the list. Return takes the row picked,
the arrow keys pick another. Nothing typed offers nothing, so there is
no empty search to refuse and no error to leave, and the sites left
out lose their own field. What fails has no place of its own, so it is
a toast. Escape empties the field, and the next leaves it. The words
of a run, Find's here and Collect's or Find's on Sources, stand under
the button at the right of the row under the bar, `line` on
`Run.svelte`, so the bar keeps its room for the field. The other
answer, a New search row as Today's New story, kept two fields, if
only one at a time.

Trying it, the user asked for the lists apart: each group is a card of
its own under its head, as a group of Settings is, `sections` in
`frontend/src/lib/searches.ts`, and Next run is Next. A row no longer
says Next run or Paused, since its list says it. The row that adds
stands in Next, under its head, where the search goes, and its
highlight is its cell's, with no strip of the card over it. The run's
line said "9 of 9 stories started at your sources", which read as
nothing the user could place, beside "None found" and what Exa cost.
The line now says how many searches the money bought,
`FindEnd.Searched`, "None found from 5 searches, Exa $0.06". The
share of stories that began at a source the user reads is no longer
shown, only kept with how the run ended, since the user wants no hover
text: nothing on the page explains itself on hover. Next stands even
when nothing is due, and says so in its card, so it never seems gone.
A build that does not know the searches, main and the other pull
requests until this one is merged, drops them when it writes
`ethertimes.json`, so the searches it kept, with their pages, start
again from the built-in list.


## Later: a search paid for once

A run noted the searches Exa answered only as it ended, so a run the
app quit in noted none of its paid searches and the next run paid for
them again. And a search Exa answered with something that could not be
read was asked again by every run, paid each time.

- A search Exa answered is written to `ethertimes.json` the moment it is
  answered, in `Data.Looked` and in `Data.Searches` with what it gave,
  `Finder.answered`. One whose answer could not be read counts as
  asked, since Exa was paid for it, and Searches says why it failed.
- One that failed before Exa answered, which costs nothing, is asked
  again by the next run, as before.
- A run stopped by hand still takes back a story whose site Exa named
  was not asked yet, so the next run asks it again, see
  `TestAStopBeforeExasSiteIsAskedAsksTheStoryAgain`. As it ends it puts
  back what Looked held of that search before the run. A quit never
  reaches that end, so the search stays asked and the site it named is
  not asked, which costs a site rather than a search.
- A stop by hand that lands after Exa answered and before the run
  follows the pages it gave leaves the search asked too, and its pages
  unread, see `TestAStopAsExaAnswersLeavesTheSearchAsked`. Taken back,
  the next run would pay Exa a second time for the same answer, and the
  stop has a window of microseconds there. So it costs what the pages
  would have named, as a quit does.
