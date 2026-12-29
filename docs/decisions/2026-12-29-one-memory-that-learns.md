# One memory that learns from its own choices

29 December 2026.

## The problem

The app guesses all day: whether two posts tell one event, whether a story goes
on from an earlier one, which sentence answers a question. A guess was a line
through a number, set once by a session on the briefs it had. So the app was as
good on its hundredth brief as on its first.

The user asked for "the shape of this engine" that gets "better by itself over
time, just by the app being used and briefs being sent out", and said what does
not count: "if we are not changing or moving in number space, and if we are not
training a model, then we're just tinkering with a prompt again". On 29 December
they asked for all of it at once, by three designs made apart and then brought
together, "because one point of view is not good enough here".

## Five designs

### 1. What is kept once: a web

One file of knots, sentences, stories and questions, and of threads between them,
each with a grade and the reasons for it.

- Layers: `internal/memory` over the store. Nothing under it knows it.
- Good: Undo takes one reason out, and the grade is worked out again.
- Cost: some 40,000 threads in 60 days, 5 to 10 MB written whole at every act.
- What it can't do: a dozen weights learn how to weigh, never where to look.

### 2. What changes for one reason: everything is a choice

Every guess is a choice among a few, and a small matrix for each kind, a lens over
the number space, learns from them which is close.

- Layers: a record in the store, the learning beside it.
- Good: one record for every kind, and any later idea is tried on the same
  choices in minutes.
- Cost: 131,000 numbers a lens from some 500 choices a day, chosen by the model
  that would then be asked to judge them.

### 3. What the reader sees: the writer learns

Every sent story is a lesson for the language model itself.

- Layers: a layer over the model's weights, made after Publish.
- Good: the only one that changes how a draft reads.
- What it can't do: a better writer of wrong or missing facts. The user: "it's not
  the writer's responsibility to tell the truth".

### 4. Who may know about whom: tools

Research asks tools, and learns which of them answers which question.

- Layers: one interface between research and what looks things up.
- Good: one path for every story, where dashboards' stories had one of their own.
- What it can't do: say what belongs together.

### 5. Extend what is there: the lines and the log

No new record. The lines are set again from `decisions.jsonl` after every brief.

- Layers: none new.
- Good: the least code.
- Cost: the user merged ten times and split once in nineteen days. An app that
  waits for that learns next to nothing, and they asked to be needed less.

## The decision

The record of design 2, with the reasons of design 1 as its hints, and the
weigher the app had for pages as the judge of every kind.

- **A choice**, `store.Choice`: what it is about, a few options, the hints of
  each, the best or none, how sure, and who said so. IDs and numbers only, in the
  brief's folder. What the user says stays in `decisions.jsonl` and stands over it.
- **The weigher**, `internal/weigh`, taken out of `internal/research`: a few
  weights over the hints, held to where they start. What they learned is used only
  once it does better than that start on briefs it never saw. All of them go
  through one gate, `weigh.Trial`: it has to lead by more than chance gives. The
  first kind below learns so, and since the page Memory the other two from the
  user's presses.
- **The number space stays as it is.** A lens may join as one more hint, and is
  used once it finds more on questions marked by hand.
- **Links only grow**, and a storyline is worked out from them.
- **What the weights settle themselves teaches nothing**, or the app would learn
  from its own guesses. One in ten of the pairs asked is one they are sure of, so
  they go on being held to the answers.

### The first kind: do two posts tell one event

Closeness and shared names decided it. Of 68 pairs marked by hand it found 16 of
31 that belong together and joined 16 of 37 that do not. The language model, one
plain question a pair, found 24 and joined 4.

So weights over four hints settle every pair in doubt, between 0.70 and 0.85 in
closeness, in place of the line: how close the two lie, and the words, the numbers
and the names of the headlines they share. The model is asked about the 40 pairs
of a Collect the weights are least sure of, two at a time, each once, and its
answers teach the weights. The next Collect goes on with 40 more.

What there is to say for it, one run each, of 104 answers of the model, 61 of them
of pairs marked by a session. Each day was judged by what the other days taught:

| Who settles the 61 | Right |
| --- | ---: |
| the rules of ties | 32 |
| weights with no start, taught by the other days | 45 |
| those weights, the model asked about a third, the ones in most doubt | 50 |
| the model alone | 51 |

- **That it gets better with use is not shown.** Over the start, learning from 104
  answers changed nothing: 69 of 104 as the model said, where the start had 72. So
  the start stands until what was learned does better, and the log says of every
  Collect how both did.
- **Nor that it asks less.** The weights were sure of 24 of the 104.
- More hints were tried on the same answers, the rarest name both hold, the hours
  between them, one author, their lengths. None did clearly better: 66 to 70 of 104
  with them, 67 without.

Three days were grouped again from the start, by the weights and the few answers
there were. 588 stories became 635, mostly stories of two or three matters taken
apart: a hack's from a price report, stablecoin trends from a story on narratives.
Read by a session, about 6 of the 35 splits looked at were wrong, like two posts on
one burn of tokens. The model is asked about such pairs first.

The user's own merge or split counts for five of the model's answers, and of a
merge only the pairs with one post on each side of it. Two stories left as they
were in a brief that went out teach nothing. That was built and taken out again:
nobody may have looked.

**Two groups of posts become one story where a third of their pairs are tied.**
At first any chain of ties joined them, as it had before the weights, and a pair
settled as two did not keep them apart. The first Collect on the user's Mac, the
same day, showed what that does: a digest of the day, like two of the events it
named, made one story of 19 posts on three, and the user rejected it with the
Ethereum upgrade of 7 January in it. 13 of the pairs in that story had been settled
as two events. With no pair settled, the largest story of those posts has 8.

Now the surest ties join first, a key before any likeness, and each time two groups
meet, their pairs are counted. One pair called two that is one tears nothing, since
the others outvote it: the model calls 7 of 27 so. A post with no words of its own
counts for neither side, and a key always joins. Grouped again from the start, over
eight days, by a session that read every story that came apart:

| The day's largest stories, in posts | Any chain | A third of the pairs |
| --- | ---: | ---: |
| 29 December, three events of Ethereum's | 19 | 9, 4, 2, 2 and 2 |
| 27 December, the Treasury's rule and a review by the OCC | 16 | 11, 4 and 1 |
| 26 December, the theft at Coinbase and a freeze at Bybit | 14 | 8, 5 and 1 |

A half split the posts on the 7 January upgrade in two, and a quarter joined two
events of post-quantum keys again. Of what a third takes apart, a lone alert on the
theft at Coinbase is wrong.

#### A story is grouped again

Grouping moved a story whole, so one put together wrongly stayed wrong all day and
only grew: the one of 19 posts had 23 after the next Collect, though the rule above
was in the app by then. So a story that is the app's alone is grouped again whenever
a Collect brings a new post, from the post that gave its headline and any the user
bookmarked. What still ties to that comes back, and the rest goes where it belongs.
The story keeps its ID and its state, so one rejected for its headline stays rejected
with that event, and the news it had swallowed is a story again. The app may then
queue that or take it into the brief by itself.

**A story somebody worked on stays whole:** in the brief, whoever took it in, done,
merged, split, connected or taken out by hand, noted, with a headline chosen, a link
put right or words typed, researched, drafted, or parted by the judge. An act taken
back counts too, since Redo needs the posts it was about. Past news stays, and so does
every story when the posts were not measured or the pairs in doubt not settled, since
then nothing says that it is wrong.

**What was said of its posts comes along with a queued story.** Answers are kept with
the brief they were given in, and a pair inside a story was never looked at again, so
nobody missed them. Now the answers of the model and the presses of the user on
Memory are read from the briefs the story waited in as well.

**Tried on the briefs of 22 to 29 December,** the posts of each day in five Collects by
their time, by the session that built it. Another agent checked the setup and calls it
sound one way: it could have failed the idea, and a pass holds only for what it tried,
stories nobody worked on. Counted are the pairs of posts grouped otherwise than when
the day is grouped at once, which says whether the order matters and not whether a
story is right:

| Day | Pairs before | Pairs with this | Posts that left a story |
| --- | ---: | ---: | ---: |
| 22 December | 12 | 0 | 4 |
| 23 December | 17 | 0 | 3 |
| 24 December | 454 | 0 | 20 |
| 25 December | 20 | 0 | 7 |
| 26 December | 8 | 0 | 6 |
| 27 December | 10 | 0 | 2 |
| 28 December | 0 | 0 | 0 |
| 29 December | 4 | 0 | 1 |

That it comes to 0 is close to given, since starting again from one post is nearly
grouping at once. In four other orders the checker tried, 6 to 38 pairs were left over
the eight days. So for a story nobody worked on the order hardly matters, and a rule or
a lesson the app gets later puts right what it grouped before. For the others it still
does, those worked on or with a number of a dashboard: by the end of a day that is 98
of 377 stories of several posts.

Grouped once more with nothing new and the same answers, no post moves. When the model
answers more pairs meanwhile, some do: in a try with 40 more answers a Collect, partly
made up, 15 posts over the eight days.

Over the 40 Collects 2,008 stories were new or changed, so judged, where it was 1,993.
The pairs in doubt went from 2,428 to 3,684, and in the same try the model was asked
1,113 times where it was 1,102, since 40 a Collect is the most.

That the stories are right is another question: 39 posts of 24 December are one story
either way.

### The second kind: what a story goes on from

Research had likeness and a shared name to say it. On the user's 36 answers that
found 13 of 29 and was right on 20, and the language model's links found 24 and
were right on 27. So each story researched is asked of once, right before it is
written: which of the six closest earlier stories does it go on from, or none.
Nobody presses anything. A new story is held against every story of a storyline,
so each link lets the next one be placed where likeness to the last chapter
would not. What the user connected or took out stands over both, one home for both,
`Data.Connected`.

- **Only an answer the model is 90 % sure of counts,** of a story and of none alike.
  Any other leaves the word to likeness and the shared name, and the story is asked
  of again.
- **Today does not show these links.** Four of the seven pairs that do not go on
  were let in, where likeness let in none, and the user wants what Today shows to be
  "right before it is complete". They serve the sentence below. The line of research
  shows what likeness or a page ties, as before.

### The third kind: what a reader needs from before

Links alone changed no draft: since [a story is written from its
pages](2026-12-28-a-story-is-written-from-its-pages.md), Write reads no earlier
story. A rule for what to hand on was not found. The closest sentence repeats the
news, and the one closest to a question answers another one.

So the model picks, out of the four closest sentences found along the storyline,
the one the reader needs, or none. It goes to Write and to the fact check word for
word, with its page and its day, after the pages of the news and as the first to
give way. The line for how sure the model has to be, 0.6, was set after looking at ten
stories.

The stories read for it are those the new one is linked to, then the closest of the
storyline, five in all. Never offered is what the story's own pages say already, and
a sentence of a page that does not name whom its own story is about and whom the new
one is about. The second half came from the review: "The team had to outbid the
attacker twice" says of nobody who that was, and Write gave it to the wrong one.
A sentence whose every amount the news gives already is left out in Go, since the
model picked one though it was told not to.

It comes seldom. Of 57 stories of 25 to 28 December 20 were linked, 13 of
them rightly as a session read them and 4 wrongly, and 7 got a sentence, one of them
that amount told again. No wrong link got one: the page never named whom the story
is about. Seven earlier stories had no research, and before 23 December the user's app
kept no pages, so there the sentence has to name them by itself. Both pass with time.

Once the user takes the earlier story out, the next Write goes without its sentence.

### What may teach and what may not

Four objections of the sessions that designed the other parts, all taken:

- **"It stands" is no lesson.** A draft left alone may be one nobody read. What
  counts is an act: a merge, a split, a connection, a story taken out.
- **The right and the wrong of a lesson come out of the same draw.** Weights taught
  with wrong ones picked for being close learned that close is bad.
- **A story's own pages come first.** Of 45 open questions 8 were answered there and
  2 more anywhere else in the app.
- **"Nobody has said" is an answer,** and not the same as none of these.

A lens over the number space, design 2's own idea, was tried on 722 answered
questions and found a right sentence for 13 of 76 where closeness has 32. It
stays out until it has better lessons.

## What it costs

A Collect asks 40 short questions at most, two at a time, beside the usual 77 s. On
the user's Mac they took 21.6, 22.5 and 22.0 s in three Collects of 29 December, 1.09 s
a question, and 0.66 s of that went into writing an answer of one word: the mark of a
thought the model may not think, a fence, an object and white space, 20 tokens in all.
Now the answer is the word alone, `Question.Choices` with no schema, 5 tokens. What a
Collect takes now is read from the user's next report.

The word answers as the object did, on 248 pairs of the user's posts asked of the same
model in a cloud session. 77 of them were close, and only those moved: 7 with the word, 5
when the old form was asked twice. Of the 68 a session had marked 59 were right, 57
before. All 7 went from yes to no, so it may join a little less, which the share of yes
in the next reports will say.

**Still open: 2 tokens,** with thinking switched off in the template too. 13 of 148 pairs
moved, more than the 7 allowed beforehand, so it is not shown to be as good. It is not
shown to be worse either: 7 of them turned right, 4 wrong and 2 nobody could say.

Each story researched costs two short questions more, about 2 s of the usual 337 s,
which is reckoned.

**It costs little more after a year than after two months, and nothing is thrown
away.** The app learns from the newest 60 briefs, `store.LessonBriefs`, and keeps the
choices of every older one, as the user asked on 30 December 2026, for a way of learning
nobody thought of yet. Only the links between stories are asked of all of them, and
`Store.Links` reads each brief's once a run of the app. The presses are read once a call,
`memory.Settled`. `BenchmarkWhatWasChosen`, in a cloud session, the middle of five runs,
on briefs with as many choices as the user's of 29 December:

| What is read | Briefs | Before (ms) | After (ms) | Change |
| --- | ---: | ---: | ---: | --- |
| for one story's research | 60 | 393 | 217 | 45 % faster, ± 5 % |
| for one story's research | 365 | 1177 | 248 | 79 % faster, ± 5 % |
| to settle one Collect's posts | 60 | 581 | 460 | 21 % faster, ± 5 % |
| to settle one Collect's posts | 365 | 1124 | 456 | 59 % faster, ± 1 % |

The first of them after the app starts reads the links of every brief, 282 ms more with
365 briefs, once.

## What is not proven

- The pairs were marked by a session, not by the user.
- Whether fewer wrong joins make better drafts was not measured, nor whether the
  sentence from before does.
- The model teaches the weights its own mistakes. Only the user's merges and
  splits, and pages of a later day, put those right.
