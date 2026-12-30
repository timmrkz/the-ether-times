# Research asks memory

30 December 2026. It builds on
[the graph](2026-12-30-one-graph-asked-by-every-part.md),
[a small model that reads](2026-12-30-a-small-model-that-reads.md) and
[a question is made of a gap](2026-12-30-a-question-is-made-of-a-gap.md), and takes the
place of the notes in [research on a story](2026-12-15-research-on-a-story.md) wherever the
reading model is there.

## The problem

The user, that day: "the memory model design should actually enable us to not ask the
language model", "What we need to do is find information, map it structurally in our
memory model, and then just query it. And the only thing that probably requires the
language model is to write the drafts." On reading only some of the links: "this is broken
by design". On facts nobody asked for: they are "a nice side effect in order to grow
memory. Because eventually the facts found earlier may become relevant at some point, and
then we already have the answer." And on how far to go: "get a first version out and just
make it work as a proof of concept, and then we can iterate."

Research asked the language model in 13 places. Seven of them read: a note of each page,
why the news happened from each page, which facts to keep, which questions they answer,
what to ask next, which page of the archive may help, and which sentence answers. Opening
a page took 0.4 seconds on the user's Mac and its note 12.1, so a run read 12 pages and
left 24 links of a story unopened.

That reading also lost answers. Of 160 questions research had left open on 28 and 29
December, a whole answer to 55 stood on pages it had already opened. Replayed, 46 of the
55 were questions worded alike for every story, those of Settings and "Why did this
happen, and why now?". They share no word with their answers, so nothing finds them.

## Five simulations

### 1. Who may know about whom: a reader in front of research

A package of its own opens links, keeps pages and says when to stop, and research only
asks. The line is clean, but what to open next depends on what is still open, and what is
open on what was read. Every turn would cross the line twice with the whole state of the
run. It would be the right cut the day something else than a story reads pages.

### 2. What changes together: the turn stays, the page's step changes

A turn picks leads, opens them, takes in what they say and asks what is open. Only the
third step is about the language model. So the turn, the trail, the tools, the web and the
stops stay as they are, and a page is taken in whole in place of being noted. The old
step stays for a Mac that has not fetched the reading model.

### 3. Where state lives: every page cut into small facts as it is read

Each sentence of a page is taken apart and put into the graph on disk. The next story
would look facts up and cut nothing. But the cutting is what loses the answer today, and
what was cut last week would stand wrong until it is cut again. Pages are kept whole, and
the graph is made of their sentences when a question is asked, as it is now.

### 4. What runs together: all pages first, then all questions

Read until the links run out, then ask once. It is the simplest loop. But a run would
read 100 pages for a question the third one answered, and a question that comes from what
was read would never lead anywhere.

### 5. What a test has to build: no language model in the loop

A run whose language model answers nothing has to come out with answers. That needs the
questions to be made without it, the pages to be taken in without it, and one place that
says which sentence answers. It is the test that says whether the change was made at all,
`TestResearchAsksMemoryAndNoLanguageModelReadsAPage`.

## What converges

The turn stays in all but the first. Pages are kept whole in all five, and the sentence is
picked by the reading model, which points at words and can't write. Two ways of taking a
page in exist until every Mac has the reading model, and they differ in one step.

## The decision

- **A page is taken in whole**, `Run.takeIn`: its text to the end goes to memory, and
  every link of it onto the frontier. Nobody notes it or sorts its facts.
- **More pages.** 16 a turn and 40 a run in place of 4 and 12, fetched side by side. Which
  come first is still weighed, and none is left out for being unlikely.
- **Questions come from gaps**, what the story leaves open in its own words, from the
  user's note, and why the news happened, asked in the news' own words. The plan raises
  none, and those of Settings are not asked.
- **The reading model says which sentence answers**, `surest`: of the four closest, the
  first it marks an answer in. Where it marks none the question has no answer.
- **One source is a guess**, `Question.Likely`. Of 105 sentences the reading model was
  sure of 22 were wrong, and where no answer is there it often marks one all the same. So
  the question stays open, research looks on, and no later story takes the answer over.
  It is closed once a second source says the same and neither has it from the other, or
  the user says it is right. Write is handed the sentence either way, word for word with
  its page and day, since that the page says it is true. The web, which is paid for, is
  not asked for one.
- **A reason** is found the same way. Up to three sentences go on to the check that ties
  one to the news, which is as strict as before.

The language model is still asked whose work the news is, to split the user's note, for the
sentence that ties the reason to the news and its check, and for the
day of old news. The short answers are the words the reading model marks. Each of these goes one at a time, after this.

    internal/research  the turn, what is open, which page next
      internal/graph   a sentence and a question taken apart, and compared
      engine/reader    where in a sentence the answer stands
      internal/store   the pages, whole, and the facts that answered

## What follows

- A run reads three times the pages, and every one of them is there for the next story.
  They take more room in the app's folder and in a report. Forget takes them after 60
  days, as before.
- A run has fewer facts in its file: only those that answer something. Write reads pages
  whole and is handed the answers, so it needs no more.
- If the reading model fails in the middle of a run, the run answers nothing and says so
  in the log. The drafts are then written from the pages alone.
- Few questions close: of 1,235 answers 46 had a second source. Most runs read all they
  may, which costs little now.
- It was wrong if answers the reading model picks are right less often than those of the
  language model, or if drafts lose what the noted facts gave them.
