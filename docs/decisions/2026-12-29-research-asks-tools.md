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
- **Every tool that has something of whom the question is about is asked**, and what
  they say is held against the question. Picking tools by their own line came first
  and was worse. Of the 33 questions one of them could answer and did say something
  for, three tools picked by their line had the right sentence among the four shown
  for 19, and asking all of them has it for 29. Nearly every tool answers in about a
  second, and what they say of a chain or an app is held for an hour.
- **A tool that explains a change is asked only when hardly any lies nearer**, since
  it may read the blocks of a chain. It loses none of the 29.
- **Which sentence is the answer is a choice**, `store.ChoiceAsks`, kept and learned
  from like every other, see [one memory that learns](2026-12-29-one-memory-that-learns.md).
  Its hints are how near the question lies to the tool's line, how near to what the
  tool said, and how often the tool's sentences were the answer before.
- **Near is measured against what is usual.** A line that says Ethereum lies near
  every question that does, so a question is held against those of earlier briefs.
- **Where nothing they said is near enough, nothing is shown.** That leaves out 83 of
  the 280 questions that name a chain or an app, and none of the 29. This floor is
  never learned, or what seldom answers would be shown no more and could never show
  that it does.
- **What is learned decides the order, once it won.** It has to put the right
  sentence first more often than nearness alone, on briefs it never saw.
- **Only what was graded teaches.** The language model has to have been shown the
  sentence. Where another page had the answer, nothing is said of the tool.
- **A tool has 10 s**, and 40 s where it explains a change. They are asked side by
  side, and a run waits 60 s for all of them at most.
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
  climbed among the fees. What a tool says first, who made the most of the change, is
  the reason as it stands, with the sentence that ties the change to the news before
  it, `Sentence.Ties`. The model says whether that change is why the news happened,
  and code that it is the very change, see [below](#later-30-december-2026-what-a-tool-worked-out-is-held-to-code).
  About a chain they are asked only when the headline comes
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

A question asks eleven tools on average, side by side. It costs a second or
two, and who bought into a fund 3 to 23 s, from a cloud session. That one reads about 100 MB, 20 of them over the
line, which is why it is held for an hour. The longest a run can wait for all tools
is 60 s. A reason found in what a tool says costs the language model nothing where values
say that it is the news, and else the one ask and the check of any reason. None of it was timed on the user's Mac.

Until 30 December 2026 it was read as a page, and the model picked the line that says
why. A story reads a page once. Research on Invesco USTB lost the reason in one run,
asked the tool again in the next, and threw its answer away, since its page was read.

The first shape of this change read every address a story named, asked or not, for
up to 45 s. That is gone.

## What is not proven

- That a draft gets better by it. The counts above are of questions a tool could
  answer, marked by one session, not of answers in briefs.
- That it learns. Learned from seven eighths of the marked questions, by story, and tried
  on the rest, weights, the record of each tool and what a tool answered before gave
  26 to 29 of 33, where the start has 29. There is little left to choose better. What
  is left is which questions are asked: a tool can answer 37 of the 409.
- That 29 holds elsewhere. It was marked by one session and chosen on the same
  questions.

## What would show it was wrong

After ten briefs, the choices of the kind `asks` say how many questions were asked and
how many answered. If fewer than one in twenty was, the tools answer what
nobody asks, and the work belongs in the questions.

## Later, 30 December 2026: what a tool worked out is held to code

Invesco USTB climbed among the fees, the fund tool said which account had bought all of
the rise, and no draft told it. The language model had picked that reason. Then its own
sentence for it went through the fact check of a page's words, and was doubted: no
source says in words that who bought a fund made its fees rise. On made up asks the
check doubted three of four right reasons. It was 95 % sure of a wrong one, that fees
fell because an account had bought, and 98 % of another, that the buyer of a month made
the fees of one week.

What a tool says is worked out by the app, and Write is handed the tool's own sentence,
never the model's. So only one thing is left to ask, whether that change is the news.
Values say it, not the model and not a headline read twice. `data.ChangeOf` gives what a
finding is of: whose number, what it counts, which way it went and over how many days.
Each sentence of a tool that names who made a change carries the same,
`Sentence.Change`. Where all four are one, `Change.Is`, it is the reason, `workedOut`.
The model is asked only where a page gives another reason beside it. Asked whether the
buyer was why Invesco USTB climbed, it said yes in five tries and no in one.

One the model picked is refused, with its name in the log, where it surely is another
change, `Change.Other`:

- `other_way`: the number fell and the tool tells of a rise.
- `other_days`: who bought in a month does not explain one week.
- `other_number`: a fund that was bought into has no more holders for it, no other
  yield and no other price. The check was 98 % sure that it had, and only luck kept that
  out of a draft.

Everything else goes through the check as before: every post, a share, which shrinks as
others grow, a move that one day made, and a number of which one of the four is not
known. A post is held to one gate less than before, since the model no longer picks the
line of the tool that tells why. The first one is taken, who made the most of it.

Which apps moved with a chain names nobody who made the change, so it is asked about
like any reason. A reason held stands in later runs for as long as the news is the same. Only the run
that asked the tool knows its change, so the next one that found any fact held it to the
check again and lost it.

What it does not hold is the size: a fund's fees can rise by more than its coin did.
The sentence told says how much of the coin's rise the account made, and nothing of
the fees.
