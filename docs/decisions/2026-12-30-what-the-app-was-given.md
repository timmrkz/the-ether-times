# What the app was given stays whole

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

**How often** is not known, only that it happens. A script looked for such numbers in
the drafts of 20 briefs, 383 stories, in the user's report of 29 December 2026, and
found 5 mistakes. In 90 sentences it let through, drawn at random, another agent found 2
surely wrong, so it missed more than it found.

It is a small part of the issue. Of 19 false drafts read one by one, 6 bend a line
the app wrote, 4 of these by calling a thing what it is not, which is no number and
stays open like the other 13.

**It is not about numbers.** This began as a type for numbers alone. The user said on 30
December 2026: "numbers are just one type of fact", and "what we need are generic
information space solutions in order to organize facts so that we can link questions
with answers". A list that says Obex runs on Ethereum, or that a bridge was hacked on
ApeChain, gives the app a small fact as whole as a dashboard's fees, and the app threw
that away the same way. So below, a dashboard's number is the example the designs were
worked through on, and what was built holds any small fact.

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
  everything that carries its words, read by whoever compares two facts.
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
internal/research        a fact takes along the small facts its sentence tells
internal/sources/data    a dashboard, makes the words and the parts in one step
internal/sources/events  a list of hacks and of new apps, the same
internal/store           Given, on Item, Linked, Fact and Sentence
internal/grammar         Known.Fact, a small fact known whole as one read from a sentence,
                         and SamePlace, whether two places say the same
```

- **`store.Given`** is of whom, what is said, what that is, up to which day and over how
  many. What it is can be an amount, a name or a thing: "Obex", "runs on", "Ethereum". No
  model fills one in, and what the app isn't sure of stays empty.
- **What is said is only that,** "transactions on Ink". The days have fields of their
  own, and so has how a number was worked out where it is no reading, `Given.As`: a
  usual day, a mean or a median. So a day and a week of one thing carry one name, and
  nobody reads back from words what the app knew as it made them.
- **One way to write a dashboard's,** `internal/sources/data/parts.go`. The words are
  written with what `counter.on` gives back, and that keeps the parts. So it holds for
  everything the app reads itself: every kind of finding, the pages behind one, the
  sentences of a series, and every sentence a tool gives research. There is no list of
  the readers that do it. A test of each of them fails on an amount told without parts.
- **A fact keeps those its quote has,** `Fact.Given`, so they come along when a later
  story is told from it. $1.28 million is BlackRock BUIDL's in the story of another fund
  too, and what an account holds is the account's, never its fund's.
- **It is the small fact the grammar finds,** `grammar.Known.Fact`. "The fees of Ink are
  $1.28 million" read on a page and the same from a dashboard are one act with the same
  places, so nobody who holds two facts against each other asks where one came from.
- **One comparison of two places,** `grammar.SamePlace`, for a name, a thing, an amount
  and a day alike. A comparison of two numbers by their fields, `stories.Agree`, was
  built first and is out: it was a second way for one kind of fact.

**Told and not kept:** a round number that was passed, a share or a change worked out of
two that are kept, what a sample of a chain's blocks says, and so far what one
transaction moved.

### A check of finished drafts, built and taken out

The first version of this change also held each sentence of a draft against the numbers
of its story, in code of its own with lists of words that speak for a sentence. The
user asked on 30 December 2026 how it fits the memory model: "No workarounds, no
tinkering, no weird exceptions." It was one. It looked facts up in a second way, for
drafts alone, for numbers alone, and nothing it did made the app better at anything.

A draft's sentence is to be held against the known facts the way a question or a new
fact is, with the same lookup and the same comparison. Whose number it is comes out of
that by itself. It is built on those once they are in, as a change of its own, and
the fact check stays as it is until then.

## Where it stands in the memory model

Questions, answers and research are to stand on one memory: facts, the things they are
about, and how they hang together. This is a part of it, not a neighbour:

- **Things.** `Given.Of` is a name nobody has to find in a sentence, one of the ways a
  thing comes into the memory.
- **Facts.** A dashboard's or a tool's sentence is a fact with its parts given, where one
  of a page has to be taken apart first.
- **Links.** Two facts say the same, go on from each other or speak against each other.
  The graph asks that of their places, one by one, and doesn't ask what kind of fact
  either is. Two sites that call one measure by different names stay two until the
  measure's words are found to mean the same, as with any other two facts.

## What grows with use

The small facts the app knows whole. Every Collect and every research adds some, and an
earlier story hands its own on to the next one.

**It learns nothing by itself.** By the four kinds of change in
[LEARNING.md](../LEARNING.md) it is the ground others learn on, and alone it makes no
draft better but by its lines, which name whose a number is and its days. **Not
measured:** how many fewer numbers go wrong in drafts with the new lines.

## What follows

- An item read before this has none, and nothing is made up for it.
- DefiLlama's sums end the day before they are read, held against the days they add up
  for its fees, DEX and options volumes. The lines say that day now, where a draft used
  to give the day of reading. Ethproofs does not say when its 7 days end, so its line
  has the day of reading, unchecked. What burned the most ETH in 30 days has no day,
  since its site gives none.
- A reader of another list gives its small facts the same way, in the step that writes
  its words.
- It was wrong if the links after this one have to read a small fact back out of the
  words of a dashboard or a list, or ask whether a fact is a number.
