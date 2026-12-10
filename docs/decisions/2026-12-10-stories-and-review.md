# What the model makes of a story, and what the user makes of it

10 December 2026, for the spec's batch 2, Today.

## The problem

The user, 10 December 2026: "Please start a new agent for the next batch."
The next batch is the spec's batch 2, Today: "stories with links
normalised, grouping, covered and update, the judge, simulations with
lenses, votes, close calls and agreement, the list with accept, reject,
move and undo, notes with Dictate, keys". It is done when "item pairs
group as expected, yesterday's story comes back only as an update, votes
from fixed answers give the expected groups, bridge walks for every key
and every undo, 8 simulations on the user's Mac report their time."

Measured on main at 1503e86:

- `internal/store/briefs.go` already holds `Story`, `Simulation` and
  `Pick` inside `Brief`, with the fields the spec's data model names, and
  nothing fills them.
- `internal/store/decisions.go` holds the log, with `Append`, `Undo` and
  `Redo`, and the acts as constants. Only Sources writes to it today, in
  its bindings, `cmd/ethertimes-app/sources.go`.
- `internal/collect/` is the one writer of items. It knows nothing of
  stories.
- The engine loads llama-server and keeps it loaded, but the port took
  out the one place that asked it something, Frame Fairy's search. No
  code asks the model a question.
- Four kinds of work come after a collection: grouping, which asks the
  model only for a pair in between, judging, one question a story, the
  simulations, one long question each, and the votes, which ask nothing.
  the user's acts come at any time, while that work runs.

## Five simulations

### 1. What is true: the user's state only in the log

The model's fields stay in `brief.json`, and the user's acts live only in
`decisions.jsonl`. Nothing writes a story's state, place or note into
the brief: Today replays the log over the brief each time it is read,
and Undo is a line that drops an act from the replay.

- Layers: the app's Go side, then a review package that reads the log
  and the brief, then the store.
- Names that cross: the acts, the replay and the view of Today, about 12.
- Next changes: a draft's hand edit is one more kind of line to replay.
- Cost: every read of Today, so every key, replays the whole log, which
  grows by every act of every day, and the judge, the votes and
  publishing would each need the replay to know what the user decided.
  One home for the state, and no second copy to keep in step, is what it
  buys. Dropped for the replay on every key, but it names the price of
  the design chosen below: two homes, the brief and the log, which must
  never part. See What follows.

### 2. What changes together: one package for everything after a collection

One package, `internal/stories`, groups, judges, simulates, votes and
takes the user's acts with their undo.

- Layers: the app's Go side, then `internal/stories`, then the store and
  the engine.
- Names that cross: `stories.Model`, the question and the answer, and
  for the acts `Accept`, `Reject`, `Move`, `Note`, `Undo`, `Redo` and
  the view of Today, about 14.
- Next changes: batch 3's drafts and redraft are the model's again, and
  land here. Its hand edits are the user's, and land here too.
- Cost: one package with two writers of one story, the model's work and
  the user's, under one name. Who may change Default and who State is a rule
  only a reader of every function sees.

### 3. Where state lives: one writer per field of a story

The model's fields of a story, items, headline, section, score, why,
votes, default, covered, have one writer, `internal/stories`. the user's,
state, place in the brief and note, have another, `internal/review`,
which also writes his acts into the decision log.

- Layers: the app's Go side over both, both over the store, stories over
  the engine through an interface of its own.
- Names that cross: from stories `Model`, `Ask`, `Editor`, `Progress`,
  and the pure steps `Plan`, `Apply`, `Covers`, `Vote`, `Agree` for
  their tests. From review the acts and `Today`, the view. About 16.
- Next changes: drafts are the model's, in stories. Hand edits and
  redraft instructions are the user's, in review. Publishing is a third
  writer, of the brief's post and step, and gets a package of its own in
  batch 3.
- Cost: two packages, and one rule between them, that the brief's
  order is review's and the votes only add to it, see What converges.

### 4. What runs together: a job queue for the model's work

A queue in the app runs grouping, judging and simulating as jobs, as
Frame Fairy's queue ran a video's work.

- Layers: a queue in `cmd/ethertimes-app/` over the stories package.
- Names that cross: a job type and its states, about 8 more.
- Next changes: drafting is another kind of job.
- Cost: the queue was left out of the port on purpose. Only one chain
  runs after a collection, one step after the other, as the collection
  runs, and the collection runs on a goroutine of its own behind a
  recover. A queue for one chain is machinery. Dropped, the chain runs
  the way the collection does.

### 5. What a test has to build: pure steps, and the model as a function

Every step that decides something is a function of a brief and an
answer: `Plan` and `Apply` for grouping, `Covers`, the parsers of the
judge's and an editor's answers, `Vote`, and review's acts. The model is
`stories.Model`, a function a test writes in a line.

- Layers: as in 3.
- Names that cross: as in 3, plus nothing for the tests.
- Next changes: a fixture of answers is all a new rule's test needs.
- Cost: the model is asked outside the brief's lock, and its result put
  in after, so a step is split in two, plan and apply.

## What converges

- One writer per field of a story, from 3, which 2 had as a rule only a
  reader sees, and 5 needs, since a test of the votes must not need the
  log.
- The model behind a function type in stories, from 5. The engine
  answers it with `engine.Ask`, wired in the app.
- No queue, from 4. The chain after a collection runs as the collection
  does, and says how far it came through the same state.
- Ask outside the lock, write inside, from 5. The brief is written by
  `Store.UpdateBrief`, and a step that asks the model works on a copy and
  puts its result into the brief as it is by then, since a collection or
  the user may have changed it meanwhile.

One rule crosses the two writers: the order of the brief, `Brief.Order`,
belongs to review, since moving is the user's. After a vote stories adds the
stories newly picked to its end, and takes out those neither picked nor
accepted, and never reorders what is there, so a vote never moves a
story under the user's hand.

## The decision

```
cmd/ethertimes-app            bindings, the chain after a collection
  internal/review             the user's acts, their undo, the view of Today
  internal/stories            grouping, judging, simulations, votes
  internal/collect            the items
internal/store                the brief, the log
engine                        Ask, the model on this Mac
```

## What follows

- Two new packages, with a line each in ARCHITECTURE.md and a box each
  in the drawing.
- `engine.Ask` asks the model for JSON that fits a schema, streamed, and
  gives up on a server that says nothing for two minutes.
- The price candidate 1 names: a story's state is in the brief and its
  acts in the log. Review is the one writer of both, under one lock, and
  keeps each brief's acts done and undone in memory once read, so a key
  reads no log. A note kept and not logged when an act on its story
  comes is logged first, so Undo always takes back the last act made.
- Notes everywhere, as far as this batch has things to note. A note on a
  simulation is in the brief beside it and goes through review like a
  story's, undone with Z on Today. A simulation has no number of its
  own, so its line in the log names it by `stories.SimulationID`, a
  fingerprint of its pool, its lens and its seed. A note on a source is
  kept on the source and logged by `sources.go`, which logs every other
  act on a source. A brief's own note and a draft's come with the
  brief and the Briefs page, in batch 3.
- Looking back: the story pane lists every act on the story in the
  briefs before, and on the story it updates, read by review from the
  log once per brief and kept, so a story opened reads no log.
- What would show it wrong: a change that has to touch both packages for
  one act. Drafting in batch 3 is the test. Its drafts are stories', its
  hand edits review's, and if a redraft has to change both, the line
  between them is drawn in the wrong place.
