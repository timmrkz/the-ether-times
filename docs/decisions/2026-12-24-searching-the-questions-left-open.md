# Searching the questions research leaves open

Replaced in part on 25 December 2026: which question is asked and in which
words, see [where research asks](2026-12-25-where-research-asks.md).

24 December 2026, for the user, who asked for it on 23 December 2026 with
hard rules, circuit breakers and numbers that show over time what it
brings and what it costs. It replaces two parts of
[the field mapped](2026-12-21-the-field-mapped.md): Find sources searching
for a gap, and a gap's page going back to research.

## The problem

Research writes down what a story raises and cannot answer. What was read
from the user's report of 23 December 2026:

- The 51 stories they kept from 19 to 23 December left 128 different
  questions of their own open.
- Of 65 runs of research, 48 ended at the fourth and last turn, and 209
  questions were still open then. Find sources searched only for those
  closed as unfound or dead, 28, and had asked for 7.
- What such a search found was read the next time the user pressed
  Research on that story, which nothing asked them to do. None of the 7
  was answered.
- By their wording 62 of the 128 are guesses, like what a launch will do
  to a market, which no page states.
- Ten that asked for a fact were looked up by hand, and five were
  answered.

So a search is worth its $0.007 when it asks for a fact, when a page it
finds is read while the story is still worked on, and when a question
that found nothing is not asked again in other words.

## Five simulations

### 1. The search belongs to Find sources

The principle: who may search. Find sources searches already, so it
searches more of the open questions, and research keeps reading what it
finds on the next press.

- Layers: none new. `discover` writes the search and `research` reads its
  links, `discover.Leads`.
- Crosses: 1 name, there already.
- Next changes: a limit is one more rule of a run of Find sources.
- Cost: the smallest. The answer waits for a press nobody makes, which is
  what was measured, and a run would ask for a story the brief has sent.

### 2. A second research by itself

The principle: what runs together. After a research ends, a job of its
own searches, and starts a second research when a page was found.

- Layers: a new job in the queue, between research and drafting.
- Crosses: 3 names, the job, its state on the story and its line on the
  pane.
- Next changes: every rule about research, Stop, Relaunch, a story moved,
  the order of the list, has to be said for the second one too.
- Cost: the drafts are written twice, about a minute each time, and the
  user may have read or picked the first. The first are ready sooner.

### 3. The search is a turn of research

The principle: what changes together. Research knows its own questions,
what it read and how many turns it has left, so it asks for a search
where it would stop or before its last turn, and reads what comes back
the way it reads any lead.

- Layers: `research` takes a function, `Run.Seek`, as it takes its page
  reader and its archive. `discover.Finder.Seek` is what the app hands it.
- Crosses: 2 types, `Seeking` and `Sought`.
- Next changes: another way of finding a page, the archive of pages
  research read, is another lead before the same turn.
- Cost: research takes longer, by one short ask of the model and the
  search, and by a turn when it would have stopped sooner.

### 4. A search while drafting

The principle: where the answer is needed. The draft says which fact it
lacks, and that is searched and put into the sentence.

- Layers: `stories` would call out to the web while it drafts.
- Crosses: the searches and the page reader into a layer that has neither.
- Next changes: every check of a fact in research would be needed again.
- Cost: the question is the best one there is, since a draft asks it. Two
  ways to read a page and two ways to check a fact drift apart.

### 5. A list of questions, a bit at each Collect

The principle: where state lives. The open questions of every kept story
are a list of their own, and each Collect searches the best of them, as
the app does other big work.

- Layers: a list in `ethertimes.json`, filled by research and emptied by
  the collection.
- Crosses: 4 names, the list, its writer, its reader and its age.
- Next changes: a shared limit is easy, since one place asks for all.
- Cost: the answer comes at the next Collect, after most stories are
  written. A second copy of what the stories hold already.

## What converges

- The search stays in `discover`, in 1, 2, 3 and 5, with the checks, the
  sites left out and the row on Searches it has.
- What it finds is read by research, in 1, 2, 3 and 5, so a fact still
  comes only from a page's own words.
- The money and the count are kept in one place, `store`, in all five,
  since a limit two places keep is no limit.
- The page has to be read before the drafts, in 3 and 4. 1, 2 and 5 are
  late, by a press, a second draft or a day.
- Only 5 needs a list. What was asked is a note kept already.

## The decision

The search is a turn of research, 3, with the one place for the limits.

- `cmd/ethertimes-app` hands `discover.Finder.Seek` to `research.Run`.
- `research`, layer 3, says when: once in a run, before the last turn, or
  where it would stop with a question open. It reads the pages found
  before any other and counts a question as answered only by a fact.
  That turn stays at four pages: the one or two found, then what the
  user's note asks, then the rest. It explores no other branch, so the
  story's own questions lose one page to the search.
- `discover`, layer 3, says whether, for which question and what is
  asked. The model picks the question the drafts need most that a page
  can state, or none, and writes the opening of that page. A question the
  user's note asks is sent as it stands, see
  [the note steers research](2026-12-25-the-note-steers-research-and-drafts.md).
  - A story of the user's own is never searched for. Its core is written
    from their note, which stays on their Mac.
  - Searches at Exa now count as spent, so two researches at once never
    pass a limit together. No lock is held while Exa answers, so Stop
    ends each at once.
  - It counts each search's answer once, `Finder.Answered` and `Told`,
    however often the story is researched again.
- `store`, layer 4, holds the limits and the counts, `openquestions.go`:
  - One question a story. The next only once that one was answered.
  - At most `OpenPart`, 30 %, of Exa's month, each day its share of what
    is left, so the user's own searches keep the rest.
  - When fewer than one in ten of the last 20 were answered, two a day
    until more are. Nobody has to turn it back on.
  - Nothing once Exa's whole month is spent, by whatever search.
  - What each search cost, and whether it was answered and told, on the
    search's own row, kept eight weeks, no words of the story. The cards
    are counted from the rows the list shows, so the two never differ.
    The days were counted beside the rows at first. A build of the app
    older than the counts kept the rows and dropped the counts, and three
    questions stood under a card that said one.
  - A build older than the numbers also drops from a row what it cost and
    brought. A row with no cost is found out again, once, before Searches
    is shown and before the next search: the story's own file says which
    fact answered the question, on which page, and what its drafts tell,
    `Finder.recount`.
- A number counts on the day of its search: asked, answered, and told by
  a draft. A draft told it when a sentence holds an amount, or two of the
  terms, that only the answer brought.
- A news site may answer. The search leaves out the social sites,
  `sources.Social`, and what the user added to the sites left out, and not
  the news sites Find sources leaves out, where no news starts. Of 16 open
  questions looked up by hand on 24 December 2026, with a web search that
  is not Exa's, the two best pages were others for 5, and the same 9 were
  answered either way. So it is not expected to answer many more.
- The questions stand under the cards, those of the week shown, each with
  its story and what became of it, and in no list of the searches for
  sources. One Find sources asked, before research searched them itself,
  is not listed.
- Searches shows the four counts by week, on a tab of its own, Questions,
  since every list there has a tab as on Sources and Tags, in four cards,
  as the user picked on 24 December 2026. They stand there before the first
  search too and say when it comes, since hidden they looked missing.
- Drafts the user wrote or picked are never replaced, as with every
  research.

Find sources asks for no gap any more, so each question is paid for in
one place. The site of a page research found a fact on is still a point
for Find sources, so a site such a search finds is suggested once two
stories used it.

## What follows

- Research takes longer. A run that goes to its last turn asks the model
  once more, for the question, and Exa once. In the first collection
  with it, eight stories, that took 1.3 to 2.6 seconds a story, 12 seconds
  of 1786, about 1 %. A run that would have
  stopped sooner has one more turn, when a page was found.
- It costs about 8 to 10 searches a day, about $2 a month.
- It buys an answer in the first drafts. How often is what the cards say.
- It was wrong if the cards say after a few weeks that few answers reach
  a draft, or that each costs more than the user finds it worth. Then the
  limits hold it at two a day meanwhile, and `Run.Seek` left out takes it
  away whole.
