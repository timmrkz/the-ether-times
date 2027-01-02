# A small memory in the Laboratory

2 January 2027.

## The problem

The user wants a memory that learns structure from text by itself, in three
spaces, information, behavior and causation, and does not want to be married to
one kind of learner: "The goal is to create a learning and thinking machine."
On 2 January they asked for "a minimal laboratory in Go that implements this
design so that I can run the tests with the learning and the evaluation on my
machine". And for its text: "Let's maybe cache the training data so that it
doesn't just download the same bytes all over again. And make sure it survives
then me switching pull requests in the app." 
The design agreed on: bits are yes or no facts about a covered spot, a rule is
bits that have to hold together, a bubble is the words a rule votes for, kept in
the space, and on the next level a bubble is a bit. Each space has a pool of
rules of its own, by the same code. A pool starts empty and grows while that
helps. The gym covers a word, three words, a sentence, never the next word, and
is gone after training. A small neural network that grows by the same law and
plain counting are the rivals.

What would show that it works, said before the first run, on texts never taught,
each in two orders of chance: the rules find more covered words than counting,
without a space fewer are found in at least one exercise, and what shares most
bubbles with a number is a number, and with a month a month, far more often than
by lot. Three pools against one, and rules against the network, are open either
way. What does not hold goes out.

As the code is, a case of the Laboratory is always a story of a brief, and it
waits for the language model's turn. This test is about no story and asks no
model. Nothing in the app keeps a text that is not the user's news.

## Five simulations

### 1. Who may know about whom: a package of its own under the Laboratory

`internal/lab/spaces` holds the learners, the gym and the judge, and knows
neither the Laboratory nor a story.

- Layers: on layer 3, under `internal/lab`. Names that cross: `Trial`, `Plan`,
  `Text` and `Library`.
- What moves: nothing. A case of the Laboratory may have a name in place of a
  story.
- Next changes: another learner is one type behind `Learner`. Another trial is a
  row of `Trials`.
- Cost: a package that goes when the test is answered, or moves when it holds.

### 2. What changes together: inside the new core of the memory

The learners go into the open proof of concept of the memory, beside what it learns with.

- Layers: `internal/core` of that pull request.
- What moves: nothing, and two threads write in one package.
- Next changes: every try of one waits on the other.
- Cost: the question, whether the spaces learn at all, gets mixed with how a
  story is told. The user asked for main as the base.

### 3. Where state lives and how long: the texts in the app's folder

The text to learn from is kept beside the briefs, through `internal/store`.

- Layers: `internal/store` gains a kind of file.
- What moves: 18 MB that can always be fetched again into the folder that holds
  what cannot.
- Next changes: Forget and Report a Problem have to know the files and leave
  them out.
- Cost: what is the user's own and what is not lie in one place.

### 4. What runs together: a program of its own

As `ethertimes-prompts` is, run from a terminal.

- Layers: outside the app.
- What moves: nothing into the app.
- Next changes: its answers need a way to whoever wrote it.
- Cost: the user runs no terminal, and asked for the Laboratory.

### 5. What a test has to build: the texts inside the build

The texts are embedded in the app, so nothing is fetched.

- Layers: none gained.
- What moves: 18 MB into the repository and into every build.
- Next changes: another text is another large file in the history for good.
- Cost: every update is larger for one test that goes again.

## What converges

- **The learner knows no text and the gym no learner**, in 1, 2 and 4. That is
  the user's own line: hiding "is an implementation detail of the gym. It's not
  an implementation detail of the algorithm inside of the engine."
- **The texts are not the user's, so they lie in the Mac's caches**, in 1, 2 and
  4, as the copy of the code for Build on this Mac and the answers of the
  prompts do.
- **The Laboratory runs it**, in 1, 2, 3 and 5, since its report carries what
  came of it.

## The decision

The first.

```
internal/lab/tests.go     the test and its cases, one for each part of the text poured in
internal/lab/             runs them. A case with a name has no story and takes no turn
internal/lab/spaces/      the memory, the gym, the trial, the shelf, and Library, which keeps the texts
internal/lab/graph/       one space, the same code three times
internal/lab/rules/       the learners of the rules of a space
engine/fileio/            a file replaced in one step
```

- **The texts** are two files of BabyLM at one commit, 18 MB, fetched on the
  first run into `~/Library/Caches/The Ether Times/texts` and read from there by
  every build. Each is checked to the byte at every read, so a damaged one is
  fetched again and another one is never read.
- **Nothing is written** but those two files and `laboratory.json`.
- **The learners run side by side**, on all cores but four, each behind a
  recover, so one that goes wrong ends its case and not the app.

## The memory and its rules

The first build poured the texts into the learners, so the three spaces were
only a view of them. The user rejected that on 2 January 2027: the learners are
there only to learn the rules of the graphs and bubbles of the spaces. So the
memory is the spaces, and the learners only shape them.

**One space, three times.** `internal/lab/graph/` is a space: nodes,
connections between them with a label and a strength, and bubbles. A bubble is
a node too, the kind of one node, and holds the nodes that stand where it
stands, beside the same neighbours, so they can stand in for it. Bubbles
overlap and can hold bubbles. The first build filled a bubble with the words
that stood near its node, which pulled the light toward common words, and the
user's run of 2 January 2027 showed it: every learner found fewer words than
the memory with no bubbles. Information, behavior and
causation are that code three times. What differs is what their nodes are and
who asks them.

- **Information** has a node for every word. Its connections are labelled by
  how many places apart two words stood, and those up to eight places apart
  beyond that as of one story.
- **Behavior** has a node for every step the light can take: follow the
  connections that lead to the place asked, go into the bubble around a lit
  node, ask causation, look through the lens, and stop. The lens is the story
  of the text asked: of the light at the covered place it keeps what stands on
  the words of that text or on words that stood in one story with them, so the
  light stays in its story. The first build looked at two words either side of
  the covered place and nothing else, so it could not tell one story from
  another. Again takes the step before once more, so a way can loop. Two steps
  that behavior's own learner holds to go together gather into a step of its
  own, the pair taken most first, a bubble of the behavior space holding the
  two in order, four at most, so behavior grows its own steps. The learner is
  told after each covered word that the steps of the way that led most right
  go together and those of the way that led least right do not. The first
  build gathered the pair taken twice as often as an even choice, a number
  chosen by hand, and prototype 2 of the same design gave behavior a learner
  of its own. Its connections say which step goes on from which.
- **Causation** has a node for every bubble of information, and is poured
  with every text as information is, each word swapped for its kind: the
  bubble of the commonest word among those that stand in for it. So it is the
  same space one level up, with connections between kinds and bubbles of
  kinds, and its own learner. Asked from the kind of a word seen and how far
  it stood, it answers which kinds the missing thing is of. The first build
  filled a side table from the gym's corrections alone, which prototype 2 of
  the same design did not, and it was right.

**Who talks to whom.** The gym talks to information alone. It asks what stands
at a covered place and tells the truth after. Information asks behavior which
ways the light takes, and causation where a way says so. Neither sees a word.

**When what changes.** Pouring a text in reshapes information: each connection
between words within two places grows where the learner says so, and the
bubble of each word is offered the words that belong most beside the same
neighbours at the same distance, by how often they stood there times the share
of all their places that this one is, so a word that stands everywhere does not
crowd out one that stands there above all, which it takes in or lets go of as the
learner says. How sure the learner is that a node belongs is its average over
every time it was asked since the node joined, and the node leaves once that is
no more yes than no: so a member asked about often, where the space is dense,
settles, and one asked about seldom, where it is thin, keeps moving. Nothing is corrected then. Asking a covered word tests the spaces, and the
truth corrects them: behavior's ways grow by how much of their light was on the
truth, causation's learner is corrected as information's is, on the kinds, and
information's learner is
told that the connections to the truth should have grown and those to a wrong
guess should not. Where a connection grows as a text is poured, the learner is
also asked whether it should reach the two nodes that stand in surest for its
other end, and where it says yes that connection grows by half as much: so the
learner writes into the graph what it holds true beyond what was poured. Before,
a learner could only keep a connection from growing, so the memory with no
learner was as far as any learner could get. A stand-in in the bubble of a word seen belongs there where
it leads to the truth from where that word stood, and does not where it leads
only to the wrong guess.

**The learners.** One learner per space answers every question of its shape, of
a connection or of a bubble, told by the question which it is. It is shown only
what the graph says, each a share: of a connection how strongly the two are
tied either way and how much of the label it takes up, of a bubble how alike
the places the node and the bubble's own node stand in are, how common each is
beside the other and how many members it stands alike with, and of both how
much the two bubbles overlap. The Tsetlin Machine is the loss-guided coalesced
machine as `internal/lab/tsetlin/` ports it, reading each share as steps that
are reached and steps that are not. The network has one hidden layer of eight.
Counting counts the answers of each set of steps, and the control lets every
connection grow and keeps no bubbles, so no learner is asked anything.

**What is tried.** All of the text is poured into one memory for each learner,
in two orders of chance, with a covered word asked in every fourth text just
before it is poured, so what is asked was never seen.
The Laboratory reports after an eighth of the text, after half and after all of
it, each part going on from the memories the one before kept, so the first
report comes within minutes, as the user asked. A memory is kept every 4,096
texts and when it is stopped, so the Laboratory can be stopped at any moment
and goes on from there.

**What was first seen**, in a cloud session, one run each, an eighth of the
text: the control found 62 % (618 of 1,000) covered words among its ten
guesses, and with bubbles counting 59 % (587), the Tsetlin Machine 58 % (579)
and the network 58 % (584). So the learners do not yet shape bubbles that help,
and the test on the user's Mac, over all of the text, is where it is judged.

**The lines it draws.** Every 500 texts each memory is asked the same 200
covered words of texts it is never poured, so a line that climbs is a memory
that learned. The first build drew the share found among the last 250 words
asked as it poured, and those grow harder as the memory holds more words, so a
falling line could not say whether it learned. How long the rest takes counts
the judging after the pouring too, a step for a text poured and one for a word
asked, since the user's run of 2 January 2027 said 0 seconds for minutes while
every memory was judged. Stop is heard at the next text, not 256 texts later.
In the cloud, one run each, 200 covered words, 4,000 texts: the memory with no
learner found 63 % after 500 texts and 64 % after 4,000, against 46 % for the
ten commonest words, and answering a word took 3.5 ms at first and 37 ms at
the end. So it stops learning early and grows slower, and the lines now show it.

## What follows

- It costs the user some minutes of their processor when they press, and the
  app's build a package for as long as the test is open.
- It buys an answer on the user's Mac to those questions, each with its line drawn
  before the run.
- It was wrong if a learner needs the language model or the user's stories to
  learn anything, or if what holds here cannot be used by the app's memory.
