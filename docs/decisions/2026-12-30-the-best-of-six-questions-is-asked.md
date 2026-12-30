# The best of six questions is asked

30 December 2026. It builds on
[sentences taken apart in Go](2026-12-29-sentences-taken-apart-in-go.md),
[one memory that learns](2026-12-29-one-memory-that-learns.md),
[the graph](2026-12-30-one-graph-asked-by-every-part.md) and
[the user guides the memory](2026-12-29-the-user-guides-the-memory.md), for the
issue "Many of the questions research asks are not worth asking".

## The problem

The user, on 29 December, wanted "innovative ways the app can, for one, ask better
questions, get better at asking better questions", as "structural solutions". Of the
questions on Memory: "they are just bad questions that the app asks", "future
predictions or like weird opinions and mix-ups". And of a count: "What's a no-go is
to say, well, 60% isn't good enough, so we are not doing it at all."

What is there today:

- The plan of each turn raises as many questions as there is room for, three, and
  every one of them is asked. Nothing is chosen, so there is nothing to choose better
  tomorrow.
- What came of a question teaches nothing. Bad question on Memory takes the one
  question away and changes nothing in the next.
- Of 100 of the app's questions of 23 to 28 December, read by two Claude readers who
  were told nothing, 20 asked for a forecast or an opinion, or mixed things up.
- Which first questions are best was tried that day in seven ways on 47 sent stories,
  963 questions, with the setup checked by an agent. The readers' marks failed their
  own control, so no way was shown to be better.

## Five simulations

### 1. Who may know about whom: a package that knows a good question

`internal/asking/` in layer 6: a question in, how good it looks out. But the signs are
of the story as much as of the question: what its items state, what is asked already,
which fact it grew from. The type of a story's research, its facts and its items
would all cross, and the only one who asks is research. A package with one caller and
everything of that caller's in its hands is a file of that caller.

### 2. What changes together: beside the plan, in research

One file in `internal/research/`. The plan's prompt says how many it raises, the
schema holds it to that, and the order and what is kept stand right after it. The next
likely changes, another sign, questions from a stock of sent sentences, a model that
raises them another way, touch that file and the plan. Nothing new crosses a boundary.

### 3. Where state lives: the choice beside the brief, the words on the story

`store.Choice` is the one thing the app learns from, it holds numbers and names and no
word, and it has had a kind for this since 29 December, `ChoiceWorth`, for the user
alone. The app's own choice is one more of that kind. The words of a question passed
over have no home there. They belong with those that were asked, on the story's
research, and are forgotten with it. Keeping them as questions of another state was
weighed: some 25 places outside research go through `Research.Questions`, and each would have to know
that one state is no question at all.

### 4. What runs together: the language model picks its own best

Asked for six, then asked again which three are best. That is one ask more each turn,
it moves with every wording, and the exam above had the model pick from lists of
twelve and did not show that it picks well. It learns nothing from what came of them.

### 5. What a test has to build: rules that throw away

A list of words that never may be asked. A test is a table. But of 29 questions such
words caught since 26 December a reader called 11 worth asking, so a rule that throws
away loses good ones, and a question never asked never shows that the rule was wrong.

## What converges

2 and 3 are one design seen from two sides: the order in research, the choice in the
store, the learning in the memory with the rest of what the app learns. 5 gives its
words as one sign among several, which puts a question last and never away. 1 and 4
are dropped, for having one caller and for one ask a turn more.

## The decision

- **The plan raises twice as many** questions as there is room for, six for three,
  written in the same ask. It is asked for six outright. Told that it may raise up to
  six and that three of them are asked, Gemma stopped at two or three.
- **Each question starts from what is missing.** The plan names a fact, then what a
  reader of it still misses, then asks for that. A question is a fact with a part empty,
  and asked for the question alone Gemma wrote those the story fills. See
  [the try](#what-the-try-showed).
- **Code orders them** by six signs, `internal/research/raising.go`:
  - how far the story answers it already: whole where the graph says that one of its
    facts holds the part asked for, else by how much of the plan's own guess at the
    answer the story states, a number however short
  - whether it asks for a forecast or an opinion
  - how many words it shares with a question asked anyway
  - the place it was raised at
  - whether it names nobody it is about, `graph.Whom`. "How much was stolen?" finds no
    page by its words, and no later story can tell that it was asked before
  - how often questions of its kind paid off, who, how much, how. This one counts for
    nothing until it is learned.
- **No sign throws a question away.** With room for all, all are asked.
- **The whole choice is kept,** a `ChoiceWorth` with every question in the order the
  model raised them, the signs of each, and which were taken, `Took`. So the
  model's own first three can always be read beside the three that were asked. The words
  of the others are `Research.Passed`.
- **What came of a question grades it,** `research.CameOf`, whether or not its story
  went out:
  - The story had the answer when the question was raised: a wasted question. That is
    the fact it grew from, any other the file held by then, `Question.Had`, or another
    page telling the same again, by the graph.
  - The answer was new: a question worth asking, and twice so once a brief told it.
  - Nobody had it: it counts a quarter, since a question can be good and have no answer
    in the sources.
- **An answer counts as far as the app was sure of it.** "Answered" alone is a poor
  lesson: of 107 questions called so in December one reader found 16 answered whole, 33
  in part and 58 not.
- **What the user pressed stands over it** on every story. Bad question makes it a bad
  one. Right or Closer on a sentence makes it one worth asking, unless the story had it.
  Wrong on the app's answer leaves it without one.
- Grading by what a sent brief told alone was weighed and dropped. It says nothing of
  five of the eight questions the user called bad, whose stories were in no brief, and
  gives less than half the lessons.
- **The weights learn from that** in `internal/memory/`, with `internal/weigh/`, and are
  used only once they put the better one of two questions of a story first more often
  than the start does, on briefs they never saw and by more than chance gives.

```
2 cmd/ethertimes-app/    hands research what was learned, keeps the choice
3 internal/memory/       reads what came of the questions, and the presses
3 internal/research/     raises, orders, takes, and says what came of one
4 internal/store/        Choice.Took, Research.Passed
6 internal/weigh/        the weights and the trial
```

## What follows

- **It costs** about 360 tokens more that Gemma writes at each plan with room for
  three, 857 in place of 483 and 942 in place of 599 on two stories of 29 December, one
  run each. By the 20 ms a token takes in the user's log that is some 7 seconds a plan
  and at most 14 on a research of 6.6 minutes, 2 to 4 % slower, not measured on the Mac.
- **It buys** a choice where there was none, so that every brief that goes out, and
  every press on Bad question, says something about the next questions.
- **What is not shown:** that the three taken are better than the first three the
  model names, that learning makes them better, and that better questions make a better
  brief.
- **It begins as good as what it replaces, not better.** The first weights are set by
  hand. On questions of one story since 26 December that one reader marked, one worth
  asking and not known yet and one not, 53 pairs, they put the better one first in 57 of
  100 and the model's own order in 55. Only "the story answers it already" shows a use of
  its own there. Of what is worth asking whether known or not, 89 pairs, the model's
  order is right in 70 and the weights in 53. The marks were made for another trial and
  the setup of this count was checked by nobody, so it is a hint. The forecast had four
  times the weight at first and lost it by this count.
- **It takes a while to learn.** The trial needs 90 graded questions of other briefs. In
  made-up rounds with 27 a brief a fairly strong effect was in use after 10 briefs in 81
  of 200 and after 20 in 165. Since every story counts now, there are more than 27.
- **It cannot see** what it did not ask: only a question that was asked has an outcome. A
  sign that keeps good questions back would not show in the weights. It shows to somebody
  who reads what was passed over, which is why the words are kept.
- **It is wrong** when readers told nothing find the three it took clearly worse than the
  model's first three, by the rules for trials in the review skill. As good is good
  enough, since this one learns. The log's line "what was chosen for the story's questions
  is kept" says how often the two differ, `moved_up`.

## What the try showed

First plans of stories of 29 December, Gemma 26B in the cloud, one run each. It is a look
at what Gemma does when asked so, on stories picked by their order in the brief, and no
trial of which questions are better.

Six stories, six questions each, the same stories both times. A question counts as
answered by the story where four fifths of the words of the plan's own guess stand in it.

| What the plan is asked for | Questions | Answered by the story |
| --- | ---: | ---: |
| six questions, each with a guess | 36 | 28 |
| what is missing first, then the question | 36 | 3 |

- Of 59 questions the app raised in use on that brief, three a story at most, it was 12.
  So short questions alone, six of them, had made this worse.
- **Another ground, not the same one better covered.** Four of the 36 are in both rows,
  in other words. The first asked what the post says, the second for details nobody has
  told yet.
- **Many of those are details no reader would miss,** like the address of a contract or
  the legal name of a made-up firm. None of the signs sees that. What comes of the
  questions is to teach it, and whether it does is open.
- **The three the app takes beside the first three Gemma names:** 12 of 18 are the same.
  They differ on 5 of 6 stories, by one question on four of them and by two on one. With
  the first wording it was 21 of 24 on eight stories, since nearly all six were answered
  already and there was nothing to choose.
