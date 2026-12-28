# News is written from its pages, whole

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
- What moves: one field, `Research.Near`, and `Store.PagesOf`, a story's pages in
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

## The decision

The third, with the function of the fifth.

```
cmd/ethertimes-app/        hands the brief's items and the embedding model over
internal/research/         Run.Near, asked as a run ends
internal/stories/          Nearest picks, whole reads, pagesText is what Write and the check get
internal/store/            Research.Near, Store.PagesOf
```

- **What is read whole**: up to five of the story's items by the page research kept
  of them, and up to three other pages that lie at 0.40 or closer to what the items
  say, the line facts are held to already. A page the user's note links to is read
  however far it lies. Our own earlier briefs are not.
- **No sentence the model wrote is read.** Not the core, the background, the sides
  or the bridges, and not the list of facts.
- **What answers the user's note stays**, from any page, as that page says it with
  the sentence before it, and each draft is given one. A page about something else
  gives those sentences alone.
- **Why it happened is not handed over by itself.** Of 14 reasons research found in
  the last days 9 stood on the story's own items. Of the five others at least two
  joined another matter. Where the note asks why, the page's sentence answers.
- **What a thing is stays**, a sentence of its page or its list, and so do the day
  old news happened, a hack's chains and Ethereum's share, which Go works out.
- **Where the ask is too big** the closest pages give way before the story's own do.
- **As before**: a story told from a dashboard's numbers, one of the user's own, and
  one of which no page was kept. Of 88 stories of news researched in the last six
  briefs, 74 had the page of an item and about 8 more another page about them. For
  the 6 others Write reads the research as it did.

## What follows

- **It is as fast.** 32 s a story against 33 s in the test. Picking the pages adds
  one ask of the embedding model to a run.
- **Research writes what nobody reads now, for news.** The background and the bridges
  took about 19 s of the 257 s a run takes without its wait in line. They still serve
  data stories and stories without a page. Taking them out for the rest is a change
  of its own, once the drafts hold up.
- **Not tested**: a story with a note, since the test left them out. One run and one
  reader.
- It was wrong if the user puts as many false statements right as before, or misses
  facts that only the list of facts had. The log says `paged` for each drafting and
  `near` for each research, and the brief keeps the links picked.
