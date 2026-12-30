# A question asked before leads to its answer

30 December 2026. It builds on
[the best of six questions](2026-12-30-the-best-of-six-questions-is-asked.md) and
[the graph](2026-12-30-one-graph-asked-by-every-part.md), for the issue "Many of the
questions research asks are not worth asking".

## The problem

The user, on 30 December: "if we answered a question already, then it makes no sense
at all to look for 240 sentences and sort those and ask the language model what it
thinks again." And: "if we simply had a question linked to a fact that is actually
the atomic unit of knowledge answering the linked question".

What is there today:

- A story's research keeps each question with the facts that answered it. The next
  story that asks the same knows nothing of it. Its question goes through everything
  kept again, by its words.
- "What total does the fund hold?" and "How big is it?" share no word, so the search
  by words can't bring one to the answer of the other.

## What was counted first

On 621 questions of the briefs of December, with the setup checked by an agent that
did none of it:

- 60 of them were written again in other words. The number space had the right one
  nearest for 46 and among the five nearest for 59. By words it was 42 and 54.
- No rule of wording could say that it is the same question. With eight signs learned
  on them it found 17 to 22 of 60, and it took 31 to 45 of 60 other questions about
  the same thing for it.
- Of the 621, at least 4 ask the same as one of an earlier story and at least 14 the
  same or a part of it. That is a floor, since only the nearest pairs were read.

So a known question is easy to find and hard to be sure of. Being sure has to come
from the answer, held against the new question.

## Five simulations

### 1. Who may know about whom: the graph knows the questions

`internal/graph/` holds questions beside facts, a question being a fact with one place
empty. That is where a question and a fact meet, and
[its Compare](2026-12-30-one-graph-asked-by-every-part.md) says if one fills the other.
But the graph calls no model and has no points, and which questions count as answered
is research's to say. So the graph judges a pair, and doesn't find it.

### 2. What changes together: beside the search of everything kept

One file in `internal/research/`, before the search in `remember.go`, giving the same
kind of candidate the search gives. All that follows, the four sentences shown, the
language model's pick, the presses on Memory, takes them as it takes the others. The
next changes, another way to find the known question, more of them followed, touch that
file alone.

### 3. Where state lives: a file of links

`links.json`, a question to its fact, written as research closes one. Then a link lives
in two places, since the brief has the question, its answer and the user's Wrong
already. A Wrong pressed later, a brief taken out, a fact worded again would each have
to reach the file. Read from the briefs when they change, as the words of the archive
are, `research.Shelf`, there is nothing to keep in step.

### 4. What runs together: every known answer placed ahead

The points of all questions kept on disk, so nothing waits. A few hundred questions
take a few seconds once while the app is open, beside minutes of research, and each
new one a single text. Points on disk are of one embedding model and are another thing
to throw away with it. Memory is enough until it is not.

### 5. What a test has to build: a rule that says it is the same question

A question in, the known one out, or nothing, and research takes its answer with
nobody asked. The test is a table of pairs. The count above is that table, and the rule
fails on it.

## What converges

2 holds the candidates, 3 leaves the state in the briefs, 1 gives the judge. 4 is taken
half: placed once, in memory. 5 is dropped, for judging the question where the answer
has to be judged.

## The decision

- **Every question research closed is known, with the sentences that closed it**, the
  one picked as best alone where there is one. Not why a story happened, which is a
  question of that story alone, and not those of Settings, which every story asks in
  the same words. `AnsweredOf` in `internal/research/linked.go`, a part of each brief,
  made again when the brief changes.
- **A new question is placed in the number space and the four nearest known ones are
  followed** to their sentences.
- **At most two of their sentences stand beside the four the search of everything kept
  finds**, and take no place of theirs, since a link is only as good as the answer it
  leads to. See [the trial](#what-the-trial-showed).
- **How near the known question lay is one more hint** of the choice kept, so Right and
  Wrong on Memory teach how far to trust a link, as they do every other hint, used only
  once it does better on briefs it never saw.
- **The link proposes and never decides.** Whether the sentence answers the new
  question is judged as for every other sentence.
- **It carries its day**, the day of its page, since an answer of November may be
  another one in January.

## What the trial showed

130 questions research had closed were asked again in other words. Two readers told
nothing of the ways marked every sentence. The search is the one over everything kept,
on the same sentences.

First two of the link's sentences took the place of two of the search's four. An
answer or a part of one was shown for 51 questions in place of 46: 37 by both, 14 only
with the link, 9 only without. That is **not shown** to be better. The link led to an
answer for 40 of the 58 the app had answered rightly before, and for 5 of the 72 it had
not. There it took a place from a right one.

So the two now stand beside the four. Held against the search with six places, on the
same questions and so a hint and no proof:

| An answer or a part of one | Questions | Search, six | Search, four, and two of the link | Both | Only six | Only the link |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| all | 130 | 55 | 60 | 50 | 5 | 10 |
| answered rightly before | 58 | 37 | 44 | 36 | 1 | 8 |
| not | 72 | 18 | 16 | 14 | 4 | 2 |

Not tried: whether the language model picks as well from six as from four, and how
often a question comes back once the app asks fewer that only fit one day.

## What it leaves open

- Taking the answer with no language model asked, where the fact fills the new
  question's empty place for sure. The judge of that is the graph's, one rule for a
  known fact and a found one.
- How long an answer holds, learned from how long the values of a kind of place held.
- Questions from gaps, a place most things of a kind have filled and this one has not.
