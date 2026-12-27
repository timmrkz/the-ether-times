# A laboratory in the app

27 December 2026.

## The problem

Research leaves questions open, and the user thinks GitHub answers many of
them. Looked up by hand on 26 December, GitHub answers 20 of 51 questions left
open in the briefs of 16 to 26 December: 12 of them were on a page research had
opened or in what it had kept, and 8 only on a page it never saw. Whether the
app would find them cannot be told in a cloud session. It has no language model
at the speed of the user's Mac, none of their keys, and no way to GitHub's
search beyond this repository.

The user, that night: "there would be this laboratory idea where we just run a
bunch of automated tests in the app as a separate page and step, so that I can
check out a pull request, run the tests, use the internet connections that I
have in order to do GitHub search or whatever we want to try out, and then send
the report to you". And: "Let's just make sure that your own cloud environment
doesn't restrict the solution space that we are going after."

## Five simulations

### 1. Who may know about whom: a package over the parts it tries

`internal/lab` holds the tests and runs them through research and the readers.

- Layers: on layer 3, over `internal/research`, `internal/sources/github` and
  `internal/store`. Names that cross: `Lab`, `Test` and `Outcome`. Nothing under
  it knows it.
- What moves: nothing. Research gains one door, `Run.Try`, which asks one
  question again and writes nothing.
- Next changes: a new test is a row in one table and, where it does something
  new, one function. An answered one is a row and a function taken out.
- Cost: a package that reaches into two others.

### 2. What changes together: each package brings its own tests

Research offers trials of research, the stories trials of drafts.

- Layers: each stays where it is, and the binding collects them.
- What moves: what a trial is and how it is kept, into every package that has
  one, or into one they all know.
- Next changes: a test of what two parts do together, such as a search of
  GitHub that research reads, belongs to neither.
- Cost: the parts of the app carry their trials for as long as they live, and a
  test lives a week.

### 3. Where state lives and how long: a program of its own

As `ethertimes-prompts` is, run from a terminal on the user's Mac.

- Layers: outside the app, over the same packages.
- What moves: nothing into the app, no page, no file.
- Next changes: every test needs its own flags, and its answers a way to
  whoever wrote it.
- Cost: the user runs no terminal, and their keys, the model and the briefs are
  the app's. On 25 December they did not want to be asked to run programs.

### 4. What runs together: a mode of research

A switch makes research on Today write down what it would have done otherwise.

- Layers: inside `internal/research` and `cmd/ethertimes-app`.
- What moves: the trial into the path of the daily work.
- Next changes: each trial is a branch in the code people wait on.
- Cost: the daily work slower while a trial is on, and only the stories of that
  day tried, where the 27 questions are of eleven days.

### 5. What a test has to build: cases in a file

The page reads a file of cases the user drops in, so a new test needs no build.

- Layers: a reader of a file from outside, on layer 3.
- What moves: what a test does, into a small language the file is written in.
- Next changes: another question is a line of the file. Another way of finding
  an answer still needs a build.
- Cost: input from outside that makes the app read pages, with a check of its
  own to write.

## What converges

- **The app runs them**, in 1, 2, 4 and 5, since the model, the keys, the
  briefs and the connection are there.
- **The real code is tried**, in 1, 2 and 4: `Run.Try` is a turn of research
  and its look through what was read, not a copy of them.
- **A test comes with the pull request that asks its question and goes once it
  is answered**, in 1, 3 and 5. With none in `lab.Tests`, the page is not in the
  app.

## The verdict

The first, with the page only where a build has tests.

```
frontend/src/screens/Laboratory.svelte     the page: Run the tests, what came of each
cmd/ethertimes-app/laboratory.go           one run at a time, its state, the app's own parts
internal/lab/                              the tests, their cases, a run, what a case is worth
internal/stories/                          a story drafted again, with nothing kept
internal/store/                            laboratory.json
```

What it holds to:

- **It starts only when pressed**, waits behind the user's own research before
  every case, as Find sources after a Collect does, and a press stops it. What
  was tried is kept, and the next press goes on from there.
- **It says before a run how long it takes and what it costs.** The times are
  worked out from the timings of the user's Mac, and a test that costs money says
  so.
- **It changes no story and no brief.** Its one file is `laboratory.json`, the
  last run and the four before it, so an answer that comes and goes shows. It goes with the words of a brief's items once it is as old as
  they are, and Report a Problem carries it.
- **The repository is public**, so a case names its brief and story by ID, and
  never a word of a brief.
- **A failure is no answer.** Work that went wrong is Failed with the reason.
- **It gives its turn back while it waits** for what needs no language model.

It is an exception to the rule that the app only serves making the brief, as the
user asked for it. It tries whether something works. It is no place to try the
words of a prompt, which the user stopped on 26 December, see
[the prompts](../TESTING.md#the-prompts).

## The first three tests, answered and taken out

The user ran them on 27 December, in 11 minutes. They asked whether GitHub's
pages answer what research leaves open.

- Of 12 questions whose answer research had on a page or in its facts, it
  answered 2 well. A replay of the nine it left open, without the model, says
  why: for four the six passages it is shown did not hold the answer, for four
  they did, and one could not be replayed.
- Shown every sentence it had read, it answered 4 well, one of them by chance,
  and the look took 7.4 s where it took 1.6. What loses answers there is that
  a sentence that answers a part of a question is thrown away.
- Of 15 questions the language model searched GitHub for by itself, none got the
  known answer. Of the 7 pages known to have one the search offered one, and the
  model picked others.

So noticing an answer comes before finding more pages, and neither GitHub's
search nor whole pages went into research. The tests, the search and the way to
ask one question again went out with their answers.

## The fourth test, a card of questions, answered and taken out

Also of 27 December 2026. The user asked how research knows where to look, and
for "some type of pattern that allows the various intelligence layers to be fed
and be read. By connecting input and output layers with those little memory
banks, like the cards or the forms". A card was the questions a newcomer has of
one story, each with the sentence that answers it from the memory: every
sentence the app read, found or sent before that brief, found by its meaning.
Each of 18 stories was to be drafted with the answers and without.

- The user ran 6 of the 18. Of 27 questions 2 had an answer. One was the
  advertising of a company, the other stood in the story's own facts already.
- In a cloud session, over 9 of the stories, 5 answers were kept, and 4 of them
  stood in the story's facts. The test never read those facts when it chose what
  to ask, which was its mistake.

So what a draft lacks is not in what the app read on the days before. The card,
its memory of sentences and the extra sentence a draft was handed went out. That
sentences are found better by their meaning than whole posts by their words, 26
of 29 against 18, still holds for whoever looks for them next.

## The fifth test: a story drafted from its own facts alone

The drafts of that run told of things that are not their story. Research finds
pages by the words they share, and hands every fact to Write. For "Swarm is
coming home to Ethereum" 28 of 29 facts were about something else, and 7 of its 8
drafts told of a framework for swarms of AI agents. In six stories 16 of 36
drafts told of another matter.

Several ways to tell a story's own facts from the others were tried in a cloud
session, on stories sent from 21 to 26 December. One reader put down 520 facts of
20 of them as the story's own or not, before anything was measured. The number is
how often a fact of the story comes before another one, where 50 is chance. The
first five rows are the mean of 10 stories, the last is over every fact of the
12 stories its line was set on.

| Way | Of 100 |
| --- | ---: |
| the fact beside the headline, as points of the embedding model | 71 |
| words the two share | 78 |
| how much less surprised a small language model is by the fact after the headline | 80 |
| points turned by what 128 past stories teach of which sentences belong together | 80 |
| the points with the middle of the space taken out | 76 |
| the whole page beside the whole post, with the middle taken out | 94 |

- The last one won by what it compares, not by a cleverer model. Learning on top
  of it added little, so nothing is learned.
- On the 8 stories its line was not set on it is 95. The line keeps 82 % of their
  own facts and leaves 88 % of the others.
- It costs one call of the embedding model a story and asks the language model
  nothing. It is `OwnFacts` in `internal/stories`.
- It does not see two things of one kind: the two wallets of a story on a whale lie
  as close as one would, and so do two deals of one company.

Whether the drafts are better for it is what the test asks. Each of 6 stories is
drafted twice as Write drafts it, `Editor.Trial`: from every fact, and from its
own, with the background written again from those. Both go into
`laboratory.json` and nowhere else. The page says how many facts were left out
and shows no draft. Whoever wrote the test counts the drafts of each way that
tell of another matter, without knowing the way. It holds if that number falls
to a quarter or less and the drafts do not lose what the story itself says.

It did not hold in the user's run of 27 December, one run and one reader: 7 of 24
drafts told of another matter from every fact, and 6 of 24 from the story's own.
All 6 told a fact that had stayed because research had it as an answer to the
user's note. The language model alone says that a fact answers. It closed "What are
the details of the Swarm postage batch?" with a standard for quantum safe wallets,
whose page the embedding model puts at 0.10 from the story.

So the two layers now check one another. The language model says what answers, and
the answer counts where its page lies close to the story or to the question, by the
same line. Of the pages said to answer a note in three stories the four wrong ones
lie at 0.34 and less from their question, and the best right one at 0.72. The test
drafts the two stories that failed again, and four it had not. A story takes about
a minute.

## The sixth test: one page must say it

Research joins facts of two pages that do not belong together, and says so in
what it sums the story up in: a purchase one page tells of and a sale another
does, by one investor. The fact check finds each half in some source and lets it
through. Of 48 stories of 21 to 26 December, 7 were summed up wrong in some way,
by one reader's labels.

So each sentence of the core, the background and the bridges is asked of one page
at a time, from the facts kept of that page alone, and it counts only where one
page says all of it, as in [MiniCheck](https://arxiv.org/abs/2404.10774). A
sentence no page says is taken apart into its statements, since a true one may
put together what two pages say of one name. What no page says then is a hole. So
is a sentence with a statement of somebody without a name, an investor or a
wallet, that no one page says whole: told to keep two such statements together,
the model took them apart, and Go holds them together now.

It is set before the run when it holds: at least 5 of the 7 wrong ones have a
hole, and at most 4 of the 41 right ones. The rule for nobody's name was made on
one of the 7, so at least 4 of the other 6 have to be among them. It
asks the language model about 6 short questions a story and drafts nothing, about
5 minutes in all, reckoned and not timed.

It failed. In the user's run of 27 December, 138 seconds on their Mac, 2 of the 7
wrong ones had a hole and 6 of the 41 right ones. The five it missed fit a page
but for one thing the page does not say, who or which, and the model says yes to
the gist, at 0.55 to 0.96. So a model shown a claim is no judge of it.

A build runs the tests of its own pull request alone, so a person presses once
and it ends by itself. A test that waits in another one lies in `lab.Parked`,
which nothing runs.

## The seventh test: the model fills the blank

It takes the place of the sixth. A model that sees a claim beside a page says yes
to the gist, so here it never sees the two together. Each detail of a sentence,
who, whose, where, when and how much, is taken out and becomes a question. Each
page alone answers it, in its own words. Then the two answers, a few words each,
are compared without the page or the sentence: the same, less, or something
else. The story's own items are pages too: a story told from a dashboard's
number has it nowhere else, and every detail of one was a hole without them. A detail no page gives is a hole.

Tried on four of the wrong sentences in a cloud session, one page each. Asked
whose breach it was, the page gave the firm that had it, not the one the
sentence blames. Asked who swapped, it gave a whale and not an early Ethereum
one. Nothing gave that the volumes or the losses were Ethereum's. On the one
right sentence tried two answers of six were worded otherwise, so false holes are
what it may fail on.

Only the core and the bridges are asked, not the background. That was chosen after
the labels were known: six of the seven mistakes are there, and most of the false
holes of the sixth test were sentences that explain what everybody knows.

It is set before the run when it holds: in at least 5 of those 6 the wrong detail
itself is a hole, and at most 10 of the 41 right stories have one. It asks about
16 short questions a story, about 10 minutes in all, reckoned and not timed.

## What it does not say

Each story is drafted once each way, so a difference on one story may be chance.
The stories were chosen because they hold facts of other matters, so the count
says how often leaving them out helps, and not how often the app needs it. The
labels are one reader's.
