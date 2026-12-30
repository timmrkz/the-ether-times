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
- **The weights** are 6.1 MB in the program, a number for the hash of each hint.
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

- **It costs** 6.1 MB of the app, 14 MB of memory and 11 ms once a run first asks,
  a sixth of a millisecond a question, a third for an answer and a half to one and a half for the things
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
  where they stand, how likely each is part of a name, whether it does what is done
  or has it done to it, and the act with its time and whether it is denied. So "the
  vote is open" and "the vote has passed" are two, and "no funds were lost" is no
  loss. What is said under another act is as that act has it: "denies it lost the
  funds" is not lost, "asks whether" leaves it open.
- **`grammar.AnswerIn`** gives the words of a sentence that answer a question and
  where they stand. Its weights are a file of their own, `answers.bin`, of 262 kB.
- **`grammar.Learn`** moves those weights by answers somebody marked. It holds marks
  back it has not seen yet, and gives the learned weights only where they did better
  on those by more than chance, the gate of `internal/weigh`.

None of them decides more than that. A word like Ink or Base is a name or none by
more than its sentence, so the number space weighs with it. And whether a sentence
answers a question at all is said by whoever chose the sentence.

Two lists of verbs are in it, those that deny what hangs under them and those that
leave it open, 16 stems. That is grammar and closed, like "not" and "will". The past of
a verb is learned from the treebank, 99 of 100 right on its own part for tuning,
where the ending of the word gives 91.

### What was taught

The parser learned its lessons once more in small letters, some with a capital on
every word. Then, all with the treebank's own sentences or words:

| Lessons | How many | For |
| --- | ---: | --- |
| headlines, its sentences without "the" and "is" | 5,374 | "SEC delays decision" |
| names of the field in place of its names | 3,660 | Tether at the start of a sentence, which was read as "the" |
| other verbs in the same form | 4,700 | "froze", "tighten" |
| made sentences in shapes news has and the web seldom | 5,200 | "Ink is a rollup built by Kraken" |

The cutting learned on 48,684 questions of SQuAD 2.0 whose answers people marked,
CC BY-SA 4.0, and then on 81 of the user's reports marked by a Claude reader.

### How right it is

**What is done, by whom, when and whether it is denied.** 150 sentences of 23 to 26
December nobody had used, two Claude readers, the setup checked by an agent first,
the code frozen before, one run. Before is the code before the review of it.

| Of the acts read, reader A | Before | After |
| --- | ---: | ---: |
| denied and seen, 50 sentences with a word that denies | 22 of 37 | 35 of 40 |
| not denied and called denied, the same 50 | 0 of 42 | 0 of 42 |
| the time right, 100 sentences by lot | 113 of 143 | 118 of 143 |
| who does it, by lot | 82 of 141 | 91 of 141 |
| what it is done to or reaches, by lot | 80 of 119 | 84 of 117 |

Only the denials had a line set beforehand, and it held: 9 sentences won and none
lost, with either reader. A doer that two verbs share is found on one of them only,
which is part of what is missing in the fourth row.

**Names.** On 105 sentences the graph's own trial counted the grammar beside the
number space, with weights of the day before, found and right in one number. In small letters the
rule of today, by capitals, has 11 of 100, the grammar 68, the number space 74, and
the two with the capital 80. As written the grammar alone has 74 against 83 of that
rule, and all three together 84, which is not shown to be better. They miss
different names, so they are weighed together. On the 100 by lot above, the merged
weights alone find 76 of 100 words of names as written, 81 right, and 59 in small
letters, 80 right. Before they found 67 there: they are more careful now, and the
chance each word comes with still tells it, checked on 50,296 words.

An earlier count of 98 sentences told what each way finds alone. As written only
today's rule finds Curve, wstETH, Base and BLS, and only it takes Register, Early
and Followers for names, 52 words against 4. In small letters only the grammar and
the names met before find Starknet, Aave and Morpho.

**The answer.** Not shown, too few cases. Of 29 sentences with an answer the merged
weights mark 15, 10 right, a third look at the same ones. It marks 42 of the 101
without an answer too, since it cannot tell them apart. Of public questions it never
learned from it marks 2,192 of 3,644, 1,500 right.

**Learning from marks.** From the weights of SQuAD alone, 163 answers of the app
marked by a Claude reader, in five parts, each cut by what the parts before taught:
51 of 116 right against 37, 14 won and none lost. From the shipped weights 82 more
marks changed 4 cuts, and the shipped ones stay. One run, and no agent checked that setup.

**Questions** come apart as before: 30 of the last 47 with all five parts right,
91 of 96 parts it is sure of.

**It is wrong** where one word is a verb or a thing by the sense alone, "Circle stages
settlement inventory", in headlines like "Clarity Act Collapses in Senate", and in an "if" that
opens a sentence.

## 30 December, afternoon: facts, and questions in the same shape

The user: "A fact, a factoid, is, I don't know, 1, 2, 3 words and maybe a number. A
fact is the atomic unit that carries knowledge." And of a question whose answer is
known: "there's no point in doing all of this lookup stuff and trying to guess
again". So a fact and a question have to be one shape. The design stands, functions of
the text alone. What is kept, looked up and believed is the memory's.

- **`grammar.Facts`** gives what a sentence says: an act with its places, who does it,
  what it is done to, "from", "on", "of". Each holds one to three words and maybe an
  amount, with the bytes they stand at. "Ink, a rollup" is one too, with no verb.
- **`grammar.Ask`** gives a question as that, with one place empty: "Who runs Ink?" is
  runs, Ink and nobody yet. `Place.Kinds` says what kind of thing goes there, an
  amount, a day, a name or another thing. "What amount of ETH" is "how much ETH".
- **`grammar.SameAct`** says how likely two verbs mean one act. `VerbSpace` says how
  near they lie, from one point a verb, and what the graph knows goes on top by `Weigh`.
- **A capital letter** is one hint among those the parser has. There were two rules of
  its own for it. Whoever knows more of a word adds it by `Word.With`.

A place the parser nearly read otherwise says so, and what can't be taken apart
gives no fact.

### What was taught

| Weights | From | Size |
| --- | --- | ---: |
| `kinds.bin`, the kind a question asks for | 48,684 questions of SQuAD 2.0, each with the kind of its answer as the grammar reads it, and 81 of the user's reports | 0.4 MB |
| `verbs.bin`, which verbs share a meaning | the verbs of WordNet 3.1, no explanation or example of it | 0.1 MB |
| the nine numbers of `SameAct` | 1,770 pairs of verbs in their sentences, marked by a Claude reader | none |

WordNet's licence lets it go into a paid product with its notice, which stands on the
page of licences.

### How right it is

**Facts.** On 148 marked sentences seen while it was built, so this is no proof: of 269
acts 240 are met, of 219 doers 189 are right, of 193 objects 147. In small letters 185
and 147. The proof is one exam for the whole way from a page to an answer, with the
graph.

**Two verbs.** Setup checked by an agent, 15 findings mended before the draw. 200 verbs
of facts the app keeps, each way's best among the 754 others, two blind readers who
agree on 390 of 411 whether an act is the same.

| The best one is the same act, of 200 | Alone | Only it finds |
| --- | ---: | ---: |
| the number space, the word in its sentence | 38 | 21, "hit" and "reached" |
| the dictionary | 33 | 17, "need" and "require" |
| verbs told of the same two things | 3 | 1 |
| number space and dictionary, taught | 50 | |

The two together beat either, by reader A. Reader B marked half, 35 against 30 and 30,
which is not enough to show it alone. The third way has 44 pairs of verbs to go by and
says nothing yet. It joins "bought" with "sold", so it is left to the graph, which
grows.

A verb at the mean of the points of all its uses is a better place for it than the one
use: 54 of 200 against 38, and 57 for all three. But a point for each word of a sentence
needs another embedding server than the app's. So a verb is placed once, by the text "It
will operate them soon.", with the server there is: 55 alone and 56 with the dictionary.
That costs one short text a verb, 11 ms in the cloud, and nothing when it is read again.
Of eleven such sentences this one told the marked pairs apart best. Both were later looks
at the same 200 verbs, and no agent checked their setup.

**Headlines.** "Fed Governor Questions DeFi Future" was taught twice with made headlines.
On 152 new ones 119 of 220 acts were right against 122 before, so the parser stays as it
was. Some hundreds of real headlines with their trees marked would be the next try.

**The kind asked for.** 97 questions and the same ones in other words, used while it was
built: 81 pairs ask for the same kind, and 7 more a name against another thing, "which
wallets". By the question word alone it was 14 of 60. Of 3,417 public questions it did
not learn from, 2,494 ask for the kind their answer is.

**Whole answers.** The graph finds the right sentence far more often than the cutter takes
the right words from it: "Dec" of "Dec. 6", "Gnosis" of "Gnosis, Optimism, Base and
Scroll". A day, a list, an amount with its unit, "1.1 to 1.4 TB" and what stands in
brackets are pieces of their own now, and "ACE (Aave Credit Engine)" is a fact. What kind of
thing the question asks for, and whether for several, weighs in the choice. The cutter
also learned from 2,032 questions the grammar made itself from small facts of pages, so it
can go on learning from what is read. Exam of 146 questions in two wordings, setup checked
by an agent: 147 of 292 word for word against 143 before, 13 won and 9 lost, **not shown**.
Of 3,644 public questions 1,268 against 1,216, a hint only, since they were looked at while
it was built. After the exam a list of names is found by its commas, since the parser joined
a new one wrongly, and "how much ETH" takes the ETH with it. That form has had no exam: 1,257
of the public ones, and 216 of 360 practice cases against 206. What is left is mostly the wrong thing chosen, not a thing cut short.

**The act as an answer.** "What happened to Aave?" and "What did Aave do?" ask for no thing but
for the act, so `Ask` says so, `Act.Asked`, and leaves no place empty. Of "Aave was exploited
hours ago" the answer is "exploited", where the cutter took "hours". Of 15 such public
questions about half come out right, counted by hand by the session that built it, no exam.

**When it was.** The parser had learned from texts with few dates, so a day broke the rest of
the sentence: "On May 8th, Morpho announced" lost its act. A time has a form of its own, so
it is found by its form, read by the parser as one word, "December", and put back whole.
It stands in the fact as a place with `When`, on the last act in front of it, else on the
first behind. Exam of 113 kept sentences it had not seen, setup checked by an agent, two
blind Claude readers: of 133 times 99 stand on the right word, 70 before, 31 won and 2 lost.
25 stand on a wrong one, 18 before, and 9 have no place, 45 before. Rules that asked the
tree what a time belongs to had 104. The line written before asked for 12 more than the
simple way, so they went. In the other facts the readers called the new reading truer in
17 sentences and the old in 12.

**A day before a thing.** "The May 2 exploit" says when the exploit was, not when what was
done after it was, so there `On` is the place of the exploit. Where no fact holds the thing
the day is left out. A first exam was thrown away: its readers said yes to nearly any thing.
The second asked which of two answers is closer, with ten traps where neither is, setup
checked by an agent, two blind Claude readers, 100 new sentences of posts: 80 on the right
word against 6, 78 won and 4 lost, **held**. The old answer was true of the day too in 37,
only less exact, the new one in 81. It puts 5 of 86 on a wrong word, "UTC" in "the end of
March 3 UTC", and says nothing in 14, "the March 3 balance was $5 million" among them. Of
the sentences research keeps about 2 in 100 have such a day.

**A number no fact holds.** "Funds lost a net $5 billion" gives a fact without its amount,
since the parser hangs it oddly, and then it reads the same as the news of the day before.
In 318 of 2,678 kept sentences with a fact a number or a day is in none. One rule
that put each on the nearest word above it in the tree was built and **failed**: setup
checked by an agent, two blind Claude readers, 41 of 100 on the right act or thing, 79 of
100 of those there before. So nothing guesses. `Left` names what is left over, and who holds
two sentences against each other goes by it. The next of a list and an act the parser lost
are the shapes to teach it.

**What a "not" reaches.** "Hasn't named a buyer or set a date" denied the first act and told
the second as done. Now it denies every act joined by "or" that has no subject or helping
verb of its own. With "and" it may be the first alone, so that stays. "On March 3, not on May
4" and "bought ETH, not BTC" name no May 4 and no BTC any more. And an act with "has" and no
"been" is never done to its subject: "the bank has not named a buyer" had the bank named. All
of it is read off the tree. It changes 39 of 2,942 kept sentences. Of 34 the session read
nearly all became right and none got worse, no exam. The older marked sets did not get worse.

**A capital against a verb.** "SEC Rule 40 is set to end" had "Rule" as its act. A capital
inside a sentence now speaks against a verb, by a weight chosen on the held out part of the
treebank: 6 of 4,839 such words are taken for verbs there, 27 before.

**It is wrong** where the act stands under another, "plans to replace", which is read as
the planning, and in a name with an "and" in it, "Securities and Exchange Commission",
which comes out as two.
