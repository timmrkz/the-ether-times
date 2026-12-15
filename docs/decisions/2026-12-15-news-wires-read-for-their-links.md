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

## Five simulations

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

## What converges

Simulations 1, 4 and 5 agree that a wire is read by the collection
like any source and that its links reach Find sources through
`Candidates`, the one path from a link to a suggestion. 2 and 3 show
what not to do: a second field that shadows the state, and model time
spent on what nobody reads. 1 is the one where every part keeps its
one job.

## The decision

- The state is called wire, the user's own word for these sites.
  Research already calls a link it may read a lead, `store.Lead`, so
  one name stays one thing.

- `store.Wire` is a state of a source's life. `Due` takes it, so a
  wire is collected and its health shows as any source's does. On
  Sources a wire offers Bring back, and its trash can removes it.
- `Data.Age` moves a source the weak-story rule takes to `Wire` when
  it is of a free kind and, in at least half of its judged stories
  since its state began, an item of it links to a site other than its
  own. Otherwise it retires it, as before. A paid kind, X, never
  becomes a wire: a wire is read at every Collect and is never in a
  brief, so it would cost money that no brief shows, and the user
  chose on 15 December 2026 that the rule holds for the X accounts
  they picked, with no exception. Its why says how many of its stories
  were weak and that its links are followed. Whether an item links out
  is kept in the index of its brief, `Judged.Out`, cut from the link's
  text rather than parsed, since the index is made on every brief
  written or read.
- The collection marks each item it writes from a wire, `Item.Wire`.
  Grouping leaves such an item in no story, and nothing measures its
  meaning. An item keeps its mark, so a wire brought back makes
  stories of what it gives from then on, not of what it gave before.
- `Candidates` counts every link of a wire's item in a brief of the
  last 30 days, sent or not, once per item, at weight 1, which is
  half of a link from a story the user took in. What only wires point
  at needs two of their items, `WireItems`, so one wire's aside is no
  trail. The suggestion's why says "Linked from N wire items".
- A feed's item keeps the links of its article that lead off its site,
  at most 20, `sources.LinksOut`. Until now a feed's item kept no link
  at all: the user's report of 15 December 2026 had none in 1,000 items
  of feeds, though mempoolbrief, crypto-economy and coinaconda give
  whole articles. Links to the site's own pages, its tags and other
  posts, are left out, so they tie none of its posts together. Every
  feed gains them, so a primary blog's links now point Find sources at
  what it cites, and tie its posts to the stories that link the same.
- The model still reads every site before it is suggested, so a link
  from one wire to another is passed over.
- Sources has a Wires tab beside Retired, with the why, since when,
  and Bring back, which puts the source on probation. The user picks
  nothing per source: the rule decides at each Collect and Find
  sources, and Bring back is the one switch.
- A source the user paused keeps its pause. Resumed, it is judged by
  its stories since its state began, so a news wire with enough weak
  stories becomes a wire at the next Collect.

## What follows

- A wire never leaves by itself. A wire whose links lead to nothing new
  is read for nothing, and the count of what it led to, by source,
  would show it. Not before the counts show it matters.
- The user can not make a source a wire by hand. The rule does it, and
  a source the user wants read as stories is brought back.
- The collection does not read what a wire's links lead to, since its
  items make no story, so they leave a collection's 120 links to the
  sources that make stories. The model reads the linked pages only in
  Find sources.
