# The writer learns from the briefs that went out

29 December 2026.

## The problem

The user rewords what the app drafts, every evening, and the next draft is
written as if they had not. In the eight stories of a brief of 25 to 28 December
they typed into six to eight. The language model is the file it came as on the
first day.

On 28 December they said of the changes tried until then: "this stuff again is just
prompt engineering again, right? … Like really get better, because the model is not
getting smarter." On the 29th they asked for all parts of an app that learns in one
build, on one machine that is "like resource constrained", and said what the writer
is for: "it's not the writer's responsibility to tell the truth. The writer's
responsibility is to take all of the information presented and polish it so that it
reads nicely for the reader."

What was measured first:

- Of 128 stories sent, 124 give a lesson: what Write is asked for the story, and the
  words that went out. Of their 657 sentences 92 hold a number, a name or a day no
  source has, and are not learned from.
- On the user's Mac macOS gives the graphics chip 26.8 GB. The model alone takes 16.2
  of it. A lesson of 2,048 tokens takes 18.8 GB and 21 seconds, one of 4,096 takes
  22.0 GB and 43 seconds. So the model cannot be trained beside the one that answers.
- They quit the app one to nine minutes after most Publishes. While it is open,
  nobody asks the model for ten minutes and more several times on every day.

## Five designs

### 1. What the reader sees: right after Publish

The brief goes out, and the app trains for ten minutes.

- Layers: a step at the end of `internal/publish/`.
- Good: the plainest. The next brief is always written with the last one learned.
- Cost: the app is closed before it is through, on most evenings.

### 2. Never lose an evening: go on after the app quit

A program of its own trains on once the window is gone.

- Layers: a second program, with a life of its own.
- Good: learns every night, and never while the user works.
- Cost: Quit no longer ends everything the app started. The user was asked and
  said no: "Only while it is open".

### 3. Know before you change: keep the edits apart

No training. What the user rewords becomes examples in the prompt.

- Layers: none new.
- Good: works at once and is taken back at once.
- Cost: each example makes every Write slower, and it is the prompt again.

### 4. One thing, one owner: a model of its own for the writer

A small model that only writes, trained from the ground up on the briefs.

- Layers: a third model beside the two.
- Good: the big one is never touched.
- Cost: memory the machine does not have, and 124 lessons teach no model to write.

### 5. What may be interrupted: a layer, in quiet moments

A layer of some 30 MB beside the model's file, taught a few lessons at a time while
nobody asks the model, and safe after every few.

- Layers: `internal/learning/` over the store and the lessons, the engine lending
  its memory.
- Good: a day without a quiet moment loses nothing, it goes on the next day.
- Cost: whoever asks the model while it learns waits until it is loaded again.

## What converges

All but the third change what the model does, not what it is told. All but the
second end with the app. The fourth needs what the fifth does with the model that
is there: llama-server takes a layer beside the model and lets each question say
whether it wants it.

## The decision

The fifth, with the first one's start: a Publish and a Collect are what begin it.

- **A lesson** is a story as it went out, `stories.LessonOf`: the ask Write makes
  for it today, from the pages kept, and the user's words. What no source holds is in
  the lesson and not learned from, so it teaches no invention.
- **Only Write's drafts use the layer.** `Ask.Learned` says it for each question.
  Judging, research, links and the fact check ask the model as it came. So what
  goes wrong can only be how a draft reads.
- **It is used once it wins.** How far off the model's own words are from the user's
  is measured on the brief that went out last, which it never learned from: as it
  came, with the layer in use, with the one just taught. The closest on the whole and
  on most of the stories is used, and that may be none. A layer worse than none is
  begun anew.
- **A brief is followed by 24 lessons,** its predecessors' eight new stories and
  twice as many from before, lest it forgets them, 96 at most while stories are left
  it never learned from. A lesson is a story of a brief before the last, so every
  story is an exam first and a lesson after.
- **It waits for five minutes in which nobody asked the model,** then borrows its
  memory, `Machine.Borrow`. The first ask ends it at once and gets the memory back.
  Every fourth lesson is safe, and no story is measured twice.
- **Each draft says which layer wrote it,** `Draft.Learned`, so briefs can be
  compared by it later.

```
cmd/ethertimes-app      learner: when, and what a user's press ends
internal/learning       which stories, which layer is used, what is kept
internal/learning/training   the programs in Python, MLX
internal/stories        what a lesson is
engine                  the layer per question, the memory lent and given back
```

The programs are in Python, since Apple's way to train on its chips is, and
llama-server cannot train. Their four packages are fetched from PyPI once, each held
to its hash, into a folder of their own, with a Python the Mac has already. Nothing is
fetched while the app holds no brief to learn from.

## What follows

- **A press while it learns waits longer,** for the model to load, 10 to 20 seconds
  on the user's Mac. They were told so when they chose, on 29 December.
- **Some ten minutes of the graphics chip a brief,** by the times above.
- **Page texts lie in one more place,** `learned/asked.json`, until that brief is
  learned or the next one takes its place.
- **It teaches taste, not truth.** A trial with a small model showed the user's edits
  teach nothing about what is false. That is for the pages and links Write is given.

What would show it was wrong: a reader told nothing, who compares 24 stories written
both ways, prefers the trained one on fewer than 17, or finds it adds what no source
says. That test is in the Laboratory, and had not been run when this was written. If
it fails, this comes out again.
