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

## The fifth test, a story drafted from its own facts alone, answered and built

Research hands Write facts of other matters. Six stories were drafted from every
fact and from their own. The first run failed and showed why, the second held, so
the mechanism went into the app and the test out. See
[its record](2026-12-27-facts-of-other-stories.md).

## The sixth and seventh test, the window that stands empty, answered and taken out

The user, the same day: "If you want to test something, put it in the
laboratory, I click a button, we test some stuff, and then I give you the
report." The app's window had stood empty for one to two seconds.

- One test opened the window again in a program of its own. Eight windows, none
  slow: what makes a start slow cannot be ordered.
- One read what macOS had written down of two slow starts and a fast one, WebKit's
  own steps included. In both slow ones WebKit's GPU process asked macOS for its
  audio parts and wrote nothing more, for 1.6 and 2.1 seconds until the window was
  drawn. In the fast one it went on after 2 ms.

So the app wakes that part of macOS before WebKit needs it, `soundparts.go`, and
the log says at every start how long it took. macOS keeps such a log for some
days, so a slow start is best read afterwards, from what was written while it
was slow.

## A later test, four ways of writing, answered and built

Eight past stories were drafted from the research as before, from their pages
whole, each draft from one page and each sentence from one sentence. The second
way made 3 false drafts of 32 where the first made 17, so it went into the app and
the test out. See [its record](2026-12-28-a-story-is-written-from-its-pages.md).

## A test of finished drafts

30 December 2026. It asks whether [research that asks memory](2026-12-30-research-asks-memory.md)
makes better drafts. Up to 16 stories of the briefs from that day on are drafted twice by
the user's model with the same Write: from the research the brief has, and from one made
anew. The report carries both, in an order that tells nothing, and the user says which are
better. An agent that did none of it checked the setup before any run.

- **On a copy.** `store.Beside` holds the app's data in memory as it stood in that brief,
  and the research is the very one a press of Research starts. Nothing of it reaches the
  user's stories, the log of decisions or what the app learns.
- **Its cases are picked, not named**, `Test.Pick`: nobody can know the stories of a brief
  before it is made, and the test takes only those researched the old way.
- **The copy starts no work by itself.** A story stands without drafts there between the
  two ways, which is what the app researches by itself in a brief. In the first run on the
  user's Mac, on 30 December 2026, each story was researched a second time beside the test.
- **The user's own words are taken off the copy.** Write is shown them as a model of how to
  write, and they came of the old drafts, so the new side would hold what the old one found.
- **It runs only the new way.** Without the reading model research reads as before, and old
  would be held against old, so the test doesn't start, and a case whose pages were not
  taken in fails.
- **What Write was handed is kept beside the drafts**, so a sentence of either side can be
  held against its sources. The window is sent none of it.
- **Nothing is searched for with Exa**, so it costs nothing. The research from before may
  have, which is for the old side.
- **It reads the pages of today**, up to some days after the brief, which is for the new
  side where a page was written since.

It goes out once the user has said which drafts are better.
