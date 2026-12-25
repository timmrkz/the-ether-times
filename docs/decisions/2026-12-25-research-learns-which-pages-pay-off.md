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

Read from the briefs, 3, with the closeness from the words a link shares
with the news.

The closeness was built twice, on the embedding model that groups the
stories first. On the report below the two are level, 66 times in 100 each,
the model 1 less, 7 less to 6 more. On the 31 stories since 21 December the
model did better, 74 against 67, on 74 pairs, too few to build on. The
words need no server. The model would have held about 1 GB beside the
language model for as long as a story is researched, on a Mac of 32 GB. It
is worth trying again once reports say more.

- `research`, layer 3, weighs a lead by three things, `state.worth`: how
  often pages of its form paid off, how close it is to the story's news,
  and how many links it lies from the story's items.
  - The closeness is how many words of the headline stand in the link's
    address, up to three. An address that says little, a post's, is read
    with what the page says around the link, or its title when the app has
    the page. What a page says around a link is never written.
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
- `Shelf.For` gives `Learned` beside the archive: the forms of the last 20
  briefs, `store.ProbationBriefs`, and the sites left alone. It keeps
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
    refusal counts as one. Nothing turns it back on: 20
    briefs later the refusals are out of the window, and it is asked again.
    The story's own item, a link in the note and a page the app has are
    read whatever the site did.
- `store`, layer 4, keeps on each page read its lead, how it was found and
  from where, and the question it was read for, `Read.Lead`.

Nothing of it is on screen. The log says how many of the pages research
chose paid off in each brief, once whenever that changed.

## What follows

- Tried on the same report with the code as built, each brief with only
  what the ones before it taught, 859 pages of 70 stories: of two pages in
  one turn the better one is put first 66 times in 100, and 47 by the old
  rule, 19 more, 10 to 28 with 90 % certainty. The third of a story's pages
  it puts first paid off 18 times in 100, and the third it puts last 4
  times. By the old rule that was 13 and 7. How much each word and each
  link away count was picked on these same pages, so the gain may be a
  little smaller on new ones.
- Nearly all of that comes from the comparison. The learned forms alone
  neither helped nor hurt yet, 1 less, 4 less to 2 more, since a brief
  teaches from about 90 pages. They cost nothing, and the log shows whether
  that changes.
- Only pages research had opened could be counted, so what it gains from
  one it never opened is not known.
- A page at the source is no longer read first for what it is: of the
  third put first, 52 in 100 were repositories, specifications, forums and
  dashboards, and now 32. They paid off 8 times in 100 and all others 12.
  Whether that leaves more questions open is in the log, beside the share
  that pays.
- Weighing 100 links takes about 1 ms. What the briefs teach is about
  10 ms a brief, once after each write.
- Runs read hardly more pages: of 93 in the log, two ended since no link
  was left.
- It was wrong if the share that pays in the log, about 1 in 10 before, is
  no higher after ten briefs.
