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
internal/research/  internal/sources/github/  one question again, GitHub's search
internal/store/                            laboratory.json
```

What it holds to:

- **It starts only when pressed**, waits behind the user's own research before
  every case, as Find sources after a Collect does, and a press stops it. What
  was tried is kept, and the next press goes on from there.
- **It says before a run how long it takes and what it costs.** The tests cost
  nothing: GitHub's search is free with the user's key, and neither
  X nor Exa is asked. The times are worked out from the timings of the user's
  Mac: 30 s a case for the first test, 55 s for the second, about 20 minutes, and
  245 s for the fourth, about 74 minutes.
- **It changes no story and no brief.** Its one file is `laboratory.json`, the
  last run and the four before it, so an answer that comes and goes shows. It goes with the words of a brief's items once it is as old as
  they are, and Report a Problem carries it.
- **The repository is public**, so a case names its brief, story and question
  by ID, with the page that answers and a figure from that page, and never a
  word of a brief. A story of the user's own is never searched for. For any
  other, GitHub is told up to four words the model picks from the story's
  headline, its research and the question. Three of the questions are of a
  note of the user's, so words of those may be among the four, as they are when
  research asks Exa.
- **A wrong answer shows.** An answer counts as found only when it says what the
  known page says, in whole words, and a test holds each case to a sentence that
  only sounds like it. In the test of GitHub it must come from a page the search
  gave, and one from what research had says so. Eight questions no page was found
  for are searched too, and an answer to one is shown as not checked.
- **A failure is no answer.** A page that cannot be read, an answer of the
  language model that is of no use and a search GitHub refused are Failed with
  the reason, never Not found.
- **It gives its turn back while it waits for GitHub**, whose limit of searches
  lasts a minute.

## The first run, and the third test

The user ran both that noon, in 8 minutes. Of the 12 questions whose answer
research had, it answered 2 well. A replay of the nine missed, without the model,
says why: for four the six passages it is shown did not hold the answer, for four
they did, and one could not be replayed. Of the 7 pages of GitHub known to
answer, the search offered one and the model picked others. So noticing an answer
comes before finding more pages.

The third test asks the same 12 questions of every sentence research has read,
in the same words, so what differs is what the model sees. Each is asked three
times and the first counts, and the report says what the model said each time,
which the first run did not. It takes about 5 minutes, and a press runs it alone,
since the other two have their answers.

## An exception

It is an exception to the rule that the app only serves making the brief, as the
user asked for it. It tries whether something works. It is no place to try the
words of a prompt, which the user stopped on 26 December, see
[the prompts](../TESTING.md#the-prompts).

## The fourth test: a story drafted with a card and without

Also of 27 December 2026. The user asked how research knows where to look, and
for "some type of pattern that allows the various intelligence layers to be fed
and be read, by connecting input and output layers with those little memory
banks, like the cards". A card is the open questions of one story, each with the
sentence that answers it from the memory: every sentence the app read, found or
sent before that brief, each with its point from the embedding model. On 53
questions asked by hand of a report's briefs, 29 had an answer in the memory. The
first five sentences by meaning held it for 26, the whole posts research looks
through by words for 18. Whether the drafts are better for it no count can say.

- A case is a whole story, all 18 of the briefs of 25 and 26 December. The
  language model asks what a newcomer to the story would, then says which
  sentence answers each question, or that none does.
- The sentence it names counts only where it names what the question names. Tried
  on 9 of the stories, the model took Figure-Agora for Project Agorá.
- Where one does, the story is drafted twice as Write drafts it, `Editor.Trial`:
  as it is, and with each answer an extra sentence one draft tells beside all it
  would have told. Handed over as a bridge or as an answer to a note, as research
  does, an answer changes the format of every draft and takes the place of
  others, so a difference would say nothing of the card. Both draftings go into
  `laboratory.json` and nowhere else.
- The page says Drafted twice and shows no draft. Whoever wrote the test lays the
  pairs of the report side by side for the user, each draft given an answer
  beside the one of the same angle without, who picks without being told which
  had the card. The page says how many questions were answered, and no answer.
- The memory knows no sentence of the day of the brief or later, none of the
  story itself, and none of GitHub, where words find a passage as well.
- The points are made once, held in memory alone, with the turn given back while
  they are made. A run that stops or fails leaves them for the next press while
  the app is open, and a failure to make them ends the run with its reason and
  no story counted as tried.
- Of the sentences found, only the one that answers keeps its words in the
  report. The others leave their page and day.

## What it does not say

A case tries reading, not finding. A run of research asks for all of a story's
questions at once, and leaves a page unread that names nothing the story is
about, so an answer found here may still be missed there. Where that rule would
have left the page unread, the answer says Found here only. GitHub's milestones
are not searched, since its search gives none, and of a project only the last
eight releases are offered. A page may also have changed since the brief.

The fourth test says nothing of what research would do with a card while it runs,
only what the drafts gain from one. Each story is drafted once each way, so a
difference on one story may be chance.
