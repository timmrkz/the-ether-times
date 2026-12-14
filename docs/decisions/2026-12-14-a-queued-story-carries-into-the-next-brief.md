# A queued story carries into the next brief

14 December 2026, for the good stories that miss a brief and were lost.

## The problem

The user's message of 14 December 2026, 16:45 Berlin: "are stories that
don't make it into the brief today, but that are potentially good for
tomorrow as well, suggested for the next brief tomorrow? […] I feel like
there are sometimes a couple of good stories that could be just taken
the next day in order to build the pipeline."

And at 16:54, the design he chose: "replace the undecided column with
the queued column […] queue as a shortcut, and then in the buttons in
the detail page, queue, reject, draft, done in that order. And queue
would basically just put it into the queued tab so that it stays there
when the new day comes and the new collection for the new day happens
[…] the entire rejected list should maybe just be sorted by whatever
score is used underneath. So that the undecided stories that are now
judged as being undecided just end up at the top of rejected." He tried
the canvas and said to build it, at 17:22.

Read from the code on main at 8f2e78f:

- A brief stays open until it goes out, `Store.OpenBrief`. The first
  collection after that starts a new brief, whose window starts where
  the last one ended.
- The collection skips every item seen in the last 60 days,
  `Store.ItemIDs` and `collect.Kept`, so the items of an unpicked story
  are never read in again.
- An earlier brief is only read, `ErrEarlier`, so nothing in it can be
  taken into the newest.
- Only a dashboard's finding comes back, `collect.carry`: its item, not
  its story, in up to seven briefs, grouped and judged again.
- A story's ID is a hash of its first item's link, so the same news
  keeps one ID across briefs, `stories.StoryID`.
- Grouping only places items that are in no story, `stories.Plan`, so a
  story already in a brief keeps what it has, and new items of the same
  news join it.
- One writer for each part of a brief: its items the collection, what
  the model said the stories package, a story's state and note review,
  see the comment of `internal/store/store.go`.
- Undecided held the votes' close calls, `DefaultOpen`, and the stories
  put there by hand, `StateUndecided`. Rejected held the rest, those
  the user rejected first, newest first.

## Five simulations

### 1. Who may know about whom: the store starts a brief with them

`Store.OpenBrief`, as it makes a new brief, copies into it every story
of the brief before whose state is queued, whole, with the items it
has. Nothing above the store learns of a carry, it finds the stories in
the brief like any other. The state is the store's already.

- Layers: none new. Review sets the state, the store reads it when it
  starts a brief.
- Names that cross: `store.StateQueued`, `review.GroupQueued`,
  `review.Queue`, `store.ActQueue`, a binding `Queue`. 5.
- Next changes: a limit on how long a story stays queued is one line in
  the store. Carrying something else, a note on the brief, is the same
  place.
- Cost: one pull request, about 40 lines of store, the rest a rename.

### 2. What changes together: the collection's carry takes stories too

`collect.carry` already offers the findings of the last briefs again.
It would also copy the queued stories with their items, since both are
what a brief that went out did not use.

- Layers: none new, but the collection writes stories, which only
  review and the stories package write today.
- Names that cross: the same 5, and the collection reads
  `review.Group` or the state.
- Next changes: every change to what a story is, a new field of the user's,
  must be known to the collection, which otherwise knows only items.
- Cost: as 1, and a writer rule broken.

### 3. Where state lives: a queue of its own

`queue.json` in the app's folder holds the queued stories, each with
its items, apart from any brief. Today shows Queued from the queue and
the rest from the brief. Taking one in moves it into the brief.

- Layers: a new home for state, and every reader of a story, the pane,
  Draft, the checks, the email, the search for sources, would read two.
- Names that cross: a queue type, its file, `Store.Queue`, a binding
  for each act, and a group read from somewhere else. More than 10.
- Next changes: every new reader of a story must know of the queue.
- Cost: several pull requests, and a story in two homes waiting for the
  day they disagree.

### 4. What runs together: the editor brings them in

`stories.Editor.Run`, which runs right after each collection and reads
the earlier briefs already, copies the queued stories of the brief
before in, before it groups.

- Layers: none new. The stories package writes a state and a note,
  which only review writes.
- Names that cross: the same 5, and the editor reads the state.
- Next changes: a run stopped before the editor leaves a brief without
  its queued stories until the next run, so Today shows them missing.
- Cost: as 1, a writer rule broken and an order to keep.

### 5. What a test has to build: whatever needs least to prove it

The test that matters: a brief with a queued story goes out, a
collection starts the next one, and the story is there, in Queued, with
its note and drafts, and new items of its news join it. With 1 that is
a store in memory and two calls, `OpenBrief` before and after the
brief is out. With 2 and 4 it needs a collector or an editor and their
stand-ins. With 3 it needs the queue and Today.

## What converges

Four of the five keep the story where every story is, in the brief, and
carry it whole with the items it has, so its note, its drafts and the
user's own wording come along and grouping joins new news to it. Three
of them, 1, 2 and 4, make the copy when the new brief starts. Only 1
copies it in the place that owns the brief's file and breaks no writer
rule, and its test is the smallest. The queue of its own, 3, is
dropped: two homes for one story.

What the rest decides, the same in all five:

- Queued is a state the user gives, `StateQueued`, as Undecided by hand was.
  A story in the newest brief that was put in Undecided by hand is read
  as queued. An older build reads `queued` as a state it does not know,
  which its `Group` puts in Undecided, so going back on Updates loses
  nothing.
- The votes never move a queued story. It stays until the user takes it in,
  marks it done, rejects it or queues it again to take the queue back.
- Rejected is every story outside the brief and the queue, in score
  order: the share of editors that picked it, their place for it, then
  the judge's score. A story the user rejects takes its place by score, not
  the top. Rejected keeps no hand order, since its order is the score.
  Brief and Queued keep theirs.
- What the votes leave open still fills the brief to the count in
  Settings first, `stories.fill`, as before.
- Find sources looks at the stories in the brief and in Queued of a
  brief that did not go out, as it looked at Undecided.

## The decision

The store carries a queued story whole into the next brief, as it
starts that brief.

```
interface   Today: the Queued tab, Queue in the pane, Q, a drop on Queued
   |
bindings    EtherTimes.Queue
   |
review      Queue, an act of the log. Group: brief, queued, or rejected in score order
   |
store       StateQueued. OpenBrief starts a brief with the queued stories of the one before
```

The store's comment gains the writer: the stories a new brief starts
with, only the store, as it starts it.

## What follows

- It costs a rename of Undecided through Today, review and the walk,
  and about 40 lines in the store.
- It buys a story kept for as many briefs as the user wants, with all
  the work on it, and a Rejected list that reads from best to worst.
- A queued story ages: its items keep their days, and the judge reads
  them as the news of then. Nothing ends a queue but the user.
- It would be wrong if the user finds stories in Queued he did not put
  there, or misses a close call he used to see in Undecided. The second
  is the top of Rejected now.
