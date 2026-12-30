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
- **Closer and Farther teach on every tab.** On Same news they did nothing until the
  evening of the first day. There a press beside the middle counts for 2.5 answers of
  the language model, half of one on an end. Later that evening it moved the pair itself too,
  by the same quarter, `store.CloserBy`, when the next Collect groups the posts. The
  first evening 15 of the user's 19 presses there were beside the middle, and two
  posts they had moved apart stayed in one story.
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

## What the first evening changed

The user used the page for 13 presses on 29 December 2026 and sent a report.

- **The cards that teach come first each time the page is opened.** 11 of the 13
  presses taught nothing: the window kept the cards it held from before, all of them
  of questions the plan had closed, in front of the new ones. Now only the card on
  the screen keeps its place.
- **One card in ten is drawn by lot** from those that teach. The user asked if the
  order matters. What is learned does not depend on it, since every press is learned
  from together, but nobody gets through all cards, so the ones in most doubt come
  first. With those alone a pick the app is sure of and wrong about never shows.
- **A question says what it was asked of,** its story and the sentence it grew from,
  `Question.Grew`. The user could not grade an answer to "What are the specific
  operational requirements for the standard smart contracts mentioned by HMRC?": "in
  what context is that question asked?" The fact may leave the file, so the sentence
  is kept with the question.
- **Bad question, or B, is said of the question, not of its answer.** It is a press of
  the kind `worth asking`, sets the question aside, and ends its cards. Of 120
  questions read by one reader, a Claude, 49 were worth asking, so a grade of the
  answer alone would teach from questions nobody should have asked.
- **The tools have no tab.** The user asked to guide which tool answers a question. A
  tool's sentence is a card on Answers already, so a press there is of its tool too,
  by the sentence's name, `Choice.Said`, and Progress has a card for the tools. The
  user would else judge the same sentence twice.
- **It opens on a tab with something to do.** An emptied tab still stays, so nobody is
  sent to another kind of question.
- **A tab says what it is for while the pointer rests on it,** and on the page while it
  has no card: "I don't know what background means and the explanation there is
  sparse".
- **Storylines asks if the two belong to one,** not if the later goes on from the
  earlier. A link has no direction, the days give the order, so the question asked
  more than a press ever said.
- **What came of it is shown:** "I'm just doing tasks, and now I don't know what comes
  of it". A line says what the last press did to its story and whether it was a
  lesson. The tab Progress, `memory.Learnt`, says for each kind and brief how often
  the app was right by itself where the user pressed, how many lessons there are and
  whether they are used. It is worked out from the log and the choices when asked
  for. It sets no goal and marks nothing.
- **The answer is marked in its sentence** in the yellow of a search, as the user chose
  on 30 December 2026 over the short answer standing over it. They pressed Closer where
  a sentence only contains the answer, so the words that are it are shown.
  `grammar.AnswerIn` finds them, and nothing is marked where it is not sure or where it
  would be the whole sentence. Words selected are the answer instead, by the page's own
  selection, and choose Right. They are kept with the press, `Press.Marked`, and never
  with Farther or Wrong, since a sentence that is no answer holds none.
- **A mark is a lesson of where answers stand,** `internal/memory/marks.go`. So is Right
  with the app's own mark left as it is, and the press keeps what the app had marked: of
  the corrections alone the app would have been wrong every time, and anything would have
  beaten it. Closer without a mark teaches nothing here, since it says only that the
  answer is in there. Used once it does better on marks it had not seen. A mark is kept
  as a choice, where each piece stands and what spoke for it, with no word of the
  sentence, so its lesson stays when the sentence goes after 60 days.
- **A mark comes off as easily as it went on:** Escape, Z or Undo beside it.
- **One answer holds the cards of every tab,** and a brief is read only where a card
  needs its words. On the user's folder the page is ready in 35 ms where it took
  about 200, in a cloud session.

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

The tab Progress moved to Performance the same day, as its tab Memory, as the user
asked: "it just looks like the same thing".
