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
internal/lab/tests.go     the test and its cases, one for each trial
internal/lab/             runs them. A case with a name has no story and takes no turn
internal/lab/spaces/      the learners, the gym, the judge, and Library, which keeps the texts
engine/fileio/            a file replaced in one step
```

- **The texts** are two files of BabyLM at one commit, 18 MB, fetched on the
  first run into `~/Library/Caches/The Ether Times/texts` and read from there by
  every build. Each is checked to the byte at every read, so a damaged one is
  fetched again and another one is never read.
- **Nothing is written** but those two files and `laboratory.json`.
- **The learners run side by side**, on all cores but four, each behind a
  recover, so one that goes wrong ends its case and not the app.

## How a rule learns

A rule is a clause of the Tsetlin Machine, learned only the papers' way. The
first try here invented its own way, rules born from mistakes, and the user
rejected it: the test is of the papers' machine, not of a new one. So
`internal/lab/tsetlin/` holds the machine of the first paper, ported from the
user's own getlin at the commit that follows it, then the coalesced machine,
whose clauses all answers share with a weight each, and its sparse form, whose
clauses hold only the features they took up. A flaw found on the way is fixed
where it is, and said. The machine in the memory learns by the explicit loss of
the loss-guided machine, in place of the margin: a clause's feedback comes from
how much it changes the cross entropy, and its weights follow the loss. The
loss counts the truth and the words it is held against, as the network's does.

The sparse form is needed for size alone. A gap has about 40,000 bits and about
60 of them on. A clause of the dense machine keeps an automaton for each bit, so
6,000 clauses would hold 240 million, where the sparse clauses hold a few each.

What the machine shapes stays apart from it, in a space that can be looked at:
the words are its nodes, a bubble is the words one rule counts for, and a
connection leads from a bit a rule holds to each word of its bubble, as strong
as the rule counts for it. The report names the strongest.

Each space has a pool of its own, the same code three times, and the pools vote
together as one machine. It starts with 96 clauses and grows by the law the
network grows by, half as many again when its mistakes stop falling, and stops
when growing no longer helps. Every machine a trial compares starts as big. After every window a rule that held something and never fired
starts again, so it is used for something else. One pool for all three spaces is the test beside it.
The words a clause counts for most are its bubble. Causation reads which
bubbles the other spaces expect at the gap and at the two places on either side,
each looked at as if it were the gap: a bubble is expected where the rule it was
drawn from holds, so it says what kind of thing belongs there, and the machine
then says which word. A level is added for as long as the last one made the
guesses on the kept gaps better, three at most, since each needs room in the
bits. The rules of the machine hold noisy XOR and
a planted rare feature as the paper's machine does, which tests hold.

Every learner learns until its size stops growing, up to 4 million lessons, and
then all of a trial as long as the longest, as the user chose. What each learned
is kept as it learns and when it is stopped, as the user asked, so the
Laboratory can be stopped at any moment and goes on from there.

## What follows

- It costs the user a few minutes of their processor when they press, and the
  app's build a package for as long as the test is open.
- It buys an answer on the user's Mac to those questions, each with its line drawn
  before the run.
- It was wrong if a learner needs the language model or the user's stories to
  learn anything, or if what holds here cannot be used by the app's memory.
