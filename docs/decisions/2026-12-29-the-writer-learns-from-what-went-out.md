# The writer learns from the briefs that went out

29 December 2026.

## The problem

The user rewords what the app drafts, every evening. All that comes of it is that
20 of their blurbs stand in the next ask as examples. In the eight stories of a brief of 25 to 28 December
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

No training. What the user rewords becomes examples in the prompt, which is what the
app does already, with more of them or better ones.

- Layers: none new.
- Good: works at once and is taken back at once.
- Cost: each example makes every Write slower, and it is the prompt again. They have
  been there since the first week, and the user still rewords.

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
  for it today, for one draft, and the user's words. A sentence with a number, a name
  or a day the sources lack is not learned from, and neither is one the fact check
  doubts, like a reason nobody gives. The check is wrong now and then, so a made-up
  reason can still slip through.
- **Only Write's drafts use the layer.** `Question.Learned` says it for each question.
  Judging, research, links and the fact check ask the model as it came.
- **The model wears a layer from one load to the next.** The engine looks it up as it
  loads the model, `Machine.Learned`, so a new layer never takes the model from work it
  is doing. One the server cannot start with is left out, and the day goes on
  without it.
- **It is used once it comes closer.** How far off the model's own words are from the
  user's is measured on the brief that went out last, which it never learned from: as it
  came, with the layer in use, with the one just taught. A layer worse than none is
  begun anew.
- **Then the user's own work decides,** `learning.Trial`. Closer is not liked better,
  and a layer comes close to words it wrote itself. So half of the stories are written
  with it, by lot, and the other half without. After 12 of each, out of the last eight
  briefs, how much of the blurbs the user changed is compared: less with it, and three of
  four stories are written with it. As much or more, and none is, until those briefs are
  past and it is tried again with what it learned since. Nobody is asked anything.
- **A brief is followed by 24 lessons,** the eight or so stories never learned from and
  twice as many from before, lest it forgets them. What was sent before the app
  learned comes a brief at a time. A story is an exam first and a lesson once the next
  brief is out.
- **It waits for five minutes in which nobody asked the model,** and for the app to be
  at rest, then borrows its memory, `Machine.Borrow`. The first ask ends it at once and
  gets the memory back. Every fourth lesson is safe, and no story is measured twice.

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

- **An ask of the language model while it learns waits longer,** for the model to load,
  10 to 20 seconds on the user's Mac. They were told so when they chose, on 29
  December. Typing and dictation go on beside a busy graphics chip.
- **Some ten minutes of the graphics chip a brief,** by the times above, and before it
  two short asks for each of some 32 stories, behind all other work.
- **A draft with the layer and an ask without it take turns,** since the server answers
  two at once only where both want the same. By the user's logs of three days that is
  some 13 minutes a day of two answers side by side, for half of the stories. That
  makes about 1 % more time of the model a day, reckoned and not timed.
- **Page texts lie in one more place,** `learned/asked.json`, until that brief is
  learned, the next one takes its place or 60 days are over.
- **It teaches taste, not truth.** A trial with a small model showed the user's edits
  teach nothing about what is false. That is for the pages and links Write is given.

What would show it was wrong: a reader told nothing, who compares 24 stories written
both ways, prefers the trained one on fewer than 17, or finds it adds what no source
says. That test is in the Laboratory, and had not been run when this was written. If
it fails, this comes out again.
