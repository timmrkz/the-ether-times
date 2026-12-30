# A question is held against four sentences

29 December 2026. It builds on
[one memory that learns](2026-12-29-one-memory-that-learns.md).

## The problem

Research asks some 200 questions a day and 50 to 111 stay open. The user, on 29
December: "The open ends is most unclear to me", and "questions and answers. This
is where the whole concept is still a little thin." Their idea was a question with
"4 potential answers", "a gradient", where "no question-answer pair will maybe be
ever 100% true".

Measured on the report of that morning:

- **The answers never arrived.** Of 51 questions the stories themselves raised and
  research answered, 21 had an answer no draft saw. Write reads the pages closest
  to the story whole, and the answers stood on a page about something wider, or
  past the 3,000 letters read of one.
- **What counted as answered was mostly not.** The plan of the next pages names
  the facts that answer a question. Of 51 read by hand, 22 were right.
- **Where answers stand.** Of 45 open questions 8 had theirs among the four
  closest sentences of the story's own pages. All else the app had added 2.

## Five simulations

### 1. What is asked: one ask for the whole run

As it was: the model reads four questions with six passages each and writes what
each wants, what the closest passage says and what is missing. It moves nothing,
and what it writes can't be graded, compared or learned from.

### 2. What changes for one reason: a choice among a few

Each question is held against four sentences, and the answer is one letter with
its odds. The ask is `internal/stories/`'s, the search `internal/research/`'s, the
record `store.Choice`. The next idea, a better search or a better reader, changes
one of the three.

### 3. Who knows about whom: a store of questions and links

A package of its own for questions, sentences and links between them, over
research. Research would ask it, and it would ask research for pages. The two know
each other, and every fact lives twice.

### 4. What the reader sees: answers in the draft alone

Only hand Write the answers there are. It is the least code, and more than half of
what it hands on would be wrong.

### 5. The number space learns

A lens over the points, taught by answered questions, brings the right sentence
closer. Tried on 722 lessons it found 13 of 76 among the first 12 where plain
closeness found 32. Its lessons were the app's own answers, 22 of 51 right.

## What converges

1, 2, 3 and 5 all need the same thing first: the few sentences closest to a
question, and a verdict on them that can be kept. 4 is right about the gap and
needs that verdict too.

## The decision

Design 2, with the gap of design 4 closed.

- **Where it looks:** the story's own pages, then the other pages read, then what
  the app has kept. The first place with an answer ends it.
- **What it is shown:** of the 40 sentences that share the rarest words with the
  question, the four closest by meaning and words together. On 76 questions marked
  by a session the right sentence was among them for 28. By words alone it was 22,
  by meaning alone 24.
- **What the model says:** which of the four answers best, or none.
- **A page that says nobody knows** closes the question for that run. It is no
  answer, and no draft is told it.
- **What the plan calls answered is held to the same four.** One with none among
  them stays closed, and Write is handed nothing for it.
- **Write is handed the two surest** answers its pages do not have already, word
  for word with page and day, and they give way right after what was known before.
  A sentence whose page never names whom the story is about is not one of them.
- **Every choice is kept** with how close each sentence was, its words and whether
  it stands on the story's own pages, for the user to grade and the app to learn.

Added later the same day: a question still open as the run ends is held against
every sentence the app holds, whatever story brought it, `askEverywhere`. What the
model picks there closes nothing and reaches no draft. It is a card on Memory, and
only Right makes it the answer.

## What follows

- **It costs** one short ask for each place a question is held against, up to four,
  and one for each question the plan closed, up to six a story. It takes the place of
  one long ask. Not timed on the user's Mac.
- **It buys** answers that reach the reader, and a record of every one.
- **It is wrong** when the answers handed to Write make drafts false more often.
  What stands in the list of what research did for a question shows it, and the
  fact check reads the same sentences.
- **Not proven:** that a draft gains by it. The marks are a session's, not the
  user's.
