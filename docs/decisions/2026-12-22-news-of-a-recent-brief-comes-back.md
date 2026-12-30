# News of a recent brief that comes back

22 December 2026, for the user's notes that yesterday's news came back as
a new story.

## The problem

The user's note of 20 December 2026 on the Gala Bridge hack: "That was
already a story in the brief yesterday. Now we are researching it
automatically. That's not great." On the SEC notice, at the top of
Rejected, which they had rejected two days before: "we shouldn't even have
collected this somehow. It's just a duplicate."

On main at 5c1aa57, `Plan` groups the items of one brief, and nothing
holds a new story against the briefs before it. `ToTakeIn` picks by the
judge's score. An item a brief had is never collected again, but both
stories came from new pages and posts on old news.

The judge once guessed which stories repeated a recent brief, and the
pane said so. The user had that taken out on 14 December 2026, "because
they're always wrong. What needs to be right is the grouping".

What was measured, on the user's report of 21 December 23:25, with the
embedding model the app uses. The new stories of news in the six briefs
of 16 to 21 December, 921, were held against the stories the briefs of
the five days before ran and those the user rejected there.

| Tie | what it did |
| --- | --- |
| a key both share, a page, a repository, an EIP | tied new posts on EIP-8141 to the first story that named it, days in a row |
| words from 0.35 or meaning from 0.80 | found the Gala hack, missed the SEC notice, 0.78 in meaning and 0.28 in words |
| those, or 0.75 in meaning with 0.20 in words | found both |

A story counted as told when its first item was would have held back a
story on a client in Rattle, which the user took into the brief of 21
December, and which had three more items with news. Counted when more
than half of its items were, 13 stories are marked, about two a day.
Nine tell the same news. Four are a new fact on the same subject: staking
back on four layer 2s, two more counts of the year's thefts, a theft
through a flaw patched before. None is unrelated. The user took in none
of the 13 and rejected two by hand.

The user's report of 22 December 19:32 held the first two collections with
the mark. It marked seven stories, five of them old news. The other two
were the next post of a series: the notes on that day's developers'
call, tied to those on the call of five days before at 0.28 in words and
0.79 in meaning, and the day's liquidations. The user had rejected neither
of the posts before them. Those were two of the items of large mixed
stories, 162 and 56 items, rejected for what they began with, and every
item of such a story counts as told.

The posts of a series are written alike each time, so they tie, and what
they tell is new. A title of the same source that begins with the same
three words before its first number, and names another number than each
one told, is therefore the next post of its series, and a story that
holds one is never marked. One is enough: in the story on Monday's flows
of the ETFs one item of seven was, and the rest told of the same flows.
Over the briefs of 14 to 22 December, with the marks worked out afresh,
that takes three of 27 marks away: the two above and those flows, which
the app had taken in before the mark existed.

To count only the items of a rejected story that tie to its first one
frees the same three, but two pieces of real old news with them. It is
not needed either: grouping has stopped making such large mixed stories
since, and these two are five days old soon. A call's notes rejected by
themselves tie to the next call's all the same.

## Five simulations

### 1. Who may know about whom: the collection drops them

`internal/collect/` already drops an item seen before, and could drop one
that tells old news. It would need the embedding model, which it has no
handle on, and what is dropped is gone, so a new fact lost could never
be seen. Dropped.

### 2. What changes together: the new item joins the old story

The item goes into the story of the brief that ran it, and the new brief
never shows it. That is what grouping does within a brief. But a brief
that went out stays as it went out, and an earlier one is only read, two
rules `internal/store/` holds. A story carried over with its old items
would need a state for told and a rule in every list. Dropped.

### 3. Where state lives: a mark on the new story

Grouping writes which story of which brief the new one tells again, as it
writes that a story is set aside. The picks and the list read the mark.
One field, one writer, no new file. The mark is worked out again at each
grouping, so a story that gains news loses it.

### 4. What runs together: no state, asked as the app picks

`review.AutoQueue` already leaves out a story with an item of a story
acted on in the briefs before. It could widen that by the ties. It runs
after the judge, with no embedding model at hand, and the list on Today
would have to ask again each time it is drawn, on a path a person waits
on. Dropped, but its list of briefs and its reason are kept.

### 5. What a test has to build: a function over items and points

What ties two items is a function over the items of both sides and their
points, with no store and no model, as `Plan` is. A test hands it points
it chose. The briefs are read by a second function, which a test gives a
store in memory.

### Beside them: the old stories take part in the plan

`Plan` could take the old stories as units that never change, and mark
the cluster that holds one. That is one rule for ties in place of two.
But the plan joins by shared keys, and keys are what tied every new post
on an EIP to the first story that named it, see the table. Dropped.

## What converges

3 holds the mark and 5 its shape. From 4 comes what counts as told: a
story in the brief's order or rejected by the user, `store.Brief.Used`,
the rule the collection carries findings by.

The points are the one cost. A brief's points went as the next one
started, so the items told would be asked of the model again each day,
119 to 400 of them, 44 ms each on the Mac. Now the next brief takes the
points of the last over instead, and its first grouping lets go of those
nothing asks for. The items of the days before come along the same way.

## The decision

```
internal/review    a story marked is under the news and over the changes
                   to code in Rejected, and the app's picks leave it out
internal/stories   earlierNews: what the briefs of the last ToldDays told
                   retold: the ties between their items and the brief's,
                   before the brief is held, and which of the brief's
                   are the next post of a series told
                   markAgain: more than half of a story's items, once the
                   stories are grouped, on none anybody touched and none
                   with the next post of a series
internal/store     Story.Again, and points.bin moved to the next brief
```

A story anybody touched is never marked anew, but it loses its mark once
new items outweigh what was told. A story with news of its own merged
with a marked one is unmarked, and so is a story an item is split from,
until Undo. A run in which the embedding model failed finds fewer ties,
so it only adds marks.

Nothing on Today says a story is marked. The log names both stories by
their IDs, and the decision log keeps the mark with what was proposed
when the user takes such a story in.

## What follows

A story with a new fact on old news stands lower than its score says,
about one every second day by the replay. The other way, to leave it at
its score and only not take it in, keeps the SEC notice at the top of
Rejected. It is one comparison in `listed`, so it is quickly changed.

A source that tells a hack once more under the same first words with
another sum counts as the next post of a series, so that hack comes back,
and the app may take it in. None of the 64 pairs of such titles in the
briefs of 10 to 22 December, five days apart at most, did that. The daily number told by another
source each time is still marked, since its titles have nothing in common
to go by.

It is wrong if the user takes stories in from there: the decision log
says `again` in what was proposed. It is too narrow if a note says
yesterday's news came back once more.

## Later, 25 December 2026: news older than any brief

The user bookmarked a post of 24 December that told of a hacker who drained
$26 million from Truebit, and the brief of 25 December took it in as news.
The hack was on 8 January. Research had read BlockSec and CertiK, which both
say so, and no draft did. The user: "make sure that the app can flag this or
just remove the story then with the reason."

The mark above holds a story against the briefs of five days, so it cannot
know this one. Only the pages can say it, and research reads them. So the
end of a run asks, `Run.when` in `internal/research/`:

- Go finds the days that the item telling the story and the facts of its own
  news name with their year, `DatesToAsk` in `internal/stories/`, and leaves
  out where a span begins or ends. With no day older than `FreshDays` nothing
  is asked. The item is read too, since a fact may be a part of its sentence:
  that of TokenWorks, hacked on 18 December, kept only the day of an earlier
  hack.
- The model says on which of them the very event took place, or none, and how
  sure it is. Asked of each day by itself it was sure of days of other news of
  the same company, 0.99 for two posts of Uniswap's blog.
- A day it is sure of is kept, `store.Research.Happened`. The story is then
  `Brief.Aged`, as one with an old item is, so the app neither queues nor
  takes it in, and `review.RejectOld` moves it to Rejected once its drafts
  are there, `auto_reject` in the log.

What was measured, with Gemma 4 26B, one run each, on the user's report of 25
December 22:20. Of its 104 stories of news with research, 31 name an old day.
Truebit's was the news' own, at 0.99. The surest wrong one had 0.81: a
withdrawal of 19 November, for what Sky's vault lost in a month. Then 18
stories were asked about as if told again two weeks later. Six got their own
day at 0.97 or more, the others had none or were less sure of it, and a wrong
day had 0.85 at most. So `happenedAt` is 0.9: it leaves two of three such
stories in the brief rather than throw out one that is news. It was chosen on
the stories it is judged by, and Truebit is the one true case.

Moved rather than marked, since a mark on Today is what the user had taken
out twice. The reason stands where all that research found does: the line of
research says the day in place of its count of runs, and its history asks When
did it happen?, with the sentence and the page. A toast would say it as it
happens, and the user wants no notices of what the engine found. Moved once:
after Z or a take in research never moves it again, and its drafts say the
day. In Queued it stays until the next Collect, as every story that old. Z
takes back what the user did last on another story first, since research ends
at any moment. Research that was stopped moves nothing.

It misses old news whose pages name no day with a year, and a story nobody
researched, whose posts alone say nothing of it. It is wrong if the user
brings such stories back, which the log shows as an undo of `auto_reject`.

## Later, 27 December 2026: a page older than its own deadline

The brief of 27 December told a letter of nine senators to the CFTC as news.
It was sent on 3 August. Its page names no day it was sent, so
the model was asked about three other days and rightly said none. The page
does say that the CFTC "has been asked to answer" by August 14, 2026. The
user: "maybe this just surfaces now and then it's still news that gets the
date right. Though the app should do this by itself, obviously."

So a day the story's own page has as still to come, and that is long gone,
says the page is old, `PastDue` in `internal/stories/`, in plain code:

- Research then asks one question more, on which day it happened, before any
  other of the story's own. The archive and the web are searched for it as for
  any question, inside the same limits.
- A page found for it is asked about by the day it came out too, since most
  articles name no day of their own. That is the latest day the news can have
  happened, and so is the deadline where nothing better is found,
  `store.Happened.Latest`. The drafts are told it is the latest day and never
  that it is the day. A page that came out in the last days says nothing, since
  old news is told again. A day a sentence names stands over both.
- Only a story the app put in the brief or Queued is moved to Rejected. One
  the user took in, queued or marked done stays, with its day in the drafts.
  Queued still empties of old news at the next Collect.

The model does not check the deadline itself, so the words that count are few:
somebody has been asked, told or given until a day, or has to do something by
it. Read on its own page alone, and never where that page names a day of now
too. Tried on the briefs of 10 to 27 December in the user's report, 6,961
items, 5,235 facts and 42,589 sentences of the pages kept, it finds the letter
and nothing else. Left out are "takes effect", which a right story of 24
December had for a rule that had begun, "must" and "will", which a page of now
says of who did something before a day, "gave him a deadline", which a page
looking back says too, a thing done by a day, and a day over half a year back,
which is a wrong year more often than an old page: "until January 18, 2026" in
a report of 14 December 2026.

It misses an old page with no deadline on it. It is wrong if a story of now
is told with a day it could not have happened by, which the history of
research shows as "by" that day, `past_due` in the log. An older build does not know the latest day from
the day itself, and drafts such a story as if it had happened on it.

## Later, 30 December 2026: the same choice as one event

"Congress Bans War and Death Contracts" stood in the brief of 29 December. The
user: "We already reported on this yesterday." The posts of yesterday's story
were on something else, and only its blurb told of the act. On the first mending,
one more list of words, they said on 30 December: "I don't want workarounds. I
don't want any type of weird exceptions for special cases. I want that the
solutions for those problems get fundamentally integrated into the memory model."

Whether a new post tells what a brief told is the question the app settles for
two posts of one day already, `store.ChoiceEvent`, with weights that learn, see
[one memory that learns](2026-12-29-one-memory-that-learns.md). So it is that
choice now, and the lines drawn by hand above, 0.80 in meaning or 0.75 with 0.20
in words, no longer say it.

- `toldPairs` in `internal/stories/again.go` gives the pairs of a post of the
  brief and one the last five days told that lie from 0.70 to 0.85 in meaning,
  and `Editor.settle` has them settled with the pairs of the day, in one go.
- What a brief said of a story, its headline and blurb, is one of the story's
  posts, `store.Again.ID`. It is what the user and the readers read. So it is held
  against the next posts for the user's own story and one told from a dashboard's
  number too, which have no post of news.
- How many days lie between the two posts, and that a brief told the earlier one, are
  hints beside the four of closeness. Both weigh nothing until lessons say so.
- The language model is asked about 10 of them in a Collect, on top of the 40 of the
  day, so the grouping of the day loses no question. It costs about 5 s of a Collect, reckoned. With one share for both it would
  have kept 27, 20 or 14 of its 40, reckoned on made-up pairs.
- What was learned is used only where it did worse on neither kind of pair.
- From 0.85 on two posts tell one event, and below 0.70 their words still say
  it from 0.35 on, both as grouping has it. The rule for a series, the half of a
  story's posts and what is marked stay as they are.
- Nobody is asked of a story the user touched, since it is never marked anew.
- The page Memory shows such a pair on Same news. A press there puts it right
  with the next Collect and teaches both at once. A story in the brief is never
  marked, so a press comes too late for that one.

With no language model the weights settle every pair. Where the memory cannot be
read, the old line in meaning, 0.80, stands in.

Tried on 243 new stories of the briefs of 12 to 29 December, each marked by two
readers told nothing, 43 of them told before. The setup was checked before
anything was counted, and put right.

| Way | told ones found, of 43 | new ones called told, of 196 |
| --- | ---: | ---: |
| the fixed lines | 29 | 32 |
| the choice with nobody asked | 27 | 29 |
| the choice, the language model asked of the 20 in most doubt of a brief | 35 | 33 |
| the same, its answers mixed up | 29 | 36 |

Both find 27, only the lines 2, only the choice 8, neither 6. Taken by matters and
not by stories, it is right on 12 the lines were wrong on, and wrong on 8 they were
right on. That is too close to call it better: it is not shown to be worse either. It
takes their place because it is one thing less and is set up to learn. Of the 336 pairs
to ask, 116 were asked, those that could change a story's mark. One had no answer in
time. Most told ones, 35, are of 21 to 29 December, when the briefs were longer: there
the lines find 26 and the choice 29. The user's own case is found by its pair with the
blurb, at 0.82, of which the language model is sure. Not tried: a story of the user's
own or a dashboard's told before, and what more questions would bring.

## What it still gets wrong: the next step

About half of what either way marks is new all the same, mostly a next step on the
same matter: the ETF flows of another day, the validators an operator exits after
its breach. There are two causes. Two such posts lie as close as two that tell one
thing. And the language model takes the step for the event: asked of 43 pairs both
readers called a next step, it said one event of 26.

What could tell them apart was held against 410 pairs in doubt of those stories, 122
of a told one, 142 of a next step and 146 of other news. The weights learned from all
briefs but one and were tried on that one. The number is how often a told pair
stands over one of the rest, 50 being luck. These pairs were seen before, so it is
practice and shows nothing for certain.

| Hints | told over the rest, of 100 | told over a next step, of 100 |
| --- | ---: | ---: |
| the four of closeness | 62 | 52 |
| with the graph's degrees, act, things and amounts | 60 | 49 |
| with the days between the two posts | 69 | 60 |

So the days went in and the degrees of `graph.Compare` did not. They say about the same
of a told pair and a next step: the act is one in 14 of 100 and 13 of 100. They are read
from single sentences, and a post tells its event over several.

Another question was tried on the same stories, setup checked first: with the day of each
post, whether the second reports anything that happened since. It is strict. Of the 43
next steps it called 3 one event, and of 22 told pairs it kept 9 where the old question
kept 16. By stories it finds 31 of the 43 told ones and calls 21 new ones told, where the
old question has 35 and 33. It is right on 9 matters the old one had wrong and wrong on 4.
The line written before asked for a lead of 6, so it is not shown and not in the app. Both
ideas stay open, see [LEARNING.md](../LEARNING.md).

## No mark on the weights alone, 30 December 2026

The user's first run with it called four stories told before. The weights they start
with had settled two of them with nobody asked, that the president signed an act of
which a brief had told that Congress passed it, and that a vote was moved. Main marks
both too.

So closeness and the weights only propose a mark now. The language model is asked about
each story it would hide by one pair, the nearest of one of its posts and one of all the
stories told, `agreed` in `internal/stories/again.go`. So a post beside twenty stories
told on one matter asks one question and not twenty. Its no is news, and with nobody to
answer no new mark is made. A story whose posts the judge changed may ask once more. The answer is kept and teaches as every other. That is about
one question more for each story proposed, four or five a Collect. It can only take marks
away, so it hides nothing the way before it showed.
