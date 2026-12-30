# Sentences taken apart in Go

29 December 2026. It builds on
[a question is held against four sentences](2026-12-29-a-question-is-held-against-four-sentences.md)
and [one memory that learns](2026-12-29-one-memory-that-learns.md).

## The problem

The user, on 29 December, asked for the subject, the object and the verb of a
question to weigh differently in the number space, taken apart "using just Go
code", without the language model, "so that then the learning can be more
granular and more effective". On the count: "What's a no-go is to say, well, 60%
isn't good enough, so we are not doing it at all." On what the parser misses: "we
shouldn't just throw away everything and just use the parts that we could
decipher." And on long ones: "Make a short question that's way better."

What is there today:

- A question is one text. It is made in five places of `internal/research/`: the
  plan, the user's note, the questions of Settings, the reason and the day.
- It is one point in the number space. Asked of 120 questions, that point said no
  more about which was worth asking than chance.
- Of the 154 questions stories raised from 26 to 29 December, 38 had more than
  12 words and 20 held an "and" or an "or".
- The language model could take one apart, at the price of an ask each. There are 200 a
  day, and the sentences that may answer them are many thousands.

## Five simulations

### 1. Who may know about whom: a small library under all of them

`internal/grammar/` in layer 6, beside `internal/weigh/`. It takes a text and gives
parts, and knows neither a question of research nor a brief. `internal/store/`,
`internal/research/` and `internal/memory/` may all ask it. What crosses: `Apart`,
`Short`, the type `Parts`. The next change, sentences of pages taken apart, adds a
function there and touches nobody else. It costs one package and a file of weights
in the program.

### 2. What changes together: inside research

Files in `internal/research/`, beside the asks. The least that moves, nothing new
crosses a boundary. But the parts of a question stand on `store.Question`, so
the type would live in the store and what fills it above, and the memory and the
Laboratory, which read questions too, would have to ask research for grammar.

### 3. Where state lives: nothing kept, asked each time

Parts follow from the text alone and take a fifth of a millisecond, so nobody needs
to keep them. That is the cleanest state. But the report would not hold them, so a
wrong one could not be seen from the user's own questions, and a parser taught
again would silently change what an old lesson meant.

### 4. What runs together: a model of its own in the engine

A parser from the outside, spaCy or Stanza, run beside the embedding model as
`engine/` runs llama-server. On the same 100 questions Stanza had 66 right, spaCy
50 to 53 and the parser in Go 64 to 67. It brings Python or a second runtime,
hundreds of megabytes and a program to start, for the same parts.

### 5. What a test has to build: rules without weights

Lists of words and patterns alone, with no parser and no file. Every rule would be a
line a test can name. But what is a verb in "What does the merger change" is not in a
list, and every new way to ask needs a new rule.

## What converges

1, 3 and 5 want the same thing: a function of the text alone, with no state, no
model to start and no knowledge of research. 1 and 2 agree that the asker keeps its
own rules, like how long a question may be. Only 3 leaves the parts out of the
files, and only 4 needs a second program.

Three ways to make a question short were weighed too. Cutting by the tree, what a
question is held against and the second of two things asked for, was built and
taken out: it shortened 4 of 154 more, turned "What did the SEC say regarding
stablecoins that pay interest" into "What did the SEC say", and changed the
meaning of 4 of 614 real ones. Asking the language model again costs an ask a
question. What stands is the third, the ask that says 12 words, and code that only
takes away what no question needs.

## The decision

Design 1, with the parts kept beside the question for the reason 3 names against
itself.

- **`internal/grammar/`** cuts a text into words, finds the kind of each and hangs
  them on each other, an arc-hybrid parser with averaged perceptrons. Rules in
  `parts.go` read the parts off that tree.
- **It says where it is in doubt.** Each choice that was nearly taken the other way
  is turned once, and a part that then comes out another way is named in
  `Parts.Unsure`. It stays, so whoever reads the parts can count it for less. The
  whole question always stays beside them.
- **`store.Question.Parts`** is filled for every question as a run ends, always
  from the text as it stands then. The words the model wrote stay in `Whole` where the
  question was cut.
- **`grammar.Short`** cuts at one place and leaves out one kind of word. Two joined
  questions come apart where each says by itself what it is about, and one over 12
  words loses words like "specific". The first means is the ask itself, which now
  says 12 words and one thing.
- **The weights** are 5.4 MB in the program, a number for the hash of each hint.
  No text of what they were learned from is in them.

```
3 internal/research/  internal/memory/   raise questions, use the parts
4 internal/store/                        keeps the parts beside each question
6 internal/grammar/                      a text in, its parts out
```

### What it was taught on

Every text may be used in a paid product. The treebank GUM, which the first try
learned from, may not in part, and financial-qa-10K, which the second did, names no
licence on its page. Both are out.

| Lessons | Trees | From | Licence |
| --- | --- | --- | --- |
| sentences and questions | 12,544 | the training part of Universal Dependencies English EWT | CC BY-SA 4.0 |
| public questions | 7,000 | SQuAD, trees made by Stanza | CC BY-SA 4.0 |
| questions made up by a script, 4,000 of them short | 10,000 | phrases of pages the app read, trees made by Stanza | made here |
| questions the app raised | 376, six times | the user's reports, trees made by Stanza | our own |

Stanza is under the Apache licence, and the models of it used here learned on EWT
alone, so nothing of GUM came along. The weights are given on under CC BY-SA 4.0, as
the treebank asks, which binds the file and not the app around it. It stands on the
page of licences.

## What follows

- **It costs** 5.4 MB of the app, 13 MB of memory and 12 ms once a run first asks,
  a quarter of a millisecond a question, half of one for an answer and about one for the things
  of a sentence, on a cloud machine.
- **It buys** finer things for the weights of the memory to learn from: which parts
  of a question a sentence shares, in place of how close the two texts are.
- **How right it is.** Counted three times, each on questions no count had used,
  read by two fresh Claude readers who agree on 46 of the last 47, with the setup
  checked by an agent before the first.

| Count | Parser | Questions | All five parts right | Expected | Parts it is sure of, right |
| --- | --- | ---: | ---: | ---: | ---: |
| 1 | the first | 99 | 56 | 65 to 75 | 88 % |
| 2 | taught short questions too | 100 | 67 | 60 to 70 | 89 % |
| 3 | this one | 47 | 30 | 28 to 33 | 95 % |

The numbers are by reader A. Reader B gives 56, 57 and 29. 47 questions tell 64 of
100 from 50, not from 70.

- **The sign of doubt** named 29 parts in the first count, 12 of them wrong, 35 in the
  second, 10 wrong, and 6 in the third, 1 wrong. More of what it doubts is right than wrong, so a
  part in doubt stays and is only named.
- **It is wrong** when the parts bring no answer closer. The trial of matching part
  by part held narrowly on 96 answered questions and is to be counted again on new
  days, see [LEARNING.md](../LEARNING.md#open-ideas).

## 30 December: any sentence, not only questions

The user, on nodes found by their capital letters: "that's not good enough. Because
why would we assume that other people capitalize for us in order to identify a
node?" And on Memory: "none of those sentences figured out as answer or actually
the concrete answer itself". The design above stands, a function of the text
alone. It has two more, and nobody else moved:

- **`grammar.Things`** gives each thing a sentence speaks of: its words and
  where they stand, how likely each is part of a name, whether it does what is done or has it done to it, and the act
  with its time and whether it is denied. So "the vote is open" and "the vote has
  passed" are two.
- **`grammar.AnswerIn`** gives the words of a sentence that answer a question and
  where they stand. Its weights are a file of their own, `answers.bin`, of 262 kB.

Neither decides. A word like Ink or Base is a name or none by more than its
sentence, so the names met before and the number space weigh with it. And
whether a sentence answers a question at all is said by whoever chose the sentence.

### What was taught

The parser learned its lessons once more in small letters, some with a capital on
every word, and 5,374 headlines made of the treebank's sentences by leaving out "the"
and "is". The cutting learned on 48,684 questions of SQuAD 2.0 whose answers
people marked, CC BY-SA 4.0, and then on 81 of the user's reports marked by a
Claude reader.

### How right it is

98 sentences of posts and pages of 29 December, read by two Claude readers, with the setup checked by an
agent first. Counted by the words that belong to names, with the parser before it learned headlines, one run:

| Way | As written: found, of 100 | As written: right, of 100 | In small letters: found, of 100 | In small letters: right, of 100 |
| --- | ---: | ---: | ---: | ---: |
| the rule of today, by capitals | 95 | 72 | 5 | 73 |
| the grammar | 61 | 89 | 41 | 89 |
| the grammar and the names met in 17 days | 65 | 91 | 62 | 93 |

As written, only the rule of today finds Curve, wstETH, Base and BLS, 51 words, and
only it takes Register, Early and Followers for names, 52 words against 4. In small letters only the
grammar and the names met before find 94 words, among them Starknet, Aave and Morpho. The names met before lift what is found there
from 41 to 62 after 5 days, and to no more after 17.

On 105 more sentences nobody had scored, the graph's own trial counted the
grammar beside the number space, found and right in one number. In small letters the app's rule has
11 of 100, the grammar 68, the number space 74, and the two with the capital 80. As written no way beats
the rule of today by enough to show, 84 against 83. So they are weighed together.

- **The act** of a plain sentence is right in 99 of 138, who does it in 80 of 115 and what it
  is done to in 67 of 133.
- **The answer.** A first try, which also had to say whether there is one, marked
  5 of 114 sentences and failed. This one is asked only where there is one. Of 26
  unseen ones it marked 12, 9 right, and of the second reader's 22 it marked 9, 7 right. That is too few to call it
  shown. It was counted twice on them, 7 of 12 before it was taught again without the choice of "none".
- **Questions** come apart as before: 30 of the last 47 with all five parts right,
  91 of 96 parts it is sure of.
- **It is wrong** most in headlines with a capital on every word: "Congress Bans War
  and Death Contracts" has no act for it.
