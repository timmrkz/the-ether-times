# The news of a story is settled once

28 December 2026. It builds on
[a story is written from its start and its pages](2026-12-28-a-story-is-written-from-its-pages.md).

## The problem

The user, that evening: "how are you going to address those two next issues
fundamentally so that the changes here actually last?" And: "What we do not want to
do is more tinkering. We want structural ideas and changes".

The two issues were what the first record left. Seven new stories of that evening
had 28 drafts, read by one reader who was told nothing of the change and by the
builder:

- **11 of the 28 did not tell the main news of their story.** All four that both
  readers called false were among those 11.
- **8 of the 11 told what a page of another event says**: one that is not about the
  news, or was written weeks before it. Of the 13 pages picked for six stories five
  did not tell the news and two told it as a plan, 17 and 26 days before.

The cause of both is one. Three steps each had an idea of their own of what the news
was, and none knew the others':

| Step | Its news |
| --- | --- |
| research | the core, a sentence the model wrote at the first sorting |
| the choice of pages | the middle of what all items of the story say, and a page near its subject passed |
| Write | another core, which the model wrote before the drafts |

And the format itself led away from it. No two drafts were to share an opening, and
each was to open on what its angle puts first, so only the one on what happened
opened on the news.

## What was measured

With the embedding model the app uses, on the pages and drafts of that evening, one
run. The question put to it is the one grouping asks of items, whether two texts
report the same event, in place of how near two texts lie in subject.

- **It parts the pages.** In five stories those that tell the news lay at 0.82 to
  0.97, and those of another event at the same project at 0.69 and below. At 0.75, the
  line the app already takes for news told again, the five wrong pages go and the
  other eight stay. The two old plans pass it, and go by their day.
- **It parts the drafts, less sharply.** At the same line it finds 7 of the 11 drafts
  that miss the news, and none of the 17 that tell it.
- **It is no check for what is false.** Of the 28 drafts it would have left out 2 that
  were false, 2 that were loose and 3 that were right, by the fresh reader's marks. Of
  the 3 drafts that reader was sure are false 2 would still be shown.
- **All of these drafts were written the old way.** None has been written the new way
  yet, since a cloud session has no language model.
- **Of 40 drafts the user sent** from 23 to 27 December five lie below the line, most
  of them ones their note had steered away from the headline.

## Five simulations

### 1. Who may know about whom: the judge names the news

The judge reads every item first, so it could write the sentence everybody uses.

- Layers: `internal/stories` alone, a field more on the story.
- What moves: the judge's answer, and every story judged before has none.
- Next changes: a story that changes its items has to be judged for its sentence.
- Cost: a sentence the model wrote stands over everything again, and one mistake in
  it is in every draft.

### 2. What changes together: one core, passed on

Research's core is handed to the choice of pages and to Write, so there is one.

- Layers: as now, Write reads one field more of `store.Research`.
- What moves: little.
- Next changes: a Write with no research has no core, so it keeps its own beside it.
- Cost: two ways again, and the one sentence is the model's.

### 3. Where state lives and how long: the news is worked out, never kept

A function of the story and its items says the news: the title of the item that heads
it, or what its post opens on.

- Layers: a function of `internal/stories`. Research, above it, calls it.
- What moves: no field and no file. The headline on Today already says which item
  heads a story, so what the user sees and what the drafts tell are one.
- Next changes: a story whose biggest event changes has another headline, and with it
  another news, with nothing to bring up to date.
- Cost: it is as good as its source. A thread that opens on something else than its
  news gives a poor sentence.

### 4. What runs together: the pages vote

The news is what most pages of the day repeat.

- Layers: `internal/research`, once the pages are read.
- What moves: the news is known late, after research has looked for it.
- Next changes: Write without research has no vote.
- Cost: pages repeat the background too. For a story on Turkey's new rule the vote
  would have been an older list of the OECD.

### 5. What a test has to build: the drafts are judged after

Drafts are written as before, and a check drops those off the news.

- Layers: `internal/stories`, between the drafts and the fact check.
- What moves: one step.
- Next changes: none to what is written, so 11 of 28 are still written wrong.
- Cost: the user gets fewer drafts where they could have had right ones.

### 6. What the model may write: it points, and Go copies

The five were worked through first, and the third was built. The review ran it over
the stories of five days: of 23 headed by a post with no title, three opened on what
led up to the news and one, a bare link, on nothing. A post says its news in its
fourth sentence as often as in its first. So a sixth, by the way research keeps facts:
the lines a story is told from are numbered, and the model names one.

- Layers: one function of `internal/stories`, `Settle`, before research and before the
  drafts.
- What moves: one small ask a story, about 450 tokens to read and one number to
  answer. The story keeps the line and the items it was picked from.
- Next changes: a story that gains an item is settled again, and so is one whose
  biggest event becomes another.
- Cost: the model may point at the wrong line. It cannot make one up.

On the four stories the third got wrong the right line stands among those numbered.
Whether the model picks it was not tried, for want of a model.

## What converges

- **One sentence for all steps**, in 1, 2, 3 and 6.
- **A sentence somebody wrote**, in 3, 4 and 6. The model's own were what was wrong
  before Write too, see the first record.
- **Known before anything is read or written**, in 1, 3 and 6.
- 5 alone mends nothing, but behind the others it catches what the writer still gets
  wrong.

## The decision

The sixth, with the third for where the model gives no line, and the check of the
fifth behind it.

```
internal/stories/news.go    Settle has the model point, News says it, newsCloseness how close a text tells it, onNews which drafts are shown
internal/stories/pages.go   Nearest, which pages tell it
internal/stories/draft.go   every asking for drafts holds it, word for word
internal/research/          its core, and every ask that names the news, is News
internal/store/             Story.News and Story.NewsOf
```

- **The news** is a title or a sentence of the items the story tells, a title of the
  findings of its place where it is told from a dashboard's numbers, or the user's own
  headline, else their note. Where the model gives no line it is what the item that
  heads the story says first. The model writes no core any more, in research or before
  the drafts.
- **Of a story of numbers the model picks which one**, once for all drafts. That is
  what the user asked for on 19 December: whether a newer number is told "has to be
  figured out on a case-by-case basis". Each draft picked for itself before.
- **A page is read whole only if it tells that news**, by grouping's question at
  0.75, and was not written more than five days before the story began. What came
  before reaches the drafts the way the pages of the news tell it. Pages the user's
  note links to are read however far they lie, as before.
- **Pages and drafts are held to the whole items**, not to the one line. A line says
  less than a page that tells the same: of 136 drafts of news 49 tell an item of their
  story and lie under the line to its first sentence.
- **Every draft opens on the news** in words of its own, and then answers its angle, a
  question the news raises. So drafts may share the first sentence, and are compared
  from the second on.
- **A draft that tells something else is not shown**, and none is asked for in its
  place, so a story may have fewer drafts than Settings asks. The closest stays where
  all are off. Where the user wrote a note, it says what the story is and none is left
  out.
- **One line for both**, `tellsFrom`, the one news of a recent brief is told by. No
  number was fitted to the stories above.

## What was turned down before

[Research on a story](2026-12-15-research-on-a-story.md) dropped taking the core from
the items "since a wire's headline is no sentence a draft can stand on". That was when
the drafts were written from the core and the facts. Now they are written from the
whole pages, and the line only says which news in them is the story's. And it is picked
among all lines, so a wire's headline gives way to one that says more.

## What was not taken

- **To ask again for a draft that was left out.** It is slower, and the writer would
  read the same sources.
- **To hold a draft to the headline alone.** It finds two more of the 11, and leaves
  out drafts of other stories that tell a post of the story itself.
- **Words shared with the headline** in place of the embedding model. Pages that tell
  the news in other words share a fifth of them.
- **To let the judge point**, as the review proposed. It reads the start of each item,
  and every story of a Collect, while about ten a day are drafted.

## What follows

- **As fast, by reasoning.** A drafting writes about 120 tokens less, some 3 s on the
  user's Mac, and asks the embedding model once more, about 1 s, and the
  model for the line once a story, about 1 s. The choice of pages no longer measures
  every item of the brief.
- **Not mended**: two of the six false drafts had the right news with one word too
  strong. The fact check still finds little.
- **Weak evidence**: seven stories, one evening, one run.
- **When it is wrong.** On the user's next new stories, at least 28 drafts read by
  somebody told nothing, at most 2 of 28 may miss the news and none may tell an older
  event as the story. If more do, this idea is wrong and is not patched. The log says
  `off_news` and `news_unmeasured` for each drafting.

## Since 29 December 2026: the story is fixed, the side is free

The line above was tried on the user's next eight stories, 30 drafts, read by
somebody told nothing. It did not hold: 5 missed the news and 3 told an older event
as new. On hearing it the user said the line itself was wrong: "the idea of the
various drafts in the first place was to allow the drafts to tell different sides of
the story, because it's not always 100% clear what the main story even is", and
"there's no right or wrong here, really, unless a draft is just factually false".

What they sent says the same. Of 110 stories with a side known, 62 went out on what
happened and 48 on another side. And one draft at least told the main news in all 15
stories read on the two days, before this change and with it.

- **Kept:** one sentence is the news, and it says which pages are read and which
  story the drafts are of.
- **Changed:** only the draft of what happened opens on it. Every other opens on what
  its angle asks. All four drafts of a story had opened on the same sentence.
- **Changed:** a draft is held to what the items and the pages that tell the news open
  on, not to the items alone. Of the 28 drafts of 28 December the items alone hid seven,
  three of them right. With the pages it is one. Two of the six that are back say
  something false, so this check guards even less against what is false.
- **Counted from now on:** drafts that say something false or mix facts, an older event
  told as new, and whether one draft of a story tells its main news.
