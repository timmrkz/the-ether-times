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
cmd/ethertimes-app   a step of a Collect and of a research, so it shows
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
- **Forgotten means gone,** words told nowhere else too. Names of people are words.
- **Bubbles of several words, roles and weights are not in this step.** What was tried on the day gives no
  clean yes or no on which words settle together, so each connection is to keep how strong it is, and whoever
  reads it decides. Nothing here is on disk, so the form can change with every step.

## The light, in its rough shape

The user wants to try the whole idea before any of it goes into the app's daily work, and without a Collect or a
change to the day's brief, as they said on 1 January 2027: "so that we can see whether it actually flies or not".
So all of it is built together, kept off main, and tried in the Laboratory on briefs that went out.

- **The lens** of a story is its own words, each as strong as the story leans on it, `internal/lens/`. Light goes
  from it over every line that shares them, and a line told spends the light of its words.
- **The space of behavior** is a second web of the same kind. A step of a telling is poured in with the words that
  say how a thing is told and not what happened, like because, but and will, and a number.
- **What is learned,** from the pages that came in and the stories the user sent before: which line comes next, how
  much light and news count, when it is over, and what is left out of a line. No number of steps is set.
- **A line is told from the words,** not taken from an article. Light falls on an act and goes on to who did it,
  to what, how much and when, over the connections of every line the story lit. Who and what stay as bright as the act.
  Any other word gets what its head has, times the share of lines that have it there with the lens on it, times
  how many voices tell the two words together. Under a set rest the connection doesn't hold and the light ends.
- **A line keeps its say when it leaves a word out.** It lost half of it at first, so after a few words only the longest
  line was left and was told word for word: of 36 lines the user saw, 23 stood so in one text, which they were
  told only after they wondered how words alone could read so well. On four earlier days, 79 lines, it went from 43 to 29.
- **The same words are one voice,** on however many sites, since copies of one report outvoted all others.
- **The page shows how each line came about:** its longest runs of words that stand like that in one text, and where,
  looked up in the whole web afterwards and not taken from what the light says of itself.
- **What is one thing stays whole:** the parts of a name, a list, and a "no", which its line always brings along. An
  act that lost who did it, or whom it was done to, is left out. A line with another number there tells of something
  else and lends nothing more, and what "it" is stays in its own line. The order of the words is learned from the
  lines and from the sentences the user sent.
- **The first blurb** is those lines, with no language model. The writer gets it alone, to make a paragraph. Beside it
  stands the blurb in the articles' own sentences with pieces left out, to see what telling from the words is worth.
- **How the light goes from word to word is set by hand:** how much a name carries into another line, how much the lens
  adds, how many voices a connection needs, and where it stops holding. Learning it from the last 16 stories sent
  told 30 later ones no more like the user did and changed what it told from day to day.
- **Both pictures are drawn from that light:** the ways it went, how much of it arrived, and the ways that didn't hold.
  The space of behavior is drawn by its acts, the verbs of the lines the story lit, with bubbles gathered the same way as
  those of words, from what is told in one breath and with whom. Those bubbles are only drawn, the light does not go
  by them yet.
- **A number is of one thing that one did,** so it comes only from lines where whoever is told of did that
  same act, and who did it is told before how much. What a site says
  word for word on three pages or more is no news and is never told.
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

**What is still set by hand:** those, and how many lines lend their connections. Next come two
drafts from it beside two of the old way, unmarked, and memory leading research to what it does not know.

## What follows

On a copy of three weeks of briefs, 10 to 30 December 2026, on 4 cores of a cloud machine, three runs: 6,435 posts and
pages, 89,180 lines and 1.6 million words, 48,176 of them different. Pouring them all takes 1.6 seconds once
after each start of the app, beside other work of the first Collect or research, and holds 29 MB, 66 MB at its
highest meanwhile. It grows: the last six days, which have the pages of research, added 1.7 MB a day, so
60 days come to about 100 MB, by multiplying and not measured.

A lens was tried outside the app on this form, with words and sentences alone. Light that starts on one page of a story and
may go everywhere lands on the story's other pages with 4 of 100 parts of what leaves the page. Through a
lens, which lets it pass the more easily the more of a sentence the story has lit already, it is 30 of 100, over 91 stories. Another agent checked
it: plain likeness to the first page, with no light, came to about as much, so it shows that words are enough to
hold a story together, and not yet that light is needed for it.

It is wrong if the light cannot tell who did what from words and roles and needs the facts after all. Then
the web is asked by nobody and goes, and nothing has to be moved, since nothing was kept.
