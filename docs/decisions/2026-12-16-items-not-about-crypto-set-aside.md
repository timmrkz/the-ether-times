# Items not about crypto are set aside before grouping

## The problem

The user, 16 December 2026: "Could you please work on a task so that the
stories that are actually not about Ethereum are ensured to be at the
very bottom of rejected? Or that those actually are not considered for
grouping, so that we can just spare the work? Because then we can keep
the wires and find the stories that are actually relevant, but just not
deal with all of the spam that's actually not Ethereum or crypto
adjacent." They wanted it as fast and as accurate as it can be, and asked
that the word list cover more than Ethereum's name: its layer 2s, its
protocols, its ecosystems and the words of the EVM.

What was measured on the code as it is. The judge names the other chain
a story is about, and `stories.Elsewhere` sends such a story to the foot
of Rejected. News that is not about any chain, a flaw in a web server,
a central bank's rate, a fintech's round, gets no chain, a score of 1,
and sits in Rejected among the score-1 stories of Ethereum, each one a
call to the language model first. In the report of 16 December 00:31,
280 of 1,314 items were not about crypto at all, labelled by hand, most
from ctxsec, bugbounty.wiki, signal-lab, theindustryspread and
openmarketnotes, and some posts of the people the user follows on X.

Every check below was tried on those labels, chosen on the briefs of
10 to 14 December, 677 items, and then run once on the two briefs after,
637 items. The data and scripts are in the project's files,
`off-topic/`. Counted are the items set aside of each kind.

| Check | Ethereum, set aside | other crypto, set aside | not crypto, set aside |
| --- | --- | --- | --- |
| words alone, briefs chosen on | 35 of 273 | 27 of 196 | 159 of 169 |
| words alone, briefs after | 13 of 173 | 7 of 339 | 100 of 111 |
| words, meaning and source, briefs chosen on | 0 of 273 | 0 of 196 | 109 of 169 |
| words, meaning and source, briefs after | 0 of 173 | 0 of 339 | 66 of 111 |
| the same without the source, briefs chosen on | 8 of 273 | 12 of 196 | 137 of 169 |
| the same without the source, briefs after | 2 of 173 | 3 of 339 | 85 of 111 |

Words alone lose posts in Ethereum's own words, ACDT calls, Lido grants,
"Hoodi was indeed goodi". Meaning alone, the embedding model's point of
an item asked what it is about, held against example sentences, lost a
few posts of the people the user follows, like the naming of Izar. Their
source vouches for those: without it 25 items about crypto would be set
aside. Grouping's own point, held to the examples as well, was tried
too. It set aside 9 items fewer and kept no item the topic did not, so
it is not used.

## Five simulations

### 1. Who may know about whom: the collection drops them

`internal/collect/` would drop an item not about crypto before it is
written. The collection knows nothing of the embedding model, which is
the engine's through `stories.Embed`, so it would need a second handle on
it, a boundary crossed upward from the edge of the chain. What is
dropped is gone, so a mistake can never be seen or undone, and the
sources' counts of what they gave would change meaning. Dropped.

### 2. What changes together: the judge answers it

The judge's answer gains a field, crypto or not, and a story not about
crypto goes below Elsewhere. One field in `judgeSchema`, one in
`Story`, `judgeVersion` raised. It costs a judgement per story, the work
the user wanted spared, and every story is judged again once. It is the
right place for what slips past a cheaper check, not for the check.

### 3. Where state lives: a mark on the item

`store.Item` gains a mark, written when the item is grouped. Items are
the collection's to write, and a mark on an item from grouping is a
second writer of items. A story set aside also needs a place in
Rejected, so the story would read the mark of its item anyway. A field
on the story, written by grouping, the one writer of what the model
made of a story, keeps one writer for each.

### 4. What runs together: items, inside grouping, in the same call

Grouping already asks the embedding model for a point of every item.
The check asks, in the same call, a second point of only the items that
name nothing of crypto, and once a run the points of the example
sentences. The engine stops writing the instruction itself and the one
who asks writes it, so one start of the server answers both tasks,
`stories.Meant`. `setAside(brief, meanings)` reads the brief and the
points and returns the items to set aside, a function with no model
that a test hands points it chose. They are left out of `Plan`, and made
stories of their own under the brief's hold after the stories `Plan`
made, so no ID is taken twice.

### 5. What is simplest: whole stories, after grouping

Group as now, then mark a new story nobody touched set aside when every
item in it fails every check, and look again when it gains an item. No
`plannedApart` and no `putAside`, and spam about one flaw is one story.
It spares only grouping, about 50 ms for 500 items, so what it gives up
in time is nothing. What it gives up is what the user asked for: grouping
joins whole themes, at 0.70, so a post on quantum computers ties to the
story of Ethereum's post-quantum work, the story is no longer wholly
set aside, and the post's words go to the judge and to Draft with it.
Kept out of grouping, an item not about crypto never joins a story about
crypto.

## What converges

Candidates 3 and 4 meet in one place: a function in
`internal/stories/` over the brief and the points grouping already
asks for, its answer a field on the story. 5 would be smaller, but lets
items not about crypto into stories about it. 1 is dropped because a
drop cannot be undone and the collection would reach the model. 2 is
kept for later, as the net for what slips through, not built now.

## The decision

```
internal/stories  Editor.group
  meaningsOf      one embedding call: points for grouping, topic points
                  for items with no crypto word, the examples once
  setAside        words, meaning, source
  plannedApart    Plan over the items not set aside
  putAside        after Plan's stories, each item set aside a story of
                  its own, Story.Aside
internal/stories  Editor.judge skips a story set aside until it is taken
                  into the brief or Queued, then judges it and clears Aside
internal/review   Rejected: the rest, then Elsewhere, then Aside
internal/store    Story.Aside, counted weak for its source
engine            Embed asks each text as it is given, its task in it
```

An item is set aside when it has no word of crypto, a strong word or
two weak ones, its point asked what it is about is not nearer the
crypto examples by more than 0.02, it has at least 12 words, and its
source does not vouch for it: a source vouches unless at least 3 of its
other items are in the brief and fewer than 70 % of them are about
crypto. Without the embedding model nothing is set aside. A reject, a
note or a split leave a story set aside as it is. An older build reads
a brief without the field: it groups nothing again and judges those
stories, so nothing is lost.

## What follows

It buys judgements: the stories wholly set aside on the briefs of the
report were 0 to 47 % of each brief's stories, 0 on 16 December, each a
call to the language model of a few seconds on the Mac. It costs one
more point for each item that names nothing of crypto, about a third of
the items, and 24 example sentences once an app run, in the call
grouping makes anyway.

It was wrong if the user finds Ethereum news at the foot of Rejected, or if
spam still crowds Rejected: the log line of each run says how many were
set aside, and the decision log says when the user takes one up, `aside` in
what was proposed. Items with a source of fewer than 4 items in a brief
are never set aside, so spam from a source that posts little passes to
the judge, which is where candidate 2 would come in.
