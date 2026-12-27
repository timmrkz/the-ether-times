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

The research compared nine ways on 235 stories of the user's briefs of
10 to 15 December, which Claude labelled, not the user, and the limits
below were chosen on those same stories, so its numbers are the best
case. Two checks together sorted best:
the story's headline embedded with an instruction about time, closer to
12 written examples of news that can wait than to 12 of news of the day
by more than 0.02, and rules over dates and tense that do not lean
clearly toward the day. They queued 70, 69 rightly, and lost 1 of 78
stories of the day. The user chose to watch five briefs before anything
moves.

Measured on main at f89e298, and on the branch of the pull request that
sets aside items not about crypto, at 9cd12b3, which this one builds on:

- `Editor.Run` in `internal/stories/editor.go` groups, judges and
  drafts, each step written before the next.
- `engine.Embed` starts the embedding model's server, asks it and stops
  it, about 2 s to load in a cloud session. On main its one instruction
  is fixed in the engine, "Find the news items that report the same
  event". The pull request it builds on moves the instruction into each
  text, `stories.Meant`, so one start answers texts of several tasks,
  and holds an item's point against the centres of two sets of examples,
  about crypto and not, in `internal/stories/aside.go`.
- A story's headline is its first item's title, `stories.Headline`, from
  grouping on.
- The decision log holds the user's acts, written only by
  `internal/review/`, and Undo reads it back.

## Five designs

1. **Who may know about whom.** The question asked of the embedding model
   is the stories' business. Either `stories.Embed` gains the task as an
   argument and the engine wraps it in "Instruct: … Query:", or each
   text carries its own instruction, written by the stories, and the
   engine passes texts through. The second is what the pull request this
   one builds on chose, and it is kept: one call can then ask texts of
   two tasks, and nothing new crosses the boundary. Nothing above the
   stories learns of the mark.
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
instruction given to the embedding model comes from the stories in every
design. Only the fourth asks when, and its answer, after judging, is
kept for the reason it gives. The check of meaning is the same as the
one that sets items aside, two sets of examples and a point's lean
between their centres, so the two share one helper rather than two
copies.

## The decision

The layers stay as they are. `internal/stories/` gains a step after the
drafts, `waits`, and `store.Story` a field, `Wait`, which only the
stories write. The step asks the embedding model with
`Meant(canWaitTask, headline)`. Both checks of meaning, the one that
sets items aside and this one, hold points against `poles`, in
`internal/stories/poles.go`: two sets of examples, their centres, and a
point's lean between them.

    interface              shows nothing of the mark
    the app's Go side      logs each call of the embedding model
    internal/stories       waits.go: rules, examples, the step
                           poles.go: the centres both checks share
    internal/store         Story.Wait in brief.json
    engine                 Embed(ctx, server, texts), unchanged

## What follows

- Costs: one more start of the embedding server per Collect, and about
  50 short texts and 24 examples asked, a few seconds. The rules take
  about 186 ms for 50 stories of 3 items each, the most they read, in a
  Go benchmark in a cloud session. Each call of the embedding model is a
  line of the log with its time, so the cost on the Mac is read off.
- An older build of the app writes brief.json without `wait`, so going
  back to one drops the marks of the open brief. The next Collect on a
  newer build marks those stories again, since a story with no mark of
  its judgement is looked at.
- Buys: the user's acts on five briefs, read from his reports, say
  whether the mark holds, before any story moves.
- Wrong if: the marks queue a story of the day more than once in fifty,
  or find so few stories that can wait that the queue stays empty.

## What counts as a mark that holds

Decided before the five briefs, so the marks cannot be read to fit.
The user queued 5 of 292 stories in the research, so his acts alone
cannot say which stories were news of the day. For each of the five
briefs, from the user's report:

1. Each story marked that it could wait is labelled news of the day or
   not from its items, the way the research labelled, before his acts
   on it are read. The marks hold when at most 1 in 50 of them is news
   of the day.
2. They find enough: on average at least 3 marked stories a brief, or
   the queue stays as empty as it is now.
3. They are worth queueing: fewer than 1 in 3 of the marked stories are
   ones the user rejected, since the second pull request would fill
   Queued with them.
4. Marked stories the user took into the brief the same day are listed
   for him, with one question: would any of them have been worse a day
   later. A yes counts against the first measure.

## Later: the marks move stories

The user, 16 December 2026, on a card, chose to queue the marked
stories now rather than watch five briefs first. They want the queue to
hold any story that need not run on a given day, of which the week's
data moves were one kind. So after each Collect `review.AutoQueue`
queues stories that can wait beside the data story, by the step the
data stories already take, with no design of its own:

- `stories.WaitsToQueue` picks, of the stories marked of their latest
  judgement as able to wait, scored 3 or more, untouched, about
  Ethereum and no data story, those the judge scored highest, and of
  two scored the same the one whose headline leans further toward later
  first.
- As many as fill Queued up to five the app queued, all in one Collect,
  so the queue is full the first day, as the user chose on 17 December
  2026 over one a Collect, the pace of the data stories. The ones the
  user queued and the data stories count apart.
- The act is `auto_queue`, the app's own, and Z takes it back. A story
  taken back, or any story whose item the log names in the last week of
  briefs, is never queued by itself again.
- One nobody touched goes back to Rejected after a week of briefs,
  `auto_unqueue`, as a data story does. Since 18 December 2026 every
  story in Queued does after some days, `store.FreshDays`: five then, three
  since 27 December.

What follows:

- Cost: the pick looks once more over the brief already read, about
  0.16 ms more a Collect in a Go benchmark, inside the spread of the
  measurement.
- Wrong if the user takes back with Z, or moves into the brief that
  same day, more than one in fifty of the stories queued, the limit
  this record set for the mark. Then the margin of meaning goes up.

## Later: hacks first

- On 19 December 2026 the user could not tell which story was the day's
  best, and found that hacks, one of the most important things, were
  neither queued nor suggested. 24 stories of that brief had the judge's
  top score, 4, and nothing ranked them but how many items each had.
- Since that evening the app takes the judge's best news into the brief
  after each Collect, hacks among it. What was left was the order.
  `stories.Better` now puts a hack the judge proposed before every other
  story, if its headline tells of the hack and something names its chain.
  `stories.Hack` tells one in Go, so no model is asked. In the briefs
  below 8 stories are such hacks, and each one is a hack.
- Measured on the user's 8 briefs of 14 to 21 December 2026: of 155
  stories of news the judge proposed and that need not wait, he kept 37
  in the brief.

  | Kept among the | By items | Hacks first | Change |
  | --- | ---: | ---: | --- |
  | first | 1 | 3 | 200 % more |
  | first 3 | 3 | 7 | 133 % more |
  | first 5 | 9 | 12 | 33 % more |
  | first 8 | 14 | 19 | 36 % more |

- How many sources told a story, how new its first item is, and whether
  an article or a post told it were tried beside it. None put a story he
  kept before one he did not more often than chance, 0.45 to 0.54 of the
  pairs, so none is used, and stories that are no hack still tie.
- A hack found once the brief holds its least, or one that can wait,
  goes to Queued by `auto_queue`, not counted among the five that can wait, since left in
  Rejected it is not put before the user. Taking it into the brief past
  the least was turned down: the user chose that number.
- Today asks for this order at every act, and reading the words of a hack
  for its chain each time was about a third of drawing the brief of 22
  December 2026. So `stories.Hacks` remembers the answer with the print
  of the words it was read from, and reads a story again only when an
  item or what research found has changed. A mark on the story itself
  was turned down: every place that changes a story's items or research
  would have to keep it right.
