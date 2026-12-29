# One memory that learns from its own choices

29 December 2026.

## The problem

The app guesses all day: whether two posts tell one event, whether a story goes
on from an earlier one, which sentence answers a question. A guess was a line
through a number, set once by a session on the briefs it had. So the app was as
good on its hundredth brief as on its first.

The user asked for "the shape of this engine" that gets "better by itself over
time, just by the app being used and briefs being sent out", and said what does
not count: "if we are not changing or moving in number space, and if we are not
training a model, then we're just tinkering with a prompt again". On 29 December
they asked for all of it at once, by three designs made apart and then brought
together, "because one point of view is not good enough here".

## Five designs

### 1. What is kept once: a web

One file of knots, sentences, stories and questions, and of threads between them,
each with a grade and the reasons for it.

- Layers: `internal/memory` over the store. Nothing under it knows it.
- Good: Undo takes one reason out, and the grade is worked out again.
- Cost: some 40,000 threads in 60 days, 5 to 10 MB written whole at every act.
- What it can't do: a dozen weights learn how to weigh, never where to look.

### 2. What changes for one reason: everything is a choice

Every guess is a choice among a few, and a small matrix for each kind, a lens over
the number space, learns from them which is close.

- Layers: a record in the store, the learning beside it.
- Good: one record for every kind, and any later idea is tried on the same
  choices in minutes.
- Cost: 131,000 numbers a lens from some 500 choices a day, chosen by the model
  that would then be asked to judge them.

### 3. What the reader sees: the writer learns

Every sent story is a lesson for the language model itself.

- Layers: a layer over the model's weights, made after Publish.
- Good: the only one that changes how a draft reads.
- What it can't do: a better writer of wrong or missing facts. The user: "it's not
  the writer's responsibility to tell the truth".

### 4. Who may know about whom: tools

Research asks tools, and learns which of them answers which question.

- Layers: one interface between research and what looks things up.
- Good: one path for every story, where dashboards' stories had one of their own.
- What it can't do: say what belongs together.

### 5. Extend what is there: the lines and the log

No new record. The lines are set again from `decisions.jsonl` after every brief.

- Layers: none new.
- Good: the least code.
- Cost: the user merged ten times and split once in nineteen days. An app that
  waits for that learns next to nothing, and they asked to be needed less.

## The decision

The record of design 2, with the reasons of design 1 as its hints, and the
weigher the app had for pages as the judge of every kind.

- **A choice**, `store.Choice`: what it is about, a few options, the hints of
  each, the best or none, how sure, and who said so. IDs and numbers only, in the
  brief's folder. What the user says stays in `decisions.jsonl` and stands over it.
- **The weigher**, `internal/weigh`, taken out of `internal/research`: a few
  weights over the hints, held to where they start, and used only once they do as
  well as the language model on briefs they never saw.
- **The number space stays as it is.** A lens may join as one more hint, and is
  used once it finds more on questions marked by hand.
- **Links only grow**, and a storyline is worked out from them.
- **What the weights settle themselves teaches nothing**, or the app would learn
  from its own guesses. One in ten of those is asked all the same, so they go on
  being held to the answers.

### The first kind: do two posts tell one event

Closeness and shared names decided it. Of 68 pairs marked by hand it found 16 of
31 that belong together and joined 16 of 37 that do not. The language model, one
plain question a pair, found 24 and joined 4.

So the pairs in doubt, between 0.70 and 0.85 in closeness, are asked in every
Collect, 150 at most and each once. Weights over four hints learn from the
answers: how close the two lie, the words, the numbers and the names of the
headlines they share. Taught by the model's answers alone they found 20 of those
31 and joined 2 of the 37, with no model asked. So the more the app is used, the
less it asks.

The user's own merge or split of two posts counts for five of the model's answers.

### The second kind: what a story goes on from

Research had likeness and a shared name to say it. On the user's 36 answers that
found 13 of 29 and was right on 20, and the language model's links found 24 and
were right on 27. So each story researched is asked of once, right before it is
written: which of the six closest earlier stories does it go on from, or none.
Nobody presses anything. A new story is held against every story of a storyline,
so each link lets the next one be placed where likeness to the last chapter
would not. What the user connected or took out stands over both.

### The third kind: what a reader needs from before

Links alone changed no draft: since [a story is written from its
pages](2026-12-28-a-story-is-written-from-its-pages.md), Write reads no earlier
story. A rule for what to hand on was not found. The closest sentence repeats the
news, and the one closest to a question answers another one.

So the model picks, out of the four closest sentences found along the storyline,
the one the reader needs, or none. It goes to Write and to the fact check word for
word, with its page and its day, after the pages of the news and as the first to
give way. On ten linked stories of 25 to 28 December five got a sentence, read as
helpful by a session, five got none, and none got a wrong one. The line for how
sure the model has to be, 0.6, was set after looking at those ten.

Facts whose page never names whom they are about, and what the story's own pages
say already, are never offered.

### What may teach and what may not

Four objections of the sessions that designed the other parts, all taken:

- **"It stands" is no lesson.** A draft left alone may be one nobody read. What
  counts is an act: a merge, a split, a connection, a story taken out.
- **The right and the wrong of a lesson come out of the same draw.** Weights taught
  with wrong ones picked for being close learned that close is bad.
- **A story's own pages come first.** Of 45 open questions 8 were answered there and
  2 more anywhere else in the app.
- **"Nobody has said" is an answer,** and not the same as none of these.

A lens over the number space, design 2's own idea, was tried on 722 answered
questions and found a right sentence for 13 of 76 where closeness has 32. It
stays out until it has better lessons.

## What it costs

A Collect asks for its pairs in doubt, 97 to 336 a day in the briefs looked at
and 150 at most, until the weights settle them. Each story researched costs two
short questions more. Neither was timed on the user's Mac.

## What is not proven

- The pairs were marked by a session, not by the user.
- Whether fewer wrong joins make better drafts was not measured, nor whether the
  sentence from before does.
- The model teaches the weights its own mistakes. Only the user's merges and
  splits, and pages of a later day, put those right.
