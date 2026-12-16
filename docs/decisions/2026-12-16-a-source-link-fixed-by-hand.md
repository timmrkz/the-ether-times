# A source's link fixed by hand is the item's own link

16 December 2026, for a story whose source link scrolled to a reply.

## The problem

The user, 15 December 2026, 23:23 Berlin: a story's source link must be
fixable on the story pane, and the real source added by hand. A forum
link scrolled the page down to a reply. On 16 December he chose how:
the pencil on the main pill, or Cmd+K, edits the main source's link in
place, "I only want the canonical source to be edited". A link on the
same source fixes it. A link from another source is the real source,
made the main one, and the old one stays second.

Read from the code on main at f89e298:

- A brief's items are written by the collection alone, said in
  `internal/store/store.go` and in the row of `internal/collect/`.
- An item's link is read by eleven packages: the email and its credits
  (`internal/brief`), the pane and Open (`internal/review`,
  `cmd/ethertimes-app`), grouping, judging and drafting
  (`internal/stories`), research (`internal/research`), finding sources
  (`internal/discover`) and the checks of the links before Publish.
- A walk of the kind `site` moves a finding's link when the site gives
  it another, `collect.moved`. No other source changes an item's link.
- The main source is `Story.Main`, an item's ID, written by
  `internal/review` (SetMain).

## Five simulations

**1. Who may know about whom: the item's own link.** `review` writes the
link onto the item, marks it `Item.Fixed`, and adds an item of the kind
`page` for a link from another source. The collection leaves a fixed
item's link alone. Every reader of a link reads the fixed one with no
change. One field crosses into the store, one check into the
collection. One pull request.

**2. What changes together: a link kept on the story over its item.**
`Story.Links`, item ID to link, and `Story.Added`, links of its own, as
a story of the user's own keeps its note's links. The items stay the
collection's. Every one of the eleven readers learns to ask the story
first, or reads the wrong link: research would read the scrolled page,
grouping would join by the old one. The next reader added forgets it.

**3. Where state lives: a file of fixes.** `fixes.json` beside the
brief, read over the items as the brief is opened. Items stay the
collection's on disk, but a new home for state, a second write for
every act, and the same eleven readers depend on the merge being done
before them.

**4. What runs together: the collection fixes it.** The pane hands the
link to `collect`, which writes the item as the one writer, through a
call of its own. The act and its undo still belong to `review`, so the
undo would call the collection back. Two owners of one act.

**5. What a test has to build: the note's links.** The link is put in
the story's note, and the note's links become its sources, as for a
story of the user's own. Nothing new in the store, but the note is
words the user writes to steer Draft, and a link in it changes what
Draft is told. It also cannot fix the main source's own link.

## What converges

Three of the five (1, 4, 5) keep the link where its readers already
look, the item, and four (1, 2, 3, 5) keep the act and its undo in
`review` with every other act. Only 2 and 3 keep the items the
collection's alone, and both pay for it in every reader.

## The decision

Simulation 1. `internal/review` writes an item's link, and adds an item
of the kind `page`, only by the user's hand, through its marks, so Z and
Redo, after a restart too, take it back. `Item.Fixed` says the link was
the user's, and the collection never moves it. The collection stays the
one writer of what was collected.

```
window: Story.svelte, the pencil and the field
  review.FixLink (act, marks, Undo)
    store.Item.Fixed, Story.Main
      collect: leaves a Fixed link as it is
```

## What follows

It costs a second writer of items, said in `store.go` and in the rows
of `internal/collect/` and `internal/review/` in ARCHITECTURE.md. It
buys a fixed link every reader follows with no change. It would be
wrong if a reader had to tell a link given by hand from one collected:
then `Fixed` is read there, or simulation 2 is the better home.
