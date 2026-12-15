# News wires read for their links

15 December 2026, after
[the weak-story rule of Find sources](2026-12-11-finding-new-sources.md),
which retires a source whose stories are mostly weak.

## The problem

What the user asked, 15 December 2026:

- "If we are not looking into those outlets, then how are we supposed
  to find the bottom of those news? How are we then supposed to find
  the sources behind them?"
- "I want the trail without the noise."
- "How are we then flipping a switch there? Is this just a button? Or
  can this be automatically identified? Do I have to make a pick on
  every source?"

A news wire, a site that retells what others published first, is
noise on Today: of the 1,277 items of the user's last five briefs, one
item of a wire in 26 reached a brief, one of a primary source in 8.
But a wire's articles link to where the news started, and some of those
places the app does not read yet. The weak-story rule now retires a
wire, so the links are lost with the noise.

What the code at c580807 does and does not do:

- `Data.Age` retires a source with at least `WeakStories` judged
  stories since its state began, more than half of them weak, see
  `Story.Weak`.
- `discover.Candidates` counts the links of items only in stories of
  briefs that went out, so a wire's links count only when one of its
  stories was taken into a brief, which is rare by the definition of a
  wire.
- Find sources has the model read every site before it suggests it,
  `FitAsk`, so a link to another wire is not suggested as a start.

## Five simulations, and a sixth

Each works the change through from one principle of its own, see
Changing the architecture in [ARCHITECTURE.md](../ARCHITECTURE.md).

### 1. One primitive per thing: a state of a source's life

A source's life is its `State`: suggested, probation, active, retired,
paused. A wire is one more: it is read at every Collect, so `Due` takes
it, and its items are marked as a wire's when the collection writes
them, `Item.Wire`. Grouping leaves a wire's items in no story, so the
judge, the drafts and Today never see them. `Candidates` counts their
links over the same 30 days as a brief's. `Age` moves a weak source to
wire instead of retired when its items link out, and `Bring back`
moves a wire to probation, as it does a retired source. Sources shows
wires on a tab of their own. One field changes meaning, none is added
to `Source`.

### 2. What changes together: a role beside the state

A source has a state and a role, `Role: "wire"`. A wire on probation,
or active, means nothing, since a wire's items make no stories and
probation counts stories. So the role takes the state's place in every
check, and every check of a state also has to ask the role. Two fields
that move together are one field. Rejected.

### 3. Judge by the item, not the source

Every item still makes a story. The judge gives a story of a wire a
verdict of its own, "retold", and Today hides it while its links are
counted. It is the most exact: a wire's rare first-hand article would
still reach Today. But the judge reads every wire item, 288 of
mempoolbrief's alone in five briefs, minutes of the model on the
user's Mac on each Collect, for stories nobody sees. Rejected for what
it costs on the path the user waits on.

### 4. Where state lives: a list of wires that Find sources reads itself

The wires are a list in Settings. Find sources reads their pages
itself at each run and follows their links. Nothing changes in
collecting or grouping. But it is a second reader of feeds beside
`internal/collect`, the one writer of items, with its own cursors and
its own failures, and what it read is gone after the run, so a link
that two runs saw counts once. Rejected: one primitive per thing.

### 5. Keep nothing that is not shown: links, not items

The collection reads a wire's feed but keeps only the sites its items
link to, a tally on the source, and no item. A brief is smaller by
what a wire gave, up to 100 KB in a day of mempoolbrief. But the
tally is a second kind of state the collection writes, the report
shows nothing of what a wire gave, and `Candidates` gets a second input
of its own, where the first is the brief's items. Rejected for now. If
the size of a brief comes to matter, a wire's item texts can be
dropped first, the way an item's text is after 60 days.

### 6. The simplest rule: every weak free source is a wire

The review of the pull request asked for the smallest rule. Rather than
measure, at the moment a source turns weak, whether its items link out,
every weak source of a free kind becomes a wire, and a wire is judged
afterwards by what it does: one whose `WireItems` items or more since it
became one linked to no other site is retired, since it leads nowhere.
Nothing about a story's links is kept for the rule, only whether each
item links out, and a source whose feed gave no links before feeds kept
them is not retired for that. Taken, see below, with a button for the
user beside it.

## What converges

Simulations 1, 4 and 5 agree that a wire is read by the collection
like any source and that its links reach Find sources through
`Candidates`, the one path from a link to a suggestion. 2 and 3 show
what not to do: a second field that shadows the state, and model time
spent on what nobody reads. 1 is the one where every part keeps its
one job, and 6 is the smallest rule for when it applies.

## The decision

- The state is called wire, the user's own word for these sites.
  Research already calls a link it may read a lead, `store.Lead`, so
  one name stays one thing.

- `store.Wire` is a state of a source's life. `Due` takes it, so a
  wire is collected and its health shows as any source's does. On
  Sources a wire offers Bring back, and its trash can removes it.
- `Data.Age` moves a source the weak-story rule takes to `Wire` when
  it is of a free kind, and retires it otherwise, as before. A paid
  kind, X, never becomes a wire: a wire is read at every Collect and
  is never in a brief, so it would cost money that no brief shows, and
  the user chose on 15 December 2026 that the rule holds for the X
  accounts they picked, with no exception. Its why says how many of its
  stories were weak and that its links are followed.
- A wire whose `WireItems` items, 20, or more since it became one
  linked to no other site is retired, since it leads nowhere. Whether
  an item links out is kept in the index of its brief, cut from the
  link's text rather than parsed, since the index is made on every
  brief written or read, and `Store.Judged` gives each source's items
  with it, `SourceCount.Gave`.
- Every source the user has taken in that is not a wire offers Wire on
  its row, the mark of a link, which makes it a wire at once, paused or
  retired too, and Undo takes it back. The answer to "Is this just a
  button?" is both: the rule decides by itself, and the button is
  there for a source the user already knows is a wire, like the ones
  they paused.
- The collection marks each item it writes from a wire, `Item.Wire`.
  Grouping leaves such an item in no story, and nothing measures its
  meaning. An item keeps its mark, so a wire brought back makes
  stories of what it gives from then on, not of what it gave before.
- `Candidates` counts every link of a wire's item in a brief of the
  last 30 days, sent or not, once per item, at weight 1, which is
  half of a link from a story the user took in. What only wires point
  at needs two of their items, so one wire's aside is no trail. A link
  to a site that retells news, `sources.Retellers`, counts for nothing,
  as it does in a story. The suggestion's why says "Linked from N wire
  items".
- A feed's item keeps the links of its article that lead off its site,
  at most 20, `sources.LinksOut`. Until now a feed's item kept no link
  at all: the user's report of 15 December 2026 had none in 719 items
  of feeds, though mempoolbrief, crypto-economy and coinaconda give
  whole articles. Links to the site's own pages, its tags and other
  posts, are left out, so they tie none of its posts together. An
  article with more than three links is a roundup, like a weekly
  digest, and ties stories by none of them, so one roundup does not
  join every story it lists into one. Every
  feed gains them, so a primary blog's links now point Find sources at
  what it cites, and tie its posts to the stories that link the same.
- The model still reads every site before it is suggested, so a link
  from one wire to another is passed over.
- Sources keeps wires apart, as the user asked on 16 December 2026,
  since they mean something else: its first tab, once All, is Sources,
  what is read for stories, and Wires holds the wires, with the same
  columns, since a wire is read as any source is. Why it is a wire and
  since when are behind its Health. The mark of a link makes a source a
  wire, and the same mark crossed out on a wire reads it for stories
  again, on probation. The user picks nothing per source: the rule
  decides at each Collect and Find sources, and the two marks are the
  switch by hand.
- A source the user paused keeps its pause. Resumed, it is judged by
  its stories since its state began, so a news wire with enough weak
  stories becomes a wire at the next Collect.

- Find sources no longer asks GitHub for the other repositories of a
  team the app reads. The user's report of 16 December 2026 had six such
  suggestions of eight: test suites, libraries and a Stellar project,
  none of them news, and they chose to stop them. A client's news is in
  its main repository's releases, which the app reads.

## What follows

- The count of what a wire's links led to, by source, would show which
  wires earn their reading. Not before the counts show it matters.
- The collection does not read what a wire's links lead to, since its
  items make no story, so they leave a collection's 120 links to the
  sources that make stories. The model reads the linked pages only in
  Find sources.
- A feed's links now start the collection's follows of GitHub links,
  up to three an article, from the same 120.
