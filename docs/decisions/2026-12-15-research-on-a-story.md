# Research on a story

15 December 2026. The second of two pull requests from the research
design. The first, Collect, is
[stories grouped by ties](2026-12-15-stories-grouped-by-ties.md).

## The problem

The user, 15 December 2026: drafts retell one source's bias, and the
user wants a research loop per story, "research like Claude", "go out
and research, rabbit holes, more sources", expand the context, then
crystallize it, and draft from real angles. Research is started "by
hand per story", follows "the link trees deeper", Exa "last or never",
and is "one repeatable research cycle (expand, crystallize, hypothesize,
expand) that improves when re-run". The questions it
serves were read from the user's own rewrites of the three briefs sent before 15 December, and the user asked for them in
Settings. After Collect merged: "start working on the second pull
request in order to get the auto research going".

Measured on main at 2c3e65e:

- Drafting reads a story's items and nothing else, `stories.draft`. A
  note's links are read for a redraft, at most 4, `stories.NoteLinks`.
- A page is read by `collect.Looker`, the kind that knows its site or
  `page.Reader`, which keeps its title and up to 3000 runes of text and
  drops its links.
- The model is asked through `stories.Model`, one ask at a time, held
  to a JSON Schema, about 900 tokens read and 65 written a second on the
  user's Mac.

## Six simulations

### 1. A step of the editor, by what runs together

Research is one more step of `stories.Editor`, after judging, for the
stories the user marked. It shares the editor's model, its progress and
its hold on the brief.

- Layers: none new. `internal/stories` grows by the cycle, about 900
  lines, beside grouping, judging and drafting.
- Crosses: nothing new, `Editor.Run` gains a list of stories to research.
- Next changes: data series, past briefs and teaching sources all land
  in `internal/stories`, already 3,600 lines of code.
- Cost: one package to read for every change of any of them. The
  editor's run is Collect's, so research would wait for a Collect or
  make one.

### 2. A package of its own, by who may know about whom

`internal/research` holds the cycle. It knows `stories.Model` and
`stories.Ask` to ask the model, a function that reads a page, and
`store` for the types it keeps. Nothing under it knows research.

- Layers: `internal/research` at layer 3, beside `internal/stories`,
  using it only for `Model`, `Ask` and the drafting it hands the file to.
- Crosses: `research.Run(ctx, Story, items, questions) (store.Research,
  Counts, error)`, `research.Read`, `research.Page`.
- Next changes: data series is a reader the cycle asks, past briefs a
  second source of pages, teaching sources a reader of the research
  kept, each in this package.
- Cost: one package, one boundary of four names. The app's Go side runs
  it as a job of its own.

### 3. The model chooses its tools, by what a test has to build

The model is an agent with tools, read a link, search, write the file,
and decides itself when it is done.

- Layers: a tool loop in `engine/`, the tools in the app.
- Crosses: a tool schema per tool, the model's whole conversation.
- Next changes: every new source of pages is a tool.
- Cost: a test has to script a whole conversation. Gemma 4 26B A4B has
  26 billion parameters, about 4 billion of them at work for each token,
  and a model that size wanders and loops with free tools, and the
  window of 16,384 tokens fills after a few pages. Nothing outside the
  model says whether a turn made progress.

### 4. State in files of its own, by where state lives

Each story's research is `briefs/<id>/research/<story>.json`, beside
`brief.json`, written through `internal/store` like every other file.

- Layers: as in 2, with a new kind of file in the brief's folder.
- Crosses: a path per story.
- Next changes: a split or a join of stories has to move or merge files,
  Report a Problem has to gather them, Undo has to find them, and the
  60-day forgetting has to find them too.
- Cost: `brief.json` stays smaller and is written faster on every act,
  but a story's research can outlive the story, and every part that
  handles a story has to know of a second place it lives.

### 5. Research while collecting, by what changes together

Every story that scores 4 or more is researched as part of Collect, so
the list arrives researched.

- Layers: as in 1, inside Collect.
- Crosses: as in 1.
- Next changes: the cost of every turn is paid by every Collect.
- Cost: at about 60 s a turn and 3 turns, 43 stories of the 15 December
  brief are 2 hours. The user asked for research by hand, so that Collect
  stays fast.

### 6. Research pages as items, by one primitive per thing

Every page research reads becomes an item of the story, kind `page`, and
the drafts read items as they do now.

- Layers: as in 2, writing items as the collection does.
- Crosses: items, which every part already knows.
- Next changes: none in drafting, Report a Problem or forgetting.
- Cost: an item is what a source gave, and a page research read is not
  one. Grouping, judging, the pills on the pane, Find sources and the
  decision log would all count research's pages as news, and a story
  would grow by sixteen items a run. What research concluded, the file
  and its open questions, still needs a home of its own.

## What converges

- Research is a job of its own that the user starts, in 2, 3, 4 and 6. 1 and
  5 tie it to Collect, which the user asked to keep fast.
- The app holds the cycle and counts progress, in 1, 2, 4, 5 and 6. Only 3
  leaves it to the model, and it fails the small model.
- A story's research lives on the story, in `brief.json`, in 1, 2, 3 and
  5, written through `internal/store`. 4 gives it files of its own, a
  smaller `brief.json` for a second place every part must know. 6 makes
  pages items, which every count of news would then take for news.
- The cycle in a package of its own, 2, because the next steps, data
  series, past briefs and teaching sources, all belong to it and not to
  grouping and judging.

## The decision

`internal/research` holds the cycle, a layer 3 package beside
`internal/stories`:

```
cmd/ethertimes-app      the job that runs research on the stories asked
internal/research       the cycle: widen, narrow, ask, choose, counted
internal/stories        Model and Ask, the drafting the file feeds
internal/store          Story.Research, written whole in brief.json
```

- **The cycle.** A turn widens, reading the next 4 pages one at a time
  and noting each against the open questions, narrows, rewriting the
  research file from the old one and the notes, asks what is still open,
  and chooses the next pages. The model answers a schema each time. It
  never chooses a tool.
- **A fact needs a page.** A page's note gives each fact with the page's
  own words that state it, and a fact whose words the page does not hold
  is dropped. The file names its facts by the note that gave them, so a
  fact with no page cannot enter it.
- **Progress is counted.** A turn's progress is its new facts in the file
  and the questions it closed. A page that added neither is a dead end,
  a question with 2 dead pages is dead, a site dead twice goes to the
  back. A turn with no progress is followed by one that only explores,
  and a second stops the run. A run stops too at 4 turns, at 2 pages a
  question, at 3 steps down the trail, when no open question has a
  lead, or since 26 December 2026 when
  [no link left is worth a turn](2026-12-25-research-learns-which-pages-pay-off.md#later-a-turn-needs-a-link-worth-it).
- **Nothing twice.** A page is on the trail by its cleaned link and by a
  fingerprint of its text. A question too close in words to one asked
  before is dropped.
- **The questions** are a field of Settings, one a line, the seven from
  the user's rewrites by default. Each is open from the start, a story
  adds at most 3 of its own, and the user's note is the first.
- **What is kept** on the story: the file, its facts with their pages,
  the questions, the trail and the frontier, so Research again starts
  where the last run stopped.
- **Drafts read the file**, not the items, once a story has one. Both, the
  items first, were tried on 26 December 2026 with `make prompts`. On 6
  stories, 4 of which it changes anything for, drafts came 49 % near to what
  the user sent, after 53 %. That is not proven: it could be 19 % less to 1 %
  more, in a count that leans to the old prompt. One draft took a total from an
  item that meant something narrower, about 80 times too small, and nothing
  marked it red. It helped where a note asks what research did not keep. One
  note asked when a founder died, which only the articles said: 2 of 4 drafts
  told it, 0 of 4 without the items. One story is too few to build it on.
- **Pages show their links.** `page.Reader` keeps the links of a page
  for research, `store.Linked.Links`, never written to `brief.json`.
- **The briefs are the record.** Research reads first what briefs that
  went out told of the same thing, up to 3 stories of the last 30
  briefs, by meaning, or by shared words without the embedding model,
  `research.Related`. A fact from one is of the kind earlier brief, and
  drafts lead with what is new.
- **Numbers are Go's.** A finding is read with what its series says,
  worked out by `data.Told`: where it stands, its moves over a week, 30
  days and a year, the year's highest and lowest, and when it last stood
  there. The model notes those sentences and writes no number of its own.
- **Research teaches Find sources.** A repository, specification, forum,
  dashboard or blog research found a fact on for a kept story is a
  point, found by research, and two stories suggest it or ask its site.
  A site read in vain for 3 kept stories is never suggested. The maker
  research names counts toward its home's search as a story's search
  does. Nothing is added by itself.

## What follows

- Research of one story is about 60 s a turn on the user's Mac, 3 turns
  and its drafts about 4 minutes, reasoned from the speeds above, not
  measured. It runs in the background, one story at a time.
- `brief.json` grows by a story's research, about 15 KB for a file of
  1,200 words, its trail and frontier.
- It was wrong if drafts from research read further from the user's own
  words than drafts from items did. The user chose on 15 December 2026
  to build it all without a test run first, and to judge it in use.
- Measured on the user's Mac on 15 December 2026, research took 4 to 5
  minutes a story, in 2 to 4 turns of 1 to 14 pages. The user then chose
  that every story taken into the brief is researched before it is
  drafted, not only one Research was pressed for, since drafts from the
  items alone retell one source. Research of a story taken in runs on
  its own after the act, in the same turn as a pressed one, and Draft
  stays to word a story again from what research found.

## Later: a page about other news is not read by the model

In the user's report of 21 December 2026, research read AI news of
Coinbase and Vitalik Buterin for a story of Kleros, and Solana's revenue
for one of Ink, and the drafts told them. A page was dead only once the
model had read it and found no fact, and a page about other news gives
facts.

What a story is about is now worked out in Go, `subject.go` in
`internal/research/`: the names its headline holds that its items write
as names, and the other names its items write often. A page that names
none of them in its title, its link or its text is left out before the
model reads it, so its facts reach no draft and its links are not
followed. It is not dead, takes none of the run's pages and ends no run:
two dead pages close a question, and nothing was read for it.

- One of the story's own names is enough, and of the other names it
  takes two, since one exchange or judge is in many stories.
- What the items and the note link to is always read, and so is what a
  question of the note asks about. One that names no subject keeps every
  page read for it.
- A repository, specification, forum or dashboard the story's own page
  cites is read too, since a source rarely names the story told of it.
  The links of a finding's dashboard are not: they are its other rows.
- The app's archive gives only pages about the story too, and the next
  best takes the place of one that is not. Of the 141 pages it and the
  earlier briefs gave from 18 to 21 December, 68 were not.
- A headline with no name, like one of rules in the UK, lets every page
  through. So does one whose only name is its first word, a guess, since
  that has its capital either way. A name too many costs a page of the model's time, one missed
  costs a source, so what is in doubt counts as a name.
- The model was not asked whether a page fits, because that costs the
  very read this saves. The maker it names was not used either, since it
  named Anthropic for a client written by an engineer.
- Tried on the 173 pages of that report, 50 are left out, 20 of which had
  given nothing. By their titles and notes most were about other news. A
  few were near it: a glossary of tokenized stocks for a story of Ink,
  the repository of a dashboard.

Facts a story holds from before stay with it until it leaves the brief.

## Later: an everyday word of a headline is no name

In the user's report of 22 December 2026 research still read 58 pages of
other news, in 11 of 16 stories. World Chain's story read of World
Liberty Financial, one on the storage network Swarm read of the Swarm
Entropy Framework, and 7 of its 8 drafts told that.

- How other news writes a word says what it is. The app's archive counts
  in how many items a word stands in small letters and in how many with a
  capital: World 96 to 32, Galaxy 0 to 21. A word written small half as
  often as with a capital, or more, is an everyday word. No list of words
  is kept, and a word the archive does not know counts as a name.
- An everyday word is a name together with the words beside it, World
  Chain. By itself in the headline, Swarm or Curve, it is one only where
  a page writes it with its capital and no other name at its side, or has
  it as a part of its address.
- A page longer than a post names the story in its title or its address,
  or twice. News sites end a page on the headlines of other news.
- The chain a headline only says something is on is not what the story is
  about, where it names anything else: a hack on Base.
- A headline with no name is about what the titles of its other items
  name, where the first item says it too. With none there either, every
  page was let through, until 24 December 2026, see below.
- A people is its land, so the Russian Duma's story reads of Russia.
- A question of the note on Swarm and Ethereum is about Swarm, for the
  pages it brings and for the facts that answer it.

Tried on the 292 pages of the reports of 21 and 22 December that could be
told by hand to be about their story or not. The rules were made on these
pages, so they were tried too on 175 stories of 10 to 20 December they
were not made on, with the items of the other stories of the same brief
as the pages of other news.

| Pages let through | Before | After | Change |
| --- | ---: | ---: | ---: |
| of other news in the reports, 157 | 74 | 10 | 86 % fewer |
| about the story in the reports, 135 | 135 | 131 | 3 % fewer |
| of other stories, 10 to 20 December, some 21,000 | 963 | 274 | 72 % fewer |

- Of the 10, 6 are of another company named Codex, which no name can
  tell from the chain Codex.
- The 4 lost are near the story rather than on it, like a repository of
  proofs of inference for a story of the standard for them.
- On a new Mac the archive is empty, so every word of a headline counts
  as a name. The other rules hold from the start, and this one comes as
  the archive fills. So the same story can read other pages a week later.
- Rules that changed nothing on these pages were taken out again.

## Later: a post cut before its names, and facts of other news

In the user's report of 24 December 2026 a story on the releases of 12
Ethereum clients held 30 facts, 26 of other news, and those closed all
seven questions of Settings. The headline of a post is only its
first words, and this one was cut before it named anything, so every
page the archive gave went through.

- Such a story is about what its first item names: its title, then the
  titles of the others as above, then its own first lines, with the
  accounts it names and the one who posted it. Names it gives as
  examples, "clients, including Geth", are left out, since other news of
  Geth is not its news. A story that names nothing there either, or that
  the user wrote with no item, takes every page as before.
- A link is no name. A headline that holds nothing else is about what the
  post goes on to name.
- A page about other news may name the story's subject in passing and is
  read. Each of its facts is now looked at by itself: when neither its
  words nor its page's title or link name what the story is about, it is
  of other news. On a short page, a post, every fact counts as the
  story's when the page names it.
- A fact of other news is kept beside the story, with the first sentence of
  its page that names what the story is about, in the page's own words,
  `store.Fact.Beside`:
  "Securitize's tokenized HINC fund is now borrowable collateral on Aave
  Horizon" for what the page says of HINC. Research keeps single
  sentences, and without that one the drafts set HINC beside Securitize
  with nothing between. A page with no such sentence gives no fact of
  other news.
- Such a sentence is no bridge yet: "Read next: Kleros votes" names the story
  too. So the drafts and the fact check read, of these facts, those on a
  page a bridge of the story goes to and those that answer a question. The
  rest stay in the file, where the next run may find what joins them. The
  bridges are what the model writes over the sorted facts, see [what joins
  the facts of a
  draft](2026-12-24-a-draft-says-what-joins-its-facts.md).
- The sorting and the drafts read these facts apart from the story's own,
  under that sentence, and so does the fact check. Go keeps the two apart
  where the model could mix them: no side rests on one, no fact of the
  story gives way to one, and they are cut first when the file is full.
  The research of a later story reads none of them.
- A question of the note, one the story raised and the one of Ethereum's
  share of an industry take such a fact as their answer, since they ask
  for it. One of Settings names nothing and would take any, so it takes
  none.

Built first were two ways of leaving them out, of the drafts alone and
then of the file. Both took the wrong thing away. Somewhat related facts
make a story better, as the user said on 24 December, and what was
missing is how they belong to it.

Tried on the 26 stories researched on 23 and 24 December, on the 609
facts in their files. 64 of them were of pages that are no longer read
and do not enter, and 37 of pages that are, each under a sentence that
names the story. The story above keeps its own 4 facts and none of the
26. 13 of 137 settled questions of Settings stay open, 11 of them in the
two stories whose headline was cut before a name, so research reads on
there, up to its four turns.

## Later: a hack says on which chain it happened

The user, on 20 December 2026: "Hacks need to mention on which chain
they happened. Otherwise this is not a fact." The app had taken a flaw
in the contract of Black Check into the brief, and neither its item, 13
pages of research nor 4 drafts named a chain. Nothing had asked.

- Whether a story is a hack is told in Go from the words of the item
  that heads it, `hack.go` in `internal/stories/`, not of all of them:
  one item that recalled an old hack made a whale's liquidation one. Of
  the 2,379 stories of 11 to 21 December 31 are hacks.
- Its chain is one DefiLlama's list of hacks gives, one the title or a
  sentence that tells of the loss names, or one research found as the
  answer. A chain named anywhere else is only mentioned: news of a loss
  at Binance recalled one on BNB Chain four years before.
- Research of a hack with no such chain, 13 of the 31, asks for it beside
  the questions of Settings, and only a fact that names a chain answers
  it.
- Drafts of a hack with a chain are told to say it. With no chain, they
  name one only where a source says the hack happened there. A draft that
  still leaves it out is kept as it is: the user wants no retries in
  drafting, and a missing fact is better than a wrong one.
- The app takes no hack into the brief by itself of which nothing names
  a chain at all, 8 of the 31, 2 of them scored high enough. The user
  still can.

What the rule misses, on purpose: a break-in at a company, a theft of
keys, a yearly sum of hacks, which happened on no one chain. An everyday
word that is also a chain, Base or Ink, counts only where it is written
as a place, on Base, so a page may name a chain in words the app does
not see. The question then stays open.

## Later: the core is the story's own news

The brief of 23 December 2026 said that Securitize moved the whole
market's $16.6 billion of tokenized assets, and that 87 hacks on many
chains were Ethereum's. Both stood in the core, the one sentence research
keeps of a story, which every draft has to tell.

- The model wrote the core from the facts alone. It was never shown the
  story, and the facts come from every page read, the other news of a
  company among them. The ask also called every story one about
  Ethereum.
- The sorting of the facts, `narrow`, now reads the story first,
  `storyOf`: its headline and the start of its items, at most 1,500
  letters. The core is what those say happened, a number stays with
  whom the items give it to, and Ethereum is named only where they do.
- A data story keeps its finding as its core, as before.
- Dropped: taking the core from the items with no model, since a wire's
  headline is no sentence a draft can stand on, and checking the core
  after it is written, an ask more each turn for what the first can be
  told.

## Later: two pages at once, and a last turn that ends

The report of 24 December 2026 held 34 minutes of the language model at
work, 30 % of it on the notes of pages and 23 % on choosing the next ones.

- **Two pages at once.** A run alone notes as many pages at a time as the
  model answers asks, `Run.Slots`, two on the user's Mac. The notes are
  added in the order of the pages, so what a run finds does not depend on
  which answer came first. Where two runs go at once, each keeps one ask.
- **The last turn only checks.** It used to choose pages and questions
  that no turn was left to read. It now says only what was answered, with
  an ask of its own, `Run.check`. The leads found before it stay on the
  story for the next Research.
- What a run finds, its facts, its questions and where it stops, is
  otherwise as before.

## Later: no turn of the model for nothing

The user, 25 December 2026: "We shouldn't just blindly feed a paywall into
a model in order to figure out what's happening here", and they wanted
what is of the same kind between the layers found too, made lighter and as
fast as possible. Read from their report of 24 December 2026:

- 30 of the 702 pages research kept held nothing to read: a post that is
  only a link, an account's page on X, a robot check, a copyright line. Go
  tells 26 of them. The other four are a site's slogan, which is left to the
  model, since news is told in as few words.
  Each took a turn of the model and one of a run's pages, and two of them
  closed a question as answered by nothing.
- 73 of 1,089 links on the trail could not be read. Each took one of the
  four places of a turn, so such a turn read three pages or fewer.
- Each sorting wrote the background, the sides and whose work the news is.
  Only what the last one wrote was read by anyone.
- 40 of 77 stories ended with three questions of their own open, which
  is all one may have. Each plan still wrote up to three more, and the app
  threw them away. The plan also went through the questions answered
  before.
- The line on what a page is, written for every page, was read by nothing.

So:

- **Go says what is no page**, `nothingOn`, before the model is asked: no
  words of its own, a paywall with only a teaser, a login or a check for
  robots. A page says itself that it is not free to read, in
  `article:content_tier` or schema.org's `isAccessibleForFree`,
  `store.Linked.Paywall`. A long text is read whatever it declares. Such a
  page is not read, as one the site refused, and the trail says why. A post
  is asked only for words of its own, since X never gives a wall, and one
  that says nothing but where to read on gives its links to the next turns.
- **The next link takes its place** in the same turn, `state.spares`, also
  for a page that is gone or says what another said. The spares are chosen
  as the turn begins, so what a run finds does not depend on which answer
  came first. A site that lets nobody in twice waits at the back, but for
  one a page of was read in the run: a forum keeps its members' pages to
  itself and not its threads.
- **A turn's pages are read at once**, `Run.ahead`, so a slot of the model
  does not wait for the web.
- **What is written from the whole file is written once**, as the run
  ends, `Run.tell`, after the last check and on the same words, so the file
  is not read twice. The core is written by the first sorting, since the
  items it tells do not change. A run stopped by hand has its facts and no
  background yet, since Stop ends the work at once. One that had a
  background keeps it, and `store.Research.Untold` says it is older than the
  facts. Whichever comes next, Write or Research, writes it first,
  `Run.Tell`, so no drafts are written from the facts alone. Where no answer
  of the model fits, the drafts are written without it, and the history of
  research says that it could not be written, and once it was.
- **The plan goes through the open questions once each**, with the facts that
  answer one or the links that may, and raises only as many new ones as there
  is room for as it is asked. Room it makes itself, by answering one, is the
  next plan's. Before, half of it was a list of the questions answered long
  ago. Holding that list to the open ones by its schema alone was tried and
  is wrong: the model then named each of them, and closed five of eight with
  a fact on the same subject, like "the scheme is under audit" for when the
  audit ends. Told that most questions have no answer yet it closed none, an
  answered one either. So the ask says what an answer is, with an example.
- Dropped: sorting only when the file is full, since a fact two pages tell
  would count as two and close its question sooner. Leaving the links out
  of the last turn's notes, since a question with no link left is told to
  the drafts as not found. Reading the length of a page alone: of the 24
  kept pages of 200 to 299 letters 21 gave facts.

## Later: the model points at a line, and a row says its columns

In the reports of 19 to 24 December 2026 facts were thrown away since the
model had not copied their sentence word for word, and their questions were
closed for good. Pointing at a line fixed that, and then lost the numbers
of dashboards, 22 of the 195 facts of data stories, since a page came as
one run of text, with RISE's numbers beside Base's name.

- **A number, not a quote.** A page comes to the model in numbered lines,
  `linesOf`, and it answers with the line of each fact. Go takes the words.
- **A page followed is read as it is built.** `laid` in
  `internal/sources/page/` gives a heading, an entry, a number with its
  name and a row under the names of its columns, each on a line with its
  mark, `store.Linked.Laid`. The archive keeps it as the text of the page.
- **What joins a number to its name is the page's own structure,** one
  element that holds the two, or a cell and the head of its column, never
  that one stands after the other. An entry of a list ends where the page
  ends it. A row that does not fit its columns, two sums side by side and a
  line made of short ones are shown to the model and are no fact: a missing
  fact is better than a wrong one.
- **The fact says it whole.** The page, every heading the number stands
  under, the group of its row, and each number after its column's name, so a
  draft and the fact check need no table. "2026 (planned)" over "Costs" is
  another number than "2025". The page's name goes only before a number with
  its name and a row, since a page lists headlines of other news too.
- **One number for many names is one fact.** "TVL by chain: Ethereum $11.1b,
  Base $394m" is one line. Told apart, the model took all eight facts it may
  give from the first list of Aave's page, and none of the fees the story
  was about.
- **New heads start new columns,** also in the middle of a table. A row of
  heads with a value in it is a row, like a total.
- **A fact kept stays one.** The archive gives it to the next story with a
  mark of its own, `store.FactMark`. The marks are for `linesOf` alone:
  `store.Prose` takes them off what goes into a draft or a question.
- Dropped: a table given to the model as it stands with a fact of its own
  words, since that is a copy again, and a reader for each dashboard, since
  the pages research opens are not known before.

## Later: only the plan closes a question

In the user's report of 25 December 2026, 22:20, 8 of the 13 questions a
story raised itself that were closed were closed by sentences that do not
answer them. How many validators Launchnodes ran was closed by what an
outage cost it in 2023, and research stopped after two turns. The note on a
page names a question for every fact it gives, close or not, and one fact
of a forum or a repository was enough.

- **The note on a page only attaches** its facts to questions,
  `state.fromNotes`, so the file keeps them. The plan, and the check of the
  last turn, read every fact beside every open question, and they alone
  close one, `state.answer`. The story's reason is closed by its page's own
  ask, as before. No ask is added.
- **The answer is written before its facts are named**, in at most 12
  words. Asked for the facts alone, the app's model named none for 5 of 6
  questions the facts do answer. Written out, it is held to its facts:
  words like "unknown" and a number they do not state are no answer,
  `state.answers`. The schema asks for every open question, since without a
  least the model went through 2 of 7.
- **What the plan names adds up over a run**, and once a question is
  answered only that is kept as its answer. A hack was told to be on Base
  too, from a fact only attached.
- **One retelling is enough once nothing is left to read** for the
  question, `state.settle` and `state.end`. Before, the drafts were told
  "Not found" beside the very fact. They are told it now only where no fact
  was attached at all.
- Accepted: a run reads on where a wrong sentence used to stop it, and the
  plan writes more. The model still misses some answers it is asked for in
  an odd way, and those questions stay open with their facts in the file.

## Later: an answer that does not fit

Two researches of 24 December 2026 ended at a plan of the model that did not
fit, one with two whole turns of facts, and neither story got its drafts.

- **A run needs no answer to go on.** Without a plan it reads the next links
  in the order it has and calls no question not found that nobody held beside
  the facts. Without a sorting it keeps every fact there is room for, and the
  core is the story's headline until the next sorting writes one. Nothing is
  asked a third time. Only a model that cannot be reached, or a stop, ends a
  run.

## Later: a full file weighs its facts

In the user's report of 25 December 2026, 22:20, a second Research on the
Bank of Japan's tests read for four minutes and kept none of it: the file was
full, and the newest facts were cut from it.

- **A full file cuts what is needed least, not what is newest,**
  `cutFirst`. The model is shown every fact and names what a reader needs
  least. While there is room, what it names is kept where the file needs it,
  as before. Without room, what it named goes first, old or new, then what
  answers no question, then a fact of the question that has the most.
- **The only fact a question has is not taken because the model named it**,
  nor the only one the plan named as its answer, or the question would stand
  answered by nothing.
- What was cut last before stays last: what answers the note, the reason and
  the numbers the drafts tell.

## Later: the plan stays on many lines

26 December 2026. About a quarter of what the model writes as it plans the
next pages and sorts the facts is line breaks and indentation. Kept out of
the answer, they were to save time.

Tried with the app's own model and its helper, on the same asks of stories
of 21 December, one answer of each. A pass is one turn of the large
model, and every pass takes about the same time, 38 ms on the user's Mac.

| Ask | Passes, many lines | Passes, one line | Change | Seconds saved |
| --- | ---: | ---: | ---: | ---: |
| The plan, 11 asks | 170 | 139 | 18 % fewer | 1.2 |
| The plan, the 7 that raised as many questions | 170 | 148 | 13 % fewer | 0.9 |
| The sorting, 2 asks | 48 | 45 | 6 % fewer | 0.1 |

- **The helper model writes the empty space already.** It guesses it, and
  the large model takes several tokens in one pass, so a quarter fewer
  tokens is far less time. A run plans three times at most, so it would be
  at most 4 seconds shorter, of about 180 with its drafts.
- **It asks less.** On one line 4 of the 11 plans raised fewer questions of
  their own and none raised more, 14 in place of 21. The questions answered
  were as many, 39 and 40.
- **Asked for in words too, it is worse.** Of two plans one raised no
  question where it raised three, and the other answered none of the five
  it had answered.

So nothing was built. It is worth another look only without a helper
model, or for an answer that is mostly empty space.

## Later: a word that only stands beside names is no name

27 December 2026. The drafts of a story on one draft ERC gave a false reason:
the one another standard, ERC-8547, gives for itself. The app took ERC for a
name of the story, so every page on any ERC counted as about it, and 17 such
pages were read.

- How other news writes a word says this too. The archive counts on how many
  pages a word is a name in a sentence, and on how many it is one by itself at
  least every other time: with no name at its side, none it is of, no number on
  it, and not as a kind of thing, this ERC. One by itself on less than one page
  in six is a part of names, a loose word, and no page is about the story for
  it alone. No list of words is kept.
- A page counts once, so one post that says ERC forty times changes little. A
  word is judged only once 20 pages name it.
- It is counted in sentences only, since a headline writes every word with a
  capital.
- The whole name still counts, Tornado Cash, and so do its other words, the
  Japan of the Bank of Japan. A story with no name but such a word keeps it,
  before the chain it is on.
- Without South, South Korean banks had no South Korea, so a people is now its
  land for Korean as it was for Russian.

| Word | Pages that name it | By itself |
| --- | ---: | ---: |
| South | 63 | 0 % |
| Act | 137 | 6 % |
| EIP | 511 | 10 % |
| ERC | 110 | 11 % |
| Bank | 119 | 12 % |
| BNB | 84 | 26 % |
| Korea | 85 | 31 % |
| Aave | 112 | 44 % |
| Coinbase | 170 | 78 % |

Tried on the report of 27 December, 145 stories researched and the first
3,000 letters of 886 pages read for them. The names of 19 stories change, each
by losing a word like these. 22 pages no longer count: 17 on other standards,
of the draft ERC, and 5 of three other stories, two of which are near their
story.

A page read before this is not read again. So Research takes every fact out of
the file whose page only a loose word let in, by what the file keeps of the
page, and tells the background again. In that report this takes 16 facts of
other standards from the one story, the false reason among them, and nothing
from any other.

What was tried first and not built: leaving out every fact of a page that
names a thing the story never does. On 110 pages of 25 to 27 December it left
out 12, and about half of them belonged to their story.

## Later: a story moves on after its research

Research reads a story once, and the story goes on growing. An item that
joined after the run, or that the run left unread, reached no draft, since the
research file stands in for all the items. In the report of 27
December 2026, 11 of the 54 stories of news researched and sent from 17 to 26
December had such items, 40 in all. Launchnodes was researched on the evening
of the 25th and went out on the 26th with drafts that had none of the 1,164
validators and 185,305 ETH its newer items gave.

An item of which research kept one fact and left the rest is not helped: about
43 % of the numbers in the items of those stories are in nothing Write reads,
where it was 57 %, by a rough count.

Every item beside every research was tried before and made drafts no better,
12 % more to read for nothing. So only what the file has nothing from is added.

- **An item no fact is from is drafted from in its own words**, beside the
  file, at most four, the newest first, each with its day, `unheardText`. A
  number only it has is one a source states. It gives way after the pages of the
  note and the user's blurbs when the ask is too big. A story whose every item
  gave a fact is asked as before.
- **A story that moved on is researched again**, `stories.Outgrown`: one in the
  brief with at least three items its research never came across, and as many as
  it did. After a Collect, or as it is taken in, the app researches it once
  more behind the user's work and shows new drafts. It is the app's own act,
  `auto_redraft`, and Z brings the drafts before back, after what the user did
  last on another story. A story the user typed in, picked another draft of or
  is done with is left alone, also when that comes while the research runs. No
  other act starts one, `arrived`. While it runs, about five minutes, the story
  takes no Done and the brief no Publish, as with any research, and Stop ends it.

From 17 to 26 December the second rule takes in three stories of a brief:
Butter Network with 9 new items of 11, Coinbase with 8 of 13 and Launchnodes
with 8 of 12. On all three the user had chosen another main item by hand, and
on none of the seven others that went out with one or two late items. The rule
was drawn from the same report, so the next one has to show whether it holds.
One or two late items are not worth five minutes of the model again: Write
reads them now.
