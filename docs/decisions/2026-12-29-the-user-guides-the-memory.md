# The user guides the memory on a page of its own

29 December 2026. It builds on
[one memory that learns](2026-12-29-one-memory-that-learns.md) and
[a question is held against four sentences](2026-12-29-a-question-is-held-against-four-sentences.md).

## The problem

The app links by itself: a question to a sentence, a story to an earlier one, two
posts to one event. The language model gives every one of those links, so nobody
puts its mistakes right. The user rarely comes across one while making the brief:
ten merges, one split and no Connect in nineteen days.

They asked for it on 29 December 2026: "a permanent type of laboratory or like page
in the app where the app presents me with questions and potential answers". That
changes a rule. Until then the app had no such page, and what it learned was shown
nowhere.

## Five designs, each tried on the user that day

### 1. What is asked: yes or no

A question, one answer, true or false. It is the least to build. The user: "no
question-answer pair will maybe be ever 100% true", so either press would often be
a lie, and a forced yes teaches the wrong thing.

### 2. What changes for one reason: strike out the worst of four

The model finds four, the user takes away what does not fit. It never asks for a
truth. It is four things to read for one press, and the page knows about four
where a storyline has one.

### 3. Who knows about whom: the better of two

The page needs to know nothing but an order. The user picked it first, "I think 2
at a time is easiest", and asked what happens "if both are wrong".

### 4. What the user sees: closer or farther

One question, one answer, two buttons, "one interface that's always the same", so
they "can crank out more guidance in the shortest amount of time". It holds for
every kind of link. It can't say that an answer is plainly wrong.

### 5. Extend what is there: buttons where the link shows

A press beside each answer in the line of research on Today. No page, and no
switch of screen. It is seen only for the story open, so a brief gives a handful,
and it puts a chore into the one screen that has to stay fast.

## What converges

4 with the two ends of 1: one thing, one other, and five points between Wrong and
Right. 2 and 3 taught what the middle is for: a card nobody can say anything of is
left with one key.

## The decision

- **The page Memory,** after Tags. Each card is one choice the app made. The five
  points are Wrong, Farther, Leave it, Closer and Right, the middle chosen on every
  new card. H and L or the arrows move, Return takes it and brings the next, a click
  does both, and Z brings the last card back.
- **A tab for each kind of link, never two kinds in one.** The user: "that should
  stay the same type of task, unless I go to another category", since switching is
  "super hard for my brain".
- **A press is a line of the decision log,** `store.Press`, and nothing else keeps
  it. The app's choices stay as they were made, and `memory.Choices` puts the
  presses over them for whoever reads them.
- **It counts at once** for a story whose brief has not gone out: the answer Write is
  handed and the sentence from before. A storyline counts on every day. Right and
  Wrong stand over whatever the model says later. Closer and Farther move how sure
  the app is by a quarter, and Leave it changes nothing.
- **Only `internal/review/` writes the story,** as for an act on Today. It keeps how
  the app had the question beside it, `store.Guided`, so a press taken back brings
  exactly that back, and does the same again when a run of research ends, so a press
  made while it ran stands. Right and Wrong on a storyline are Connect and Take this
  story out, and Z on Today takes the press back with the act, `Press.Acted`.
- **A question the plan alone closed is a card only until its brief goes out.** Nobody
  goes by it after that, and nothing was known of it that a press could teach.
  Cards that teach come before those that do not.
- **It teaches,** `memory.Trust`: a few weights learn when the model's pick is to be
  gone by, from how sure it was and what else was known. They start at the model's
  own word, are used only once they were right more often on briefs they never saw,
  by two times the root of the picks they doubted, and a pick they doubt is kept, marked and shown to the user first.

```
the page, frontend/src/screens/Memory.svelte
  cmd/ethertimes-app, guiding.go
    internal/review, guided.go: what a press makes of its story
    internal/memory, guide.go and trust.go: the cards, the presses, the weights
      internal/weigh       internal/store, presses.go and choices.go
```

Research asks nobody. It is handed two questions it may ask, how near the user said
a sentence comes, and whether a pick is doubted, `Run.Graded` and `Run.Doubts`.

## What follows

- **It costs** the user's time, which the app is meant to save. So nothing waits for
  the page, marks it or asks for it, and there is no goal to reach on it.
- **It buys** the only verdicts on the app's links that are not the model's own.
- **Not shown:** that a brief gets better by it. Moving points of the number space by
  such presses was tried on 76 questions marked by a session. On stories it had not
  seen it found the right sentence for 25 to 29, and 28 without. So no press moves
  the space.
- **Chance:** with hints that mean nothing, the weights got by in 24 of 40 made-up
  rounds when being right once more was enough, and in 2 of 40 as it is now,
  `TestChanceTeachesNothing`.
- **It is wrong** if the log's line "what the user taught was tried on picks it had
  not seen" never has `right` over `start` after some 200 presses of a kind.
- Cards of links made before this change hold no numbers of what was known, so a
  press on one puts that link right and teaches nothing further.
