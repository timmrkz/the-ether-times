# A story of the user's own, added on Today

13 December 2026, for the post the user could not get into a brief.

## The problem

The user's message of 13 December 2026, 00:24 Berlin: "Yeah, let's work
on adding a story manually. And I think I just want to do this in the
detail page on today. […] Maybe there could just be like a little plus
or add thingy under every list. And then I could basically just get a
node pad or like a node field with dictation. And I would just treat it
as a prompt. I would paste stuff in there. I would talk into it. And
then I could basically just draft it and get the 4 simulations for it.
And all of the links in there should then be investigated whether they
should be treated as sources, so that those sources end up in the
suggestions if they make sense."

What started it: a post on X about staking that the user wanted in a
brief, which no source of the app had read. The four are read as the
four drafts Settings asks for, which the thread said to the user: a
simulation votes on what the model found, and a story the user wrote is
picked already.

The canvas of 12 December 2026 drew three places for the control. The
one built while his pick waits is a New story row at the end of the
card of Brief and of Undecided, his "under every list" but Rejected.

Read from the code on main at dbd5d00:

- A story is `store.Story` in the brief's file, its items `Items`, ids
  of items the collection wrote. Every reader of a story, the list, the
  pane, the brief's links, the checks, the search for sources, starts
  from its items.
- `internal/review/` is the one writer of a story's state and note.
  Every act is a line of the decision log, and Undo and Redo read a
  story's state back from the line, `mark{State, At}`.
- `stories.Editor.Redraft` drafts any story with the note as what to
  change, and reads the pages the note links to, see [the pages a note links to](2026-12-12-the-pages-a-note-links-to.md). The background
  drafting drafts every story in the brief that has none.
- The judging judges every story with no judgement after a collection.
- `internal/discover/` finds where the stories of the last month began,
  from their items. A note's links are read by nothing but Draft.

## Five simulations

### 1. Where state lives: a mark on the one story

`store.Story` gains a mark, `Own`. Such a story has no items, its note is its
prompt, and its links are its sources, worked out from the note each
time they are read, `stories.NoteLinks`. Review adds it, `review.Add`,
as an act of the log like any other, and Undo takes it back to a state
of no list, `store.StateRemoved`, so Redo finds its drafts and note
again. The judging, the votes and the background drafting leave it out,
the user's Draft drafts it.

- Layers: none new. The store holds a mark and a state, review writes
  them, the stories read them, the brief and the view read its links.
- Names that cross: `Story.Own`, `StateRemoved`, `ActAddStory`,
  `review.Add`, `review.Leave`, `stories.ErrNothingYet`, `Row.Own`,
  and two bindings, `AddStory` and `LeaveStory`. 9.
- Next changes: the note's links as suggested sources read the same
  `NoteLinks` in discover, and touch nothing here. A story of the
  user's own with an item, a post the app did read, would be the same
  story with an item.
- Cost: a few lines in five packages, no new file in the app's folder.

### 2. What changes together: the note's links become items

Add writes an item for each link of the note, of a kind `page`, so
every reader of a story works as it does today.

- Layers: review would write items, which only the collection does.
- Names that cross: a kind of item with no source, a writer of items in
  review, a rule of when a changed note adds or takes away items. 6.
- Next changes: every edit of the note writes items again. An item kept
  60 days, then dropped, takes the story's sources with it. The search
  for sources would read the user's links as items a source gave, so a
  story the user wrote would count as one the app found.
- Cost: a second writer of items, which the architecture names one of.
  Dropped for that.

### 3. Who may know about whom: a list of its own

The brief gains `Own []Story`, a list beside its stories, read by
Today as a fourth group.

- Layers: the same, with a second kind of story.
- Names that cross: a list on the brief, a group, every reader of
  stories asked to read two lists, the order, the votes, the email. 10
  or more.
- Next changes: every new rule of a story is written twice.
- Cost: a copy of a primitive, which the engineering rules forbid. One
  story, with a field where two uses differ.

### 4. What runs together: the collection writes the note's links

The collection, still the one writer of items, writes an item for each
link of the note at once, read through `collect.Looker`, which reads a
note's links already, and the story is made of them.

- Layers: the collection over the page reader, review asking it.
- Names that cross: a call of review into the collection, a source
  named for the user, a rule of when a changed note writes items. 4.
- Next changes: every reader of a story works unchanged. But the user's
  links count as items the app found, so the search for sources reads a
  story they wrote as one a source of theirs started, and items go after
  60 days, taking the story's sources with them.
- Cost: a page read on every add and every edit of the note, which
  Draft reads anyway. Dropped for the count of where stories start.

### 5. What a test has to build: only the interface holds it

The pane keeps the note as a prompt and calls Draft on nothing until a
first draft comes, then the Go side writes the story with its drafts.

- Layers: the interface holding a story that the store does not.
- Names that cross: a binding that writes a story and its drafts at
  once. 2.
- Next changes: a restart loses what was typed, Undo cannot reach it,
  and the interface holds a rule of a story, which it never may.
- Cost: few lines, but state outside the store. Dropped.

## What converges

The first, second, fourth and fifth keep one story. The first, second,
third and fourth keep review the writer of an act on Today. Every
simulation drafts from the note through `Redraft`, as Draft already
reads its links. Kept: a mark on the one story, review its writer, the
stories its drafter, its links worked out from its note and never
written as items. The second and fourth need items, and both are
dropped: the second for a second writer of them, the fourth because
the user's links would count as starts the app found.

Kept after the review: the mark is the story's ID, `own-` and twelve
hex digits, read by `Story.Own`, not a field of its own. An older
build, which the user runs whenever Updates follows another pull
request, writes the brief whole with the fields it knows, so a field
would be lost there and the story read back as one with no items to
judge and draft from nothing. Every build keeps the ID.

Kept from the fifth: a story added and left with nothing in it goes
again, because an empty row with no headline is a row the user has to
remove by hand. `review.Leave` takes back its add, an undo in the log
like Z, wherever its add stands, while no later act names the story.

## The decision

```
interface   Today: New story row, C and Cmd N, the pane's note as prompt
   |
app         AddStory, LeaveStory, Redraft as before
   |
review      Add, Leave, Undo and Redo of add_story, Story's links from the note
   |
stories     Redraft drafts it from the note, judging and votes leave it out
brief       its links are its note's links
   |
store       Story.Own, StateRemoved, ActAddStory
```

## What follows

- Costs: one state in the brief's file and a prefix of an ID. An older
  build, after going back on Updates, knows neither: it shows such a
  story under Undecided, a removed one too, its judging asks about a
  story with no items, and its drafting drafts one in the brief from
  nothing. Back on this build, the story is the user's own again.
- Buys: any post, read or not, in a brief in a few seconds, with the
  four drafts and the user's own words.
- Remove, on the pane of a story of the user's own in place of Reject,
  takes it away to `StateRemoved` as an act of its own, `remove_story`,
  since a story they wrote is no verdict on what the app found.
- The links of a note as suggested sources are the next change, in
  `internal/discover/`, after the engine's pull request on it merges.
- It was wrong if the user's story needs the judging after all, for
  example to be placed in a section by the model.
