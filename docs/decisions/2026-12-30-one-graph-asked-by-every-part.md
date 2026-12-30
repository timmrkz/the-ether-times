# One graph, asked by every part

30 December 2026. The third part of a chain: sentences taken apart, numbers that
keep their parts, this, and on it which questions are asked and what was told before.

## The problem

The user, 29 December 2026, of what the app learns: it "must be able to be found",
and of a graph of known things and facts: "I think that's what we need to do as
well." On the 30th: names found by capital letters are "not good enough", "I think
the graph is the thing that research should use first", and of three faults mended
one by one: "I don't want workarounds. I don't want any type of weird exceptions for
special cases. I want that the solutions for those problems get fundamentally
integrated into the memory model."

What was there: four parts each asked in a way of their own whether the app knows
something already. Research held questions against sentences by closeness and words.
A draft's numbers were checked by lists of words. News told before was found by
closeness, with an exception for hacks. Two posts were one event by five numbers.

Counted in a report of 29 December 2026: of 473 questions research raised itself, 7
came back in some form, and 232 of 326 that name something of their own have an earlier
fact on it from another story. So facts hang on things, not on questions. All facts
kept are under a megabyte.

## Five simulations

1. **Where state lives.** A file of facts of its own. Undo, Remove, a merge, a press
   taken back and Forget would each have to reach into it. A fact could outlive its
   story easily. Two copies of everything to keep the same.
2. **What is kept once.** The briefs hold the facts, and the graph is made of them
   again. No act has to know of it. It costs the making, about 0.9 ms a fact on a
   cloud machine, one run over 4,112 facts, so a brief's facts are taken apart once.
3. **Who may know about whom.** In `internal/memory/`, where links of stories are.
   But that part uses research, and research asks most, so the two would be in a loop.
4. **What changes together.** Names written on each fact in the store. A better rule
   for names would leave every old fact with its old names.
5. **What a test has to build.** A part without memory or files: facts go in, an answer
   comes out. A test hands it two sentences.

## What converges

In 2, 4 and 5 what can be worked out again is not written down. In all but 1 the
sentence stays as its page says it, and a name points to it. 3 shows the place: under
everything that asks.

## The decision

2 with 5, in `internal/graph/`, under research, the review and the memory:

```
internal/research   asks, and says what it makes of it, the other parts after it
internal/graph      Take and Ask, a sentence or a question taken apart
                    Find, the facts most like one
                    Compare, what two say of each other
internal/stories    what amounts agree
internal/grammar    who, what, to whom, and which words are names
internal/store      the briefs, which hold the facts
```

- **Compare gives one of six answers:** same, next step, fills, against, other, and
  unknown, which is what it says of nearly every pair. Unknown is never a no.
- **A name** is found by the grammar alone, which weighs a capital itself, and then looked
  up in the words of every other, "the inverse lookup", as the user asked. So one fact that
  tells a name makes it known in all. How often a word was a name in the facts kept is
  weighed in there: Ethereum is one in any text, and base only where the text says so too.
  One name in several spellings is one: Butter Network and ButterNetwork, with and without
  accents. Find says how who asks spells it, `Near.Named`.
- **A sentence holds small facts,** `Fact.Small`: an act with who, what, when and how much
  around it, one to three words each. The user, 30 December 2026: "A fact is the atomic
  unit that carries knowledge." The sentence, its page and its day are the proof. They are
  worked out and not kept, like all else here, so a better grammar mends the old ones.
- **A question is a small fact with one place empty,** and what stands there in a kept fact
  is the answer, `Says.Filled`, "Kraken" and never the sentence. A person, a day and an
  amount are places alike and are held against the gap in one way, see `fill.go`. "Numbers
  are just one type of fact", as the user said that day.
- **A fact knows its page's title and day,** `store.Read`, kept with the page as research
  reads it. Of 4,386 facts in one report 3,611 had neither, since only the pages of posts
  kept theirs, and 1,022 name nobody in their own words, "The network took in $395k last
  week". For a page read before 30 December 2026 the pages the app kept say it, 1,545 of
  2,900 in that report.
- **No better way of finding names helps those facts.** Of 104 without one, 45 drawn by
  lot and all 59 without a capital letter, one Claude read 2 with a name in them, a site
  and an address. Practice, setup not checked. So the number space waits until text in
  small letters is read in some number.
- **What is said comes before the saying of it.** "Paribu says it covered the loss"
  tells that it covered the loss. The act under another is the event, with its own time.
- **What the app was given whole is a small fact like any other,** `Fact.Given`, a
  dashboard's fees as well as the chain an app runs on. It stands behind those read from the
  words, fills a gap the same way, and is held against another place by place.
- **Find goes by names, not by meaning.** Research puts what it gives beside the
  sentences closest in meaning.
- **Who asks today:** research alone, for the facts on whom a question names and for how
  much of it a sentence has. Which questions are worth asking reads Same and Fills in the
  next pull request of the chain. News told before was tried with the degrees and does not
  weigh them yet, see [its record](2026-12-22-news-of-a-recent-brief-comes-back.md).
  A draft's sentence, two posts on one event and the next page to read still ask in ways of
  their own, and follow one by one.

## Research asks it first

"Why do it sequentially anyway?", the user asked on 30 December 2026. "The app can look
into pages, look into the graph all at the same time, and only if there are logical
sequences or dependencies, then we do one step after another."

| Before | Now |
| --- | --- |
| the first pages, then the tools, then memory by the story's own words | memory beside the pages of every turn, and the tools beside the first |
| what memory said closed a question, however old | it waits until those pages and the tools were heard, and answers only what none of them does. Its day is shown to the language model, and is a hint of the choice |
| what research found on the page of an item was hidden behind the item, which holds the first lines alone | all of it is there: 907 of the 4,112 facts of the 20 briefs of December 2026 could not be found again |
| what other stories brought was a choice apart that taught nothing | one choice of an answer, with hints more: whether the sentence is about the story, how much of the question it has, part by part, `Says.Fit`, how many pages give one answer, and how old it is |

What is still one after another, and why:

- A story's first research has no question of its own before its first pages are read,
  but for its note's. Those they raise are asked of memory beside the second pages.
- What memory and the tools said is taken up before the next pages are planned, so the
  plan is for what nobody knows yet.
- The web is paid for, so it is asked last, and memory before it.

`Fit` orders nothing yet. On 26 questions with a known answer closeness and words put it
first for 13, and with `Fit` added for 10 to 12. These cases were used before, so it is
practice and no proof. It is kept with every choice, so the presses on Memory can teach
what it is worth.

## Does it find more?

Not shown. 65 questions the app asked from 24 to 29 December 2026, each with only what the
app knew by the day before, two readers who were not told the ways, setup and outcome each
checked by an agent. Among the four sentences held against a question an answer or a part
of one stood for 13 as before and for 15 now: 10 of them both, 3 only before, 5 only now.
The line was 6 more. Whole answers alone were 7 before and 6 now. The 3 lost are one more
than the line for harm: more sentences to choose from pushed them out of the four. All
that was won came from asking every story by rare words, none from the graph alone.

Of 40 facts another story had brought, asked for by a story that has nothing to do with
them, 33 stand among the four, 32 of them without the graph. Before looked only at pages
about the story, so it could hardly find any.

The order looked like the weak place. Of 16 answers put in on purpose 7 came among the four, and
the line was 12. None of the 6 put in for the graph to find did. One reason is mended: a
name in another spelling was found and then counted as no word shared. That brought one
more, 8 of 16, so most of it is open.

Eight sentences in place of four were tried next, since for all 18 questions any way
answered something stood among the first eight. Setup and outcome checked, 195 questions
no trial had used, with the titles of pages: for 27 an answer or a part stood among the
first four, and for none at place 5 to 8 alone, so at most 1.9 in 100 could gain and the
language model was not asked. With the titles it was 27 and without them 26.

So the order is not what holds memory back. For 168 of the 195 nothing among the first
eight helps, and of the 47 of December that neither way answered an agent searching all
the app held by hand found nothing for 40. What memory holds is still too little of what
the app asks.

## Small facts, and what they are good for so far

Names, on 212 sentences by two readers used once before, so practice. Found and right in
one number, of 100, with the names the graph knows looked up too:

| Sentences | Before | Now | Change |
| --- | ---: | ---: | ---: |
| small letters, by lot | 65 | 68 | 5 % better |
| small letters, everyday words | 73 | 78 | 7 % better |
| as written, by lot | 73 | 75 | 3 % better |
| as written, everyday words | 83 | 86 | 4 % better |

It finds fewer and is wrong less often: right went from 57 to 68 of 100 in small letters.

**Finding what a new question asks for: not shown.** 160 questions with an answer in
memory, setup and outcome checked by an agent. The right answer stood first for 93 with
small facts, verbs alike and sentences together, and for 94 with a search of sentences
alone, 80 of them the same. Small facts alone, in this form, 56. So the sentence finds, and the
small fact is what is given and linked.

**In the right sentence** the gap is filled rightly for 129 of 194, 111 before the grammar
found times by their form, and the grammar's cutter,
which learned from marks, is right for 142. One of the two is for 161. Practice, the
script's own marks. The reading model took the cutter's place since, see
[its record](2026-12-30-a-small-model-that-reads.md).

**A question asked before** needs none of it: of the same 160, worded anew by somebody
else, 116 led to a right answer without a search or a model and 15 to a wrong one, most
because the answer was cut out of its sentence again rather than given as it was kept.

**Verbs that mean one act** are placed once each in the number space by `graph.Verbs`,
about 11 ms a verb in the cloud, and kept as long as the app runs. "Halted" then stands
closer to "paused". On the 194 practice questions, ranked by the fit alone, the right
sentence stood among the first five of 2942 for 113 with them and 116 without, and the gap was
filled rightly for 112 and 111. Which fit moved by more than 0.05, it was up for 10 and
down for 4. So here it is as good, not better, and it is in for the acts only it tells.

**Questions made ahead from every small fact by the grammar**, 12338 of them, brought the
right answer to the top for 34 and 35 of 97, and added nothing beside the search of
sentences, 74 and 57 with them against 76 and 62. Many read badly, "Mainnet is what?".
Not shown, and open for better made ones.

**What else a question says has to agree,** the $20 million of "When did Aave raise $20
million?", held against the same place of a fact by `grammar.SamePlace`. A fact where it
surely is another fills no gap. On 194 practice questions, ranked by the fit alone, the
right one of 2942 sentences stood first for 91 and before for 82, 79 of them the same, and
among the first five for 121 and 116, all of those among them. Practice, no setup checked.

**Verbs that mean one act could be learned by reading**, two pages of one week that tell the
same things and amounts with another verb, "bought back" and "repurchased". Of 23 pairs told
of two different things two blind readers called 18 one act and 5 steps of one. It needs every
sentence of every page taken apart, 65 s in the cloud for the 20 days of one report, while the
4295 noted sentences alone teach one pair. It grows with the days read, 7 pairs of two things
from 5 days and 23 from 20. But of 15 known facts that only another verb hid it tied none, so
it is not built.

**So the small facts of whole pages are not kept.** They are taken from the few sentences that
lie near what is asked, under a millisecond each, by the grammar as it is that day. A file
of them would need every page taken apart again whenever the grammar gets better, and
nothing asks for all of them at once. Should the words of old pages go one day while what they
said stays, that file is the way.

**The whole pages research read** are asked too, not only the sentences it noted of them,
`research.ReadOf`. Of 57 questions the app had left open, one blind reader found an answer
or a part of one for 7 among the four nearest noted sentences, and for 11 with the whole
pages, none lost. That is a first look. What a question never meets does no harm: with four
times as many sentences the nearest one was right for 169 of 194 practice questions instead
of 175, and the sentences handed on by their words still held the right one for 193, as
before. So no part guesses which sentence is worth keeping.

**When a fact is so is read from its own words,** `graph.Fact.When` on `stories.SpanOf`: a
day, a month, "yesterday", "since 3 December", "by August". The day of its page only says
from where to count, since "the date of a page does not automatically equal the date of the
event", as the user said on 30 December 2026, and a fact that says no day has none. It is
worked out each time, so a page whose day is put right puts right every "yesterday" on it.
What was done on Tuesday and again on Wednesday is not one fact. Of 1500 kept sentences 405
name a time and 277 had a small fact with one, 359 since the grammar finds times by their
form. The session that built it read 70 of the 277 and found 6 wrong, a year of another number or the day of what came before. The rest name
the time of a thing, "the April 2026 exploit", or the parser misses its place.

**No fact is taken away because a later one says otherwise.** The other way was counted
first, on 80 pairs that tell one act with another value in one place, two readers, setup
checked, outcome not. The later one replaced the earlier for 7. For 46 both stay true, a
fear index of Monday and one of Tuesday, 24 tell the same thing, and on 3 the readers
differ. So every value stays with its own day, `Fact.When`, and the question picks: one
that names a time, "in November", is filled by no fact that surely was at another. Two
that can't both be right stand side by side, for how many origins each has to decide. A
wrong tie then costs one answer and never a fact.

## Can it confirm itself?

"I don't want to be the single point of failure, and I can't be automated", the user said
on 30 December 2026, and asked for another way of confirming facts. Four were looked at,
on cases used before, so this is practice and drops none of them:

| Way | What was seen |
| --- | --- |
| two sites tell one fact | 2 of 46 pairs had two origins, the rest went back to one announcement, filing or post |
| two pages give one short answer to a question, copies left out | the nearest sentence was a whole answer for 5 of 27 where another page agreed, for 8 of 123 where none did |
| a sentence has every part of the question | 3 sentences, 2 with a part of the answer |
| the answer went out in a brief | told for 1 of 9 whole answers, 1 of 11 part ones, 4 of 25 wrong ones |

None confirms by itself. The same day the user asked for it all the same: a fact is to gain
weight as more pages say the same, so the app does not settle for a guess. The first two are
one thing now, `Run.voices` in `internal/research/voices.go`. A question is a fact with a gap,
so whoever gives the same answer to it tells the same fact, in whatever words:

- *One voice for each origin.* A page has it from whose page it is and from whom its
  sentence names. Two that share one of these are one voice, so a company on its site, on
  its account and quoted by a paper is one, and so is a copy.
- *All the app has kept is asked,* not only what the run read, and nothing is stored: a page
  taken away takes its voice along.
- *Only what is said to be so counts.* A denial, a plan and a question are no voice for
  what happened, `Fact.Stands`.
- *A voice counts as much as its sentence speaks of the question,* by how well it fits and
  how many of the question's names it has. One that has none says the same words of
  something else.
- *The app is no voice.* What it wrote itself and what the language model picked count for
  nothing. A sentence the user said is right counts, but not for the story they said it of.
- *It says that an answer is likely true, never that it is one.* Three sites that tell what a
  pool lost say nothing of its balance. So it stands beside how well a sentence fits, starts
  with no weight, orders, closes and hides nothing, and is used once it chose better on
  stories it never saw.

A stricter shape was built first, that every part of the fact is told by the other. On the
report of 29 December 2026 it spoke for 5 of 1,333 sentences that answer a question, too
seldom to ever learn from, so it is not in the app. This one speaks for 48 of 1,237, and
counts something for 32 of them. The reading model says what a sentence answers. For this it
reads the kept sentences that have the answer in them, 2,849 more beside some 13,300.

Two readers told nothing of the idea read 33 of its voices, practice, setup checked. The
grammar's cutter still marked where the model had not read then, and 34 of 45 pairs stayed. 26 told
the same fact. Of the 22 that count something 20 did, and of the 11 that count nothing 6. But
they called 19 of the 33 one source told twice, and only 5 surely another: two papers write
from one announcement and neither says so. So a voice is no proof, and nothing in the app
may call a fact confirmed by it. How to see that is open.

More reading brings few more. With 1,856 pages more, 2.3 times the sentences, facts research
noted that another origin tells went from 66 to 85 of 4,072, counted by the stricter shape
in one run, and one session read about half of the 19 new ones as the same fact.

Nobody goes by a sentence another story brought until the user moved it closer or said it
is right, or until their presses taught the app when to, `internal/memory/trust.go`. Then
Write is handed it, `store.Question.Goes`. Of the 15 sentences they had moved closer by 29
December 2026, 13 held the answer or a part of it.

## What follows

- A new use is a caller with a row of its own on what it does with the six answers. A
  second lookup, or a second "is it the same", is what this is against.
- Tried on 4,112 facts of one report, setup not checked: of 140,306 pairs that share a
  name it calls 16 the same, and one session read all as one fact or a part of it. So it
  is careful and misses most. Of 17 pairs it missed among December's stories the act
  stood in other words in 8 and the grammar misread a headline in 7, so most of the way
  is the number space's, weighed beside these degrees, and the grammar's.
- It would be wrong if, asked first, it answered no more questions than closeness does
  and no more with every day. That trial is written before it is run.
- **Not in use yet:** of the six answers the app reads `Same` and `Fills`. `NextStep`,
  `Against` and `Other` wait for facts that replace or correct others, the next thing to
  build, and go if that is built without them.
- **A denial fills nothing,** "Kraken no longer runs Ink" for who runs Ink, and says who
  it is not, `Says.Denied`, so an answer kept from before can be given up for it.
- **Memory:** the pages kept whole and the graph over them take about 45 MB while the app
  runs, on 20 briefs, 974 pages and 6,005 facts, and all are taken apart in 4.2 s once
  after a start, counted once by the review agent on four cloud cores. It grows until the
  briefs are 60 days old, and then no more.
