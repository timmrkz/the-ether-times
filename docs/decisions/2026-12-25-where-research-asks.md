# Where research asks

25 December 2026, for the user, who read the questions research had left
open and asked for a different search than Exa. Offered three, they said:
"we are just changing one endpoint for another, while maybe the app just
has to be better at figuring out where to ask and what", and "we should
need to figure out why the questions that the research had could not be
answered".

## The problem

The stories of 24 and 25 December left 46 different questions open, those
of the user's notes among them. Each was looked up by hand.

- 6 had their answer in what research had read already. Upshift's
  $633.54 million stood on the page its story came from. The 8,535 ETH
  drained from Truebit was a fact of its own file. A page is noted once,
  for the questions open then, and from its first 3,000 letters, though 439
  of 774 pages went on after them. Of what GitHub says it was the first 600.
- 14 had their answer at a place one can name from the question: a
  protocol's page on DefiLlama, the notes of a client's release, a
  ministry's own text.
- 12 can be answered by no page. They ask for a guess, an effect or a
  judgement.
- 14 were not found by hand either.

The search was asked 7 times and gave 2 answers. It sent the opening of an
imagined page with its answer guessed, and one on the Bank of Japan did not
name it. The one page on EthBench it found was put aside, since the
headline of its story names no EthBench. Exa had a page 4 hours and 17
minutes old, so how late its index is was not what stopped these.

## Five simulations

### 1. Another search service

The principle: where the web is asked. Brave or Microsoft's service takes
the place of Exa, or is asked beside it.

- Layers: a new reader beside `internal/sources/exa/`.
- Crosses: a key in Settings, a budget, a row on Searches.
- Next changes: each further service is one more of each.
- Cost: $5 to $7 for 1,000 searches, and a new account. It answers none of
  the 6 and none of the 12, and shouts the same question into the same web.

### 2. Every kind of question has its place

The principle: what kind of thing is asked. The model says who would know
and what kind of page states it, and the app knows the address: DefiLlama
for an amount, the latest release for a new version.

- Layers: a table in `discover`, one line a kind. `research` takes one more
  function, as it takes `Run.Seek`.
- Crosses: 1 type, the page and its question.
- Next changes: a new place, a court or a chain explorer, is one line.
- Cost: one ask of the model, which the search needed anyway, and no money.
  It knows only the places somebody wrote down.

### 3. The nearest first

The principle: what an answer costs. What was read is asked before what is
kept, that before a page to open, and that before a search to pay for.

- Layers: `research` alone, which holds what it read.
- Crosses: the whole text of a page, from its reader to the run, in memory.
- Next changes: a place is put into the order by what it costs.
- Cost: one more ask of the model for each look. It answers only what was
  read.

### 4. The model looks things up by itself

The principle: who decides. The model is given tools, a search, a page, a
list of protocols, and goes on until it has the answer.

- Layers: a loop in `research` that hands it the tools.
- Crosses: every place, its arguments and its answers into the asks.
- Next changes: a new place is a new tool.
- Cost: [research on a story](2026-12-15-research-on-a-story.md) keeps the
  tools from the model on purpose. Each step is an ask of several seconds on
  the user's Mac, nobody knows how many there are, and money is spent on a
  word of the model.

### 5. A map of every maker's pages, filled at each Collect

The principle: when the work is done. The app looks up the site, the blog,
the releases and the documents of each maker ahead of time and keeps them.

- Layers: a list in `ethertimes.json`, filled by the collection.
- Crosses: 4 names, the list, its writer, its reader and its age.
- Next changes: a place is one more column.
- Cost: hundreds of pages asked for makers no story is about. The app has
  most of it already, its sources and DefiLlama's list.

## What converges

- Which page to read comes from who would know and what kind of thing is
  asked, in 2, 4 and 5.
- Free places come before paid ones, in 2, 3 and 5.
- A fact is only what a page says, in all five.
- The list of who there is comes from what the app reads already, in 2
  and 5.
- Only 1 needs a new account, and it alone helps with none of what was
  found.

## The decision

3 is the order and 2 fills its middle: what was read, what was kept, the
place that would know, and the web last.

- `research`, `again.go`, looks through the facts of its file and the whole
  text of the pages it read, before the archive is asked and once more as
  the run ends. Each question is looked for in every page once. Go picks the
  six passages closest to a question by the rarest words they share. The
  model names the closest of them, says what it says and only then whether
  that answers. Go drops one that says nothing the question did not, that
  states a number its passage does not, that gives no time to a question
  that starts with when, or, in a story that names nobody, one of a page
  with none of the question's numbers.
  - One such sentence closes a question. Two pages are still wanted where
    the plan names the facts, `state.settled`, while pages are left to read,
    and a fact a page's note ties to it closes nothing. The web is not paid
    for a question the plan named an answer to on one page, `state.stated`.
  - Asked for the answer or nothing, the model gave false answers or missed
    true ones. Naming what is wanted first and judging last found what
    Upshift holds.
  - It still said yes to half an answer, a score for how the score is made.
    So it writes down what is missing, and an answer with something missing
    is none. That stopped six wrong ones on the user's stories and five that
    would have done. A wrong answer closes its question for good, and an open
    one goes on to the place and the web.
  - Over 21 stories of 24 and 25 December 2026 with 43 questions open, six
    were answered this way and none of the six was wrong, read by hand.
  - It looks through the lines a page is laid out in, `linesOf`, so a number
    comes with its heading and its column. Ten of those stories were tried
    again with them, and with Upshift's page as it is today: five of the six
    held and none was wrong.
- `store.Linked.Whole` is the text of a page as far as 24,000 letters. It is
  never written to disk. What GitHub says of a release or a README is given
  to the model as far as any page.
- `discover`, `places.go`, holds the table: DefiLlama's page for an amount,
  the latest release or the repository of a maker the app reads. It costs
  no money, so no limit of the searches holds it. For a story of the user's
  own nothing is looked up. Only a whole name counts, since the page of
  another holder answers every question about a number, and wrongly. One
  page a run is read, for every question it would answer, and a run whose
  pages are spent reads it before the web is paid.
- `discover.Finder.Seek` stays the way to the web, last and with its limits.
  The model gives the question in its own words with the names it is about,
  in place of an opening. What the user's note asks still goes as it stands.
- One ask picks for both, `stories.GapAsk`, kept from one to the other. It
  gives each question the kind of page that would state its answer, a guess
  when none would, and before that who would know: asked for the kind first,
  it wrote the question once more for a name. The first with a known place is
  looked up there, and the web is asked for the first that is no guess.
  Asked only which can be looked up, or which cannot, the model put good
  ones aside, like what Upshift holds. It writes the number of the question
  down before the words to search with: it had written the words of the next
  one, and Go puts aside words of another question. A guess stays open in
  the story and is never looked up. It is not dropped, since the model may
  be wrong about one.
- A page found for a question is about the story when it names what the
  question names, or when it is the place.

## What follows

- A new place is a line of `places` and its test. A ministry's own text or a
  maker's blog has none yet. The web is asked for those.
- A sixth design, where the model names the address and the app only checks
  it, would reach them. A made-up address costs a page, and one that leads
  somewhere else answers wrongly, so it waits for proof that the known places
  pay.
- Exa stays, last. Whether another service finds more is worth asking once
  the answers are no longer lost before it is asked.
- It was wrong if the share of the questions closed as not found does not
  fall over the next 20 briefs, or if answers come from pages about another
  holder. The log says how often each step answered, `answered_again` and
  `placed_pages`, and every answer in the line of research opens its page.

## Later: what the first day showed, 26 December 2026

The user reported from build 54a181b that "answers to questions that the
research has can generally not be found still". The eight researches of that
afternoon answered 14 questions from what they had read, found one page of a
known place, and searched the web for four. The tab Questions said Not found
for all four. Looked up one by one:

- **One had been answered.** Who got the $42 million linked to Trump stood in
  ProPublica's article, and the run's own check had named it. The tab only
  knew of answers on the pages the search itself found.
- **One counted as answered and was only half,** which wallets take JPYSC. The
  news report names none, only wallets and platforms of others.
- **One was answered in the story's own article**, what Article 17 let
  Bithumb do. The search did find Bithumb's notice and the Korean paper that
  quoted it, and both let nobody in. No other page was tried.
- **One, the CPU use of five clients on a devnet,** was in no page the search
  gave. The story's post has one of the five. The rest may stand in the
  releases of a repository the app does not read, which was not confirmed.

Of the questions the plan raised itself, others asked for a number the file
had, one was no question, and some spoke of "fact 9" or began with "R2.",
and went to the web like that.

What changed:

- The plan is given the range a question's `serves` may have. It had written
  the id of a fact there, and every question of a story was lost.
- `raised` takes the plan's own numbers out of a question and drops one that
  asks nothing or still names a fact by its number.
- The pages read since the first look are looked through right before the web
  is paid. ProPublica's article was read in the turn between the two.
- The web gives four pages in place of two. Two are read as before, and the
  others only take the place of one that lets nobody in, `state.spares`.
  They are no part of the frontier, where a question with a lead left would
  stay open, and once two were tried they are over.
- A question of the tab that research answered from another page says Found
  elsewhere, worked out from the story as the tab is opened, so those of the
  days before are right too. The cards go on counting the search's own
  answers alone, since they say what the search is worth.

What was tried and taken out:

- **New words for the plan.** It wrote what the facts lack before each
  question and was not asked why the news happened. Tried on the eight stories
  it was made on, once, and judged by the session that wrote it, 3 of its 17
  questions asked what a fact says against 12 of the old plan's.
  `make prompts PROMPT=plan` then asked both about 20 stories of the four days
  before. Of the new plan's questions 8 % were answered by a later page and
  43 % by what it had read already, against 14 % and 51 % for the old one,
  neither proven. It asked 38 questions in place of 25 for the same four
  answers, like what USDC is worth in dollars. So the plan keeps its old words,
  and about half of what it asks is still known already.
- **Other words before that.** Told to ask what a reader would ask next, it
  asked how much of everything. Told to say who would know and the kind of
  page, as `GapAsk` does, it called none a guess.
- **A filter in Go** that dropped a question whose figures one fact has. It
  dropped how much Upshift manages for a fact about its fees. `lookAgain`
  answers from the facts and costs nothing at Exa.
