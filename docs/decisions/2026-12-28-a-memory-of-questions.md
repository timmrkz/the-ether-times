# A memory of questions, tried in the Laboratory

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

- **The user's word lives where it lives now**, in `store.Connected`, in 1, 2 and 4.
  A press on Today and an answer in the Laboratory are one act.
- **What the model says is kept apart from it**, in 1, 3 and 4, so it can be thrown
  away and made again.
- **It grows from the stories of today, not from a list of old ones**, in 1, 2, 4
  and 5.

## The decision

The first, with its page in the Laboratory, since it is not proven.

```
frontend/src/components/Memory.svelte      the page: a pair to answer, the links, the open questions
cmd/ethertimes-app/remembering.go          one growth at a time, behind research
internal/memory/                           facts, questions and links, a growth, what the answers say
internal/review/running.go                 Judge, the user's word on two stories
internal/store/                            memory.json, and Connected as before
```

How a story joins:

1. The earlier stories to hold it against are found three ways: the four closest
   in meaning, up to two more by a link of those, and up to two whose open question
   lies closest to the story. Likeness only finds. It says nothing.
2. The language model reads one pair at a time and says which open question of the
   older story the newer one answers, by which sentence, or none.
3. What the story leaves open is kept: what the user's note asks and no page
   answered first, then up to three the model finds.

What feeds it:

- **a story told in a brief** is a new point, held against the earlier ones once its
  research ends
- **the user's note** asks the first of its open questions
- **Connect and the trash can on Today** make and cut links
- **an answer in the Laboratory** does the same, one press each

An answer is for the two stories alone. It never writes a draft, and no fact goes
from one story to the other, as [connecting by hand](2026-12-27-connected-by-hand.md)
says.

## What would prove it, and what would not

Every pair the embedding model finds is read twice: from the two stories alone, and
with what the memory holds of them, the open questions, the links and what the user
said of pairs like it. The user sees the pair and the question and not which way
read it how. The line was set before the first answer:

- **It works** when, of the pairs the two ways read differently, the memory is right
  on 15 of 20, or as large a share of more. A coin does that one time in fifty.
- **It does harm** when it is wrong as often.
- **In between it does nothing**, or too little to pay for.

Pairs read differently come first on the page, since only they decide. The page also
counts how often a pair found by likeness, by a link and by an open question was
right, which says whether the links find what likeness does not.

A pair neither way took for a link is never shown, so what both miss is seen only
where the user connects two stories on Today.

This says whether the memory reads the news better for being used. Whether drafts
get better by it is the next question, and it is asked only once this one is
answered.

## What follows

- The app takes about half a minute of the language model more for each story of the
  brief, behind the user's own work, from the first press of Grow on.
- The sentences of other people leave the file after 60 days, as those of a brief's
  items do. The questions stay.
- Report a Problem carries the file.
- If it does not work the package, the file and the page go out, and what the user
  connected stays.
