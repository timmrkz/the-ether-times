# How good the briefs are is counted from the briefs

26 December 2026.

## The problem

The user, 25 December 2026: "How many facts do we get right and wrong? How
diverse are the stories that we tell? What are the ratios between quote data
and bookmark stories? What are the areas that our briefs cover? How can that
be qualified? And how well are we doing those? All of those things I would
love to get measured." And of the words they change in a blurb: "tell the
tracing thread that this must be measured in the app too", a sentence dragged
from another draft being "the same as me writing words".

What it needs is there: every brief is kept whole, with its stories, their
items, every draft and the words that went out, at 0.2 to 2.5 MB each. Two
things were missing. How many sentences the fact check read was only in the
log, so the ones it put right were of nothing. And nobody had read what it
passes and what it doubts against the sources, so a page of its count would
have drawn a guess as a fact.

## Five simulations

### 1. Who may know about whom: a package over the briefs

`internal/quality` is handed briefs and gives counts.

- Layers: on layer 3, over `internal/store`, `internal/stories`,
  `internal/research` for whom a headline names and `internal/brief` for whom
  a story credits. Names that cross: `Of`, `PageOf` and the types of the page.
- What moves: what kind a story is of, from the rows of Today into
  `stories.KindOf`, which both ask.
- Next changes: another measure is a row in one table and its words in one
  file of the interface.
- Cost: a package more, that leans on four others.

### 2. What changes together: beside the times, in `internal/timings`

The page is one, so its rules are in one package.

- Layers: the reader of the lines would know briefs, items and drafts.
- What moves: nothing.
- Next changes: a measure of the briefs is written in the package of the
  lines, which shares with it the word usual and nothing else. The times
  are lines kept five weeks, the briefs are kept for good.
- Cost: two life cycles behind one door.

### 3. Where state lives and how long: a score written as a brief goes out

Publish counts once and keeps the numbers in the brief.

- Layers: `internal/publish` would ask for the counts. Names that cross: the
  score, read by builds older and newer than the one that wrote it.
- What moves: a second copy of what the brief says already.
- Next changes: a rule made better leaves the old briefs counted by the old
  one, so two weeks side by side are not of the same thing.
- Cost: the briefs sent so far would have no score.

### 4. What runs together: counted as things happen

Each check, each key typed and each publish adds to a count.

- Layers: a counter in the editor, the review and publishing.
- What moves: the rule, into three packages.
- Next changes: every one is made in three places, and an undo has to count
  back.
- Cost: work on the paths a person waits on, for a page that is mostly
  closed. What the user changed is not known until the brief is out.

### 5. What a test has to build: a brief in, numbers out

A test makes a `store.Brief` in a few lines and checks the page.

- Layers: as in 1. Names that cross: as in 1.
- What moves: nothing.
- Next changes: a brief that was counted wrongly becomes a test.
- Cost: none beside 1.

## What converges

- **Counted when the tab is opened, nothing kept**, in 1, 2 and 5. The
  sixteen briefs of the user's report of 25 December take 0.2 s to read and
  count in a cloud session, and only one that changed is read again,
  `store.PerBrief`.
- **The rules in Go, in a package of their own**, in 1 and 5.
- **What cannot be counted afterwards is written down where it happens**, the
  one thing 3 and 4 are right about: how many sentences the fact check read
  goes into the draft it read, `store.Draft`'s `Checked`, beside those it put
  right.

## The decision

```
1  frontend              the tab Briefs of Performance.svelte
2  cmd/ethertimes-app    performance.go: which briefs, and the sources' names
3  internal/quality      what each brief counts, and beside the others
3  internal/stories      KindOf, and Checked on the drafts it checked
3  internal/research     Names, whom a headline names
4  internal/store        the briefs as they are kept
```

- **Only briefs that went out**, over the stories they ran.
- **Eight counts**: how many areas, how many stories from numbers and from
  bookmarks, how many tell of nobody told of before, how many different
  sources, the words the user changed in a blurb, the headlines and the
  blurbs that went out as written, and the sentences the fact check put
  right of all it read.
- **Told of before** goes by the names in the headline, as research finds
  what a story is about: the same name in a story over it or in one of the
  five briefs before, as many as the days news stays news.
- **The words changed** are held against the draft closest to the blurb,
  word by word in their order. On the user's report this gives what a count
  made by another script gave for the same days, 9.7 words a blurb from 19 to 24 December, 91 % of
  the headlines kept and 26 % of the blurbs.
- **Usual is the brief in the middle** of all but the last, as on the rest of
  the page, over 30 days whichever are shown.
- **It shows and does not judge.** No number is called good or bad and none
  has the colour of a warning: what is good is the user's to say for each.
- **Every count is of the rows under it.** The tab lists the stories of the
  brief looked at, with what each counts for, so a number can be followed to
  the story.

## How true the fact check is

Read against their sources by the session that built this, a language model
too, before the page was drawn: every draft of 13 stories of 24 and 25
December, 300 sentences, headlines counted.

| | Were wrong, or in no source | Were right | Together |
| --- | ---: | ---: | ---: |
| Put right by the fact check | 16 | 12 | 28 |
| Let through | 17 | 255 | 272 |
| Together | 33 | 267 | 300 |

- **It finds about half of what is wrong**, 16 of 33, and 12 of the 28 it put
  right had been right. Those were only worded anew, and stayed right.
- **Of the 17 it let through**, 10 said something wrong and 7 what no source
  says. Six of them are of one story, whose drafts mixed up two wallets, and
  one sentence it had put right there was still wrong.
- **So the count of sentences put right is no count of errors**, though the
  two are near each other, 28 and 33. The card is called for what it counts,
  and its info mark says what this reading found.
- In nine of the 13 stories the check had doubted something, more than in a
  usual story, so the share put right, 9 %, is likely higher than elsewhere.
- It was one reading by one reader, so the numbers say about how much, and
  nothing finer.

## What follows

- The sentences checked are counted from this build on. The briefs before
  have none, and their card says so.
- A headline that names nobody counts as new, and so does one that says the
  same of somebody by another name. The first word of a headline counts as a
  name only when more than its capital says so, so one that opens with Lido
  and names nobody else counts as new too.
- Words typed into a card after a polish count as changed with the polish,
  since the polish's own words are not kept once they are the user's.
- It was wrong if the numbers do not move when the briefs get better or worse
  by the user's own eye.
