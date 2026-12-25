# Research searches the app's own archive

Replaced in part by
[2026-12-25-research-learns-which-pages-pay-off.md](2026-12-25-research-learns-which-pages-pay-off.md):
the archive is asked for the story's news before the first turn, and for the
questions of Settings also while links are left for them.

16 December 2026, for the user's ask that research answer questions no
link leads to.

## The problem

The user, 16 December 2026, 21:50 Berlin, on a story about Google Cloud
ending Blockchain Node Engine: they asked in a note which providers gain
from it and which others there are, and asked whether research can
answer that reliably. They then chose to search the app's own archive
first and Exa after it, in a second pull request. At 22:00 and 22:01:
"please do an architecture simulation with like search algorithm
contenders", "how fast we can search internally", "how accurate the
search is or can be semantically", and what its limits are, "because
that will also inform the questions that the research tasks are
actually allowed to ask".

On main at 9ac14dd:

- `internal/research` reads only links: the story's items, the links
  on them up to three steps out, the links of the note, and the stories
  of the last 30 briefs that went out, matched to the story by
  `Related`. It has no search. A question no lead on the frontier is
  for is closed as not found after the first turn, `state.settle`.
- The app keeps every item's words for 60 days, `store.Forget`, in the
  folder of its brief. Items of other briefs, and items of the open
  brief that are not in the story, are never read by research.
- The user's report of 21:28 shows the cost of that: the same Google
  news came in on 15 December, two items that name QuickNode, Google's
  pick, and research could not see them.

## How the designs were measured

The test set is 28 questions in eight kinds, asked of the 1,675 items
in the user's report of 16 December 21:28, seven briefs from 10 to 16
December: names, meaning (a question in other words than the items),
lists, numbers, why, background, what came before, and six questions
research's model asked itself on 14 to 16 December, with its guesses.
The top five items of every design, for each question, were pooled and
judged by hand, about 450 items: 2 answers the question, 1 helps, 0
does not. A question's own story's items do not count.

Two numbers per design. Found is the share of the questions with an
answer in the archive whose best answer is among the first two items, the
two pages research reads for a question. Rank is nDCG@5, how close the
first five come to the best order. Each kind has two to five
questions with an answer, so one question moves its numbers by 20 to 50 points:
the kinds say where a design is weak, not by how much. Measured once,
in a cloud session, with the embedding model the app uses, Qwen3
Embedding 0.6B Q8_0, on the CPU.

The query is the question, then the question with the model's guess at
its answer, the way research's model already writes one for its own
questions.

| Design | Found, question | Rank, question | Found, with guess | Rank, with guess |
| --- | --- | --- | --- | --- |
| words, whole items | 81 % | 74 % | 81 % | 78 % |
| words, passages of 80 words | 77 % | 75 % | 77 % | 76 % |
| names only | 69 % | 59 % | 69 % | 59 % |
| meaning, points of their own | 58 % | 57 % | 62 % | 60 % |
| meaning, grouping's points | 58 % | 52 % | 58 % | 54 % |
| words, then meaning for the first 40 | 62 % | 61 % | 65 % | 68 % |
| words and meaning fused | 69 % | 68 % | 69 % | 74 % |

By kind, found with the guess, words against meaning: names 75 and 75,
meaning 75 and 50, lists 100 and 67, numbers 100 and 100, why 100 and
100, background 100 and 33, before 100 and 100, the model's own 40 and
20.

What the numbers say:

- Words find the most, in every kind but none. News retells a thing in
  its own names, QuickNode, EIP-8037, BN254, and the words of the
  question meet them. Meaning finds what an item is about, not the one
  fact in it: a whole item is one point, from its first 2,400 letters,
  so a fact deep in a long article is not in its point, and a post of
  ten words that only names a thing comes nearest of all.
- The guess helps where the question has no names: a list question
  went from 75 % to 88 % rank, the model's own from 42 % to 56 %.
- No score says that the archive holds no answer. The Aave question,
  whose answer only the story's own item gave, had the highest cosine
  of all, 0.85, on an item that does not answer it. Only reading the
  page tells, which is what research's note of a page already does.
- What came before is found best of all from the story's headline: for
  four stories, the question "In what context and time does it
  unfold?" with the headline put the same news from other briefs first
  and second, in words and in meaning alike.
- Lists are only as whole as the news the app read. No item lists the
  providers of managed nodes, so the archive names QuickNode and no
  other. That is Exa's, in the second pull request.

The query that shipped adds the story's headline. Seven of the 28
questions belong to a story with an answer elsewhere, so it was
measured on those seven, the story's own items left out as research
leaves them out, and an item no one judged counted as no answer:

| Query | Found | Rank |
| --- | --- | --- |
| question | 86 % | 74 % |
| question and guess | 57 % | 70 % |
| question, guess and headline | 86 % | 79 % |

Seven questions are few, one moves found by 14 points. The questions
of Settings, What exactly happened and the like, were not among them.
They name nothing of their own, so their words find nothing the
headline does not, reasoned, and they share one search by the
headline.

How fast, measured in a cloud session, five runs, median:

| Step | Items | Time, ms |
| --- | --- | --- |
| read seven briefs' items from their files | 1,675 | 12.8 |
| build the index of words | 1,675 | 58.8 |
| build the index of words | 15,075 | 484.1 |
| build the index of words, made-up words as news uses them | 15,000 | 315.4 |
| one search | 1,675 | 0.3 |
| one search | 15,075 | 3.4 |

15,075 items are the report's items nine times, about 60 days at 250 a
day. The made-up items are `BenchmarkArchiveFrom`, 60 briefs of 250
items of about 100 words from 30,000, which allocates 164 MB a build,
let go when the run ends. Not timed: the embedding model on the user's Mac. Its log of 15
December gives about 23 s for 1,000 texts, so meaning over every kept
item embeds about 15,000 texts once, about six minutes, and keeps
them, and words then meaning embeds 41 texts for each question, about
1 s after the server starts.

## Five designs

1. **Who may know about whom.** Research searches by itself. The app
   hands `research.Run` the briefs, as it hands it `Earlier`, and
   `internal/research` builds an index of words over their items for
   the run and searches it for each open question. Nothing crosses a
   boundary but an `iter.Seq[store.Brief]`. No new state, no model.
   Next changes, a better query or a passage index, stay in one file.
   Cost: one file and its test, about 300 lines.
2. **Where state lives.** Meaning kept for every item. Each brief keeps
   its `points.bin` past its day, not only the newest, and research
   searches the points. A new home for state, about 61 MB for 60 days,
   and the rule of 16 December, that the next brief removes the points,
   is undone. Measured weakest of all, 58 % found.
3. **What runs together.** Words, then meaning for the first 40. The
   index of 1, and an embedding of 41 texts for each question while
   research runs, with no state. Measured below words alone, 62 to 65 %,
   for about 1 s and a server start each question.
4. **One primitive per thing.** Grouping's ties carried across briefs:
   the names and links a story shares with items of other briefs, as
   `stories.Plan` ties items in one brief. Reuses what is there, but a
   question is not an item, it has few names, and meaning questions
   fall to 25 % found.
5. **Who knows what is asked.** The model writes the words to search
   for each question, as discover writes the opening of a page for
   Exa, and the index of 1 searches them. No state, one more ask of the
   model for each open question, about 5 to 10 s each on the Mac,
   reasoned, so about a minute a run for seven questions. Not measured
   on its own: the guess is words the model writes, and it already
   lifts the model's own questions and lists. The questions of Settings
   name nothing for the model to start from but the story, which the
   headline already brings.

Words and meaning fused, by the rank in each, is in the table, but it
is 1 and 2 together, not a principle of its own: the best rank for
what came before, 91 %, and below words everywhere else, for the state
of 2 and the cost of both.

## What converges

Three of five search an index of words built in Go from the briefs as
they are, 1, 3 and 5. Four of five need no new state, and 2, which
does, is measured weakest. Every design that reads the model's guess
does better with it. Kept from 4: the story's headline goes into every
query, since the same news elsewhere is what the headline finds best.
Dropped: passages, which found names better and background worse, and
meaning, until a question the words cannot reach shows up in a report.

## The decision

Design 1. Research searches the words of every item the app still
keeps, in every brief, with BM25, once a run for each open question
no lead is left for, the last place to look before the question is
closed as not found. A question the story's links still serve is not
searched, so a run with its answers in reach reads no more than
before, as the user asked on 17 December 2026.
A question of the user's note or of the model's own is searched in
its words, the model's guess and the story's headline. The questions
of Settings share one search, by the headline. The best two items not
read yet become leads for the question, one step from the story, read
like any page. The story's own items are never given.

The search runs at the end of a turn, before `settle`: the first turn
reads the story's own items as before, and a question the model asks
in a later turn is searched before it can be closed as not found. A
full frontier lets go of the leads `pick` would read last, so a lead
for an open question stays. Design 5's lesson goes into the ask: the
model is told to put in its own questions and guesses the names the
answer would hold, since those are the words the archive is searched
by.

```
cmd/ethertimes-app    hands research.Run the briefs, newest first
internal/research     Archive: the index of words and Search
internal/store        the briefs and their items, as they are
```

## What follows

- Building and searching takes about 0.6 s a run on 60 days of items.
  Nothing is kept.
- Runs read more pages. Of the 12 runs in the user's log of 16
  December, 4 stopped for want of a lead after 0 or 1 page with 10 or
  11 questions open, 4 ended complete and 4 at their four turns. A
  page took 25 s, median. Only a question with no lead left gets the
  archive's pages, so the runs that grow are the ones that stopped for
  want of a lead, up to their old limit of 16 pages, 4 turns, or two
  turns with nothing new.
- A search gives at most two pages from the archive in a run. A
  question both gave nothing for is dead as before, and is Exa's to
  try in the second pull request.
- What research may ask: questions with names, the story's own and the
  guess's, about what happened, numbers, why, and what came before. A
  list is only as whole as the news the app read, and a question about
  what no source wrote finds nothing here.
- It is wrong if the user's reports show a question the archive could
  answer, by an item research never read. Then meaning comes back, as
  design 3, measured against these 28 questions first.
