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

A run whose language model reads no page has to come out with answers. That needs the
questions to be made without it, the pages to be taken in without it, and one place that
says which sentence answers. It is the test that says whether the change was made at all,
`TestResearchAsksMemoryAndNoLanguageModelReadsAPage`.

## What converges

The turn stays in all but the first. Pages are kept whole in all five, and a sentence of a
page is the answer, never words a model wrote. Two ways of taking a
page in exist until every Mac has the reading model, and research chooses between them in a
dozen places, all by `Run.takesIn`. The old one goes once every Mac has it.

## The decision

- **A page is taken in whole**, `Run.takeIn`: its text to the end goes to memory, and
  every link of it onto the frontier. Nobody notes it or sorts its facts.
- **More pages.** 16 a turn and 40 a run in place of 4 and 12, fetched side by side,
  two of one site at once. Which
  come first is still weighed, and none is left out for being unlikely.
- **Questions** come from the user's note, from why the news happened, asked in the news'
  own words, from the gaps of what the story says, and once a run from the language model,
  `Run.wonder`. It is shown the first four sentences of the story's items and the twelve of
  the pages that lie closest to the news and say more than the items do. Those of Settings
  are not asked.
- **What the story's items say already answers no question it raised.** The user has read it
  and Write is handed it whole. Nine words in ten of a sentence standing in the items is
  the line, `state.saidAlready`. What the note asks may be answered by them.
- **The language model says by a letter which sentence answers**, as before, of the few
  that lie closest. The reading model was to do it alone and was tried first, see What was
  tried. It marks the words in the sentence that was picked.
- **One source is a guess**, `Question.Likely`. Of 20 answers the language model picked in
  December 2026 two readers found 7 whole, 10 in part and 3 wrong. So
  the question stays open, research looks on, and no later story takes the answer over.
  It is closed once a second source says the same and neither has it from the other, or
  the user says it is right. Write is handed it only then. The web, which is paid for, is
  not asked for one.
  A likely answer leaves the question open, so `Question.HasAnswer` is what a search and
  the searches' count ask.
- **The same sentences are held against a question once.** Only a page read since brings
  another look.
- **The pages are sorted once for Write**, `Run.sortPages`, before the web is paid and as
  the run ends. The language model is shown up to 63 sentences of all pages, page by page:
  the 51 the reading model surest finds a reason in and the 12 closest to the news that say
  more than the items. It gives the numbers of up to three that say why the news happened,
  and of up to two that say something new about this very news, `store.JoinsAdds`.
- **A reason** is one of those three. Each goes on alone, the best first, to the ask that
  ties it to the news and to its check, which is as strict as before. The ask no longer
  shows the story's items: beside them a small model took the cause from there. One the check refuses is not taken again, `Fact.Refused`.
- **Write is handed the two that add to the news**, word for word with their page and day,
  after the answers two sources give. The questions still find what memory keeps, but an
  answer to a question the app made of a sentence is mostly that sentence again.

The language model is still asked for questions and letters, whose work the news is, to split the user's note, for the
sentence that ties the reason to the news and its check, and for the
day of old news. The short answers are the words the reading model marks. Each of these goes one at a time, after this.

    internal/research  the turn, what is open, which page next
      internal/graph   a sentence and a question taken apart, and compared
      engine/reader    where in a sentence the answer stands
      internal/store   the pages, whole, and the facts that answered

## What was tried

100 questions of 33 stories of 28 and 29 December, on the pages research had read then,
marked by two readers told nothing. The setup was checked by an agent, the table's later
rows were not, and it is practice: these stories were known. Right is a whole answer by
one reader's marks, who read all rows.

| Who says which sentence answers | Given | Right | In part | Wrong |
| --- | ---: | ---: | ---: | ---: |
| today, what the notes of the language model tied to it | 55 | 21 | 17 | 17 |
| the reading model alone, from 0.1 sure | 85 | 13 | 17 | 55 |
| the reading model alone, from 0.5 sure | 34 | 9 | 8 | 17 |
| a letter of a small language model, from 0.5 sure | 71 | 20 | 23 | 28 |
| the same, from 0.7 sure | 60 | 20 | 20 | 20 |

A right sentence stood among the eight nearest for 28. So finding it without the language
model works about as well as its notes did, picking it does not. The letter costs one
short ask for a question, a note cost one long ask for each page. The small model stood in
for the Mac's larger one, which a cloud machine can't hold.

Questions of gaps alone left the first two stories tried with one question each. Readers
called 1 of 16 good for an empty place, 4 of 8 for a name and 36 of 83 of the language
model's. So it raises some until the gaps are better.

## The first trial, and what it changed

14 stories of 28 and 29 December were researched both ways and two blind AI readers marked
the sentences each way hands Write. Of the 14 from before both called 6 useful, of the 20
from this change 1. Only the sentences were compared, no draft was written, so it says
nothing of the drafts.

The questions were raised of the posts alone, so their answers said again what the posts
say, 14 of the 20. All 6 useful sentences stood on pages this change had opened whole. So
the questions are raised of what the pages say too, and what the items say is no answer.
That was made after looking at these 14 stories, so they can't show whether it works.

What is compared next is finished drafts, in the [Laboratory](2026-12-27-a-laboratory-in-the-app.md):
the user's own model writes the drafts of a story from both researches, and the user says
which are better, not knowing which is which.

## The second trial, and what it changed

On 30 December the user compared the finished drafts of 8 stories, written by the model of
their Mac, not knowing which research each came from. The old was better 4 times, the new
never, and 4 times there was no difference, twice since both had the same material.

What Write had been handed was read by one session and checked by nobody. The old side had
a reason for 2 of the 8, the new for none: the question why was held against the four
sentences closest to it, and those tell the news again. The sentences handed over as likely
answers told the news again twice, something general three times and older news five times.
So the reason is looked for among more sentences and by the reading model. Of 18 old
stories whose reason stood on a kept page it was among that model's first 16 for 7 and among
its first 51 for 15, which is where the 51 comes from. And what Write
is handed is picked for the news and no longer for a question. Whether that is better the
user says of other stories, the same way.

## What follows

- A run reads three times the pages, and every one of them is there for the next story.
  They take more room in the app's folder and in a report. Forget takes them after 60
  days, as before.
- A run has fewer facts in its file: only those that answer something. Write reads pages
  whole and is handed the answers, so it needs no more.
- A kept page takes about 20 KB of memory while the app runs, 5 for its text and 15 for
  its index. 15 stories of 40 pages a day are 12 MB a day, so some 700 MB after 60 days,
  and a question then takes over a second. It is fine for the first weeks and has to be
  mended before two months are kept.
- Few questions close: of 1,235 answers 46 had a second source. Most runs read all they
  may, which costs little now.
- It was wrong if drafts lose what the noted facts gave them.
