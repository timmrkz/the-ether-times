# Numbers scored by their history, not by the model

16 December 2026, for the user's report of that evening: a Collect put
little in Queued, while "a bunch of metrics or data stories point at
data that declined or rose significantly on the week", and he asked
"how do we judge significance in the most performant way so that the
collection can be as fast as possible". He chose, on a card, to score
the stories of a dashboard's numbers in Go and no longer ask the
language model of them, and to queue the best few of them by
themselves. This record covers the score. The queueing is
[Data stories queued by themselves](2026-12-16-data-stories-queued-by-themselves.md).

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
  the report's brief held 40 data stories, stories of findings alone,
  41 findings in all, among 249.
- The judge asked the model of each, about 1 s a story, 40 of the 191
  asks of that run, about 40 s of the run's 248 s.
- The model scored "Stablecoins on Arbitrum One down 2 % in a week" a
  3, a move that series makes in about half of all weeks. The user
  found it in the top quarter of Rejected that evening and called it
  spam.
- The user took Aztec's weekly operations +125 % into the brief, and
  queued Convex's weekly fees +48 % and Unichain's value secured +24 %.
  Rarity alone scored them 1, 1 and 2, since Aztec and Convex move that
  much often. Asked on a card, he chose that a large percent counts on
  its own, beside how rare it is.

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
   write, takes the data stories out of the model's queue, so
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

    internal/stories               numbers.go: a data story gets the score
            |                      of its strongest finding, no model
    internal/sources/data          Finding.stands: rarity in its own history,
            |                      breakout, size and the move, a list's by rule
    internal/store                 Item.Stands, Item.Section

How strongly a move in a chart stands out starts from how rare it is:
the powers of ten of one in how many spans of the move one as large
came, in up to 730 days of its own history before the move's own span.
A move is counted once however many days it stayed as large, so a
week's move seen once a year is 1.7, and 2.86 at most. That is halved
when the number stays inside the range of the month before the move,
and weighed by the number's size, from half at its floor to whole four
powers of ten over it. Then the move adds itself, 1 for a doubling or
more. A record, a round number, or a year's high or low is rare by its
rule, 2.86 or 2.56, weighed the same, with no move added. A series of
fewer than 90 days of moves has the move alone.

A finding in a list stands by its rule: a new leader 2, a newcomer to
the top ten 1.5, from far down up to 1.7, a climb of three or more
places 1.35 to 2, a share of the top that moved 0.5 and 5 times its
points, a week far from the rest its move and up to 0.5 more for how
far, and a list's largest week that stands out by no rule half its
move.

A data story scores 4 from 2, 3 from 1.2, 2 from 0.5, and 1 below. No
number alone is a 5.

On the report's brief this gives PancakeSwap's year low 4, Base's
fees +117 % and Unichain +24 % 3, Aztec +125 % and Convex +48 % 2, and
Arbitrum's stablecoins -2 % 1, read from series of 366 days, the most
an item keeps.

## Later the same evening: a walk brings only what stands out

The user found "Stablecoins on Arbitrum One down 2 % in a week" in the
top quarter of Rejected and asked why the app would report a 2 % move.
It was the largest week of a walk that found nothing standing out,
which a walk brought since 13 December 2026 so every collection had a
number. Asked on a card, he chose that a walk brings only moves that
stand out, and added: when the places visited tell nothing, "explore a
little more" in "other parts of the forest".

So a walk brings the week that stands out most, `bringing` in
`internal/sources/data/data.go`, and only one that stands at least 0.5,
a filler. When nothing new stood out and no week does, it visits 4
places more of the same site, drawn the same way from those not visited
yet, `walkOn`, and again once more, `further`. A site whose 12 places
tell nothing brings nothing.

- Costs: up to 8 more places read a site, each one call of under
  0.5 MB mostly, only on a Collect whose first 4 told nothing. The
  sites are read side by side, so it adds the time of 8 calls to the
  slowest site at most, not timed.
- Wrong if: most Collects bring no number at all, or the moves brought
  are still ones the user rejects.

## Later, 22 December 2026: a bar from what the user takes in

The user asked, of two kinds of data story he never took in, that no
fixed number decides which reach Today. They were a share of a
top that moved a few points, and a small move of a week a walk brings.
In the briefs of 10 to 21 December he passed over all 17 shares, and the
smallest week's move he took in was 14 %.

- A finding says what it moved in and how far, `Measure` and `Moved` in
  `store.Item`, a share of a top or a number against a week before.
- `Store.Bars` works out one bar for each of the two: the smallest move
  that ever ran in a brief that went out, or where none ever did,
  anything larger than all he passed over in the last 20. Under ten
  findings of a kind there is no bar. What he took in never ages out,
  because small moves are no longer offered: with his smallest pick of
  14 % gone the bar would climb to 25 % and then 41 %, past moves he took.
- The reader holds a share of a top and the week a walk brings to it,
  through `sources.Request.Bars`. A row whose share is under it can
  still be told for a week far from the rest. A move rare in a chart's
  own history, a record and a new leader have no bar.
- Until 27 December 2026 `carry` did not offer a share under the bar again,
  and since then it offers no finding again.

The report's briefs give a bar of 22 points for a share, and 14 % for a
week. Every one of the 11 shares on the brief of 21 December is under it.

A kind he never took has no bar again once the briefs that offered it
are more than 20 back, and a few are offered again.

It was wrong if data stories the user would take in go missing: then
the bar follows too few of his picks.

## Later: a number told whole

26 December 2026. The user asked that data stories be good, not only more
of them: "Data stories are very often very problematic and confusing and
false and without context". The findings of 12 to 26 December were held
against the dashboards' numbers of that day. Of 28 findings about a
protocol 27 had the right number, and still told the wrong story:

- Ave.ai's volume "up 135 % in a week" was 2 % on Ethereum and 91 % on
  BSC. PancakeSwap AMM's fees were 0.3 % on Ethereum. A protocol's chart
  counts every chain. Its rise was the one wrong number too: DefiLlama has
  since put the week before right, and it is a fall of 6 %.
- Aave V3's fees "up 131 % in a week" only undid the crash of 3 to 5
  December, as did SMARDEX's "up 1,262 %".
- Aave V3's fees could fall because they went to Aave V4.

So:

- A finding about a protocol, new and about to be told, asks DefiLlama
  once more for its number by chain, `tellWhole` in `onethereum.go`. With
  less than half on Ethereum and the chains on it over 30 days it is not
  told. Otherwise its text says the share, and what the whole project did
  over the same time. A fall is not told when the project fell less than
  half as much, nor a low when the project is at none: "Weekly fees paid to
  Aave V3 at its lowest in a year" was "half of the truth", since Aave V4
  had grown. A move is not told when Ethereum and the chains on it had less
  than half of it, and for a record, a year's high or low and a round number
  the 30 days that led there count. When the share cannot be read the finding
  waits for the next Collect, and the log says why.
- A move that ends where the number stood in the month before it began
  says ", after a fall" or ", after a rise" in its title, and its text the
  day and the number. It counts half of all it is scored by, where only
  its rarity was halved before.
- A record, a round number and a year's high or low say what the number
  was 30 days and a year before, where that went the same way and by a
  tenth or more. A move says a year that went the other way with the word
  still, since two spans told side by side made drafts contradict each
  other on 18 December.
- A row with less than a thousandth of a list's week is not told for its
  week: "RFQ up 194 % in a week" was $1.9 million of $7 billion.
- A move as large as one that came five times or more, and once in 60 days
  or oftener, says it is nothing rare.
- A number a tenth or more under its record says by how much. Given the two
  numbers alone, drafts had $35 million "near" a record of $802 million, and
  the fact check called none of them red.
- Told so, Write still headed 2 of 12 drafts with "nears its record", at 69 %
  and 35 % under it. A rule that put "stays under" there was tried and taken
  out: it also made "nears record low" into "stays under record low". So the
  next day, issue 645, the fact check got the number itself: a finding keeps
  the highest and the lowest its number ever was, `Series.Highest`, and a
  headline that has it near a record it reaches less than three quarters of is
  put right, or takes the finding's own name. See `internal/stories/record.go`.
- A share of a list of fewer than twenty is a share of all of it. A kind of
  DEX says what it is.

It was wrong if a protocol the user follows goes missing: then half is
too much to ask.

The same evening the user asked for stories that give hope over those of less
going on. Those score 2 at most now, see
[the record of what is queued](2026-12-16-data-stories-queued-by-themselves.md#later-the-same-evening-less-going-on-is-not-queued).

## What follows

- Faster: about 40 s less model work in a run like the report's, 40 of
  191 asks of about 1 s each, about 16 % of its 248 s, reasoned from
  its log, not timed. Working out how a finding stands takes
  1.2 µs on 760 days, in a Go benchmark in a cloud session.
- The text of a move now says how many times a move as large came,
  counted the same way, "came twice in the 386 days before", where it
  said on how many days.
- A finding written by an older build has no `Stands` and scores 1, so
  the findings carried from before this build sit at the foot of
  Rejected until their 7 briefs are over.
- The model no longer reads why a number moved in the news of the day.
  A story where news and a finding were grouped together still goes to
  it.
- Wrong if: the user takes into the brief data stories scored 1, or
  rejects most of those scored 4.
