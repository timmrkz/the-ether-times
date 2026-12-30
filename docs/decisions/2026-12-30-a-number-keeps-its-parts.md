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

**How often** is not known, only that it happens. The code of this change was run over
the drafts of 20 briefs in the user's report of 29 December 2026, with the numbers
read back out of the old lines: 383 stories, 11,038 sentences. Another agent checked the
setup and read what it found. Then the rules were changed to what stands here, and
the table is of these, which nobody checked again. One run each, on the drafts the
rules were made on:

| What the script knew of | Sentences that tell a known number | Looked bent |
| --- | ---: | ---: |
| what the stories had, in the old lines | 506 | 6 |
| the same, worded as the new lines are | 506 | 9 |
| and by hand every number earlier briefs had of the same list | 510 | 12 |
| and by hand every number of every brief | 643 | 10 |

- The 12 are wrong by their sources, and they are 5 mistakes told several times: 9 give
  7 or 30 days to one day, 3 give one fund the fees of another.
- **That the app would have known the other fund's number is not shown.** The script put
  it in by hand. No fact the report still holds with that story has it.
- The last row is a stress and no case of the app's. One sentence of its 10 is of
  something else that happens to be the same amount.
- **It misses more than it finds.** In 90 others drawn at random the agent found 2 surely
  wrong and 4 to argue about, which would be 10 to 25 of the 395 different ones.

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
internal/store           Number, on Item, Fact and Sentence
```

- **`store.Number`** is of whom, what, how much, up to which day and over how many. No
  model fills one in. What the app isn't sure of stays empty.
- **A fact keeps the numbers its quote has,** `Fact.Numbers`, so they come along when a
  later story is told from it. That is how the app sees that $1.28 million is
  BlackRock BUIDL's in the story of another fund.
- **The fact check notices, in code,** `internal/stories/bent.go`: a number told with
  all its digits where nothing says that it is another's, or 30 days told as their
  last one. It is silent as soon as anything speaks for the sentence: a line of a page
  that has the number and names somebody else, or the name or the days anywhere before
  it in the draft.
- **It only raises a doubt.** The model that puts sentences right is told whose the number
  is and of which days, and writes the sentence again or leaves it. Code takes no
  sentence out and marks none in red.
- The user's own words are not held against it.

The first version was surer of itself. It took a bent sentence out, and red where that
could not be. The review broke it: OP Mainnet told as Optimism was bent,
so was an unrelated sum of the same size, and with a sentence about one fund gone, the
"It" of the next one was another fund. A wrong sentence made by the check is the very
mistake it was for. What code knows for certain is the number, never what a
sentence means by it.

A record of every bent sentence, for something to learn from, was built and taken out
as well. It called right whatever the check was silent on. The numbers, the drafts and
the sentences put right are kept in the brief, so the same can be read back from
them any day.

It is one way for every story: a news story whose research came upon a dashboard's
number is held to it just the same.

## What grows with use, and what is a hope

**Grows, with nobody asked:** the numbers the app knows whole. Every Collect adds some, an
earlier story hands its own on to the next one, and whoever ties facts to the things
they are about has the names here, `Number.Of`.

**A hope:** that a fact checker learns from the mistakes found this way and then sees
those no code can. [LEARNING.md](../LEARNING.md) says it takes about 100 false sentences.
5 mistakes in 20 briefs would take over a year, and with the new lines there should be fewer.

So by the four kinds of change there, this is a fix, and a guard that only asks. It is
not foundational, and nothing in it makes tomorrow's draft better because of today's.

**Not measured:** whether the writer gets fewer numbers wrong with the new lines, and how
often the model puts a bent one right. The log says from now on how many looked bent,
`bent` of the fact check.

## What follows

- A finding read before this has no numbers, and nothing is made up for it.
- Lists, rollups and charts give theirs. Pegs, hours, venues, ranks, a spike's
  contracts and its senders do not yet, and each is a few lines where it is made.
- DefiLlama's sums end the day before they are read, held against the days they add up
  for its fees, DEX and options volumes. The lines say that day now, where a draft used
  to give the day of reading. Ethproofs does not say when its 7 days end, so its line
  has the day of reading, unchecked.
- This is the second link of a chain on questions, research and memory, which the user
  wants merged together. `stories.Agree` says for the links after it whether two
  readings of one number are the same, another, or can't be told. It answers only for
  one name, one measure and the same days, so it says nothing of two sites that call
  a measure by different names. Nothing in this link asks it.
- It was wrong if `bent` counts sentences that were right, seen in a draft's `Mended`,
  or if it stays at 0 while the user still finds numbers of others in drafts.
