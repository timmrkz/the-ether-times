# Searches that learn from the brief

23 December 2026, for the user, who asked that the searches improve by
themselves. It replaces the wider search of
[an engine that finds where news starts](2026-12-12-an-engine-for-primary-sources.md)
and of [the model in Find sources](2026-12-13-the-model-in-find-sources.md).

## The problem

The user, 19 December 2026: "I think part of that is also because the
searches that we have are not evolving. I don't have time to think about
great search queries for Exa. So somehow this needs to evolve by itself."

Read from the code on main at 12bdb17: `Finder.likeAsk` wrote one search
for each free source the app reads, in the order they were added, from its
20 newest titles, whether or not it ever gave the user a story. Each was
asked again every 20 briefs, whatever it had brought, and so were the
built-in searches and those for a maker's own site. What a search found
was counted for the Searches page and read by nothing else.

What was measured, on the user's report of 22 December 19:32, twelve days
of briefs:

| Way of a search | searches kept | sources it found | of those, the user added | stories they took in with an item of a wire it found | stories they took in with an item of a first-hand source it found |
| --- | --- | --- | --- | --- | --- |
| like a source the app reads | 43 | 6 | 4 | 0 | 0 |
| the own site of a maker | 17 | 1 | 1 | 0 | 0 |
| built in | 1 | 0 | 0 | 0 | 0 |
| where a story started | 22 | 3 | 2 | 21 | 0 |

So no search has brought them a story first hand yet. The 21 are of two
sites that are now read as wires, which retell what others made. The four
sources added from the wider searches, a forum, a team's blog and two
security researchers, were 6 to 8 days old and on probation, so nobody
can say yet what those four searches were worth.

Among the 43 were GitHub repositories, three exchanges' price pages and
dashboards. The one for a trading protocol's forum asked Exa for the page
of a forum for home automation. Twelve free sources that are no wire, not
43, had given them a story they took in, and four of those are dashboards.

A source they add is on probation for 20 briefs, so that is how long a
search needs before anybody can say what it was worth.

## Five simulations

### 1. The search is the thing that lives

Each search has a life like a source's: a state, an age and a score kept
with it. It says plainly what is strong. It keeps a second copy of what
the sources and the briefs hold already, and the two drift apart.

### 2. The source stays the seed

One search for each source, as before, ordered by the stories it gave. It
is the smallest change. A search is still written from all a source
publishes, where most of it is not what the user takes in, and once all
twelve have been asked nothing new is written for 20 briefs.

### 3. The story is the seed

One search for each story the user took in, written from that story. The
searches follow what they pick, day by day, with nothing to set. A story
from a source a search found writes the next search, so a good search has
children and a bad one has none.

### 4. The model writes from the winners

The model is shown the searches that worked and those that did not, and
writes new ones. Nothing had worked yet, so it would have nothing to learn
from for weeks, and why it wrote a search could not be said on the page.

### 5. Many arms, one budget

Each way of asking gets a share of the searches of a run by what it
brought. With a dozen finds a month the shares would be noise.

## What converges

All but the first work the score out from what is kept already: the source
names the search that found it, `store.Source.Search`, and the brief names
the source of each of its stories. 2, 3 and 5 agree that a story they took
in is the only signal that counts, neither a find nor a source added.

To score a search by the sources the user added or removed was weighed
too. An added source looked promising on the day, and its 20 briefs of
probation are there to find out whether it was. Counted as a win, it would
have a search asked again before anybody knows. So it only keeps the search
until the trial is over. A source they removed gives no story, so it needs
no count of its own.

3 gives the new searches the user asked for without a second place that
learns.

## The decision

```
briefs        the stories they took in          kept, tookIn
  worth       of a search: the stories the
              first-hand sources it found gave
              them, and whether one of those is
              still on trial                    yieldOf, worths, firstHand
  strong      brought a story: asked again
              after 20 briefs, in the same
              words, the best first             strongAsk
  new         one from each story they took in,
              once, those of a found source
              first                             likeAsk, stories.OpeningAsk
  weak        20 briefs, no story and no source
              on trial: dropped                 weak
```

- A story they took in is one a brief that went out ran, or one they marked
  done in a brief that did not. What the app put in the brief of today by
  itself says nothing of them.
- A wire a search found counts for nothing, since the story would have been
  in the brief without it. Counted, wires would have been the best finds of
  all.
- A source is on trial while it is suggested or on probation. Its 20 briefs
  start when the user adds it, which may be long after the search was asked,
  so its search waits with it.
- The search for a maker's own site is asked once, since one that found the
  site is done. The user's own searches and the built-in ones are asked
  every 20 briefs whatever they brought, since they are on subjects the
  user chose and theirs to pause or remove.
- A wider search takes three sites the app does not read yet. Those it
  reads take no place.
- The search asks with the opening of the page whoever made that news
  would write, as a story's own search does. Told to think of another
  maker, the app's model named a news site and wrote what could be
  anybody's advert for five stories of five, where it wrote the maker's
  own page with its names and numbers for seven of eight. Exa matches
  pages by meaning, so the maker's page finds its site and those that
  publish alike.
- A story whose own search has its opening is asked with that one, so the
  model writes it once.
- A story told from a dashboard's numbers writes none, since it names
  nobody who made news.
- Of the 43 searches written for sources, 39 go with the first run. The
  four with a source on probation stay until its trial is over.
- Nothing new is kept. The store holds the opening Exa was asked, and
  never the story's words, as for a story's own search.

## What follows

- A run asks no more searches than before, 12 on a press and 3 after a
  Collect. The room is now used at every Collect, where the searches for
  sources ran out until 20 briefs had passed, so a Collect may ask up to
  three, about 2 cents.
- Whether it finds better sources can only be seen on the user's Mac,
  since only their key asks Exa. On Searches a search that worked shows
  sources under Added and is asked again, and the rest leave the list
  after 20 briefs.
- After each Collect the background work is longer by those searches, about
  5 to 10 s each. Nobody waits on it.
- It would be wrong if, after 40 briefs, no search of this kind had
  brought them a story. Then Exa is not where their news is, and the wider
  search should go.
