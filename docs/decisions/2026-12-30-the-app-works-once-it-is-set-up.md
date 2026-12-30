# The app works once it is set up

30 December 2026.

## The problem

The user, 30 December 2026: "can I then please have the check in the app that
collect can only run and that the app can only work if everything is set up
correctly?" And, with a picture of Settings where the reading model was
missing: "the settings page knows that something is wrong, but the warning or
the error does not translate into the sidebar".

They had made the brief of the day on a build that reads with a new model,
which was not on their Mac. Research went on without it, a line in Settings
said so, and nothing else did.

The verdict on each part was made where its row is drawn: the models in
`standing.ts`, the places under Publish to and the keys in
`Settings.svelte`. So whatever else wants to know has to judge again, and the
next row is one more nobody else hears of. How it looks is the user's pick,
from mockups. What has to be decided here is who judges, and where work is
kept from starting.

## Five simulations

### 1. Who may know about whom: Go judges it all in one place

One file of the app's Go side, which sees the engine, the keys, the sources
and the settings together, works out what is missing, each with a severity,
its words and its row. It tells the window on one event.

- Layers: unchanged. One event, one binding, one type of six fields.
- What moves: the verdicts on keys and places leave the interface.
- Next changes: a new model is a line there, and its row, the dot and the
  buttons follow.
- Cost: about 250 lines. Work has to ask it before it starts.

### 2. The least that changes: Settings tells the sidebar

Settings already knows. A store in the window collects what its rows warn
about, and the dot and Collect read the store.

- Layers: unchanged, all in the window.
- Next changes: every row has to remember to tell.
- What fails: the store is empty until Settings was opened once, and the Go
  side starts work by itself, after an act, a Relaunch or a Collect, with no
  window asked. The user's case would have passed.

### 3. Where it fails: each part refuses its own work

Research refuses without the reading model, grouping without the embedding
model, the readers without their keys, each with an error that says so.

- Layers: right, each part knows what it needs.
- Next changes: a new part brings its own refusal.
- What fails: it is known only once the work has begun. A Collect that spent
  money on X and then found no embedding model is what the user wants to
  never see.

### 4. The data: what is missing is a file

What is set up is kept in `ethertimes.json`, written by whatever sets a part
up, and read by all.

- What fails: a model removed in Finder and a key put into the environment
  change nothing in it. A second truth beside the disk drifts, and this was
  about two places that say different things.

### 5. One gate: work asks where its turn is given

Every research and draft takes a turn, `researchTurn`. The turn is not given
while something is missing, and what waits stays in line.

- What is good: one check, and what waited starts by itself.
- What fails: a Collect, Find after it and the check of typed words take no
  turn there. Stories would show as waiting in line for hours, which says
  that the app works. And the line is lost as the app closes, which is how
  llama-server comes back.

## The choice

The first, with what the fifth is good at: what waited starts by itself. So
that it survives a restart, a story taken in meanwhile is marked in its brief
with `Story.Resume`, the mark a Relaunch leaves on research it ended, rather
than in a line of its own.

The work asks at each start, `held`: Collect, Find, Research, Write, the
Laboratory, the research of stories taken in and of those that moved on, and
the work after an act. That is one call in eight places, against one gate
that would have to be built first. Work already running goes on, since the
model it uses is loaded.

**Red or amber.** Red is what a step of making the brief cannot run without:
llama-server, the language, the embedding and the reading model, the key of
Exa, and the key of X or Neynar while a source is read with it. Red stops all
work. Amber is what leaves every step running and only does less, like the
GitHub token, or what waits beside the brief, like the speech model or a
place to publish to. The session chose this line. One key missing stops the
free feeds too, since a brief from half the sources is what the user did not
want to make unknowingly, and pausing those sources is the way on.

## What would change this

If the user finds themselves kept from a brief by a source they do not miss,
the key of a source becomes amber, one word in `keyNeeds`.
