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
- No rule of wording tried then could say that it is the same question. With eight signs
  learned on them it found 17 to 22 of 60, and it took 31 to 45 of 60 other questions
  about the same thing for it.
- Of the 621, at least 4 ask the same as one of an earlier story and at least 14 the
  same or a part of it. That is a floor, since only the nearest pairs were read.

So a known question is easy to find and hard to be sure of. That is the thing to solve.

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
already, but for a Wrong pressed once it went out, which the decision log has. A Wrong pressed later, a brief taken out, a fact worded again would each have
to reach the file. Read from the briefs when they change, as the words of the archive
are, `research.Shelf`, there is nothing to keep in step.

### 4. What runs together: every known answer placed ahead

The points of all questions kept on disk, so nothing waits. The app has a primitive for
points kept in memory, `stories.Memo`, and memory is asked beside the first pages, so
the few seconds of the first time hold nothing up. Memory is enough until it is not.

### 5. What a test has to build: a rule that says it is the same question

A question in, the known one out and how sure that is, and research takes its answer
with nobody asked. The test is a table of pairs. The rules tried first failed on it, and
[a better one](#is-it-the-same-question) came of asking the number space a second thing.

## What converges

2 holds the candidates, 3 leaves the state in the briefs, 4 gives the primitive for the
points and 5 the rule. 1 judges what a pair of questions can't show: whether a later
fact says something else by now.

## The decision

- **Every question research answered is known, with the one sentence picked as its
  answer.** One closed without a pick has none anybody stands for. Not why or when a story
  happened, which is a question of that story alone, and not those of Settings, which
  every story asks in the same words. `AnsweredOf` in `internal/research/linked.go`, a
  part of each brief, made again when the brief changes.
- **A new question is placed in the number space, and the four nearest known ones are
  held against it**, `internal/research/same.go`. Not among them is one whose answer the
  user called wrong, for either question, or that they called a bad question.
- **Where it is the same question for nine in ten sure, its answer is taken as it is.**
  That is looked at first. Nothing kept is searched then, no page of the day is asked for
  it, and no language model. It counts as an answer though another story brought it,
  since the doubt there was whether it is about the same thing.
- **Only where both questions say whom they are about**, `graph.Whom`. "How much was
  stolen?" is another question in every story. Nor does a name say it that stands in the
  place asked for, the ETH of "how much ETH", that is a kind of thing since the facts
  know several, L2s and DAOs, or that is named everywhere, as Ethereum is in one fact of
  eight. No list of words, the facts say which these are.
- **And only where the answer can't have moved**, `Run.settles`. What is asked for is a
  place of a fact, not whether something is so. Looked up as before are an amount or a day
  of what isn't over, a total up to now, who comes first, how something stands, and
  anything told from the day of asking, "last week". What was done, with no day in the
  question, may have been done again, so "How much ETH did BitMine buy?" gives the kept
  answer for five days. And no later fact seems to say otherwise, for either of the two
  wordings, nor one the story found itself. Doubt is enough there, since it costs only the
  look the app took before.
- **And only where the kept answer is no guess,** `Run.stands`. It is a pick of the
  language model, and of 130 questions research had closed two readers called 72 not
  answered rightly. That the two questions are one says nothing of that. So the user has
  called it right, on either question, or somebody else gives the same answer, in a
  sentence that fits the question as well as a later one has to that speaks against it.
  A copy, or another page of the same site, is nobody else, see `voices.go`. Two who are
  wrong alike still pass. The answer taken is no surer than it was the first time.
- **Otherwise it is one more candidate.** The sentences of the two likest stand beside
  the four of the search and take no place of theirs, and the language model says which
  answers. What the day's pages say comes first there, as with everything from memory.
- **An answer taken over names where it came from**, `Question.Same`. A chain of stories
  that ask the same leads to the one answer somebody found, and Wrong on any of them is
  Wrong for all, also once the first is opened again or its brief is gone.
- **How sure it was is one more hint** of the choice kept. The answer stands on Memory
  like every other, and Right and Wrong there teach how far to trust a link, used only
  once it does better on briefs it never saw.
- **The known questions are placed once a run, while it reads its first page**, and kept
  for as long as the app is open.

## Is it the same question

Told without a language model, from six signs of a pair: how close the two lie by what
they are about, how close by what they ask for, how close what only one says lies to what
only the other says, how many words that is, whether the empty places take one kind of
thing, and whether the verbs mean one act. Never where one has a number or a month the
other lacks. The second is the new one: the embedding model takes an instruction, so it
is asked to place only what a question asks for. On the same 322 rewordings held out the
rule knows 35 without that and 96 with it.

Each trial had its setup checked by an agent before it ran. A writer turned sentences no
trial had used into questions, and wrote beside each a lookalike, another question about
the same thing in as nearly the same words as they could. A second one worded each again.

**First try**, closeness, kind of place and leftover words: **failed.** On 163 new
questions it knew 114 again, and took 66 of the 163 lookalikes for the known one, weekly
for monthly. At most 4 were allowed.

**Second try**, the six signs and three more, at eight in ten sure, on 161 new questions,
with two readers told nothing of the ways:

| | Asked | This rule | Closeness alone | Both | Only the rule | Only closeness |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| worded again, right one known | 161 | 94 | 95 | 70 | 24 | 25 |
| given another one's answer | 161 | 0 | 0 | 0 | 0 | 0 |
| lookalikes wrongly taken | 161 | 24 | 80 | 18 | 6 | 62 |
| other questions of the thing, wrongly taken | 161 | 1 | 13 | 1 | 0 | 12 |

Closeness had its bar set on these same questions, in its favour. So the rule **held** in
knowing at least half again with none of another's answer, and in beating closeness. It
**failed** the line for lookalikes, at most one in ten. What it takes are opposites:
"stolen in the hack" for "recovered from the hack", "seats filled" for "seats vacant".

**What is built** was taught on those too, 4,276 pairs, three signs fewer that brought
nothing, and answers by itself only from nine in ten on. On pairs held out while teaching
it then knows 96 of 322 again and takes 3 of 361 lookalikes. The parser taught on public
text alone moves that hardly: with it 128 of 549 rewordings it was taught on are known in
place of 133, and 3 of 178 lookalikes taken as before. With the 447 rewordings of
older rounds it is 175 of 769, not quite one in four. That bar was chosen after seeing the
numbers, on the same pairs, so it is a count and no trial. The rest are not lost: their
answers stand beside the search's.

**The agent that checked the trial advised against this step.** With the line for
lookalikes failed it would have the rule propose an answer and the language model confirm
it. It is built all the same, since not asking again is what the user wants, with the bar
higher and with the rules above on what can't have moved, which the trial did not have.
Every answer given this way stands on Memory and is counted, `answered_before` in the log.
It is wrong, and goes back to proposing, when more than one in ten of those pressed there
are Wrong.

**Of the 621 questions of December** 344 ask for a place of a fact. 82 of those name
nobody, 33 only a name that says nothing, and 78 ask for what moves. 151 are left that may
be answered this way. Read through, a few still slip by, "the VC rankings".

**In use it will answer rarely at first,** the more so since the kept answer has to be more
than a guess, which the review of all five pull requests found missing. Of 621 questions the app raised in December at
least 4 ask what an earlier one had asked, and 3 of those 4 hold a number the other one
lacks. Those questions were long. Those raised now are shorter, and each answer makes the
next hit likelier.

## What the first trial showed

Before the rule there was the link alone. 130 questions research had closed were asked
again in other words, so every one of them was known already. Two readers told nothing of
the ways marked every sentence. The search is the one over everything kept, on the same
sentences.

First two of the link's sentences took the place of two of the search's four. An
answer or a part of one was shown for 51 questions in place of 46: 37 by both, 14 only
with the link, 9 only without. That is **not shown** to be better.

So the two now stand beside the four. Held against the search with six places, on the
same questions, so a hint and no proof: 60 against 55, 50 by both, 10 only with the link
and 5 only with six places. In 24 of the 27 where a sentence of the link counts it is the
question's own answer from before. With that taken out of what the app holds the link
falls to 49 against 55. So it brings back what was answered and finds nothing new.

What is built differs from that trial. There a known question gave all its facts, the
closest to it first, and here the one picked. And there the search brought four and the
link two of its own, where here one both found counts as the search's.

## What it leaves open

- **How long an answer holds.** It was to be counted: how often the place a question asks
  for was filled with something else on another day. Of 938 questions of 20 briefs the
  graph fills the place of 10 for sure, and 3 of those on two days. So nothing goes by
  age, and an amount as it is now is always looked up. It can be counted once the graph
  fills more. The 10 are in the project's files, `experiments/question-gaps/holds.json`.
- Who leads or runs something changes seldom, and no page may say so on that day. The kept
  answer stands until a later fact differs. How well such a fact has to fit, 0.7 of the best there can be, is a
  guess, and so are the five days.
- Whether it knows real questions of the app again, since 4 are too few to say.
- Whether the language model picks as well from six sentences as from four.
- Questions from gaps, a place most facts of a kind have filled and this one has not. A
  first look at 278 stories found 149 such gaps in 74 of them. Most make no question worth
  asking, "For what does Circle set up a unit?", so what a reader misses is not said by
  what others have. Its setup was not checked, and the idea stays open.
