# A memory that small tasks teach, tried in the Laboratory

28 December 2026.

## The problem

The app forgets. Every story is researched and written as if it were the first
on its matter, but for what research finds again in earlier briefs by likeness.
The user asked how the engine would have to look "in order to get better by
itself over time, just by the app being used and briefs being sent out", and of
a graph of what the app knows: "what connects two nodes?"

The answer they liked: a question. One fact raises it and a later one answers it.
Facts are the points, each a sentence somebody wrote. Questions are the links.
The questions nobody has answered yet are where it grows, since tomorrow's news
is held against them.

Simulations of one day in cloud sessions spoke for parts of it and against
others, and the user found them all "flawed one way or the other". They asked for
the thing itself: "we should just build something in the laboratory and basically
try to prove it one way or the other". And it must not stand beside the app
untouched: "all of the things that come in as a signal should be used where
relevant. Whether that's just me using the app normally, or whether there is a
page where I can grade or tick a box or answer a question or connect some links".

## Five simulations

### 1. Where state lives and how long: a file of its own

A package keeps the memory in one file, grown by every story told.

- Layers: `internal/memory` on layer 3, over the store and the language model as
  `internal/stories` hands it. Nothing under it knows it.
- What moves: nothing. It reads the briefs, and what the user said of two stories
  where that is kept already.
- Next changes: Write asks it what was known. That is one question put to one
  package.
- Cost: one more file, which can be made again from the briefs.

### 2. What is kept once: every link on the later story, in its brief

As `Research.Continues` is.

- Layers: only research and the store.
- What moves: a sent brief is written again whenever an old question is answered,
  or the answer is known on one side alone.
- Next changes: which questions are open means reading every brief whole.
- Cost: the rule that a sent brief stays as it was.

### 3. What a test has to build: a test of the Laboratory

A `lab.Test` with a case for each pair of stories.

- Layers: `internal/lab` as it is.
- What moves: nothing, and nothing is lasting. A case is tried and gone.
- Next changes: a test names its stories by ID in the code, so the stories of
  tomorrow are never in it.
- Cost: it is one more simulation of days gone by.

### 4. Who may know about whom: a part of research

Research reads the memory before it asks and writes it as it ends.

- Layers: `internal/research` grows by a second thing it owns.
- What moves: the growth into the time the user waits for a story.
- Next changes: a memory that turns out useless is cut out of the longest file of
  the app.
- Cost: the daily work slower for something not proven.

### 5. What changes for one reason: read back from the decision log

Links and questions are lines of the log, and the memory is made from it.

- Layers: `internal/store` alone.
- What moves: what the language model said into a log of what the user did.
- Next changes: whoever counts the user's decisions has to leave those out.
- Cost: a log that is no longer one of acts.

## What converges

- **The user's word is kept apart from what the model says**, in 1, 3 and 4, and in
  the store with the rest of what they said, so nothing the model does loses it.
- **A press on Today is a word too**, in 1, 2 and 4.
- **It grows from the stories of today, not from a list of old ones**, in 1, 2, 4
  and 5.

## The decision

The first, with its page in the Laboratory, since it is not proven. What it holds
is what the user laid out the same evening, after the first shape had failed.

```
frontend/src/components/Memory.svelte      the page: a tab for each task, and how the app does
cmd/ethertimes-app/remembering.go          one growth at a time, behind research
internal/memory/                           the cases, what the app says of each, what the answers prove
internal/review/running.go                 Judge and Teach, the user's word in the log
internal/store/                            memory.json, and Judged, an answer about two stories
```

### What failed first

The first shape joined two stories by a question and asked the user whether the
later one went on. On the user's Mac it read 78 stories in 18 minutes. Of 96 of its
links read by hand, by one reader, 15 were right and 7 partly. The page asked three
things in one. The user took it apart: does the question connect the stories, is it
reasonable to ask, and does the later story answer it. "This is very poorly thought
through."

### Small tasks

Then they said what holds. Tasks that each ask one thing and show what is needed for
it and no more, "that the app can try itself, that I can help steer. It's very
simple."

| Task | What is shown | What answers it |
| --- | --- | --- |
| Storylines | an earlier and a later story | does the later one continue the earlier one |
| Answers | a question, then a story | does the story answer it |
| Odd one out | four headlines | which one does not belong |

A fourth asked whether a question makes sense for a story. The user tried it on the
mockup and found it the hardest, "full of ambiguity", and asked why it matters. Of
262 questions research had thought up for stories they sent, about 30 had an answer
that reached the text, counted by matching words, and those read no better than the
rest. So it is not asked. Whether an answer reaches the brief is said by the brief,
and learning from that is a step of its own.

### How a case is made and answered

1. Its page opened, the app makes up to five cases of every task, from the headlines
   and blurbs of the briefs. Storylines hold a story against the earlier ones closest
   in meaning. Answers take the questions of the user's notes first, then the shortest
   that research asked, against the closest story of that day or later. A stranger
   lies in the middle between close and far from the three it is mixed among.
2. The language model answers each before the user sees it, twice, in the same words:
   once alone, and once with what the user said of the cases closest to it, up to
   three for each answer there is.
3. The user answers. Only then the page says what the app had guessed, and the answer
   goes with the next cases. The app's own guess is never a lesson.

What teaches it beside the page:

- **Connect and the trash can on Today** say that two stories are one or are not.
- An answer about two stories is `store.Data.Judged`. It reaches Today only where it
  means the same there: two that go on are connected, and two that do not are taken
  apart only where they are the whole running story. Undo on Today passes over it.
- Every other answer is a line in the decision log, `teach`.

It writes no draft, and no fact goes from one story to the other, as
[connecting by hand](2026-12-27-connected-by-hand.md) says.

## What would prove it, and what would not

Where the app says one thing with the user's answers beside the case and another
without them, the user's answer says which was right. The line was set before the
first answer:

- **It learns** when it is right with them on 15 of 20 such cases, or as large a share
  of more. A coin does that one time in fifty.
- **It gets worse** when it is wrong as often.
- **In between it does not learn**, or too little to pay for.

Beside that the page counts for each task how often the app was right in the first 20
answers and in the last 20 after those, and in those last ones without the user's
answers. That last column tells learning from cases that merely got easier.

This says whether the app judges better for being taught. No task reaches research
or a draft yet. That is the next step, for a task the app does well enough, Storylines
first: research is given facts of earlier stories that are only alike, and some were
sent under the wrong story.

## What follows

- Nothing runs before a page of it is opened. A growth starts only while no research
  runs or waits, and gives its turn back after every case, so research pressed
  meanwhile waits for one case at most, two short asks.
- The file holds the app's own questions and no words of other people, so nothing in
  it has to go after 60 days.
- A case the model has no fitting answer for is left out until the next growth.
- A damaged file begins anew. The user's answers are in the decision log too.
- Report a Problem carries the file.
- If it does not learn the package, the file and the page go out, and what the user
  connected stays.
