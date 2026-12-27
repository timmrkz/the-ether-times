# Research learns which pages pay off

25 December 2026, for the user, who asked that day how research can get
better at "finding the better places to look for any given question", since
it felt like "trial and error, and there is no learning involved". Of two
ways shown to them they picked the one where links are compared with the
news and the app works out by itself what pays. It replaces one part of
[research searches the archive](2026-12-16-research-searches-the-archive.md):
that the archive is asked only once a question has no link left.

## The problem

Research reads up to 16 pages a story. Which ones was decided by the kind
of site alone, `rank` in `internal/research/state.go`: a repository before
a forum, a forum before a blog, any news site last. Measured on the user's
report of 24 December 2026, 129 stories researched:

- Of 961 pages research chose for stories in a brief, 430 gave nothing: 295
  held no fact, 70 were other news, 65 could not be opened. 114 gave a fact
  the wording that went out tells and the story's own items do not.
- Of two pages read in one turn, one that paid off so and one that did not,
  the rule had put the better one first about half the time. A coin does
  the same.
- A page of the app's own archive paid off about twice as often as a link
  followed, and was looked for last.
- Sites that refused the app were asked again for every story. Of 22 asks
  after two refusals in a row, 21 failed again.
- A page read did not say how it was found, so no report could show what
  finds good pages.

## Five simulations

### 1. Points written by hand

The principle: the simplest thing that works. The measured shares of each
form of page become a table in the code, and a session measures them again
from a report.

- Layers: none new. A table in `internal/research/`.
- Crosses: nothing.
- Next changes: a new kind of site waits for a session to measure it.
- Cost: the smallest. It learns only when somebody asks for it, which is
  what the user did not pick.

### 2. A ledger of sites and forms

The principle: where state lives. A file counts for every site and form
how many pages were read and paid, and each research adds to it.

- Layers: a new home in the app's folder, `store` its writer.
- Crosses: 4 names, the file, its row, its writer and its reader.
- Next changes: whether a page paid is known only once the brief went out,
  so publishing would write to it too. A story taken back, a draft worded
  again or a brief removed has to take its counts back.
- Cost: a second copy of what the briefs hold, which drifts from them.

### 3. Read from the briefs, every time

The principle: one source of truth. The briefs hold every page read, every
fact with its page, and the wording that ran. What pays is worked out from
the last 20 of them as a run starts.

- Layers: none new. `research.Shelf` holds a part of each brief already and
  makes it again when the brief was written.
- Crosses: 1 type, `Learned`, from the shelf to the run.
- Next changes: another way of counting is one function, and it counts the
  briefs there are at once, with no numbers to move over.
- Cost: a few milliseconds a brief, once after each write.

### 4. The model judges the links

The principle: who knows best. The language model is asked which of the
links tell more about the news.

- Layers: none new, one more ask before each turn.
- Crosses: nothing.
- Next changes: a prompt nobody can count on, tried again with every model.
- Cost: an ask of a few seconds a turn, and the model picks links from a
  page already, which is what was measured above.

### 5. A model of its own, trained on the log

The principle: learn the whole choice. Every page with what it came to
trains a small ranker, outside the app.

- Layers: a tool of its own, and a file of weights the app reads.
- Crosses: the weights, their version and the inputs both sides compute.
- Next changes: every new input trains it again.
- Cost: training on the log is not for version 1, see the decision log
  rules in CLAUDE.md, and 114 pages that paid are too few to train on.

## What converges

- What pays is read from the wording that went out, in 1, 2, 3 and 5. A
  fact kept in the file is no measure, most are never told.
- A page has to say how it was found, in all five.
- Only 2 keeps a second copy. The briefs hold it all, in 1, 3 and 5.
- How close a link is to the news is worked out for each story, in 3, 4
  and 5, and cannot be learned as a count.

Three things were tried on the report and left out, since they changed
nothing: points by the kind of question, points by single site, and more
than about 20 stories of history.

## The decision

Read from the briefs, 3, with the closeness by meaning, and with the small
ranker of 5 trained inside the app from those same briefs.

The closeness was first built on the embedding model that groups the
stories, held against the headline alone. Counted within one turn it was
level with the words a link shares with the headline, so it was taken out
again to save about 1 GB. The user said the same evening that this was no
learning, and compared "not even on a semantic level". Counted over all
pages of a story, 979 pairs in place of 173, and held against the story's
open questions too, meaning puts the better page first 75 times in 100 and
the words 68. So it is back.

A ranker that trains itself was asked for in the same words. It reads the
briefs, never the decision log, whose training stays outside the app. It
gained nothing yet, see What follows, so it is used only while it proves
itself on pages it was not trained on.

- `research`, layer 3, weighs a lead by five things, `state.worth`: how
  close it is in meaning to the story's news, how close to the open question
  about the story it is closest to, how many words of the news it shares,
  how often pages of its form paid off, and how many links it lies from the
  story's items.
  - What is compared is the link's address, with the page's title when the
    app has it, or for an address that says little, a post's, with what the
    page says around the link. That is never written.
  - The questions of Settings are asked of every story, so they tell no page
    from another and are not compared.
  - Without the embedding model the shared words stand in for the meaning.
  - What each of the five is worth starts at `startWeights` and is learned
    from the pages of the last 20 briefs, `train`, a logistic regression held
    to where it started. Each brief is judged by what the others taught,
    `Trial`, and the learned weights are used only while they are ahead on
    200 pairs or more, by 1.6 times what they differ by from story to story.
    A lead of 1 pair in 100, the rule at first, switched them on by chance
    for the briefs of 20 and 21 December in the replay, and off again after.
  - What a page was weighed by says which way its numbers were made,
    `weighedWay`, so those of another model or wording teach nothing.
  - The embedding model is held from the first text of a run to its end,
    `Editor.Asking`. Everyone who needs it at the same time, two researches
    or a Collect beside one, shares the one server the engine runs,
    `modelHost.embed`. So with two researches going it may still run beside
    the first one's drafts.
  - The user's note, what an earlier brief said, a dashboard's numbers, the
    news of the day a number broke, and a page searched for on the web stay
    before the rest, and the story's own items fill the first turn, as they
    did. Each later turn reads one more of them at most while links wait.
  - The archive is asked for the story's headline before the first turn and
    for the questions of Settings after it. Its pages take their turn with
    the links, by the same weights. A question of the story alone, its
    note's above all, is looked for there as
    [the note steers research](2026-12-25-the-note-steers-research-and-drafts.md)
    has it, built the same day: the model picks among the pages while links
    are left, and they go first. Two pages by words alone would mostly share
    a name with it.
- `Shelf.For` gives `Learned` beside the archive: the forms and the weights
  of the last 20 briefs, `store.ProbationBriefs`, and the sites left alone. It keeps
  nothing on the disk, so it is learned again as soon as a brief is written.
  - A story counts once the user took it in: its brief went out with it, or
    they marked it done. The brief still open teaches only the refusals.
  - A page paid off when the wording that ran tells a number or two terms
    of its fact that neither the headline nor the items state,
    `stories.Brought`, the rule `Reached` counts answers by.
  - A site is left alone when its last two asks were refused, a 401, a 403,
    a 451 or the 202 of a check for robots. Only the page reader says so,
    `sources.ErrRefused`, since the same answer of GitHub's or X's API is
    about a key or one post. A page read from the app's own copy after a
    refusal counts as one, and so does a check for robots in the page's
    place, see below. Five days after the last
    refusal it is asked again, as the user chose the same day over 20
    briefs, and one more refusal leaves it alone for another five.
    The story's own item, a link in the note and a page the app has are
    read whatever the site did.
- `store`, layer 4, keeps on each page read its lead, how it was found and
  from where, and the question it was read for, `Read.Lead`, and what it was
  weighed by, `Read.Weighed`. The weights learn from pages that have it, so
  they start with the first brief researched by this build.

### Beside what cuts wasted time

[Research spends no time on paywalls](2026-12-15-research-on-a-story.md) was
built the same day, and the two meet in three places:

- **Which site is left alone.** Within a run a site that lets nobody in
  waits at the back, whatever the reason, `state.back`. Over the runs only
  one that refuses the app is left alone. A paywall or a login is of one page,
  others of its site may be free, and finding one costs a look and no turn of
  the model, so it leaves no site alone.
- **What a page nobody could read teaches.** Nothing: the next link takes its
  place in the turn, so it says nothing of what its like are worth. Before it
  counted as a page that paid nothing.
- **Which link takes the place.** The next one by the same weights. The links
  of a post with no words bring along what it says around them.

Nothing of it is on screen. The log says how many of the pages research
chose paid off in each brief, and how often the learned weights and the ones
at the start chose right, once whenever that changed.

## What follows

- Tried on the same report with the code as built, each brief with only
  what the ones before it taught, 859 pages of 70 stories. Of two pages of
  one story the better one is put first 75 times in 100, 49 by the old rule
  and 68 by shared words: 26 more than the old rule, 19 to 34 with 90 %
  certainty, and 7 more than the words, 1 to 12. Within one turn, 173 pairs,
  it is 69, 47 and 66, too few to tell meaning from words.
- Beside what cuts wasted time, without the pages Go now tells hold nothing
  and those nobody could read, 713 pages of 68 stories and 791 pairs, it is
  71 in 100, 48 by the old rule and 65 by shared words: 23 more than the old
  rule, 14 to 31, and 6 more than the words, 1 less to 12 more. So part of
  what each of the two gains is the same, and meaning against words is no
  longer certain.
- The third of a story's pages it puts first paid off 18 times in 100, and
  the third it puts last 4 times. By the old rule that was 13 and 7.
- The questions were read as the runs ended with them, some of them raised by
  the pages counted here. With only those known before each page was read it
  is 74 in 100 in place of 75, as a reviewer measured. The start was picked on
  these same pages, so the gain may be smaller on new ones.
- How often pages of a form paid off brings nothing either, 75 in 100 without
  it and with it. What learns and pays today is the list of sites that
  refuse, which would have saved 19 of the 22 asks after two refusals.
- The learned weights chose as well as the start and no better, 74 against 74.
  Started from nothing they rose from 66 after 5 stories to 72 after 40, so
  there is something to learn. By the end they held closeness to a question
  worth twice as much as closeness to the news.
- Only pages research had opened could be counted, so what it gains from
  one it never opened is not known.
- A page at the source is no longer read first for what it is: of the
  third put first, 52 in 100 were repositories, specifications, forums and
  dashboards, and now 34. They paid off 8 times in 100 and all others 12.
  Whether that leaves more questions open is in the log, beside the share
  that pays.
- What the briefs teach takes about 10 ms a brief once after each write, and
  the weights 10 ms as a run starts. The embedding model takes 0.7 s to start
  on the user's Mac and was asked for 100 longer texts in 1 to 2 s, so a
  research of about 220 s takes 2 to 4 s more. That is reasoned from their
  log, not measured.
- Runs read hardly more pages: of 93 in the log, two ended since no link
  was left.
- It was wrong if the share that pays in the log, about 1 in 10 before, is
  no higher after ten briefs.

## Later: a turn needs a link worth it

26 December 2026. A run took its fourth turn whenever a question
was open and a link was left, however little that link promised. The user had
turned down three turns for every story, since research then finds less. So
the links say when to stop, not a number of turns.

- **The chance of a link.** What a link is weighed by says how likely its
  page is to pay off, `state.chance`, once it is known how often any page
  does, `startUsual`, or `Learned.Usual` beside learned weights. The 694
  pages it was fitted to, put in eight groups by their chance: told 3 in 100
  paid 2, told 5 paid 11, 7 paid 7, 9 paid 9, 12 paid 13, 15 paid 16, 21
  paid 21, and 33 paid 26.
- **The rule.** After its first turn a run takes another only where the best
  link of it has a chance of 4 in 100 or more, `turnLeast`. With none it does
  what it does without a link: it asks the archive and the web, and ends
  where they have nothing.
- **A turn that was to explore does not end a run** while a link worth a turn
  is left. It reads that one instead, `state.worthy`.
- **What is read however far it looks:** what the story was handed, what was
  searched for, what may answer an open question of the user's note, and any
  link the embedding model did not compare. Research pressed again always
  takes a turn.

Counted on the 73 stories researched from 16 to 25 December 2026, whose
wordings told a fact of 92 of the pages research chose:

| Pages read | Least chance | Turns left out | Pages that paid, lost | Facts lost |
| --- | ---: | ---: | ---: | ---: |
| in the order they were | 3 in 100 | 0 of 240 | 0 of 92 | 0 of 1982 |
| in the order they were | 4 in 100 | 2 of 240 | 0 of 92 | 6 of 1982 |
| in the order they were | 5 in 100 | 8 of 240 | 0 of 92 | 50 of 1982 |
| the best first | 3 in 100 | 13 of 255 | 2 of 92 | 47 of 1982 |
| the best first | 4 in 100 | 29 of 255 | 2 of 92 | 131 of 1982 |
| the best first | 5 in 100 | 46 of 255 | 5 of 92 | 197 of 1982 |

Research has read the best links first only since the evening of 25
December, so the lower rows are nearer to it now. 4 in 100 leaves out twice
the turns of 3 and loses no more pages that paid. At 5 it is 5 of them, and
the user had turned down what finds less. A turn took 21 seconds at the end of
a run, on the 11 runs of the report of 25 December.

The count leaves out what keeps a turn: a page of the story's own, and one
the archive or the web gives as a run is about to end, which 5 of 13 runs of
that report got. So fewer turns are saved than it says.

The number was picked on the pages it was counted on. The log says the
chance of each turn's best link, `chance`, whether it held one read whatever
its chance, `always`, and the chance a run stopped at, `left_chance`, so a report shows whether turns just above it pay.

## Later: three turns, not four

27 December 2026. The user had turned down three turns for every story
before. They chose them now, over two and over four, once it was counted what
the last turns bring.

- On 40 stories sent from 21 to 25 December, 383 numbers and names stood in
  the drafts or the brief. The posts themselves held 75 in 100 of them. Turns
  1 to 4 brought 8, 4, 3 and 1 in 100 first, and the fourth read the most
  pages, 220.
- In 8 runs of 26 December turns 3 and 4 were 27 % of a research's work.
- What the last two turns were for stays: the archive and the place that
  would state an answer are asked before the second turn, and the web before
  the third, so a run follows links alone for one turn less.
- It was wrong if questions of the user's notes stay open more often in the
  log, `note_unanswered`, than the week before.
