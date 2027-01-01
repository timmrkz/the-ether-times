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
- **`grammar.Short`** cuts at one place. Two joined questions come apart where each
  says by itself what it is about. The first means is the ask itself, which now says
  12 words and one thing.
- **The weights** are 10.9 MB in the program, a number for the hash of each hint.
  No text of what they were learned from is in them, and that text is public.

```
3 internal/research/  internal/memory/   raise questions, use the parts
4 internal/store/                        keeps the parts beside each question
6 internal/grammar/                      a text in, its parts out
```

### What it was taught on

Every text is public and may be used in a paid product. The treebank GUM, which the
first try learned from, may not in part, and financial-qa-10K, which the second did,
names no licence on its page. Both are out, and since 30 December so is every text of
the user's, see The weights taught on public text alone, below.

| Lessons | Trees | From | Licence |
| --- | --- | --- | --- |
| sentences and questions | 12,544 | the training part of Universal Dependencies English EWT | CC BY-SA 4.0 |
| public questions | 7,000 | SQuAD, trees made by Stanza | CC BY-SA 4.0 |
| sentences of Wikipedia, 11,042 on crypto and digital money, 21,013 on companies, law and money | 32,055 | its English articles, trees made by Stanza | CC BY-SA 4.0 |
| questions and statements made up by a script, 4,000 of them short questions | 14,898 | phrases of the first two rows | CC BY-SA 4.0 |

Stanza is under the Apache licence, and the models of it used here learned on EWT
alone, so nothing of GUM came along. The weights are given on under CC BY-SA 4.0, as
the treebank asks, which binds the file and not the app around it. It stands on the
page of licences.

## What follows

- **It costs** 10.9 MB of the app, 27 MB of memory and 20 ms once a run first asks,
  a sixth of a millisecond a question and half a one for a sentence, on a cloud machine.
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
alone. It has one more, and nobody else moved:

- **`grammar.Things`** gives each thing a sentence speaks of: its words and
  where they stand, how likely each is part of a name, whether it does what is done
  or has it done to it, and the act with its time and whether it is denied. So "the
  vote is open" and "the vote has passed" are two, and "no funds were lost" is no
  loss. What is said under another act is as that act has it: "denies it lost the
  funds" is not lost, "asks whether" leaves it open.

It decides no more than that. A word like Ink or Base is a name or none by more than its sentence, so the number space weighs with it.

The verbs that deny what hangs under them are a list, 8 stems. What a verb it lacks makes of
it is below, under 30 December. The past of a verb is learned from the treebank, 99 of 100
right on its own part for tuning, where the ending of the word gives 91.

### What was taught

The parser learned its lessons once more in small letters, some with a capital on
every word. Then, all with the treebank's own sentences or words:

| Lessons | How many | For |
| --- | ---: | --- |
| headlines, its sentences without "the" and "is" | 5,374 | "SEC delays decision" |
| names of the field in place of its names | 3,660 | Tether at the start of a sentence, which was read as "the" |
| other verbs in the same form | 4,700 | "froze", "tighten" |
| made sentences in shapes news has and the web seldom | 5,200 | "Ink is a rollup built by Kraken" |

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
  amount, a day, a name or another thing.
- **`grammar.SameAct`** says how likely two verbs mean one act. `VerbSpace` says how
  near they lie, from one point a verb, and what the graph knows goes on top by `Weigh`.
- **A capital letter** is one hint among those the parser has. There were two rules of
  its own for it. Whoever knows more of a word adds it by `Word.With`.

A place the parser nearly read otherwise says so, and what can't be taken apart
gives no fact.

### What was taught

| Weights | From | Size |
| --- | --- | ---: |
| `kinds.bin`, the kind a question asks for | 48,684 questions of SQuAD 2.0, each with the kind of its answer as the grammar reads it | 0.4 MB |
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

**The act as an answer.** "What happened to Aave?" and "What did Aave do?" ask for no thing but
for the act, so `Ask` says so, `Act.Asked`, and leaves no place empty.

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
100 of those there before. So nothing guesses, and such a number is in no fact. The next of a
list and an act the parser lost are the shapes to teach it.

**What a "not" reaches.** "Hasn't named a buyer or set a date" denied the first act and told
the second as done. Now it denies every act joined by "or" that has no subject or helping
verb of its own. With "and" it may be the first alone, so that stays. "On March 3, not on May
4" and "bought ETH, not BTC" name no May 4 and no BTC any more. And an act with "has" and no
"been" is never done to its subject: "the bank has not named a buyer" had the bank named. All
of it is read off the tree. It changes 39 of 2,942 kept sentences. Of 34 the session read
nearly all became right and none got worse, no exam. The older marked sets did not get worse.

**A "no" before the act.** In "offers deposits without charging fees" and "blocked the chain
from resuming withdrawals" the small fact had the fees charged and the withdrawals resumed.
"Without" and "against" before an act in "-ing" now deny it, and so does a verb that keeps it
from being done, like "bar" or "stop", read from the dictionary by ten such verbs. The act
goes by how the one above it is read, at any depth. Where that one is denied itself, only may
or must happen, or is asked for, the act is `Maybe`: "must stop selling" tells that it sells,
and "refused to bar it from selling" bars nothing. And "Law No. 42" denies nothing.

Of 140,818 facts in 61,894 sentences 760 are denied now that were not, and 7 no longer. The
agent that reviewed it read 221 of them and searched the rest, and found 17 wrong. Three of
those are still wrong, where the parser takes "against emerging threats" or "stop counting
toward" for something else. Of 16 facts another agent had marked as a clear no, blind, 12 are
denied now and none was before, and of 10 clear yeses none is. The rule was made by looking
at such sentences, so that is a first look and no exam.

**A capital against a verb.** "SEC Rule 40 is set to end" had "Rule" as its act. A capital
inside a sentence now speaks against a verb, by a weight chosen on the held out part of the
treebank: 6 of 4,839 such words are taken for verbs there, 27 before.

**It is wrong** where the act stands under another, "plans to replace", which is read as
the planning, and in a name with an "and" in it, "Securities and Exchange Commission",
which comes out as two.

## 30 December, evening: public text alone, no open word lists

The user, on the files of weights: "I don't like that this is so opaque." On a list of
participles in the code: "how can this possibly be complete", and "like, this
implementation looks very opinionated and very brittle." On the tests: "how much coverage
do we have for the English language? How is that estimated?"

**The weights taught on public text alone.** Some lessons were questions of the user's
reports and phrases of pages the app keeps. No text can be read out of the weights, but a
word somebody guesses can be checked against them, and the repository is public. So all of
those lessons are out, for `kinds.bin` too, and sentences of Wikipedia took their place.
What the file is made from can now be shown to anybody, and the same command makes the
same file, byte for byte.

| Same tests for each | With the user's texts | Without | With Wikipedia, this one |
| --- | ---: | ---: | ---: |
| words on the right word and in the right role, of 100 | 79.0 | 78.9 | 80.4 |
| whole questions right, of 246 seen before | 174 | 160 | 174 |
| who does it, of 246 in sentences seen before | 190 | 180 | 195 |
| what it is done to, of 215 there | 159 | 158 | 164 |
| size, MB | 5.8 | 5.6 | 10.9 |

The questions and the sentences of the lower rows had been used before, so they show that
nothing was lost and prove no gain. A file of half the size read 80.1 and lost 5 of the
174, one of 1.9 MB 77.6.

**How much of English is read right.** 2,077 sentences of web logs, reviews, newsgroups,
email and answers, taken apart by people, which no lesson had, the test part of the same
treebank. They are in the repository, and `TestTheEnglishOfATreebankIsReadAsPeopleReadIt`
goes through them with every change to the package, with a floor under each row.

| Of 100, read as people read it | Right | Counted |
| --- | ---: | ---: |
| what kind of word it is | 95.2 | 25,094 |
| the word it hangs on, in the right role | 80.4 | 25,094 |
| who or what does it | 87.8 | 1,966 |
| what it is done to | 88.6 | 1,153 |
| who it is done by | 72.2 | 36 |
| when, where and with what | 68.9 | 1,123 |
| of what | 70.5 | 914 |
| "not" and "never" | 90.8 | 207 |
| sentences with every word right | 43.9 | 2,077 |

The best parsers read about 91 of 100 on the same sentences, with a language model of
168 million numbers under them. That is what is left to win. More of the same lessons
wins little, a quarter of the treebank gave 69 and all of it 77.

**What the facts of it hold.** 1,000 sentences of news and Wikipedia about which people
asked and answered 7,188 questions, a set the parser never saw. A small fact stands on the
verb for 87 of 100 questions, 85 before. One of its places holds the answer for 55, 53
before, for who and what for 69, 67 before. No agent checked that setup.

**The open lists are out.** The code had 368 words. About 270 are of closed kinds, "who",
"not", "will", the months, and English gets no new ones. About 100 were open, and such a
list is never complete:

- The past of a verb is read by the learned chooser, by the dictionary of WordNet, and by
  the ending where the dictionary has the verb. The two lists of participles are gone.
- What a question asks for is learned from 48,684 public questions. The lists of measures,
  "amount", "percentage", and of "called" and "name" are gone. "What amount of ETH" asks for
  an amount, of ETH, and is no longer read as "how much ETH".
- `Short` takes no filler words out any more, only two questions apart.

With every open list off, the weights as they were, the facts of 4 of 2,942 kept
sentences changed and 1 of 246 questions. So they held up hardly anything.

**What hangs under a verb is told as so only where the verb tells it.** The verbs that deny
were a list, and the review of the whole chain found what it lacks: "ruled out that it
approved the fund" came out as approved. A longer list lacks the next one. So it is turned
round. An act under another is told as so when one of the two usual meanings of that verb in
WordNet is one of 14 verbs like "say", "find" and "report", and an act that goes on, "began
selling", of 7 like "begin". Under any other verb and under a noun, "dismissed reports that",
it is `Maybe`, and `Maybe` answers no question for sure. A verb nobody thought of now costs a
fact and makes no false one. The list of verbs that leave it open is gone.

Of 5,850 facts of 2,942 kept sentences 210 are `Maybe` now and were not, and 8 the other
way. On the 150 sentences two readers marked before, the time of 193 of 228 acts was right
and of 187 now, 6 lost and none won, and what is denied stayed the same. Those sentences hold
none of the verbs this is for, so they show its price and not its gain.

**Two lists stay**: 8 stems of verbs that deny, since "denies it lost the funds" is more than
`Maybe`, and the few verbs like "happen" that ask for the act. A verb either lacks makes no
false fact. They are the next to be learned.

**Cutting an answer out of its sentence is out**, `AnswerIn`, `Learn` and `answers.bin`. A
small model that reads does it better, and the memory uses that.

**Questions, after a first day of use.** The user's report of 30 December showed three shapes
the grammar read wrongly. Each is mended for all words of its kind, and no weight changed:

- **A word with a hyphen is one word.** "Non-participating holders" came out as
  "participating holders", the opposite. What hangs on a word right behind a hyphen is now
  part of it. It makes 109 of 2,942 kept sentences whole and moves nothing else.
- **"Must" and "will" find their verb.** In "Which reports must banks file?" the parser took
  "banks" for the verb. It learned on 7 times as many questions with "do" and "did". So
  where it finds no verb for a "must", it reads the question once more with "did" there.
  Of 2,435 public questions with such a word 53 have another act now. The session read
  them: 35 better, 6 worse, 12 wrong before and after.
- **A question keeps what its act is for.** "What key was used to open the vault?" had lost
  the vault. It has a place "to" with "open" now, and the vault on it.

With the third came a mistake of its own. "Which bank was hacked?" asked for the one who does
it, and a fact has the bank as what it was done to, so the two never met whole. Of 48,684
public questions 3,166 ask for the other place now, and of 25 the session read 24 are right.

More lessons were tried first for "must": 3,428 questions of the public ones with "did" turned
into "must", "will" and the like. Each such round of teaching moves other questions too, and
167 of the 246 older ones were right in place of 174, so that is out. The older exams stayed
at 174 of 246 questions, 195 of 246 doers and 164 of 215 objects with what is in.

**Why the weights are bytes, and how to read them.** The user asked: "Why isn't there
another format for those weights?" There is one, plain text, and it was tried on the
weights of the day before. With the words of each hint they took 30 MB in place of 5.8, so
these would take about 56 MB in place of 10.9, in the repository and in the app, in 1.26
million rows nobody reads to the end. So the app keeps the bytes, and what a person wants
to know stands beside them in words. The command that teaches writes both:
`internal/grammar/model.bin` for the app, and `internal/grammar/model.txt` with the 25
hints that speak the most for each thing the parser can choose, "word-before the" for a
noun. A change to the lessons shows there in the diff. The dictionary of verbs is
WordNet's own list, packed.

**Making the weights again.** One command, five to nine minutes, the same bytes each time.
The lessons are 20 files of sentences with their trees, 102 MB, kept with the project's
files and not in the repository.

| Lessons, in this order | Trees | Shown | What it is |
| --- | ---: | ---: | --- |
| `ewt-train` | 12,544 | 1? | the treebank's part for training |
| `squad` | 7,000 | 1? | questions of SQuAD, trees by Stanza |
| `small/ewt`, `small/sq`, `small/hd` | 22,154 | 1? | both in small letters or capitals, and headlines |
| `small/nm`, `small/vb`, `small/sp` | 13,560 | 1 | names of the field, more verbs, shapes news has |
| `public/synth`, `public/short3` | 10,000 | 2 | made questions, long and short |
| `public/sy`, `public/sh` | 4,057 | 1 | the same in small letters |
| `public/wiki-business`, `-small` | 21,116 | 1 | Wikipedia on business, trees by Stanza |
| `public/wiki-crypto`, `-small` | 15,557 | 1 | Wikipedia on crypto, trees by Stanza |
| `public/strand` | 700 | 1 | made sentences, a verb left at the end |
| `public/wiki-business-2`, `-small` | 7,352 | 1 | more of Wikipedia on business |
| `public/shapes2` | 4,198 | 1 | made sentences, shapes read worse before |

`1?` shows each tree once and a question two times more. With `L` the folder of the lessons
and `P` its folder `public`:

```
go run ./internal/grammar/teach -out internal/grammar/model.bin \
  1?:$L/ewt-train.conllu 1?:$L/squad.conllu \
  1?:$L/small/ewt.conllu 1?:$L/small/sq.conllu 1?:$L/small/hd.conllu \
  1:$L/small/nm.conllu 1:$L/small/vb.conllu 1:$L/small/sp.conllu \
  2:$P/synth.conllu 2:$P/short3.conllu 1:$P/sy.conllu 1:$P/sh.conllu \
  1:$P/wiki-business.conllu 1:$P/wiki-business-small.conllu \
  1:$P/wiki-crypto.conllu 1:$P/wiki-crypto-small.conllu 1:$P/strand.conllu \
  1:$P/wiki-business-2.conllu 1:$P/wiki-business-2-small.conllu 1:$P/shapes2.conllu
go run ./internal/grammar/teach -kinds -out internal/grammar/kinds.bin $L/answers/squad-answers.json
go run ./internal/grammar/teach -verbs -out internal/grammar/verbs.bin data.verb index.verb verb.exc
```

The second learns with the first, so it comes after it. The third reads the files of WordNet 3.1.
