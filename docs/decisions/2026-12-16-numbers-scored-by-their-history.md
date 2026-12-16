# Numbers scored by their history, not by the model

16 December 2026, for the user's report of that evening: a Collect put
little in Queued, while "a bunch of metrics or data stories point at
data that declined or rose significantly on the week", and he asked
"how do we judge significance in the most performant way so that the
collection can be as fast as possible". He chose, on a card, to score
the stories of a dashboard's numbers in Go and no longer ask the
language model of them, and to queue the best few of them by
themselves. This record covers the score. The queueing is a second
pull request, which names it.

It changes what [Stories told by numbers](2026-12-12-stories-told-by-numbers.md)
decided, that "the judge, not Go, decides what is a story" of
numbers. Go's rules still find what stands out. Now Go also says how
much.

## What was there

Measured on main at cc158af, and in the user's report of 16 December
21:38:

- The reader of dashboards, `internal/sources/data`, gives findings:
  a move, a record, a round number or a year's high or low in a chart,
  a new leader or a newcomer in a list, and, when a walk finds nothing
  standing out, the largest move of a week, `RuleWeek`, which need not
  stand out at all. Each has a weight that orders a site's findings, and
  nothing else reads it.
- `collect.carry` offers a finding no brief ran again for 7 briefs, so
  the report's brief held 41 stories of findings alone among 249.
- The judge asked the model of each, about 1 s a story, 41 of the 191
  asks of that run, about 40 s of 219 s of work on the stories.
- The model scored Aztec's weekly operations +125 % a 3, a move that
  size the series makes on 23 % of its days, and weekly fees of mETH
  Protocol -12 %, which it makes on 37 %, a 2.

## Five designs

1. **Who may know about whom.** How rare a move is needs the whole
   series, up to two years, and a list's rule needs the list. Only the
   reader has both: an item keeps a year at most and a list's finding
   none. So the reader works it out and the item carries it, `Stands`,
   as it carries `Series` and `Place`. The stories read a number, and
   learn nothing of charts or lists.
2. **What changes together.** The rarity, the breakout and the size
   are tuned together with the rules that find a finding, in
   `notable.go` and `boards.go`. The limits that turn a number into a
   score of 1 to 5 change with the judge's scale, in the stories. Two
   files, one each side of the item.
3. **Where state lives.** The score could be worked out anew at every
   run, or kept. The judge's score is kept on the story, and a story of
   numbers is scored once like any other, by the same fingerprint,
   `Judged`, so nothing is scored twice and an older build reads a
   score as it always did.
4. **What runs together.** Scoring before the judge's loop, in one
   write, takes the stories of numbers out of the model's queue, so
   the judge's progress counts only what the model reads. A story that
   mixes news with a finding is still judged, since the news is the
   model's to read.
5. **What a test has to build.** `stands` is a pure function of a
   finding, tested on series written by hand: one that never moved, one
   that moved as much a month before, one that swings every other week.
   The stories' part is a run of the editor with the stand-in model,
   which must not be asked of a number.

## What converges

All five keep the reader as the one that knows a series and a list,
and the stories as the one writer of a story's score. 1 and 2 agree
the item carries how strongly a finding stands out, and the stories
turn it into a score. The section a finding goes in is the same kind
of thing: the reader knows the site, so a site names its section and
the item carries it, `Section`, and a test holds every site to a
section the brief has.

## The decision

    internal/stories               numbers.go: a story of findings alone gets
            |                      the score of its strongest finding, no model
    internal/sources/data          Finding.stands: rarity in its own history,
            |                      breakout, size; a list's rule weight halved
    internal/store                 Item.Stands, Item.Section

How strongly a finding in a chart stands out is the powers of ten of
one in how many days its move happens, in up to 730 days of its own
history: 1.3 for once in 20 days, 2.6 for once a year, 2.86 at most.
It is halved when the number stays inside the range of the month
before the move, and weighed by its size, from half at its floor to
whole four powers of ten over it. A record, a round number, or a
year's high or low is rare by its rule. A series of fewer than 90 days
of moves stands at 0. A finding in a list stands at half its rule's
weight: a new leader 2, a newcomer to the top ten or a climb 1.3 to 2.3, a share of
the top that moved 1 or a little more.

A story of findings alone scores 4 from 2, 3 from 1.2, 2 from 0.5,
and 1 below. No number alone is a 5.

## What follows

- Faster: about 40 s less model work in a run like the report's, 41 of
  191 asks of about 1 s each, reasoned from its log, not timed. Working
  out how a finding stands takes 1.2 µs on 760 days, in a Go benchmark
  in a cloud session.
- A finding written by an older build has no `Stands` and scores 1, so
  the findings carried from before this build sit at the foot of
  Rejected until their 7 briefs are over.
- The model no longer reads why a number moved in the news of the day.
  A story where news and a finding were grouped together still goes to
  it.
- Wrong if: the user takes into the brief stories of numbers scored 1
  or 2, or rejects most of those scored 4.
