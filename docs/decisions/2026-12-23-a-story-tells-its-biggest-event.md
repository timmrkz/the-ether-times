# A story tells its biggest event, checked by sentence

23 December 2026, for the user, who asked what the app has to do to
represent the day in Ethereum most reliably. It changes how a story is
judged and ordered, of [stories and review](2026-12-10-stories-and-review.md),
and replaces the fact check of whole drafts.

## The problem

The user, 23 December 2026: "why is the app not just talking about the
most important event in the mixed story so that the other stuff in the mix
that's not so important is either just used as context or not told in the
story?" And: "getting the scoring right and making sure that the big
events are at the top of each list, whether it's rejected, queued, or
brief, is all we have to do". And on facts: "also my own words should be
verified because I can get the facts wrong", but not a personal note at
the end, "because it's style".

What was measured, on the user's report of 22 December 19:32, nine days of
briefs:

- Of 24 big events of 14 to 22 December, picked by hand from the web, 14
  were in a brief, 6 were in the app and not told, 3 were not taken yet and
  1 had no item. So sources are not the first need.
- Most of the 6 sat inside a story named after another item. A story was
  named after its oldest item, and the judge and the drafting read the 8
  oldest. The cut of a fork's scope was items 108 and 110 of 120.
- The judge's score says how good a story is, from 1 to 5, and most of a
  day's best have the same 4. Of pairs of stories of one day, one the user
  kept and one they did not, the order by it had 52 % right.
- Of 32 stories of four briefs that went out, 6 had a wrong fact. One had
  the news the wrong way round, since research's own summary did, and the
  fact check read that summary as a source. One was typed by the user.

## Five simulations of what a story tells

### 1. Split every story into its events

Each event is a story, so every one is named and judged. Asked for all
events, the model split two stories of one event into many. The user ruled
it out, since the pieces come back as duplicates. It touches grouping,
which has to hold the pieces apart at every Collect after.

### 2. One lead, chosen by the judge

The judge reads all titles of a story, names the items of the one event
readers need most, and judges that event. The rest stays with the story as
its sources and is not told. One field on the story, the items beside the
lead, and every reader of what a story tells asks the story. A second event
gets a story only if it is about Ethereum, scores 4 or more and no other
story tells it.

### 3. Order without the model

Rank by number of items, sources, money or freshness. Nothing is asked.
None of them told kept stories from others better than chance on the day,
and the user ruled the number of sources out.

### 4. Ask the model to compare stories

Pairs or a ranking of all tied stories. It asks what the user wants
directly. Tried twice before with the app's model and it did no better than
its order today, for minutes a Collect.

### 5. Ask for facts about a story, and compute the order

The model says of a story it scores 4 or 5 whether something happened and
how many people it touches, two facts it can read off the page. Go orders
by them. On 102 stories of four days it had 68 % of pairs right against
52 %. Asked inside the judge's own answer it costs the tokens of two short
fields.

## Five simulations of the check of the user's words

The drafts' check is asked by sentence, like 5 above: the model says how it
stands by the sources, and Go decides what
follows. Checking what the user typed is a new job, with a writer of its
own, so it was worked through too.

- **As they type.** The window asks after every pause. A call crosses the
  binding for half sentences, and the model works on words that are gone.
  The next change, a second field, would need the same timer again.
- **As they publish.** The list of checks before Publish gets one more
  row. It comes last, when the user is done, holds up Publish by a call to
  the model, and is the note beside Publish they did not want.
- **As a step of the job queue.** A job of its own, with its state on
  screen. It would show what the user need not know, and wait behind the
  research of other stories.
- **Inside the stories package, start to end.** It reads, asks and marks.
  Shortest, and it gives the user's wording a second writer, which holds
  neither the review's lock nor its rules. The first build did this, and
  marks were lost with Undo, since no one place knew when words came back.
- **Read, ask and mark apart.** `stories.Words` reads what there is to
  check and gives it a key, `stories.CheckWords` asks and writes nothing,
  and `review.WordsChecked` puts the marks on, as `Polish` and
  `review.Polished` share a polish. The binding, `words.go`, holds what
  runs and what each key found. The names that cross are `WordsCheck` and
  `Checked`. A new source of truth is one more thing the key reads.

They agree that the marks stand on the card and that nothing waits. The
last keeps one writer for the user's words, so it is the one built.

## What converges

2 and 5 ask the model for something it can read off the page and leave what
follows to Go. 1 and 2 agree that a story has one event. 3 and 5 agree that
the order is computed in one place, for every list. 1 and 4 cost the most
and were measured to do worse.

## The decision

```
judge       a story of 4 items or more: LeadAsk     its event, items, score,
                                                    reach, what else it holds
            every other: JudgeAsk                   score, event, reach
  store     Story.Beside, Reach, NoEvent, Parted    Told() is what it tells
    order   stories.Better                          every list, one order
    tell    research, drafting, the pane, sources   Told()
drafts      lookAsk                                 a word for each sentence,
                                                    and the odds of each word
  numbers   numbersAsk                              the same by the lines that
                                                    hold each number alone
  Go        offScale, onlyTold                      what the model reads over
  mended    mendAsk of the doubted ones             each put right in place
  again     look                                    the drafts as they are now
            a mending likelier wrong goes again     the sentence before it
  marked    surely wrong still: Draft.Unstated, red
his words   stories.Words, CheckWords               once a field is left, a
                                                    polish or research landed,
                                                    or Undo and Redo
  Go        surely wrong, and mendAsk changes it    two answers that agree
  marked    review.WordsChecked                     differs: red, nothing else
```

- The lead ask takes the place of the judge's for the story, with the same
  first turn, so the model reads the rules once for both.
- A story the user touched, or one with a post they bookmarked, keeps its
  event. The bookmarked post leads.
- A story made of a second event remembers which it came from, so grouping
  never joins them again.
- Better orders: a hack whose chain something names, then what happened,
  then what only talks, then the rest. In each, by reach, then score, then
  items told.
- The fact check reads only the pages' own words. The core, the background
  and the sides of research are the model's, and are left out of it.
- Only a sentence the sources say otherwise is marked. One no source speaks
  of is put right in the model's drafts and left alone in the user's, who
  may know more, and a line of voice is never marked.
- A check that did not get to its end, and a sentence that stays unmarked
  though the sources do not say it, a headline, the last of a blurb or one
  surely wrong that the model has nothing better for, are steps in the
  story's history of research, `store.StepCheck`, and nothing on the cards
  says them. A story never researched has no history, so it says neither.
- The check is one word a sentence, and the odds the model gave each word.
  See [The check, built again](#the-check-built-again).
- The user's words are checked in the background. Nothing waits on it and
  nothing in the decision log says it ran. Undo and Redo bring words back
  as the log has them, without marks, so the marks are put back from what
  the same words, note and sources were found to be.
- An event is read only of a story nobody took up, asked once more as the
  answer lands, which may be minutes later.

## The check, built again

24 December 2026. The first check let the model say what the sources say of
each sentence and then rule on it. "@Securitize added $16.6 billion" went
out all the same, and its source says Securitize reports that tokenized
assets added it. A second ask for whose each number is caught that, and
turned right sentences red, and Write took longer. The user: "It should
actually be faster. It should get more right, and it should definitely not
mark correct facts as wrong."

Five ways were tried with the app's model, on 72 sentences with a number
from the user's briefs, 34 of them wrong:

- **Reasons first, by sentence.** What was built. It takes about 45 tokens a
  sentence, and it talked itself into right numbers being wrong.
- **Whose each number is, and a second look.** It caught 33 of the 34. It
  called 5 of 92 others wrong, 3 of them right.
- **More rules in the question.** Three wordings, none of them caught more.
- **One word, taken as it is.** Fast, but the word hides how sure it is.
- **One word, and how likely each word was.** The server gives the odds of
  what it could have written. They part right from wrong far better than
  the word does, at about 3 tokens a sentence.

The last is built, and it changes what a doubt costs. A sentence that may be
wrong is no longer a reason to write three drafts again. The model puts that
sentence right in its place, reads the drafts once more, and only what is
surely wrong after that turns red. So a doubt can be cheap and early,
`doubtAt`, and red late and sure, `redAt`. Of the user's own words nothing is
changed, so there the mending is the second opinion: red needs a sentence
that is surely wrong and that the model then changes. Of eleven wrong sentences
planted among them seven turned red, and of the words the user typed in 16
stories one, which was wrong.

The drafts' sentences with a number are read twice, by all the sources and by the lines
that hold the number alone. Among all the sources the model found the
$0.0008 a layer 2 transaction costs right for mainnet, 0.00 to be wrong. By
the number's own line it first notes in a few words what the number is of,
"Median L2 transaction costs", and then finds it wrong, 1.00. Three ways of
asking that were tried: the line under the sentence in the first reading,
one word for the kind of mix-up, and the note. Only the note caught it alone.

The reading of the numbers only ever makes a doubt. It called "over seven
days ETH gained 7%" mixed up, 1.00, which is right. So by it alone a sentence
is only written again, never red and never taken out. It is asked once, of
the drafts before they are mended.

Red also needs the model to change the sentence to what the sources say. A
clumsy headline was called wrong twice, and it had nothing to say of it. The
same number rounded, or only written out, is no change.

A mending is the model's too, and may be worse than what it took the place
of. The second look finds that: one more likely wrong than not, and more so
than the sentence before it, goes again and that sentence comes back.

Of the user's own words one kind is red though the look finds it right: a
number given to who only told it, `onlyTold`, as in the Securitize sentence
above. Go sees that in the words of the source, and it is also so of every
company that reports its own revenue. So the model is asked of that line
alone whether the number is the teller's own or another's, `ownersAsk`. Of
twelve such lines it called the seven that were the teller's own another's
with 0.02 at most, and Securitize's with 0.65. The numbers' reading was tried
for this and let Securitize through.

`Ask.Choices` names the words whose odds are wanted, `engine/odds.go` reads
them from the answer, and any other question of one word can use it.

## A day is told only of whom a page gives it to

Added on 27 December 2026. The email of the 26th said Ondo signed
with Asset Management One and Hanwha on December 23. One page gives that day
to the first, another tells of the second and gives none. The fact check
reads the facts of all pages together, so each half had its source.

Go now holds a day and the names of its sentence to one page, `Paged` in
`internal/stories/dated.go`. A name that is told of, but on no page that
gives the day or a day of the week, takes the day out of the sentence, "on
December 23" and nothing else. A sentence that would not read without it, or
names two days, stays, and so does the day old news happened. It runs on what research writes, the core, the background and
the sides, on the drafts before the check, and on each mending. A day that
is missing is no mistake, so nothing turns red and nobody is asked. Of the
420 sentences with a day in the report of 26 December it changes two, that
draft and the core it was written from.

Tried and left out: numbers held to one page, which found 18 of 766
sentences, nearly all right, and the words of a core held to one page, which
found far too many. Not caught: a join with no day and no stranger in it,
like one company's voting power given to another.

## A sum over days is told over its days

Added on 29 December 2026. Two drafts said "On 28 December 2026, the fund
paid $1.73 million in fees", and a third had a week's fees the same way. The
finding says $1.73 million in the last 30 days, and its own day is the 28th.
The fact check called them right.

Go now reads how many days a finding's sum is counted over from the
finding's own words, `Summed` in `internal/stories/summed.go`. Where a
sentence gives such a sum to the day it runs to, and no word says it is a sum,
"on" becomes "in the 30 days to". A headline loses the day. It runs on the
drafts before the check and on each mending, never on the user's own words.
Nothing turns red and nobody is asked.

It knows a sum by its number alone, so the number has to be written as the
finding has it, or shorter: $1.7 million is $1.73 million, $1.71 million is
not. A sentence that names any other time, a week or "daily", stays as it is.

Of the 8,316 sentences and headlines the app drafted from 12 to 29 December,
75 tell such a sum and 4 of those give a day with "on". It changes the three
false ones and leaves the right one. Four are too few to say how it does on
others.

Not caught: such a sum with "daily" or "a day" beside it, or after a day with
no comma, which no draft had, one told with no days at all, and one that only
a page states.

## What follows

- Collect gets longer by the lead asks, which read more than the judge did,
  and by two short fields for the best stories. The log says how long each
  took, `led_ms` and `judged_ms`. The user accepted about 30 to 50 s.
- An item that joins later is told when it tells the event or links to it,
  and else stands beside it. A story nobody took up is read for its event
  again at the same Collect. One in the brief or in Queued never is, so a
  big event that starts beside it that day stays on its pane, unseen in the
  lists. That is the price of never changing a story under the user's hand.
- An event names 12 items at most, and the model may name fewer than there
  are: of seven items on one fund it named one. What it named for no event
  is told too when its words or its points tell the same news.
- A story whose titles say Ethereum is never another chain's, whatever
  chain the judge names: a hack one of them puts on Ethereum, or news in
  which none names that chain. The judge filed a hack on Ethereum under the
  chain its money went to. Of the 435 stories of the report it had put
  under other chains, this brings back two, both that hack.
- A dashboard's number has no reach, since the judge is not asked of it.
  It stands under every event of the day's best stories, and the app
  queues the best number by itself.
- Write, Research and Polish get faster, since no draft is written again
  for a wrong sentence, see the pull request for by how much.
- It would be wrong if the user keeps moving stories up past others in
  Rejected as often as before, if a second event comes back as a duplicate,
  or if red sentences are mostly right. The decision log and `differs` in
  the app's log show all three.
