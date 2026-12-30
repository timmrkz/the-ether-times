# Why a story happened is asked of every page

24 December 2026, for the user, who asked for it that day: "very often
there's just some text more or less copied from some source, but then the
news that we tell do not at all explain why it came to an event, or why
that story is a story now, or in data stories why there are now more
active addresses during the week. The app has to be able to autonomously
figure out why something happened." Of what was measured and laid out for
them they chose that every story gets a question for its reason, numbers
and news alike. Since 30 December 2026 a story whose news names nothing to ask
why of has none, and its pages are asked all the same, see
[a question is made of a gap](2026-12-30-a-question-is-made-of-a-gap.md).

## The problem

Read from their report of that day, with the code on main at e8059ab:

- Of the 39 stories published from 19 to 23 December, 11 say why they
  happened, 7 of them hacks, 6 say it in part and 22 do not. Of the 6
  data stories none does.
- In 16 of those 22 research had closed its question for the reason, "Why
  is it this way, and what is the trade-off?". It names nothing, so any
  fact about how a thing works answers it.
- A finding says a number moved over a week or a month, and nothing read
  the days between. Of 62 such moves whose days can be read, one day made
  21, 11 were a step up or down, 10 came back to their usual and 20 were
  spread over the days. ZKsync Era's 78 % more active addresses was one
  day of 10,212 against a usual 2,282, and was told as growth.
- The app held the reason twice and did not see it. One rescue of 18
  December paid most of Titan Builder's 236 % more fees, in a post on
  Lido's forum that names it in its tenth line. The day Fraxtal's token
  rose 74 %, an article told of Frax's license. The archive is searched by
  the words of a question, and neither shares any with its finding.
- News of the same day is mostly not the reason. ZKsync's vote on its
  token was out in the days of its jump and has nothing to do with it, and
  Starknet's unlock came after the fall it would have explained.

## Five designs

1. **What the model is told: better words alone.** The default question
   and the ask of the drafts say more firmly that a reason is wanted. No
   new code. Told in words, 1 of 4 drafts gave the reason its file held,
   and a reason no page was asked for is not in the file. It cannot see
   the days at all. Not enough by itself.
2. **What the numbers say: the days of a number.** The data reader reads
   the days behind a finding and says which made the change, and the news
   of that day is read. It is worked out, so it is never wrong about the
   shape, and costs the model nothing. It explains no story of news.
3. **Where a reason is found: a question of each story's own.** Every
   page research reads is asked whether its own words say why this very
   news happened. On 4 of 4 pages that state a reason the model found it,
   and none on the page about ZKsync's vote. Choosing reasons later among
   the facts already kept did worse, since the one that says why the
   Senate acted now had been read and never kept.
4. **Who decides what to look up: a free investigator.** The model picks
   tools, an explorer, a search, a node, until it knows. ZKsync's day was
   explained that way by hand, with 1,000 blocks and an hour. The model
   picking a tool is what research's row in ARCHITECTURE.md rules out, its
   time has no bound, and nothing holds what it concludes to a source.
5. **Where knowledge lives: a calendar of events.** The app keeps what
   happens when, unlocks, upgrades, votes, and lays each number and story
   beside it. It needs a new home for state and sources that fill it, and
   two things on the same day are no reason, so it would mostly supply
   wrong ones.

## What converges

- A reason comes from a page's own words, in 2, 3 and 5, and from nowhere
  else. In 4 it is the model's.
- It is asked while a page is read, in 3 and 4, since what is not kept
  there is gone.
- The days belong to the reader that knows the dashboard's answers, in 2,
  4 and 5, beside [what moved a
  number](2026-12-20-a-data-story-reads-what-moved-its-number.md).
- No design needs a new package, a layer or a home for state but 5.

## The decision

2 and 3 together, on the parts there are.

- `internal/sources/data`, layer 3: `courseOf` in `course.go` says how a
  finding's number moved over its days, one of five shapes, and which other
  chains of growthepie stood far off their usual on the same day.
  `Breakdown` gives it as `Behind`, with the pages it gave before and the
  project the thing is of, Frax for Fraxtal, when the apps name one.
- `internal/research`, layer 3: `state.numbers` keeps the course on the
  story's research, `store.Research.Course`. Where one day made the
  change, `Archive.NewsOf` finds up to three pages from two days before it
  to one day after which name the thing or its project, and they are read
  before all others. Being out that day makes a page worth reading and
  nothing more: a fact on it is the story's only where it names the thing
  or its project, as on any page.
- `internal/stories`, layer 3: `courseText` puts the course beside the
  findings, for the drafts and for the fact check, and `courseRule` tells
  the drafts to say it, and to put nothing beside a move as if it
  explained it.
- Every story has one question of its own for its reason, made by Go from
  its headline or its number's day, and every page read is asked it, by
  itself once its facts are noted. Asked in the note, beside the facts and
  the links, the model missed reasons that it found when asked alone. A
  sentence that answers it is kept as the page has it, letter for letter.
  It is the first of the open questions the one web search of a story may
  look up.

What it holds to: a reason is a sentence a page states, never the
model's. Two things on the same day are no reason. Nothing that happened
after can be one. With no reason found the drafts say how it moved and
hint at nothing. A reason is held to the story as every fact is: its
sentence, or the two right before it, name what the story names, or it is
kept as other news. Asked whether a sentence is about the same event, the
model always said yes, so that is not asked. A story that names nothing of
its own takes its reason only from a page it leads to itself.

The drafts are given the reason worked out, as the first of the story's
[bridges](2026-12-24-a-draft-says-what-joins-its-facts.md), in
`internal/research/bridges.go`. At the end of a run one short ask ties the
page's sentence to the news, "Titan Builder's fees surged because a
whitehat rescue team outbid an attacker's bot". The model names the cause
first, so a sentence that names none, "reached 5 % because it hit its
target in 17 months", is no reason, and where one day made a number move it
tells that day. The fact check, given the story's items and the page's words,
never the model's own core, and not that they say why, has to be sure of the
sentence. A reason that fails any of this is a
fact like any other from then on, in the drafts' file and in the history. A data story has this one bridge and no
other, so all its drafts tell it. A story of news has up to two more, and
the drafts take the bridges in turn: with the reason alone all four tell
it, with one more the first and the third, with two more the first and the
fourth.

The bridge alone makes a sentence the reason, `store.Research.Why`. A page
gives it before anything checked it, and a run that is stopped, or a look
whose answer does not fit, never checks it: until the next run does, it is
a fact like any other. What a page says led up to the news is checked by
nothing, so it is told as a fact and never as the cause.

Before that each draft was told in words to join its facts
by the reason, which worked in the drafts tried and had the model work it
out four times, unchecked.

What the check is told decides what it lets through. Three headings over
the page's words were tried with Gemma 4 26B, one run each, on the same 15
sentences, 9 true and 6 wrong, that the model wrote from their pages.

| What the check is told | True ones kept | Wrong ones let through |
| --- | ---: | ---: |
| what pages say of why it happened | 9 | 2 |
| what pages on this news answer to why it happened | 6 | 2 |
| what pages on this news say | 3 | 1 |

Of the wrong ones, "ONDO dropped 18 % because the founder's estate faces a
deadline for taxes" passes the first two. The third is the one built, since
a missing reason is unfortunate and a wrong one is not acceptable, as the
user put it. As built it reads the story's items too, in place of the core,
and on the same 15 stories, one run, the model wrote its sentences again:
5 were kept, all true, among them "EIP-8554 implements fast beacon block
broadcast because post-quantum signatures make beacon blocks large again".
Of the 10 left out 5 were true, Fraxtal's among them. A true reason it
drops stays in the file as a fact.

In the user's report of 25 December, 22:20, 4 of 11 stories had a reason,
and for 6 of the other 7 a page had given one. Three fell at the check, two
because the model saw no cause in the page's words, rightly, and one because
the file was full and the newest facts were cut from it. The same stories
and the 15 from before, tried again with Gemma 4 26B, showed why the check
doubts a true reason:

- The sentence was broken. "Drained $26 million from Truebit because an
  integer overflow in the pricing logic" was 5 % right to the check, and
  with an of after because more than 99 %. So `tiedAsk` says when because
  takes an of.
- A detail of the news beside the reason was wrong, like who introduced a
  draft standard only together with others. So the model says it once more
  with no number, date or name it can do without, both are checked, and the
  first the check is sure of is told.

A sentence can pass the check and still not say why the news happened, since
what it says is true. The trial had counted some as true reasons until the
review of this change, so `becauseOf` refuses:

- One with no because.
- One whose cause is the news again, the same per cent: "hit 5 % of all ETH
  because it reached its target of holding 5 %".
- One that tells other news: it shares no word with the headline and no name
  with the story's items. A page of the week before told how another protocol
  was hacked, and that stood as the reason of a week of 87 incidents. The
  items count too, since a release's headline is often its code name alone.
- One that gives the page's reason for one per cent to another. Stablecoin
  volume rose 46 %, and the page said why the number of payments did, 59 %.

For a number one day moved the shorter sentence is not used, since without
its day it explains the whole week. In a full file a reason is cut last, but
not what only led up to the news, which nothing checks. Where a page gave a
reason and none is held, the log says at which step it fell, `why_lost`.

The reason is the page's sentence that says the cause itself, `saying`. The
history shows it as why the news happened, and "The stakes reach beyond
corporate titles" stood there for a cause that only the sentence before
hinted at.

The first trial of this tied sentences marked by hand and counted 9 reasons
on the 15 stories where there had been 5, but 3 of the 9 were not true of
their story, two as above and one that made the Ethereum Foundation's warning
the reason ZKsync built its proofs, not why it released them early. That one
no rule refuses, but from the whole page the model says it no more. The trial was done again the way a run does it, from the
whole page and with what comes before the sentence. On 11 pages the model
found a reason on, 2 of them of stories the wording was not made on, one run
each with the same sentences found:

| Version | Reasons kept | Of them false |
| --- | ---: | ---: |
| before | 3 | 0 |
| after | 5 | 0 |

Galaxy's ruling, the iPhone exploits and Coinbase's count of payments came,
and Bitmine's went: the model saw no cause that time, and did in the run
before. So a run moves by one or two. Truebit's and Emmer's reasons in the
report, tied from their sentences alone, are kept now and were not before.

Whether a reason was found is a step in the history of research, in brief
and with the page's words and its page behind it, or Not found, and nothing else on screen says
it, as the user asked on 25 December: "let's just use the research history
to put those updates where they belong". `store.StepReason` is the same
kind of step a bridge has.

The fact check holds a draft's reasons to the sources too. Tried on 25
December, it caught 9 of 9 false reasons that stood in a sentence of their
own, and took none out that was true. A false one behind a true number,
"rose 78 % in a week because more people started using it", passed, so it is
told that such a sentence is stated by no source, and caught 5 of 5. It
cannot see a reason that a page itself gives and that is wrong.

## What follows

- A data story of a flow, like the fees of a week, asks its dashboard once
  more, for the days, and only when it is researched. A Collect asks
  nothing more.
- Every page read is asked once more, a short question after its facts,
  until the reason is known. It is a turn of its own after the page,
  `Then` of `stories.Ask`, so the model goes on from what it has just read.
  At the end of the page's own turn it had the last 512 tokens of the page
  read again, see checkpoints in `engine/language.go`. Which pages of a turn
  are asked is decided as it begins, so the file is the same however many
  are noted side by side.
- A story whose other questions are all answered reads on for its reason,
  within the pages a run has. That was so of 12 of 156 researches to 21
  December, two pages more where one was enough.
- A story with a reason has one more short ask as its research ends.
- The next change it makes easier is a trace of the accounts behind a
  jump, which is one more page behind a finding, `Behind.Pages`.
- It was wrong if the drafts name reasons that are none, or if hardly any
  page read answers the question. The log counts the shape of each course,
  the news of its day and the reasons found, so a report says which.
