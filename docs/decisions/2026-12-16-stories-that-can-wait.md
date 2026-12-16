# Stories that can wait, marked while Collect runs

16 December 2026, for the user's ask that stories that can wait fill
the queue by themselves. This record covers the first of two pull
requests, the one that only watches. The second, which moves the
marked stories into Queued, names it.

## The problem

The user, 16 December 2026: "find a fast and cheap way to move stories
automatically into the queue, if they do not necessarily have to be
reported that day", like "a goal announced in the future", while "news
that happened that day specifically" breaks the day it is found. It is
to be decided "in Go without asking the model", since "the research task
already takes a lot of time".

The research compared nine ways on 235 of the user's stories, labelled
by hand. Two checks together sorted best:
the story's headline embedded with an instruction about time, closer to
12 written examples of news that can wait than to 12 of news of the day
by more than 0.02, and rules over dates and tense that do not lean
clearly toward the day. They queued 70, 69 rightly, and lost 1 of 78
stories of the day. The user chose to watch five briefs before anything
moves.

Measured on main at f89e298:

- `Editor.Run` in `internal/stories/editor.go` groups, judges and
  drafts, each step written before the next.
- `engine.Embed` starts the embedding model's server, asks it and stops
  it, about 2 s to load in a cloud session. Its one instruction,
  `embedTask`, is fixed in the engine: "Find the news items that report
  the same event". `stories.Embed` and `research.Related` call it.
- A story's headline is its first item's title, `stories.Headline`, from
  grouping on.
- The decision log holds the user's acts, written only by
  `internal/review/`, and Undo reads it back.

## Five designs

1. **Who may know about whom.** The question asked of the embedding model
   is the stories' business, the format it is asked in the engine's. So
   `stories.Embed` gains the task, the engine wraps it in "Instruct: …
   Query:", and the stories ask "same event" for grouping and "can it
   wait" for the mark. One name crosses the boundary anew, the task, in
   3 callers. Nothing above the stories learns of the mark.
2. **What changes together.** The examples, the two limits and the rules
   are tuned together, after each look at the user's acts. A package of
   their own, `internal/later`, would hold them, but the mark depends on
   the judge's score and on the story, which are the stories'. A file of
   the stories, `waits.go`, keeps them together with no new boundary.
3. **Where state lives.** The mark could be a line in the decision log, a
   file of its own, or a field of the story. The log is the user's acts,
   and an app's guess there would be counted as his signal and met by
   Undo. A file of its own is a second home for what a story is. A field
   of the story, `Story.Wait`, written by the stories alone like the
   judge's score, travels with the brief, into Report a Problem, which is
   how the five briefs are measured.
4. **What runs together.** Inside grouping's call to the embedding
   model, no second start, but grouping knows no story yet, so every
   item's title would be asked, about 600 a day. After judging, one more
   start of about 2 s, but only the stories scored 3 or more that the
   user has not touched, about 50 a day, and the score it needs is
   there. After judging wins: fewer texts, and no guess before the score.
5. **What a test has to build.** The two checks are pure functions of a
   story's words, its window and two points, tested with no store. The
   step is a step of `Editor.Run`, tested the way grouping by meaning is,
   with a stand-in for the embedding model and one for the judge.

## What converges

All five keep it in `internal/stories/`: the mark is what the app made of
a story, like the judge's score. Four keep it a field of the story. The
task given to the embedding model comes from the stories in every design
that asks two questions. Only the fourth asks when, and its answer,
after judging, is kept for the reason it gives.

## The decision

The layers stay as they are. `internal/stories/` gains a step after the
drafts, `waits`, and `store.Story` a field, `Wait`, which only the
stories write. `engine.Embed` takes the task as its third argument.

    interface              shows nothing of the mark
    the app's Go side      hands the stories an Embed that takes a task
    internal/stories       waits.go: rules, examples, the step
    internal/store         Story.Wait in brief.json
    engine                 Embed(ctx, server, task, texts)

## What follows

- Costs: one more start of the embedding server per Collect, and about
  50 short texts and 24 examples asked, a few seconds. The rules take
  about 59 ms a day.
- Buys: the user's acts on five briefs, read from his reports, say
  whether the mark holds, before any story moves.
- Wrong if: the marks queue a story of the day more than once in fifty,
  or find so few stories that can wait that the queue stays empty.
