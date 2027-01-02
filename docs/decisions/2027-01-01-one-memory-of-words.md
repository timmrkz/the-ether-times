# One memory, where every word is a node

1 January 2027. The first of a chain of pull requests, which all name this record. It builds on
[sentences taken apart in Go](2026-12-29-sentences-taken-apart-in-go.md) and stands beside
[the graph of facts](2026-12-30-one-graph-asked-by-every-part.md), which goes on as it is until
something better takes its place.

## The problem

The user described on 1 January 2027 what the memory of the app is to be, and asked to have
it written down:

> We are building one reshaping memory model. It contains a fundamental information space. It
> contains a fundamental behavioral space. Articles and news poured into it. Separate words that
> effectively settle as atomic units, atomic nodes inside of the information space. Every node is
> already a bubble for itself, but the connections between those are bubbles as well. And every
> bubble is like intersected by other bubbles. And when you zoom out, you have a bigger bubble
> explaining a bigger concept or category, so that you can zoom in and out and you can follow
> bubbles in all directions. While at the same time, there are other connections between nodes
> that also mean other things.

And the lens of a story shines through both spaces, and "is actually the thing that keeps the
light in its story". They also asked why it mattered at all that sentences are cut wrongly: "We
shouldn't be worried about cuts at all if every word is just a node."

What the app has cuts first. `grammar.Facts` takes a sentence apart into who did what, and
`internal/graph/` joins those facts by the names in them. What the cut loses is lost for good.
In trials outside the app 54 of 240 lines made from such facts said something their own sentence
does not. A first try at this step laid a web over those facts. Over four weeks of pages it took
74 seconds on 4 cores of a cloud machine and held 343 MB.

## Five simulations

### 1. What can be wrong: nothing that is a guess goes in

A sentence goes in as its words in order, the marks between them too, and nothing is decided.
A word is there once. Who did what, which words belong together and what is a name come later,
as what is known of a word's place in a sentence, each with how sure it is, so a wrong one is
outweighed and never costs a word. It needs the words of `internal/grammar/`, one new name there, `Words`,
which takes nothing out: the sign of $ETH, the stop of Dec. and the number of a list stand there as words of
their own. The grammar joins or passes over those, and what it says of a word it says of the bytes it stands at,
which are the same here.

### 2. Where state lives and how long: made again or kept in a file

The posts and pages are on disk already, for 60 days, by brief. A file of the memory would be a
second copy of other people's words in their order, and every Undo, Forget and mended brief would
have to reach into it. Made from the briefs once after each start it costs 1.8 seconds, see
below, and can never be out of date. What speaks for the file is that a memory that reshapes keeps
a trace of the order the news came in. Poured brief by brief, oldest first, it gets that order again.

The store could also tell the memory of every change, in place of being asked. That is one more listener
for the store to keep, called under its lock. Asking how often a brief was written is what every other part made
of the briefs does, `store.PerBrief`, and it holds as long as everything that takes words away counts as a write.
Taking the pages of a brief away did not, and does now.

### 3. What changes together: the web, and what is poured into it

How words hang together changes with every trial. Which texts count, what a page's teaser is next to
the whole page, and what is forgotten change with what the app keeps. And the user wants two
spaces that "should look the same in principle", one of knowledge and one of actions. So the web
knows nothing of news: it is handed lines of words, and a second one can be handed something else. That is two
parts, with five names to fill it: a space, a text, pour, forget and how much is held. The rest is for reading.

### 4. Who may know about whom: under research, or in it

`research.Shelf` keeps the archive of each brief and is where a page is searched by its words. It
could keep the order too, and the memory would be one more part of it. But it is a shelf of
parts, one for each brief, 12 fields by now, and joins them anew for every story. The memory is one for
all stories, and the map of it, the light and research itself ask it. Were it in
`internal/research/`, whoever asks it would have all of research under them. `internal/memory/`
stands over research today, so research cannot ask the memory there, and the app's own package hands it over, as it
does with what is known from before.

### 5. What a test has to build: two sentences

A test of the web hands it two lines and asks what a word leads to. It needs no brief, no page and no
grammar. A test of what is poured needs a store in memory and a brief. Only that the app pours
at all needs the app. The three are three files in three packages, and none waits on anything.

## What converges

All five leave the web without a word of news in it, and 1, 3 and 5 make it a part of its
own. 2 takes the file away, and with it the only thing that could be out of date. 4 is the
only one that could do without a new part, and pays for it with every later asker.

## The decision

```
internal/lab         a step of a run of the Laboratory, so it shows
internal/memory      Information: which texts, in which order, what is forgotten
internal/bubbles     Space: words, the lines that connect them, and nothing else
internal/grammar     Words: a sentence as its words
internal/store       the posts and the pages, as they are
```

- **A word is there once,** in small letters. Whether it starts with a large one stands at its place in
  each line, since "Optimism" and "optimism" are two things.
- **A line is what connects its words.** It is whole: small words, a "not" and marks are there, and a word
  leads to each line it stands in. Headings, entries and rows of tables are lines too, none joined to the next.
- **No sentence is kept as text,** only its words in order and which text and line it is, so it can be found as it
  was written. Its words in order still tell it, so it is forgotten like a text.
- **One page is poured once,** whichever stories and briefs it is in, as it was read last. A version not half as
  long as the one before is a teaser of it and does not count. Its day is the one any version has.
- **Changes to code stay out,** and every page of an earlier brief, which a language model wrote.
- **Forgotten means gone,** words told nowhere else too. Names of people are words. Light pours the memory of a day for itself,
  looks again before each story for what came in or was forgotten, and lets all of it go once its tab is left.
- **Bubbles of several words, roles and weights are not in this step.** What was tried on the day gives no
  clean yes or no on which words settle together, so each connection is to keep how strong it is, and whoever
  reads it decides. Nothing here is on disk, so the form can change with every step.

## The light, in its rough shape

The user wants to try the whole idea before any of it goes into the app's daily work, and without a Collect or a
change to the day's brief, as they said on 1 January 2027: "so that we can see whether it actually flies or not".
So all of it is built together, kept off main, and tried in the Laboratory on briefs that went out.

- **The lens** of a story is its own words, each as strong as the story leans on it, `internal/lens/`. Light goes
  from it over every line that shares them, and a line told spends the light of its words.
- **Three layers,** as the user drew them that evening: information is the words, causation "actually comes from the
  story's lens" and holds the questions, "how much, who did it, when was it happening", and behavior is "far smaller
  and simpler", the building blocks of stepping through the information.
- **What is learned,** from the pages that came in and the stories the user sent before: which line comes next, how
  much light and news count, when it is over, and what is left out of a line. No number of steps is set.
- **A line is made by questions,** `internal/lens/ask.go`, which the user saw first on slides and said "this looks good
  to me" about. Light falls on an act. Every told word opens questions: an act those such acts are mostly told with, a
  thing what hangs on it. A question is as bright as the word that opened it, times the share of voices with that answer,
  times how the lens lies on it. The brightest is asked next, the pages answer, each voice once, and the answer opens its
  own. Under a set light nothing more is asked, and the line is over.
- **How a line is built is learned from all lines,** `internal/lens/forms.go`, and from none of a story: in which forms an
  act is told, and what a thing is hardly ever said without, a "$" without its number. So no single sentence is the template.
- **Who, what and when of one act come from one line.** Each asked of all pages by itself, 53 of 105 lines of a trial were
  broken or false, by another agent's count. More about a thing, which one and how large, may come from any page.
- **Two things that happened are one line where they share somebody,** `internal/lens/join.go`, and what another page knows
  comes first. What one did goes on with "and", and what a line ends with goes on with "who" or "which", learned from how
  all lines go on about it. Only a name is the same wherever it stands, "the protocol" only in lines that are connected, since another
  agent found 13 of 60 such lines false, mostly where two things with one word were taken for one.
- **A heading is no part of a line,** `internal/lens/heads.go`. A page is kept as one run of words, so "The short version"
  stood before its first sentence and was told as who did it. What a heading is, memory learns from all pages.
- **A headline is read as a sentence,** `internal/lens/case.go`. It Writes Every Word Large, so the grammar took it for one
  long name and the main news was often missing. Which words stand small elsewhere is learned from all lines, and what a
  headline says gets twice the light. It is no step the light learns from, so it lends its words by how the lens lies on
  it, and one far fainter than the brightest is of other news. Somebody called only "the crew" gets the name the line most connected to it gives.
- **A line with a hole is left out:** what was given is said where something is given, and "a total" says of what. So is one that leaves its own line in the middle, "give a
  node" of "give a node everything it needs".
- **The same words are one voice,** on however many sites, since copies of one report outvoted all others.
- **The light looks again,** `internal/lens/again.go`, as the user asked: "looping should be a primitive". A story was over
  once nothing left was a twentieth as bright as its first line, and all twelve of the Laboratory ended so, with 29 to 147
  things untold. Now the lens is laid on what is not told yet again, and the story goes on while there is something of it
  that says something new and brings light enough.
- **Looking again makes a story longer, not better.** Another agent read its lines without knowing which were which: of 43
  told before the lens looked again 10 were whole and worth telling, and of 62 told after it 7.
- **When, where and for how much are asked too.** An act was told only with the parts its usual form has, so lines stopped
  before their point, the commonest fault that reader found. Now those answers come from the one line that tells the rest.
  What hangs on an "if" is not told, and "reportedly" stays. The next reader, with old and new lines mixed, found 33 of 95
  good where 31 of 105 were before, and 7 false where 10 were. Most lines still lack something or are broken.
- **A line keeps the word that makes its point.** Of 58 bad lines about 38 had lost it, "access" for "physical access", since
  such a word is mostly not the story's own, so the lens hardly lies on it. Which of several a thing is now belongs to
  it, by how much the word says. So do "sold by Vaultco" and "nearly". Another agent read 144 lines told before and 120
  told after that, mixed, of three days nobody tuned on: 27 of the 120 were good where 23 of the 144 were, and 13 false where 20 were.
- **Nothing is pointed to that nobody named.** "The relief" and "these exploits" were the commonest fault left. A line with such
  a word gets the name a connected line gives, or waits until a line told has it. No agent has read these lines yet.
- **A small word behind an act is told with it,** "away" of "put its wallet away", where such a word mostly stands behind what
  it hangs on. Which words do is learned from all lines. A line that lost the word joining two things, "83 % North Korea" of
  "83 % by North Korea", is left out, and so is one that stops before the second thing given. Of 207 lines 16 changed, and each
  reads the same or better, by the builder's eye.
- **A story opens with what its headline says happened,** `news` in `own.go`, in the words memory has for it. Of 30 stories of
  16 to 22 December, drawn by lot, the web had the main news of all, and the light lay on it in 29. Most that missed it had no way
  to say it: an act was taken for a thing, a headline left out its "was", a sentence hung on no act. `mends.go` and `recast` put
  those right. By the builder's eye about 10 opened with their news before and about 22 after, and no agent read them.
- **A line with a hole is told shorter, or not at all,** `holes.go`. It is laid over the line it has the most words of, and a
  small word it can't stand without, "between January" or "fell $45" for "fell below $45", stops it. Then it asks only
  the brighter questions. Another agent had called 47 of 146 lines broken, and 20 of those are no longer told.
- **A sentence with "we" in it is read too.** It was left out whole, and "US" counted as that "us", so nearly nothing about the
  United States was told. Only a told line may have no "we". A year in common makes no two happenings one any more.
- **What is told lies in the story's bubble,** `internal/lens/belongs.go`. A story told its news and then went to others that shared
  a rare word with it: of 100 lines two readers marked, 22 were about something else. A line's bubble is its words and those of what is told right
  around it, fainter with every step, a story's is its own words, and only where the two shine on each other enough is the line told. The idea and the
  first weights are another session's, from 844 answers marked by hand, where 92 % of what it let in belonged. How bright is
  enough the app learns by itself: between what goes on with an opening and the brightest of other days. In 59 stories of 14 to 22
  December the lines about other news are nearly gone, by the builder's eye. A thin story gets shorter for it, mostly one line.
- **A story is over when its light is used up.** How much light a line has to bring beside the opening, and how long a story gets, is learned
  from the briefs sent: what nine in ten of their steps bring, and as long as nine in ten of them are, 64 to 70 words then. Before,
  a hundred words were the most. They still are where no brief sent says how long a story gets.
- **No page decides what belongs,** `ties` in `again.go`. A page is where a line was read, for its link and to check it. A
  line is connected to the lines that share its rarest words, wherever they stand, and to the two said right before and after it. How bright
  those are says how much it belongs to the story, whether the story goes on with it, which "team" is meant and when "the protocol"
  is the same one. How much a word says follows from how many stretches of twelve lines have it, so a word said again and again in
  one place still says a lot: counted by pages 572 words say little, this way 523, nearly all the same. On 18 stories of earlier days
  126 lines are told where 125 were, and they read about as well, by the builder's eye alone. What is still read by page: which
  line opens a text, as a title and to learn the order of a story from, and the days of a number.
- **A sentence is read for what its own part says,** `clear` in `own.go`. Of the 50 brightest sentences of each of 18 stories,
  900, memory told 267. 184 of the others were left out whole for one colon, one quote or a second sentence beside it, and 119
  since "trade" in "would trade" is mostly a thing. Those are read now, and "Zenbank said" stays with what Zenbank said.
- **A number tells itself by the questions a move opens,** `internal/lens/tellmove.go`, where a dashboard's number is all a story has:
  how much, since when, what whose it is is, who made it, what else happened in those days, and whether a page
  says why. Nobody wrote such a story, so the days it moved are its light. What happened in the same days is no cause, so a line says
  whether a page calls it one. The words for a move are learned from lines that say from what to what.
- **Tried and left out:** a line counts more where other pages say it too, which swapped good lines for others. The next line by weights
  learned from stories told by several sites, which ended after three lines, or, fitted to this light, went to other news
  sooner. A thin story taking in pages its light falls on and that throw it back: it found the right five of one story,
  and memory could make only one more line of them, a broken one. So what is missing is saying more of the sentences it has.
- **Light is thrown back:** a word the brightest lines of a story share gives light too, a fifth of it, though the story's
  own posts don't have it. Without it a story was over once its own words were told.
- **An act that hangs on another is a question too,** `internal/lens/clauses.go`. What something was done for, when and
  with what it came is asked of the act and answered by another act with questions of its own, "adds 14 oracles,
  extending its reach to 12 chains". Where such an act says when alone something holds, or which ones are meant, "firms
  that lack a licence", a line without it says something else, so it is told or the line is not. Blind readers had found
  that 39 % of the lines lacked something. What somebody turned down, "rejected the claim that they lost coins", is told
  as no fact.
- **An act taken for a thing is read as one.** "Scraps" in "scraps bonuses" and "plans" in "plans to move" looked like
  things to the grammar, so the news of a story was no act at all. Whether a word is mostly done is what the kept lines
  say, `acted` in `internal/lens/case.go`, and an act no other line tells that way is told the way its own line has it.
- **What stands before a sentence is not read into it.** "On December 18, 2026, Vaultco's contract was robbed" was about
  a contract on a December, and "Road to new keys, day 8: Zenbank swapped a million coins" about a road. The day is the
  day it happened, `internal/lens/mends.go`, and what stands behind a colon is read by itself where it is a whole
  sentence, `pastColon` in `internal/lens/heads.go`. Behind a name alone it stays what that one says.
- **Somebody is introduced once,** `internal/lens/names.go`, "Vaultco, a bank for robots, paid", by what most of all kept pages
  say behind the name in commas, on whatever day. A number is never what a name is.
- **The page says how much one sentence has of each line,** in any order. On four earlier days, 155 lines, 134 had all
  their words in one sentence, seen by the session that built it alone. Few facts share a name and are bright at once, so
  joining is rare still.
- **What is one thing stays whole:** the name a thing mostly has, a number with what it counts, and a list, which one line
  tells alone. A "no" is told with its act or the act is left out. What "it" is stays in its own line.
- **The first blurb** is those lines, with no language model. The writer gets it alone, to make a paragraph. The
  blurb in the articles' own sentences stood beside it until 2 January 2027. The Laboratory now shows the new memory and
  this one side by side, each alone and as the writer's paragraph, and what the user sent.
- **Two writers are compared on the same first blurb.** The Laboratory says which language model wrote a paragraph and
  shows what another made of the same blurb in a run before, each with its likeliest words, so chance is no difference.
  A run stopped is begun anew once another model is picked.
- **How faint is too faint is set by hand,** and so is how much a question keeps that the lens does not light. The user
  asked that the memory learns both in time.
- **The kinds of steps only show what was done,** `internal/lens/moves.go`. They were found in the briefs sent and named by
  hand, and choose no question yet, but for the last, to look again, which is the loop above. Kinds that join into bigger ones by
  themselves fell in a check and are not built.
- **What a site says word for word on three pages or more** is no news and is never told.
- **Bubbles of every size gather by themselves,** in `internal/gather/`, from how near words stand in the same lines and how
  often texts come back to them, with no list and no model. A name lies in one for each side it has, the hacks around an
  exchange and its airdrop. The page draws those round a story's words, one inside another, as light goes through them.
- **Light knows the side it came by.** How much of the light on a line lies on a name's other side is one of the things
  learned to go by. On 72 steps of three days it was learned each time that such a line is told less, and the next
  line was foretold no better and no worse for it. How many of a story's words share a line's bubbles was tried
  too, foretold no better and is left out.
- **A story is told from the memory as it stood that evening,** poured for it in the Laboratory from the briefs up to its
  own. The memory of today also holds what was read since: 692 of its 6,435 texts say no day, and of a page read
  again it keeps only what the page says now.
- **One kind of action, for now.** Three, to begin, to come back and to go on, with a web of chances from one to the next,
  foretold the next line a little worse than one on each of four days, 95 steps in all. A blurb has two or three
  lines, which is too few to teach three. On whole articles, in a trial of its own, three did better than one.

**What is still set by hand:** those, and some forty numbers more, each beside the code of `internal/lens/` that uses it: how
many lines are looked at and lend their connections, how alike two lines are to be one voice, how much a headline counts, what a
line may not lack. They are to be learned in time. Of the steps that choose what is told, two have no test that fails without
them: that a headline counts twice, and that light on a name's other side counts less, which is learned. Next come two
drafts from it beside two of the old way, unmarked, and memory leading research to what it does not know.

## What follows

From 2 January 2027 nothing is poured in outside the Laboratory and Light of Memory. The user wants it there alone
until it flies.

On a copy of three weeks of briefs, 10 to 30 December 2026, on 4 cores of a cloud machine, three runs: 6,435 posts and
pages, 89,180 lines and 1.6 million words, 48,176 of them different. Pouring them all takes 1.6 seconds once
and holds 29 MB, 66 MB at its
highest meanwhile. It grows: the last six days, which have the pages of research, added 1.7 MB a day, so
60 days come to about 100 MB, by multiplying and not measured.

Light and the Laboratory hold a memory of their own while they tell, about 200 MB with what was learned from it. The first
story of 28, 29 or 30 December takes 19 to 26 seconds on the same machine, one run each, 18 of 26 for learning how stories are
told and 5 for how lines are built, and the next ones half a second. Earlier days took 8 to 10, since pages are kept whole only
from the 28th on. Stop ends it within about half a second.

A lens was tried outside the app on this form, with words and sentences alone. Light that starts on one page of a story and
may go everywhere lands on the story's other pages with 4 of 100 parts of what leaves the page. Through a
lens, which lets it pass the more easily the more of a sentence the story has lit already, it is 30 of 100, over 91 stories. Another agent checked
it: plain likeness to the first page, with no light, came to about as much, so it shows that words are enough to
hold a story together, and not yet that light is needed for it.

It is wrong if the light cannot tell who did what from words and roles and needs the facts after all. Then
the web is asked by nobody and goes, and nothing has to be moved, since nothing was kept.
