# Research asks tools, and no story has a path of its own

29 December 2026.

## The problem

By 28 December the app could say who made a chain's transactions jump, who had
bought into a fund, and what an address got. Each came as a path for one kind of
story. The first two read a finding of a dashboard and nothing else. The third had
a field, a draft and an ask of its own.

The user, on 29 December: "the app should be able to just do research on a story.
And whether there are different kinds or types of stories shouldn't be an
implementation detail". There should be "technical interfaces and primitives that
research inside of the app can use if it makes sense for a story", like the
number of transactions on a layer 2, and "the tools should be useful for all sorts
of news that we tell".

Counted in 18 briefs, and the questions in 20:

- Of 124 stories of news taken in, 44 name a layer 2, an app or a stablecoin of a
  list of 43 names, and 6 an address or a transaction.
- Of 409 questions, nearly all left open, a session found by hand that a lookup could
  answer 32 of the 108 of stories told from a number, and 5 of the 301 of news. Most
  of the news asks how a thing works, or what will come of it.

So news gains a little and numbers gain more. The path goes because it was wrong,
not because news was waiting for it.

## Five designs

### 1. Who may know about whom: a tool

A tool is a name, a line that says what it can answer, the kind of thing it is
asked about, and a way to ask. Research knows only that. A tool knows no story.

- Layers: `internal/sources/data` under `internal/research`, as today.
- Crosses the boundary: `Tool`, `Question`, `Thing`, `Answer` and `Sentence`.
- The next lookup: one entry in a list.
- What it leaves open: who says which tool a question goes to.

### 2. What changes together: a page like any other

Each lookup is a link on the frontier, like `chain://arbitrum/fees`, and what pays
off is learned as for pages.

- Layers: none new.
- Good: the trail, the budget and the weights are there.
- Cost: an ask of the language model for every answer, some 10 to 20 s each, to
  take a fact out of one sentence that is one already. The weights for pages have not
  won yet, and a lookup is told by its question where a page is told by its site.

### 3. What a model is for: it picks the tool

The language model is shown the tools and calls those it wants.

- Layers: `internal/stories` asks, `internal/research` calls.
- Good: it can read a question no line is near to.
- Cost: one more ask for each question. What it picks gets better only by another
  wording of the ask, which is tuning. ARCHITECTURE.md rules out a tool the model
  picks, since what it picks nobody can hold to anything.

### 4. What runs together: everything at once, for all

What `data.Breakdown` does for a finding is done for every story as it begins, for
each name in it.

- Layers: none new.
- Good: no choice to get wrong.
- Cost: up to 14 lookups for a chain, the public nodes among them, for each story
  that names one, most beside the news. The nodes refuse who asks too much.

### 5. The smallest: a finding made up for news

News that names a chain is handed to `data.Breakdown` as if a dashboard had found
something about it.

- Layers: none new, some 30 lines.
- Cost: `Breakdown` reads its days and its change from the words of a headline, so a
  headline would have to be written for it. The path stays, and more goes down it.

## What converges

- In all but 4 a question decides what is looked up. In 1, 2 and 3 a lookup is
  told whom and which days it is about, and never a story.
- In 2 and 3 what comes back is checked by what checks everything else.
- Learning which lookup answers what comes from 2, and is what 1 leaves open.

## The decision

Design 1, with the learning of 2.

- **A tool**, `data.Tool`, says what it `Answers` in one line and is asked about a
  chain, an app, an address or a transaction. It gives whole sentences, each with its
  page, who says it, its day, and the name of what it is about. There are 21.
- **Whom it is asked about** is read from the words of the question, or else of the
  headline, by code, `data.Names`. The names are those of growthepie and DefiLlama. A
  name that is an everyday word, like Base or Blast, counts only with something
  beside it that says it is meant. How everyday a word is, the archive knows.
- **A tool says what it may have something of**, `Tool.Has`, by the same two lists: the
  numbers growthepie counts of a chain, and which apps are funds. In the first use
  four of twelve lookups could not have said anything, like who bought into
  Polymarket, each in the place of a tool that could.
- **"Not read" is never "nothing there".** A node that refuses teaches nothing.
- **Which tool is a choice**, `store.ChoiceAsks`, kept and learned from like every
  other, see [one memory that learns](2026-12-29-one-memory-that-learns.md). Its hints are
  how near the question lies to the tool's line, and how often the tool's sentences
  were the answer before.
- **Near is measured against what is usual.** A line that says Ethereum lies near
  every question that does. Of the 37 questions a tool could answer, 34 name whom to
  ask about. Held against the questions of earlier briefs, the right tool is among the
  first three for 26 of them, and by nearness alone for 19. Three of the 26 are lost
  since none is asked that is not near.
- **What is learned decides the order, once it won.** It has to put the right tool
  first more often than nearness alone, on briefs it never saw. Whether a tool is near
  enough to be asked at all is never learned, or one that seldom answers would be
  asked no more and could never show that it does.
- **Only what was graded teaches.** The language model has to have been shown the
  sentence. Where another page had the answer, nothing is said of the tool.
- **At most three tools a question**, 10 s each and 40 s for one that explains a
  change, side by side, and 60 s for all a run waits.
- **A question that names a day** is asked of that day.
- **A sentence is shown for the question it was looked up for**, beside the passages
  that share words with it. "How many users does it have" shares none with the number
  of active addresses. After that it is checked like any other passage.
- **One client for everything looked up**, `data.Lookups`, for the whole life of the
  app. It spreads the calls to the public nodes, leaves one alone that refuses, and
  holds what was said of a chain or an app for an hour.
- **Why a story happened** is asked of the four tools that `Explain` a change: who
  moved a chain, what moved with it, what filled the blocks, who bought into a fund.
  They say nothing where nothing changed. The others only tell the number again,
  and by nearness they came first: the fund tool was not asked why BlackRock BUIDL
  climbed among the fees. What they say is read like a page and held to the same
  checks as any reason. About a chain they are asked only when the headline comes
  near to them, which 9 of 9 headlines of transactions or users did, and 6 of 36 of news.

```
cmd/ethertimes-app     hands research its Toolbox, keeps the choices
internal/research      which question, whom about, which tools, what answers
internal/sources/data  the tools and the names
internal/weigh, internal/store
```

`data.Breakdown` stays for now. It reads the number a finding was found by, over the
days its headline tells, which no tool can yet. What it read counts as the
tools' answer, so nothing is asked twice. Who bought into a fund was taken out again
and is a tool alone. One thing went in, `rowCourse`, the days on Ethereum alone of a
protocol that a list was about, which no tool can give yet. Its end is an issue of its
own.

## What it costs

A question the tools are asked costs a second or two, and who bought into a fund
3 to 23 s, from a cloud session. That one reads about 100 MB, 20 of them over the
line, which is why it is held for an hour. The longest a run can wait for all tools
is 60 s. A reason found in what a tool says costs one
more page for the language model. None of it was timed on the user's Mac.

The first shape of this change read every address a story named, asked or not, for
up to 45 s. That is gone.

## What is not proven

- That a draft gets better by it. The counts above are of questions a tool could
  answer, marked by one session, not of answers in briefs.
- That it learns. The first weight is fitted to those questions and tried on the same
  ones. The record of each tool starts empty.

## What would show it was wrong

After ten briefs, the choices of the kind `asks` say how many questions were asked and
how many answered. If fewer than one in twenty was, the tools answer what
nobody asks, and the work belongs in the questions.
