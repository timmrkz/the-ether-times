# The prompts are tested outside the app, on stories already decided

25 December 2026, for the user, who asked that day how anyone can "verify and
prove that the prompts that we're using for any given task are optimally
defined", and then: "I'm all for that separate testing tool and making it
somehow part of the evaluation during pull requests. I'm also open to run
tests of that separate tool on my MacBook separately so that it doesn't take
3 hours for a cloud session."

## The problem

A prompt is changed from one or two bad drafts, tried once and merged.
Tried on their report of 24 December, with the app's own model:

- Asked the same question twice, the judge gave another score on about 8 of
  39 stories. One good answer after a change says nothing.
- Seven versions of the judge's prompt ranked a story the user sent above
  one they left out in 58 to 66 of 100 pairs. None of them was proven better
  than another, though each had looked like it on some story.
- A cloud session needed 11 to 16 minutes for one version of the judge, and
  each trial was a script of its own, lost with its session.

What makes a prompt better is only known by what the user did: which stories
they sent, and with which words.

## Five simulations

### 1. The model's answers as a test in CI

- **Principle:** a prompt is code, so its test runs with every push.
- **Layers:** the questions and wanted answers in `testdata/`, a job in
  `ci.yml` that runs llama-server.
- **Moves:** nothing.
- **Costs:** the model is 14 GB and a runner has no graphics chip, so one
  prompt takes over an hour, against five minutes for a job. The repository
  is public, and the stories, notes and words of the briefs would be in it.

### 2. A mode of the app

- **Principle:** the app has the model, the stories and the user already.
- **Layers:** a page or a button over `internal/stories/`.
- **Costs:** the app only serves making the brief, and trains and measures
  nothing. A prompt that is not merged yet needs a build of its own, and
  the version before is not in it.

### 3. The questions written to a file, asked by a script

- **Principle:** the app writes each question whole, and any program can ask
  it again.
- **Layers:** a dump in `internal/stories/`, a script beside the repository.
- **Costs:** it is what the trials of this day did. The judge fits, since it
  is one question. Write does not: what is asked second depends on what was
  answered first, up to four times and then the fact check. The script
  would be a copy of Write, and drifts the day Write changes.

### 4. Both prompts in one program

- **Principle:** one run asks two texts, so nothing else differs.
- **Layers:** every prompt a named version in `internal/stories/`, the test
  over it.
- **Moves:** each prompt out of the code that fills it, into a table.
- **Costs:** the old text has to stay in the code to be compared with. The
  largest finding of the day was no word of a prompt: Write never saw a
  story's own posts once research had run. A table of texts cannot test
  that.

### 5. Each version runs its own code, one program compares

- **Principle:** a version of a prompt is a commit.
- **Layers:** `cmd/ethertimes-prompts/` over `internal/prompts/`, which uses
  `internal/stories/` and `internal/store/` as the app does.
- **Names across the boundary:** `Set` and `Answer`, the two files one
  checkout hands the other.
- **Next changes touch:** a third prompt adds its step in `run.go` and its
  rows in `compare.go`.
- **Costs:** the version before is compiled for each run, and has to have
  the tool. The first comparison is the one after it is merged.

## What converges

All but the first keep the stories out of the repository. Three of
the five need the app's own code to ask, or test a copy of it. Only the last
two compare without a second script, and only the last can test what goes
into a question and not just its words.

## The decision

The fifth.

```
make prompts
  cmd/ethertimes-prompts   what was asked for, both checkouts, llama-server
  internal/prompts         the stories, the answers, the count
  internal/stories         the judge and Write, as the app runs them
  internal/store           the app's folder, in memory
```

- **It reads the app's folder, or a report,** and copies it into memory. No
  file of the app is written.
- **The model sees each story as it stood before the user decided.** Later
  briefs are gone, and what they did with the story too, also where it
  waited in an earlier brief. Their note stays.
- **The judge is counted by the order it gives:** how much of what the user
  left out that day a story they sent stands above, in the order Today has.
  The server says how likely each score was, so one question gives nearly what
  many would.
- **That order is worked out by the app's own rules,** so news of another chain
  stands under Ethereum's, and a hack put forward stands first.
- **What was left out is drawn from both kinds,** what the old judge proposed
  and what it did not, and each counts for as many as it was drawn from.
  As many of each, counted alike, let the old scores decide: on their report
  the old judge itself got 70 % by all of them and 43 % by the good ones
  alone. What waited in Queued was not left out.
- **Write is counted by what they sent:** how many of its numbers, names and
  longer words a draft shares with it, against all that either tells. Checked
  against 96 drafts of one story rated by hand, a good draft stood above a bad
  one in 92 of 100 pairs. Counting only what a draft leaves out called one 18
  times as long better.
- **Every change comes with how large it could be by chance,** by drawing the
  days and their stories a thousand times over. A better first row does not
  win while another that counts got worse: more red, fewer drafts, no answer.
- **Both versions are asked with the same seeds,** so where they ask the same
  they answer the same.
- **Answers are kept** in the caches folder for 60 days, so main is asked
  once however often a prompt is changed.

## What follows

- CI has no model, so the session that changes a prompt runs the test in its
  own cloud session and puts the table in its pull request. The user wanted
  their Mac out of it the same day: "I don't want my machine to be part of
  the agent life cycle or feedback loop", and "by default, the agents need to
  use this tool". Slow is the price, and answers kept between sessions make
  it bearable.
- That rule was taken out on 26 December 2026, as the user asked. A test took
  hours, held up the work of the day and only ever found which prompts were no
  better. The tool stays, for when the user asks for it.
- `engine.Machine` gains `ReadInPlace`, for a machine that barely holds the
  model. The app never calls it.
- `internal/stories/` gains one door, `Editor.ToJudge`, on the code `judge`
  runs on. Nothing the app does changes. A report gains the tags and the
  settings the questions are made of, those the user changed. With the others
  in it too, a change to what the app comes with looked like none.
- The app takes the old judge's best stories into the brief by itself, so what
  was sent is partly its own pick. A row of its own counts the stories the
  user took in by hand.
- One of the user's own, one told from a dashboard and one of changes to code
  are not in the judge's test. Research, the fact check alone and grouping
  are not tested at all yet.
- What was sent grew out of drafts the old prompt wrote. Of 12 stories, 3 held
  nothing the old draft did not, which are left out now, and 8 more had 63 to
  93 % of it from there. So Write's count favours the old words, and only its
  Better can be taken at its word.
- Later, 26 December 2026: a change to what a source writes of an item changes
  no prompt and every draft made from it, so the same prompt can be asked with
  other words for the items, `-texts`. The user wants no change to what the
  model reads made blindly.
- **It was wrong if** a version it calls better leaves the user typing and
  dragging as much as before.

## Later: the research plan, 26 December 2026

The plan of the next pages was given new words, tried by hand on one day's
stories and judged by the session that wrote them. The user asked why the tool
was not used: "The objective here is that we're not just blindly changing the
prompts." Nothing the user does says whether a question was a good one, so the
plan is held to what research itself found:

- It is asked again on what the first turn of a story had read, through
  `research.Run.Replan`, on the code a run plans with.
- A question counts for it when a fact of a later turn answers it, and against
  it when a fact it had already does. The app's own check of a file says which,
  in two asks, the facts it had first.
- The later facts were read for the old plan's questions, so the count leans to
  the old prompt, as Write's does.
- Its first test turned down the words the session had called better by hand.
  Of 13 questions the check called known that were read by hand, 10 were.
