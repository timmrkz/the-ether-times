# A story says which earlier ones it goes on from

27 December 2026. What the user connects and takes out by hand came after it, in
[stories connected by hand](2026-12-27-connected-by-hand.md).

## The problem

The user asked for "information on whether this is part of a story that we already
told, so it's basically a continuation of the same story, but just with a new
update", to know "did we talk about this yesterday or last week", and that "the
stories of those days in different briefs internally are connected".

The research log already names earlier stories research read. That is another
question: of the 36 it read for the stories of eight briefs about half told of
another matter, SynFutures for a story on Panoptic. On 14 December 2026 the user
had marks of this kind removed because they were wrong too often. So a tie that is
missed costs little and a wrong one costs the feature.

Measured in a cloud session on the 148 stories of the briefs of 10 to 27 December
2026, with the embedding model the app uses, read by one reader, the session:

| Rule | What it ties |
| --- | --- |
| what research read | about half another matter |
| a shared name alone | Swarm the storage to Swarm the meeting protocol |
| closeness alone, seen from the middle | three wrong pairs more, all on post-quantum keys |
| both | 15 pairs, 12 plain, 3 one can argue about, none plainly wrong |

It misses some: the FBI and Binance, Securitize, tokenized stocks of the 21st and
the 27th. The line of 0.50 was set on these same stories, so the next briefs are
its first real test.

The app has two other answers to "told before", and neither is this one:

- `markAgain` in `internal/stories/again.go` marks **the same news come back**, by
  the ties of its items with a brief of the last days. It keeps such a story down, so
  a story that goes on must not have it: there something new happened.
- `Told` in `internal/quality` counts for Performance how many stories tell of
  **somebody** told of before. Swarm the protocol counts there, and rightly.

This one asks for the same matter on another day, whatever is new. A story can have
any of the three without the others, so none is worked out from another.

## Five simulations

### 1. Who may know about whom: the stories point at each other

Each story keeps the one before it and the one after it.

- Layers: the store holds a chain, and every brief knows the later ones.
- What moves: a brief that went out is written again each time a story goes on.
- Next changes: a tie taken back is taken back in two files.
- Cost: the one rule that a sent brief is not touched by research.

### 2. What changes for one reason: grouping says it

Earlier briefs join the items as a Collect groups them.

- Layers: `internal/stories`, before the judge.
- What moves: every story gets its tie, researched or not, and Rejected too.
- Next changes: the tie could change a score.
- Cost: grouping reads the news of recent briefs already, for `markAgain`, so the
  points are there, but only of the last days and item by item. A story has only its
  posts then, whose words are not the brief's.

### 3. Where state lives and how long: with what research found

Research, once it wrote the drafts, compares them with the drafts of earlier
briefs and keeps what it found on the story.

- Layers: `internal/research` measures, the store keeps `Research.Continues`, the
  review hands it to the pane.
- What moves: one field. Undo of the research takes it back with the rest.
- Next changes: a second judge of the pairs changes one function.
- Cost: a story never researched says nothing, and one researched before this
  only once Research is pressed again.

### 4. What runs together: worked out as the pane opens

- Layers: the review asks the embedding model.
- What moves: nothing is kept.
- Next changes: a better rule is true of old stories at once.
- Cost: the server starts as a story is opened, 0.7 s on the user's Mac, and
  reading a story waits on a model.

### 5. What decides: the language model is asked

Research hands the model the draft and the nearest earlier stories and asks which it
goes on from.

- Layers: a prompt in `internal/research`, its answer held to a schema.
- What moves: one ask more in every run.
- Next changes: every change is one of a prompt, tried on the user's Mac.
- Cost: seconds of the model each time, where points take a tenth of one. The marks
  of 14 December were the model's own, and wrong every time the user looked.

## What converges

- **One direction.** A story knows the ones before it. In 2, 3, 4 and 5.
- **Draft beside draft**: both are the user's brief's own words, of like length. In
  3, 4 and 5.
- **It runs after the drafts**, so nothing waits on it. In 3 and 5.

## The decision

The third. What measures is one function of the draft and the earlier stories with the
embedding model its one outside, so a loop over the briefs of a report tries it.

```
frontend/src/lib/research.ts   the days down the line, the closed line
internal/review/               GoesOn keeps it, no act, and the line of research has it
cmd/ethertimes-app/            asks once the drafts landed
internal/research/             Continues: a shared name and a like meaning
internal/stories/              FromTheMiddle, how close two points lie
internal/store/                Research.Continues, by the IDs of brief and story
```

- **Both a name and the meaning.** The names are those of `research.Names`, which
  Performance counts with too, in the headline and the first sentence of the blurb.
- **From the middle** of all the stories told, as in
  [facts of other stories](2026-12-27-facts-of-other-stories.md), and only with 16
  of them at least.
- **It holds the headline as it was told**, so the pane reads no other brief.
- **It is shown in the research log alone**, as the user chose: the days run on
  down the line under the oldest run, each with the paper plane, and the closed
  line says the last one. One whose brief never went out says not sent.
- **It changes nothing else**: no score, no order, no draft.

## What follows

- One ask of the embedding model at the end of a research. The points of the
  earlier stories are those the run compared at its start, so it is one text.
- The log names the earlier story by its IDs, so a report shows which ties were
  made and one can count the wrong ones.
- It was wrong if more than one tie in ten in the next reports is about another
  matter. Then the line goes up, or the pair gets a second judge.
