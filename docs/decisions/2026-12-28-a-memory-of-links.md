# A memory of links between stories, tried in the Laboratory

28 December 2026. On 29 December its page came out of the Laboratory, and what
it had shown went into the daily work: see [One memory that learns from its own
choices](2026-12-29-one-memory-that-learns.md). The page, its Grow button and
its exam below are gone from the code.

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

## Six simulations

The first five were worked through for a memory of facts and questions, the first
answer above. Where it lives came out of them and still holds. The sixth is of links
between stories, once those had taken the place of questions.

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

### 6. Extend what is there: Today's running stories

Today puts stories into running stories already, by a rule of research and by what the
user connects and takes out. The links the app makes and the stories kept out would go
in there.

- Layers: `runsOf` in `internal/review` takes two more things in. No new package.
- What moves: Today shows what it learned from the first day on.
- Next changes: one engine for good, and nothing to take the place of later.
- Cost: every wrong link is on Today before anybody knows whether it helps, and there
  is nothing left to compare it with.

## What converges

- **The user's word is kept apart from what the model says**, in 1, 3 and 4, and in
  the store with the rest of what they said, so nothing the model does loses it.
- **A press on Today is a word too**, in 1, 2 and 4.
- **It grows from the stories of today, not from a list of old ones**, in 1, 2, 4
  and 5.

## The decision

The first, with its page in the Laboratory, and on the rule of the sixth. Which stories
go on from one another is said once, `research.GoesOn`: they share a name and lie close.
Today and the memory both go by it, so whatever the memory says differently comes from
what it learned. Once it is proven the sixth is what follows, and this package goes.

```
frontend/src/components/Memory.svelte      the page: two stories to answer, and what it learned
frontend/src/screens/Laboratory.svelte     Grow, the button that has the app make its links
cmd/ethertimes-app/remembering.go          places the stories once the page is opened
internal/memory/                           the space, the storylines, the guesses, what the answers prove
internal/stories/chapter.go                the question the language model answers, which earlier story goes on
internal/review/running.go                 Judge, the user's word on two stories in the log
internal/store/                            memory.json, and Judged, what the user said of two stories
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
3. **Learning from the page alone.** The user: "The approach that we should be looking for should
   be autonomous in the first place, so that the app can actually get better by being
   used by me, so that I don't just have to make a bunch of stuff on top."

4. **The daily work alone.** The first build made links only where research had read an
   earlier story's page. On the user's Mac that gave 3 links over 130 stories, none of them
   new to Today, and all that was left was to answer. They said: "I found it weird that the
   laboratory doesn't do work. There was no grow button for me to click."

### How it learns

- **A story is a point**, where the embedding model puts its headline and blurb, seen
  from the middle of all the stories told.
- **A storyline is points with links between them.** A new story is compared with
  every story of it, so each link is one more place from which the next chapter can
  be found. A chapter that is nothing like the first may be close to the third.
- **A story kept out keeps out what is like it.** Where a new story lies closer to it
  than to the storyline, it stays out too. No number says how strong that is.
- **The app makes links by itself.** Research on a story read a page, or the story's
  own posts link one, that an earlier story was told from, and the two lie as close as
  a storyline does. Somebody who wrote the news linked the two, and nobody has to press
  anything. Under that line most shared pages of one report were of
  other matters.
- **Grow makes the rest of them.** For each story told, the closeness of the space finds
  the six earlier ones closest to it, and the language model says which of them it goes
  on from, or none. One it is 90 % sure of is a link. None keeps the pair apart where
  Today's rule would tie them, since closeness finds a chapter but never says that there
  is none. A story is read once, the newest first, each is kept as it comes, and Stop
  ends it. One whose answer does not fit is left for the next time and stops no other.
- **The user's word comes on top**: Connect and the trash can on Today, and Yes and No
  on the page. What they said last stands, wherever they said it.
- **What the app guesses is never a link.**

Nothing of the space moves. The language model is given no examples of the user's
answers and its question never changes: it makes links, and the links are what is learned.
What the user says stands over any of them. Grow runs only when it is pressed, and each
story waits its turn behind research.

### What was measured

**On marks.** A cloud session went through the 24 storylines of one report of the
user's, marked by hand by another session, day by day. The closest story of the day
goes on or not, 231 times, and 45 times it did. Every row was asked of the same pairs,
by headline alone. One run, and the last row was picked among others after looking.

| What a new story is held against | Chapters found | Others let in | Right of 231 |
| --- | --- | --- | --- |
| the first story alone, as Today's rule has it | 9 | 5 | 190 |
| every linked story | 17 | 7 | 196 |
| every linked story, and what was kept out | 17 | 6 | 197 |

So a link finds about twice the chapters, once somebody made it. Weights trained on the
directions of the space gained nothing over 270 answers.

**On the daily work alone.** Of the 274 stories told in that report the app links 11 by
itself, about 10 rightly as the session that built it reads them. Nine of the 11 Today
ties already by its own rule. The other two change what is said of 5 pairs, in two
storylines. So the pages research reads bring hardly any link that Today lacks, and
what learns so far is what the user says. A better source of links with no press is
what this needs most.

**The links of authors.** In everything collected in 19 days, 3,643 stories, authors link
66 pairs of stories of different days, half of them from lists such as a weekly digest.
Nearly all the others are true. Only one joins two stories that were told, and going over
the untold ones between two told stories was mostly wrong. So they are taken where they
are, and are too few.

**The language model as the one that links.** A cloud session asked it the question Grow
asks of 24 stories of the marked ones, by headline and a sentence, with six earlier
stories out of all 3,717 to pick from. One run, still small.

| | Stories | Linked rightly | Linked wrongly | No link made |
| --- | --- | --- | --- | --- |
| the earlier part was among the six | 14 | 12 | 0 | 2 |
| it was not among the six | 4 | 0 | 0 | 4 |
| there is no earlier part | 6 | 0 | 1 | 5 |

Another session asked it about one pair at a time, day by day over the 24 storylines.
Of 85 later stories the links it was sure of joined 21 rightly and 16 wrongly, Today's
rule along its links 10 and 11. Wanting a second yes left 20 and 9. That is a hint and
no proof, and the user's answers are what decides.

**The first run on the user's Mac,** on 29 December 2026, read 78 stories in 60 seconds. The
links went from 3 to 30, 17 of them new to Today, and the storylines from 12 to 27. The
session that built it read the links the model made: of the 12 Today has too, 11 are
right and 1 is unclear. Of the 17 new ones 8 are right, 6 wrong and 3 unclear. So where
the model says more than Today it is right little more than half the time, by one
reader. 14 pairs where the two differ wait for the user's answers, which decide.

**Pulling linked stories together**, each held to its own place, is a way another session
tried beside this one, and scored above keeping stories out on the same marks, 28 to 23.
Tried here by closeness alone it was no better. Which storyline a story is nearest to is
said in one place, `goOn` in `internal/memory/lines.go`, where one takes the place of
the other.

### How the page asks

Two storylines that lie close are shown by the newest story of the two and the newest
one before it, under one question: does the later story continue the earlier one. The
app's three guesses are taken down before the answer: with all it learned, with its own
links alone, and as Today does it. Each goes by the stories told up to the later one,
since a link of a later day would be hindsight. Pairs where the first and the last
differ come first, since only those tell whether it learns. Then the page says what the
app had guessed, and which story led it there. The two on the page stay until they are
answered, however Grow changes the order meanwhile: "halfway through, it shows me
another pair", as the user said on 29 December 2026.

- A Yes reaches Today as a connection. A No takes two apart there only where they are
  the whole running story. Undo puts back what Today said before.
- A story connected or taken out on Today takes back the answers that said otherwise,
  and those count for no proof any more.
- An answer changed after the guess was seen still teaches, and counts for no proof.

It writes no draft, and no fact goes from one story to the other, as
[connecting by hand](2026-12-27-connected-by-hand.md) says.

## What would prove it, and what would not

Where the guess with what it learned differs from Today's, the user's answer says which
was right. One link can lead to many such answers, all right or all wrong, so each
storyline decides once, by its first. The lines were set before the first answer:

- **It learns** once at least 10 storylines decided and a coin would have won as many
  one time in 200 at most: 10 of 10, 12 of 13, 17 of 20. Once that is so it stays so.
- **It gets worse** by the same line the other way.
- **It does not learn** when 60 say neither.

The page is looked at after every answer, so the line is a hard one. A coin passes it
somewhere on the way to 60 one time in 50. A memory right on 8 of 10 passes nearly
always, and one right on 7 of 10 three times in 4. The page shows the three ways side
by side, so what the daily work brought is told apart from what the answers brought.

The pairs asked are those where the two differ first, so the counts say how the ways
compare, not how often the app is right on a day's news.

## What follows

- Nothing runs before the page is opened. Then every headline and blurb is placed once,
  and the numbers are kept while the app is open.
- The file holds the pairs answered and what the language model linked, by their ids, and no words. The
  user's word is in `Data.Judged`. A damaged file is set aside and it begins anew.
- Report a Problem carries the file.
- If it does not learn, the package, the file and the page go out, and what the user
  connected stays.
- If it learns, Today's running stories take the links and what was kept out in, and
  research takes facts of earlier stories only along links. Some stories were sent with
  the facts of one that was merely alike.
- Merging and splitting stories, which the user asked for too, is the same thing with
  posts for points, a merge for a link and a split for a story kept out. It is a step of its own,
  since a day's posts are gone the next day and what stays of them has to be found.
- What the answers of research and the wording of drafts can learn from the daily work
  is not in this record.
