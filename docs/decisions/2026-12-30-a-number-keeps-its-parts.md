# A number keeps its parts

30 December 2026. Part of the issue on drafts that say something false.

## The problem

On 29 December 2026 a first pull request put a month's fees told as one day's right
after the draft was written. The user asked: "How fundamental is this change here,
and how much is just working around stuff and tinkering? Asked differently, what's
the ideal solution in a perfect world?" They closed it and asked for ideas that
improve this "structurally, fundamentally, at its core, with the requirement that
whatever we are changing and doing is able to actually improve itself or the system
around it over time by using the app".

A false draft is mostly made of right words joined wrongly. A dashboard's number is
where the app itself is to blame. It reads whose the number is, what is counted, how
much and over which days, each for certain, and then throws the parts away into
sentences: "In the 30 days before: $1.28 million, 11th." That is BlackRock BUIDL's,
the line does not say so, and the draft of another fund took it for its own. "Weekly
transactions on Ink was 7.82 million on 15 December" is the app's own line too, and
drafts that gave the week to that day only repeated it.

**How often,** counted over the drafts of 20 briefs in the user's report of 29
December 2026, by the code of this change with the numbers read back out of the old
lines: 383 stories, 11,038 sentences, 531 of them tell such a number, 9 tell it as
another's or as a day's. The session read those 9 and holds all of them for wrong, 6
by their days and 3 by their owner. The rules were made on the same drafts, so
this says that they work there and nothing about how much they miss.

It is a small part of the issue. Of 19 false drafts read one by one, 6 bend a line
the app wrote, 4 of these by calling a thing what it is not, which is no number and
stays open like the other 13.

## Five designs

### 1. Words that stand alone

Principle: whoever reads one sentence has all of it.

- Layers: none new, `internal/sources/data` alone.
- What moves: the lines of a finding. Each names whose number it is and its days.
- Next changes touch: every kind of finding, by hand.
- Cost: longer lines, some 200 letters a finding.
- What it can't do: know when a draft gets it wrong all the same.

### 2. A table for Write

Principle: numbers are data, and sentences are for people.

- Layers: a table in the prompt, from the store.
- What moves: dashboards' numbers out of the pages.
- Next changes touch: the prompt, the fact check, and what a source is.
- Cost: a story of a dashboard is researched and written another way than every
  other one, which the user ruled out: one way for every story.

### 3. Gaps the app fills

Principle: the model never writes a number.

- Layers: Write gives "{1}", and code puts the number, its owner and its days there.
- What moves: half of writing into code.
- Cost: sentences that read like a form, and every number of a page needs a gap as
  well, or there are two ways again.

### 4. Parts read back out of the words

Principle: change nothing before the draft, and be clever after it.

- Layers: none new. The closed pull request was this one.
- Cost: every line the app writes needs a pattern that reads it again, and a line
  that names nobody can't be read by any.

### 5. Parts kept beside the words

Principle: what is known for certain is never thrown away.

- Layers: one type in the store, filled where the number is read, carried by
  everything that carries its words, read by the fact check.
- What moves: nothing. An item and a fact each gain one field.
- Next changes touch: whatever makes a finding, to give its numbers.
- Cost: the same number in two forms, so both have to come out of one step.

## What converges

Four of five need the parts to be known to code after the words are made, and only 5
gives that without a second way for stories of dashboards. Design 1 is in 2, 3 and
5: wherever words are left, they have to be whole. Only 2 and 3 change what the
model is asked, and neither works for a number a web page states.

## The decision

Design 5, with the lines of design 1.

```
internal/stories         holds each sentence of a draft against the parts
internal/research        a fact takes along the parts of its sentence
internal/sources/data    makes the words and the parts in one step
internal/store           Number, on Item, Fact and Sentence, and a kind of Choice
```

- **`store.Number`** is of whom, what, how much, up to which day and over how many. No
  model fills one in. What the app isn't sure of stays empty.
- **A fact keeps the numbers its quote has,** `Fact.Numbers`, so they come along when a
  later story is told from it. That is how the app sees that $1.28 million is
  BlackRock BUIDL's in the story of another fund.
- **The fact check compares, in code,** `internal/stories/bent.go`: a number told as
  another's, or 30 days told as one. It is silent as soon as anything speaks for the
  sentence: a line of the sources that says it so, a fact, or the name or the days
  anywhere before it in the draft. A wrong one missed is better than a right one
  changed.
- **What is found is put right by what is known.** The model that mends the sentence is
  told whose number it is and of which days. If that comes to nothing the sentence
  goes, and it is red only where nothing would be left. It never reads the user's own
  words, which are checked as before.
- **How each round came out is kept** as a choice, `store.ChoiceBends`, in the record
  of [one memory that learns](2026-12-29-one-memory-that-learns.md): the sentences that
  told a known number rightly, the one that bent it, and what the language model had
  thought of each.

It is one way for every story: a news story whose research came upon a dashboard's
number is held to it just the same.

## What grows with use, and what is a hope

**Grows, with nobody asked:** the record of real sentences of the app's own writer,
each surely right or surely bent, and the numbers of earlier stories, by which a
borrowed one is known.

**A hope:** that a fact checker learns from that record and then sees the mistakes no
code can be sure of. [LEARNING.md](../LEARNING.md) says it takes about 100 false
sentences. Of the 9 found in 20 briefs some are one mistake told twice, and with the new lines
there should be fewer, so this alone comes to 100 in half a year at best. Until
something learns from it, this change is a fix and a guard, not a foundation.

**Not measured:** whether the writer gets fewer numbers wrong with the new lines. The
log says it from now on, `bent` of the fact check.

## What follows

- A finding read before this has no numbers, and nothing is made up for it.
- Lists, rollups and charts give theirs. Pegs, hours, venues, ranks, a spike's
  contracts and its senders do not yet, and each is a few lines where it is made.
- It was wrong if `bent` counts sentences that were right, seen in a draft's `Mended`,
  or if it stays at 0 while the user still finds numbers of others in drafts.
