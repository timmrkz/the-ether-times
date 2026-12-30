# A question is made of a gap

30 December 2026. It builds on
[the best of six questions](2026-12-30-the-best-of-six-questions-is-asked.md),
[sentences taken apart in Go](2026-12-29-sentences-taken-apart-in-go.md) and
[the graph](2026-12-30-one-graph-asked-by-every-part.md), for the issue "Many of the
questions research asks are not worth asking".

## The problem

The user, that day: "if we have a structure with a gap, why can't we just basically
reverse engineer again and reconstruct the question? Just simply put design for pointing
at the gap. ... So how can a question be odd or broad that way if the question is designed
to just point at the gap itself? ... Like, who's making that up? Like, if the language
model is proposing those questions, then I'm not surprised that those are off." And on
whether it goes into the first version: "I feel like that's foundational."

The language model alone wrote every question. Of the 621 it raised from 14 to 29 December
69 are short, ask for one empty place of a fact and say whom they are about, as the
grammar reads them. 230 ask for a forecast or an opinion, 66 name nobody, 143 are longer
than twelve words, and 113 ask for no place at all, like how something works.

## Five simulations

### 1. Who may know about whom: research writes the sentences

`internal/research/` has the story, its facts and its news, so it could put the words
together too. But what a doer is, and whether "stolen" is "stole" in a question, is the
grammar's. Research would learn English, and the next one to ask for a question, Memory
or a draft, would call research for it.

### 2. What changes together: beside the reading of a question

`grammar.Ask` reads a question as a fact with a gap. Saying one is the same knowledge
turned round, so both stand in one package and a new shape of a fact changes both. And
one can check the other: a question that `Ask` does not read as that very fact with that
very gap is not asked. That catches most sentences the parser cut wrongly.

### 3. Where state lives: gaps kept in the graph

Each empty place an entry of its own, found when a fact goes in and closed when another
fills it. It would have to be kept right with every fact that comes or goes, and with what
counts as a gap. A story has some 30 facts, and finding its gaps takes some 0.05 seconds,
the embedding model left out. So nothing is kept but the question that was raised.

### 4. What runs together: gaps in place of the plan's questions

The plan would be asked for no question where gaps fill the room, which saves its
tokens. But a gap never asks why or how, it is there for about half of the stories only,
and which of the two is better nobody knows yet. Side by side, what came of each says it.

### 5. What a test has to build: what stories of a kind tell

A place filled for most stories of a kind and empty for this one: who did it, for a hack.
Tried first, on 188 stories, by what the nearest stories tell. It asked how much was
stolen from a vault people had taken their own money out of. The stories are too few and
too unlike. Going by how often an act has a place at all asked mostly when somebody said
something. Both are dropped for now, in that form.

## What converges

2 is the way to say it, and its check. What a gap is stands with it: a fact says of itself
where it says too little. What the story fills already is the graph's to say. 4 turned
round is how it is asked: beside the plan's, in the one choice there is.

## The decision

- **A fact names its gaps,** `grammar.Fact.Gaps`: nobody did it, no day for what is to
  come, or a thing stands there and nobody says which one, "several banks", or how many.
  That the day of what is done is missing is no gap, since the page has one.
- **`grammar.Pose` says the question** in the fact's own words: "Lido holders approved a
  governance package" gives "Which governance package did Lido holders approve?".
  It gives none where `Ask` would read it otherwise.
- **`graph.Gaps` looks over a story:** its news and its facts. A gap another fact fills is
  none, and neither is one that names nobody.
- **A name nobody explains is a gap too,** "What is Gondi?". It is asked where the story
  uses it twice and the news of other days hardly has it. While the app holds fewer than
  1,000 texts it can't tell, and asks for none. The number space tells a person from a
  company, so it is "Who is" or "What is", with no list of names.
- **Research puts them in order** by how close they lie to the news, and leaves out what
  lies far, `Run.gaps`. They stand in one list with the plan's, and the same signs pick
  three of all. One both raise is asked once, in the plan's words.
- **One measure says that two questions of a story are the same,** `alike` in `same.go`:
  what they ask for is of one kind, and the words they share say something and are not the
  name alone. By shared words, as it was, "What is Upshift?" pushed out "What did Upshift
  lose?": of the stories at hand 28 such pairs come free, and one stays that is the same.
- **Neither kind stands first by its place.** Places are counted in turn, the plan's first, so
  of two as good the plan's goes first. A gap has no guess that could stand in the story
  already, so that sign never counts against one, which leans the other way.
- **Who made it is kept,** `Question.Gap`, and is a sign of its own, one for a place and
  one for a name. Where they begin the trial below says, and what comes of the questions
  moves them, as every other sign.
- **Why the news happened is the gap of its cause,** `grammar.Fact.Why`: the news' own
  fact, asked why, "Why did Aave retire its old market?". It is the one question for the
  reason every story has, `state.newsWhy`, with other words. "Why did this happen?" shares
  no word with its answer, so no search by words finds one. That is half of it: in a
  practice run of that day 12 of 13 reasons that stood on pages research had read were left
  out before, since only a fact the language model called a reason may answer it. A number
  is named, "What moved Fees on Ink?".
- **An act that only says which thing is meant is not asked why,** `Act.Aside`: "experts who
  spoke with Kraken". The tree says so, the verb hangs on a thing. One set off by a comma
  tells something of its own. In the user's report of 30 December such a clause gave a
  question nobody would ask. A fact the parser is in doubt of is asked about only where no
  other gives a question.
- **A word that only compares is no kind to ask one of,** "most losses", "newer attacks".
  `grammar.Word.Compares` says it, learned from the treebank's own mark for it and no list,
  `degrees.bin`, 2 KB. Tried on tenths of the treebank it had not learned from, it knew 1,366
  of 1,377 such words and took 20 others for one. A word it never met it knows less often.
  Made again with `go run ./internal/grammar/teach -degrees -out internal/grammar/degrees.bin
  ewt-train.conllu`.
- **The sentence a question was made of never answers it,** `madeOf`, nor does one that says
  no word more, on whatever page. It lies nearest to its question of all, and the language
  model took it for 12 of the 31 answers kept with such a sentence on 29 and 30 December,
  mostly surer than 0.98, and such an answer is not offered to other stories either: which 17 accounts sent the transactions was answered by the line
  that 17 accounts did. This holds for the questions the language model raised too. The
  sentence stays a fact for the drafts, and the question stays open for something else. A
  few asked what their sentence says already, "When will the reviews be completed?", so the
  drafts are not told that no page answers such a question. What tells the same in other
  words is still taken at times.
- **A question names what it is about, or it is not asked,** `state.pointed`, as the user
  asked on 30 December 2026 of "Why did it happen?": "Like anyone could ask it, but you can't
  really expect a good answer for this." It holds for every question research raises, by the
  language model or by a gap: it has a name, or a thing the story, its facts or the sentence it was made of tells
  of. Of 306 such questions kept with the briefs of 24 to 30 December it leaves out 4, each
  read by hand, and none of the 4 had an answer. Asked for a name alone, it would have left
  out 362 of 1,112, 101 of them answered, so a thing the story tells of is enough.
- **A story whose news names nothing to ask why of has no question for its reason.** Of 18
  stories of 29 December that asked "Why did this happen, and why now?" 2 had an answer. A
  page or a tool that says why the news happened is heard all the same, and its sentence is
  kept as the reason and told to Write. Only the web is not searched for it, and no history
  says that it was not found. The questions of Settings
  stay as the user wrote them, and the app still asks for the day of the news and the chain of
  a hack in fixed words. The line of research shows the question that was asked, "Why did
  Aave retire its old market?".
- **What fails costs only its own.** Without the embedding model the plan's stand alone,
  and where the plan did not fit, those made of gaps are asked all the same.

```
3 internal/research/     asks them beside the plan's, and learns which pay off
3 internal/graph/        Gaps, what a story leaves open
6 internal/grammar/      Fact.Gaps and Pose, a gap and its question
```

## What follows

- **It reaches about half.** 22 of 54 practice stories and 64 of 134 others get a
  question, 1.5 each, counted before the parser learned from public text alone. For the rest the plan's stand alone, as before.
- **It costs** some 0.05 seconds a plan here, and one call of the embedding model.
- **How they read,** on the practice stories, by the one who built it: short and each about
  one thing. Those that read oddly ask which one of something that is no thing to pick
  from, or repeat a phrase the parser cut wrongly.
- **Beside the plan's they read worse, those for a place.** Two readers told nothing
  marked 107 questions of 14 stories nothing was tuned on. Good is clear, worth asking and
  not answered by the story already.

  | Made of | Questions | Good, the first reader | Good, the second |
  | --- | ---: | ---: | ---: |
  | an empty place | 16 | 1 | 1 |
  | a name | 8 | 4 | 5 |
  | the plan | 83 | 36 | 33 |

  Of the 16 the story told 8 already in other words, 7 or 8 were no clear English, "Which
  sufficient reserves did USD1 maintain?", and 11 nobody would miss. Of the three asked of
  each story 19.5 of 42 were good with both kinds and 21.5 with the plan's alone. 15 are the
  same, 6.5 came of the plan alone, 4.5 only with gaps, "What is Fraxtal?".
- **So a question for a place starts lower,** by 1 of the weights, as the rule said that was
  written before anybody read, and one for a name starts even, with too few stories to say
  more. They stay in, since what comes of them teaches, and the user wants them in. **They
  can't stand alone yet.** The setup was checked by an agent twice, but not the change to
  the parser and the mends of the review made after it.
- **Why names its news for 94 of 134** stories the code was not tuned on, 54 by a fact and
  40 by whose number it is. The others are asked none, where the
  headline has no act the grammar reads. Where the parser is in doubt the question is asked
  last and not left out, since it names its news all the same. That an answer is found more often by it is not
  tried yet. Of the 20 made of a fact on the practice stories some five read oddly.
- **It never asks how,** nor compared to what. How something works is no place of a fact,
  and what an amount was before read oddly when tried on the practice stories.
- **It is wrong** when the choices kept with the briefs show them paying off less than the
  plan's and the weights don't put them last by themselves.
