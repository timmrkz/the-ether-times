# A memory of links between stories, tried in the Laboratory

28 December 2026.

## The problem

The app forgets. Every story is researched and written as if it were the first
on its matter, but for what research finds again in earlier briefs by likeness.
The user asked how the engine would have to look "in order to get better by
itself over time, just by the app being used and briefs being sent out", and of
a graph of what the app knows: "what connects two nodes?"

The first answer: a question. One fact raises it and a later one answers it. What
matters, they said, is a storyline that goes on.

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
is links between stories, and how it learns is said below.

```
frontend/src/components/Memory.svelte      the page: two stories to answer, and what it learned
cmd/ethertimes-app/remembering.go          places the stories once the page is opened
internal/memory/                           the space, the storylines, the guesses, what the answers prove
internal/review/running.go                 Judge, the user's word on two stories in the log
internal/store/                            memory.json, and Judged, the user's links and walls
```

### What failed first

1. **Links that are questions.** The language model joined two stories by a question
   and the user said whether the later one went on. On their Mac it read 78 stories
   in 18 minutes. Of 96 of its links read by hand, by one reader, 15 were right and 7
   partly. The page asked three things in one: "This is very poorly thought through."
2. **Small tasks with a prompt under them.** Storylines, whether a story answers a
   question, and which of four headlines does not belong, each guessed by the language
   model with the user's nearest answers beside it as examples. The user: "if we are
   not changing or moving in number space, and if we are not training a model, then
   we're just tinkering with a prompt again, and that's not valid."
3. **Learning from the page alone.** "The approach that we should be looking for should
   be autonomous in the first place, so that the app can actually get better by being
   used by me, so that I don't just have to make a bunch of stuff on top."

### How it learns

- **A story is a point**, where the embedding model puts its headline and blurb, seen
  from the middle of all the stories told, as research already does.
- **A storyline is points with links between them.** A new story is compared with
  every story of it, so each link is one more place from which the next chapter can
  be found. A chapter that is nothing like the first may be close to the third.
- **A wall is a story kept out.** A new story gives up a quarter of how close it lies
  to that one, so what is like it is held back.
- **The app makes links by itself.** Research on a story read a page, or the story's
  own posts link one, that an earlier story was told from, and the two lie as close as
  a storyline does. Somebody who wrote the news linked the two, and nobody has to press
  anything. Either sign alone was wrong too often.
- **The user's word comes on top**: Connect and the trash can on Today, and Yes and No
  on the page. Their No stands over a link of the app.
- **What the app guesses is never a link.** A storyline that grew by its own guesses
  took in more strangers with every step.

Nothing of the space moves, and no language model is asked.

### What was measured before it was built

A cloud session went through the 24 storylines of one report of the user's, marked by
hand by another session, day by day: the closest story of the day is joined at 0.50 or
not, 231 times, and 45 times at most rightly. One run, and the wall's share was picked
after looking.

| What is compared | Chapters found | Others let in |
| --- | --- | --- |
| the first story of the storyline alone | 20 | 16 |
| every linked story | 29 | 27 |
| every linked story, and walls that take a quarter | 22 | 8 |
| the same with answers drawn by lot | 14 | 15 |

Walls that take a half or more, or that keep out whatever lies closer to them than to
the storyline, found fewer. Weights trained on the directions of the space gained
nothing over 270 answers.

**Pulling linked stories together** and pushing those kept out away, each held to its
own place, found 31 and let 19 in here. Another session scored it above walls on the
same marks and 28 to 23. So which is better is open, and how close a story lies to a
storyline is worked out in one place, `goes` in `internal/memory/lines.go`, where one
takes the place of the other.

**The links the app makes by itself**: 11 among the 274 stories of that report, about
10 of them right as the session that built it reads them, with no press of the user's.
Of 621 pairs it could ask about, they change its guess on 10. That is few, so what
the daily work alone brings will show slowly.

### How the page asks

Two storylines that lie close are shown by the newest story of the two and the newest
one before it, under one question: does the later story continue the earlier one. The
app's three guesses are taken down before the answer: by all links and walls, by its
own links, and by the two stories alone. Pairs where the first and the last differ
come first, since only those tell whether it learns. Then the page says what the app
had guessed, and which story led it there.

- A Yes reaches Today as a connection. A No takes two apart there only where they are
  the whole running story. Undo puts back what Today said before.
- An answer changed after the guess was seen still teaches, and counts for no proof.

It writes no draft, and no fact goes from one story to the other, as
[connecting by hand](2026-12-27-connected-by-hand.md) says.

## What would prove it, and what would not

Where the guess with what it learned and the guess by the two stories alone differ, the
user's answer says which was right. The line was set before the first answer:

- **It learns** once at least 20 such answers are in and a coin would have won as many
  of them one time in 200 at most: 17 of 20, 35 of 50, 64 of 100.
- **It gets worse** by the same line the other way.
- **It does not learn** when 100 of them say neither.

The page is looked at after every answer, so the line is a hard one. A coin passes it
somewhere on the way to 100 one time in 40, and a memory right on 7 of 10 passes 19
times in 20. The page shows the three ways side by side, so what the daily work brought
is told apart from what the answers brought.

The pairs asked are those where the two differ first, so the counts say how the ways
compare, not how often the app is right on a day's news.

## What follows

- Nothing runs before the page is opened. Then every headline and blurb is placed once,
  and the numbers are kept while the app is open.
- The file holds the pairs answered, by their ids and the guesses, and no words. The
  links and walls are in `Data.Judged`. A damaged file begins anew.
- Report a Problem carries the file.
- If it does not learn, the package, the file and the page go out, and what the user
  connected stays.
- If it learns, Today's own guess of what a story goes on from is made by it, and
  research takes facts of earlier stories only along links. Some stories were sent with
  the facts of one that was merely alike.
- Merging and splitting stories, which the user asked for too, is the same thing with
  posts for points, a merge for a link and a split for a wall. It is a step of its own,
  since a day's posts are gone the next day and what stays of them has to be found.
- What the answers of research and the wording of drafts can learn from the daily work
  is not in this record.
