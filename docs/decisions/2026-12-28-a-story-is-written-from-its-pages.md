# A story is written from its start and its pages, whole

28 December 2026.

## The problem

The user, on the evening of 27 December: "the drafts were mostly wrong. It was
confusing facts, making up stuff, completely unreliable. I had to do a lot of
research myself." And: "the app apparently has a bunch of stuff and then it doesn't
use it or throws it away". Later that night: "The challenge is still how just false
statements are prevented in the drafts and facts to be mixed up, causing false
statements to be produced in the first place." No words of a prompt were to be
changed for it.

Once research found a fact, Write read what research had made of the story in
place of the story's posts and articles: up to 30 facts out of many pages, side by
side, and over them the core, the background, the bridges and the sides, which are
sentences the language model wrote. Of 18 mistakes in 15 stories of that evening,
five were right facts the app had and never gave to Write, one of them in the
story's own article.

A test in the Laboratory then drafted eight past stories in four ways on the user's
Mac, 128 drafts, one run, at 0519bbf. What is true of each story was written down
before it ran, and one reader read the drafts without knowing which way wrote them.

| Way | Drafts | False | Change |
| --- | ---: | ---: | ---: |
| from the research, as before | 32 | 17 | |
| from the story's own pages and the closest three, whole | 32 | 3 | 82 % fewer |
| each draft from one page alone | 32 | 7 | 59 % fewer |
| each sentence from one sentence of a page, chosen by its number | 32 | 4 | 76 % fewer |

- **The mixing happened before Write began.** 12 of the 17 said what a core, a
  background or a bridge had wrong already. Of the 96 drafts without those, none
  joined what two pages say, though the second way read up to eight side by side.
- **The writer still bends a sentence now and then**, three times where it saw
  that one alone. A sentence alone also loses what keeps it true.
- **The fact check could not help.** It marked 1 of the 17, since it read the same
  facts, and a wrong page backs a wrong sentence.

## Five simulations

### 1. Who may know about whom: Write asks research for its pages

Research hands Write what to read, as it handed it the file.

- Layers: `internal/research` on top of `internal/stories` as now. Write would call
  up into it, which no layer may, or the binding would carry the pages between.
- What moves: a list of pages through `Redraft`, the first drafts, the check of the
  user's words and the prompts' tool, four callers.
- Next changes: whoever drafts has to remember to bring the pages.
- Cost: one caller that forgets drafts from the notes again, and nothing says so.

### 2. What changes together: better notes

The core, the background and the bridges are held to one page each, or left out one
by one as they prove wrong.

- Layers: all inside `internal/research`.
- What moves: a check for each kind of note. Three were built since 23 December,
  days, foreign facts and lent sentences, and each caught what it was made for.
- Next changes: the next kind of mistake is the next check.
- Cost: a sentence nobody needs is written, checked and mended. Of the 12 the last
  check might have stopped five.

### 3. Where state lives and how long: the pick is kept, the pages are there

The pages research read are in the app's folder already. Research keeps which of
them tell the news, by their links, and whoever writes or checks reads those.

- Layers: the store keeps the links, `internal/stories` picks and reads,
  `internal/research` says when.
- What moves: one field, `Research.NewsPages`, and `Store.PagesOf`, a story's pages in
  every brief it was in.
- Next changes: another way to pick, by names or by the user's own word, sets the
  same field.
- Cost: a pick is as old as its run. The words go after 60 days with the brief's.

### 4. What runs together: Write picks as it starts

The embedding model is asked at every Write.

- Layers: the drafting holds the embedding model.
- What moves: a second model into Write, Polish and the check of the user's words,
  which runs as they leave a field.
- Next changes: the check and the drafts could read different pages, and a right
  sentence would turn red.
- Cost: a model loaded beside the language model on each press.

### 5. What a test has to build: a story and its pages in, a story out

A function without state turns a story, its items and its pages into the story as it
is read, and the drafting and the check stay as they are.

- Layers: a function of `internal/stories`, `whole`, with nothing outside it.
- What moves: nothing in `DraftAsk` or `BackedCheck` but where their sources come
  from. A page is an item of its own kind, so what reads items reads pages.
- Next changes: other pages, or more, are a change of one function.
- Cost: a story read this way has items the brief does not have, so it must never be
  written back.

## What converges

- **Write and the check read the same**, in 1, 3 and 5. In 4 they need not.
- **The pages are where they were**, in 3, 4 and 5. Nothing is copied.
- **The pick is made once a run**, in 1, 2 and 3, where the embedding model is
  loaded.
- Only 2 keeps the model's sentences between the page and the draft, and those are
  what was wrong.

## One way for every story

The first build did this for news with 150 words at least, and left the other
stories as they were: those told from a dashboard's numbers, the user's own and
those with hardly a word. The user, the same afternoon: "why should we have
different approaches for the same type of work?" Quotes, data and bookmark are
labels, and "all that is doing research and writing down what happened. This is
basically all the same."

It is. A post, a number and a note are each where a story starts, and what is
written comes from the pages that tell of it. So there is one way, and what a
story is called decides nothing about how it is written.

Whether the pages near a number are the right ones was measured before it was
built, on the ten stories of numbers in the report of 28 December 2026, with the
embedding model the app uses, one run, one reader:

- The closest pages were dashboards, at 0.44 to 0.98. They tell many numbers and
  no reason, so none is picked. The number itself is the story's start.
- Without them, pages on the thing itself pass 0.40, what it is, a vote on it, a
  release of it, and news about something else falls below.
- None of them said why the number moved. That is for the sources, not for this
  record. A draft with no page of a reason says the number and who moved it.

## The decision

The third, with the function of the fifth, for every story.

```
cmd/ethertimes-app/        hands the brief's items and the embedding model over
internal/research/         Run.Near, asked as a run ends
internal/stories/          startOf says where a story starts, Nearest picks, whole reads, sourcesText is what Write and the check get
internal/store/            Research.NewsPages, Store.PagesOf
```

- **What is read whole**: up to five pages of the story's own, those its items are
  and those its posts link to, and up to three others that lie at 0.40 or closer to
  what the items say, or, where they say nothing, to the number, to the user's own
  headline and note, or to the page a post links to. One function, `measured`, says
  how close, for these pages as for the facts. No dashboard is picked. A page the
  user's note links to is read however far it lies. Our own earlier briefs are not.
- **The items stay beside their pages**, with their kind, their day and what a list
  says of a hack. Words a page has too stand once, those of a link as well. An item whose page is a dashboard
  of DefiLlama's list of hacks has no page that tells its news.
- **A page that never names whom the story is of is not picked**, however close it
  lies, so what it tells of another does not become the story's own, see `Lent`.
- **No sentence the model wrote is read.** Not the core, the background, the sides
  or the bridges, and not the list of facts. So the background, the sides and the
  bridges are no longer made, for any story.
- **What answers the user's note stays**, from any page, as that page says it with
  the sentence before it, and each draft is given one. A page about something else
  gives those sentences alone.
- **Why it happened is handed over as its page says it**, never as the bridge the
  model made of it, and only from a page about the story that names whom it is of. Of
  the 14 reasons in the last briefs two joined another matter, and those are the two
  this leaves out: one was marked as apart, and the page of the other never names
  the story. One function says which reason that is, `ReasonToTell`, for the sources,
  the answer to a note that asks why, whether a number has a story yet and the list of
  what research did, which says Not found of one held back.
- **No draft is made to tell the reason.** It stands among the sources, and the draft
  that opens on why is asked for it. Each draft was handed it before.
- **No draft is told to work in a bridge** any more. The drafts of 24 December on
  got one each.
- **Whose work the news is**, one word the guard on names uses, is still asked for
  once new facts came in.
- **What a thing is stays**, a sentence of its page or its list, and so do the day
  old news happened, a hack's chains and Ethereum's share, which Go works out.
- **Where the ask is too big** the farthest of the closest pages gives way first, and
  the story's own last.
- **A run stopped before it picked** leaves the pick to the next Write, and so does
  one of an older build.
- **Nothing is drafted by itself** where the items hold no words, there is no note and
  no page tells of the story.
- **Briefs of older builds** keep what they hold. A background or a bridge in them is
  shown in the list of what research did and read by nobody.

## A smaller change that was not taken

The research file could stay and only lose the sentences the model wrote, since its
facts are the pages' own sentences. That is less code, and 12 of the 17 came from
those sentences. The test did not try it alone, so it may do as well. It was not taken
for three reasons. Up to 30 single sentences of many pages still stand side by side,
and one cut from its page does not say whose it is. Right facts were still missing
from the 30, five of 18 mistakes on 27 December. And the way with a single sentence
lost what keeps it true. If whole pages prove too long or too slow, it comes first.

## What follows

- **It is as fast.** Drafting took 32 s a story against 33 s in the test, and the
  whole wait after Research is about nine times that. Picking the pages adds one ask
  of the embedding model to a run.
- **Research is shorter.** The background and the bridges took about 19 s of the 257 s
  a run takes without its wait in line, in the user's log. With them gone about 7 %
  goes, which is worked out and not measured.
- **Not tested**: a story with a note, one told from a number and one of the user's
  own, since the test had none. One run and one reader. The first evening on real
  stories went much worse than the test, see below.
- It was wrong if the user puts as many false statements right as before, or misses
  facts that only the list of facts had. The log says `paged` for each drafting and
  `near` for each research, and the brief keeps the links picked.

## The first evening on real stories

The user ran it on 28 December 2026, at 6caefa0: 54 new drafts of 14 stories, read
by one reader who knew which way wrote them. 16 of 34 drafts of news stated something
false, and 14 of 20 told from a number. Of the 8 stories with drafts before, 9 of 30
were false before and 14 of 30 after. So the test above does not hold for the stories
of a day. 18 of the 30 false drafts bent text the app itself put before the writer,
and three more took a page of last year for today's. That is mended here:

- **Research on a story with drafts showed them to the writer.** Its words were "the
  drafts so far", to write others. The writer told their mistakes again, in all six
  drafts of two stories. Now they are written from the sources alone, as the
  first ones are, unless the note changed since the drafts before were written. Write
  always sends the note, so a note alone says nothing about them. Changed to
  "shorter", it is about them, and they are shown. A copy of a draft before is still
  left out, by Go, which may ask up to three times more. The user's own cards are
  shown as before, but not one where all they did was to tag somebody.
- **A thread was read backwards.** The items go newest first, and the posts of one
  thread are seconds apart, so "these funds" in the fourth stood after the fifth. The
  newest eight are still the ones read, the newest day first, and those of one day
  stand in the order they were written.
- **A page did not say its day.** One of May 2025 was told as today's news. The day a
  page was published is kept with it, `ResearchPage.Day`, and shown where it has one.
  Pages kept before have none.
- **Sentences the app made about numbers were bent.** See
  [2026-12-12-stories-told-by-numbers.md](2026-12-12-stories-told-by-numbers.md) for
  the share, the short list and what the fees are. What a thing is now reads "lists
  the project X in its category Y", since "lists X under Y" became that X is a Y.

What is left is the model's own: a word added, or two matters of one page joined, in
seven to ten of the 34 drafts of news. Nothing here mends that. The fact check marked
none of the 16 red.

So what the first evening says of the decision above is this: whole pages without the
model's notes are not enough. If about a quarter of the drafts of new stories is still
false with these mended, the proposal is no further change to what the writer reads
but a check that finds the mistakes. That is the user's to choose.
