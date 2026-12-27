# Stories of different days are connected by hand

27 December 2026.

## The problem

[A story says which earlier ones it goes on from](2026-12-27-a-story-goes-on.md),
and the app gets that wrong both ways. The user asked: "What's the interface for me
in order to either connect stories that are connected, but the app does not recognize
that itself, and then the inverse. Me breaking up a story that the app thought was
connected, because both situations will happen."

Of 148 stories of 10 to 27 December 2026, read by one reader, the session, 37 pairs
are one story going on, and the app's rule finds 13 of them.

On the first mockup they asked three more things. How to add a story in between two
that are connected. That a story taken out goes everywhere, also on a day that was
sent, whose log has to show the same. And that a sent story's page stays as it was.

So a brief that went out has to show what was said after it went out. Today no act
changes such a brief, and that rule should stand.

## Five simulations

### 1. Where state lives and how long: on the later story, in its brief

The later story keeps the earlier ones it was tied to by hand, beside what research
found.

- Layers: only the review and the brief, no new home.
- What moves: Undo, a removed brief, a queued story, all as for any act.
- Next changes: a story in between needs the user to undo one tie and make two.
- Cost: a story connected from a sent day would have to change the sent brief, and
  what a day shows depends on which of the two it was said on.

### 2. Who may know about whom: every story keeps its whole group

- Layers: the review writes the same list into every brief of the group.
- What moves: opening a story reads one file.
- Next changes: each act writes as many files as the group has days, and one that
  fails halfway leaves two truths.
- Cost: a sent brief is written again, and the list is held in as many copies as it
  has days.

### 3. One home: a file of groups, which research writes too

- Layers: the store holds groups with an ID, the review and the research both change
  them.
- What moves: what the app shows and what is kept are the same thing.
- Next changes: a better rule for the app's own ties cannot take back what an older
  one wrote, since a group does not say who put a story in it.
- Cost: Undo of a research would have to take its part out of a group others changed
  since, and what is kept today has to be moved over.

### 4. What is kept once: the decision log is read as the state

The log has every connect and disconnect already.

- Layers: nothing new is kept.
- What moves: groups are folded from the log each time the app starts.
- Next changes: the log's shape becomes the app's, so no line of it can ever change
  its meaning.
- Cost: the log is what was done, and nothing else in the app stands on reading it
  whole to know how things are.

### 5. What changes for one reason: what was said apart from what was found

Research keeps what it found with its story, as now. What the user said is kept as
pairs of stories, one or apart. The groups are worked out from both when they are
needed.

- Layers: the store keeps pairs, the review works out the groups, the interface shows
  what it is told.
- What moves: no brief is written. Undo puts the pair back to what it was.
- Next changes: a better rule for the app's ties changes what research finds, and
  what the user said stands over it untouched.
- Cost: opening a story reads what every brief told, which each brief's index holds.

## What converges

- **A group, not a chain.** The day gives each story its place, so one in between is
  connected with either neighbour. In 2, 3, 4 and 5.
- **No sent brief is written.** In 3, 4 and 5.
- **What the user said is told apart from what the app found**, or neither can be put
  right. In 1, 4 and 5.

## The decision

The fifth.

```
frontend/src/components/   ResearchLine, the days, the trash can and the plus.
                           Connect, the search over the pane
internal/review/           running.go, the groups, Connect, Disconnect
internal/store/            Data.Connected, the pairs. Told, what each brief told
internal/research/         Continues, and the ten closest it looked at
```

- **What the user said is worked in first**, then what research found, from the oldest
  brief on, and never so that two stories they said are apart end up as one.
- **Taking a story out** says it is apart from each of the others and ties those to
  each other, since it may have been what joined them.
- **The story open can be the one taken out.** A wrong tie is met on the page of the
  story that does not belong, and taking the others out there, one by one, would break
  what is right among them.
- **Another story of the same day** in the group is named on every day but its own, since
  it is no day before or after.
- **Connecting** takes back every "apart" between the two groups.
- **In `ethertimes.json`**, not a file of its own: an older build keeps what it does not
  know there, `store.Newer`, and one lock holds it.
- **By the story's ID**, which it keeps when it waits in Queued for the next brief, so
  what was said goes with it. One merged into another counts as that one.
- **Undo works on every brief for these two acts**, and only when one is the last act
  there, since neither changes a brief. Each brief has its own Undo, as before, so a
  story connected on a day is taken back on that day. What then holds of two stories is
  what the last act still standing said of them, read from the log, so two acts of two
  days are taken back in any order.
- **The act says how the app had seen the two**: tied by it or not, their place among
  the ten closest, how close, and whether a name is shared. So what the app misses can
  be counted and learned from by a tool outside it.
- **A connection says one running story, never the same actor.** Two thefts by two
  groups can be one running story. No fact of one story reaches the drafts of the
  other by it.

## What follows

- A sent story's page is the one it had, every draft, its note and its log, with
  nothing to press but the connecting. It showed the wording that went out alone
  before.
- A story with drafts and no research has the line too, saying no runs, since its foot
  is where a story is connected.
- It does not yet keep an old number from being told again as new, which the user asked
  for on the same day. Research picks the earlier stories it reads by how close they are,
  `research.Related`, and does not look at what is connected. Reading those first is its
  own change.
- Opening a story reads what every brief told, about 0.1 ms with 30 briefs,
  `BenchmarkStoryOfThirtyBriefs`.
- It was wrong if the user still connects by hand most stories that go on. Then the
  app's own rule is what has to change, and the acts say how.
