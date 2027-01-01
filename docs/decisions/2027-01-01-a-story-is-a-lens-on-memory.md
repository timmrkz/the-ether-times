# A story is a lens on memory

1 January 2027. The first of a chain of pull requests, which all name this record. It builds on [the graph](2026-12-30-one-graph-asked-by-every-part.md) and on
[sentences taken apart in Go](2026-12-29-sentences-taken-apart-in-go.md).

## The problem

The user asked on 1 January 2027 to "slowly transition over into actually implementing
this into a POC inside of the app with a chain of pull requests". "This" is the memory
they worked out with several sessions the days before, in their words of that day:

- A story is a lens. It rewrites nothing, and looks at memory only for itself.
- Light runs from the story over the bridges between things, in all directions at once,
  and a bridge wears out by being crossed, so it ends by itself.
- What the light tells is a first blurb of memory's own facts, not the sentences of the
  sources put together. The writer polishes it.
- It is judged by using it: "we can keep 2 drafts of the old way and generate 2 drafts of
  the new way", "like a blind test for me while I use the app", by what they drag, click
  and choose.

What the app has: every page research read is kept whole for 60 days and searched by its
words, `research.Archive`. A sentence is taken apart into small facts, `grammar.Facts`, at
under a millisecond each in the cloud. And `internal/graph/` says which facts name one
name. What it lacks is the way from one fact over a thing to the next: nobody can ask
what else is told of the router that was paused.

## Five simulations

### 1. Where state lives: a memory of its own that every Collect pours into

One web of everything, written to a file as items come in, and the light looks at it. It
could show all the news at once. But a file needs a home and a writer, and every Undo, Remove, merge and
Forget has to reach into it, which the graph's record already found. And one web for
everything needs one name for one thing everywhere, which the trials could not do: the best signs
were right for about 60 of 100 pairs. It waits as an issue of its own.

### 2. What is kept once: worked out for a story when it is asked for

The pages are kept already. Which of them tell of a story's affair is found by the index
there is, and only those are taken apart, 1 to 24 of them. Nothing is stored, so nothing
can be out of date, and a better grammar makes yesterday's story better too. It costs the
making each time, 0.05 to 0.5 seconds a story, see below.

### 3. Who may know about whom: a package that asks the archive and lights the web

All of it in one new package over `internal/research/`. But research is who asks for the
light, between its last page and the drafts, so the two would be in a loop, or the app's
own package would have to carry the facts from one to the other. Six names of the archive
would have to be made public for it: its words, their rarity, its pages by place, which
of them count, how a page is cut into lines and which line can be a fact.

### 4. What changes together: three things that change for three reasons

Which pages are near changes with how the archive is searched. What is one thing and what a
bridge changes with the grammar and with how names are found. How light runs, wears
and ends changes with the trials, every day at the moment. The first belongs to the archive, the
second to the graph, and the third is new.

### 5. What a test has to build: sentences in, things and bridges out

A web made of facts needs no archive, no page and no model, so a test hands it two sentences. Light
over a web needs neither sentences nor names: a test hands it three things and two bridges. Only which
pages are near needs an archive, and a test makes one from a few pages in memory.

## What converges

In 2, 4 and 5 nothing is kept and the parts stand where their knowledge is. 3 shows that
the way goes downwards: research asks, and nothing under it knows of research. 1 is the only one that
needs a file, and it waits for something nobody can do yet.

## The decision

2 with 4:

```
cmd/ethertimes-app   the step and the picture in the line of research, the cards   next
internal/research    Archive.Lens: which pages tell of the story's affair          here
internal/light       how light runs over a web, wears its bridges and ends         next
internal/graph       Graph.Web: things, and the bridges between them               here
internal/grammar     the small facts of a sentence                                 as it is
internal/store       the pages and the briefs                                      as it is
```

- **A bridge is one small fact,** and it holds its sentence by its place in the web. Nothing said of a bridge can lose
  where it stands. A reader who did not build it found that day that 54 of 240 lines made from facts say
  something their own sentence does not, so whoever is handed a fact is handed its
  sentence too, to hold the one against the other. The sentence is the proof and not the text.
- **A thing lends nobody its name or its number.** That two pages mean one thing is what
  joins them. What is told is told in the words of its own sentence, so "Butter" stays Butter
  there, and $2.8M stays what that page says.
- **A name inside a thing is a thing too.** In the trials "the Butter Network exploit" was
  an exploit alone, and what was told of it never led to Butter Network.
- **A short name is joined to a long one** only where clearly more facts say that long one
  than any other, two at least, and no fewer than say the short one. Allman stays by itself beside Kathleen
  and Nathan Allman.
- **An affair is the pages nearest to a story,** by the words of its things, each counted by how few
  pages have it. They have to name whom the story is about. Without that a pact about tokens in
  South Korea brought along two others that share most of its words.
- **A page out after the story's day is left out.** The trials once let one in, and it told
  the story how it ended.
- **What an earlier brief told is left out,** since a language model wrote it, which keeps
  the fourteenth of [the rules](../ARCHITECTURE.md). That rule also says there is one way for every story to be written. The
  two drafts from memory are a trial the user asked for, and the pull request that brings
  them words the rule anew.
- **Types of bridges and wear that is learned** come later, as what light is handed beside a web.
  The web itself knows neither.
- **The map of alike words of the trials is not ported.** It needs a library for numbers the
  app does not have. Whether two facts say the same is `graph.Compare`.

## What follows

Measured on 19 stories over a copy of the 6,292 pages kept until 27 December 2026, on 4 cores of a
cloud machine, one run each: 0.05 to 0.5 seconds a story, 0.16 in the middle, with 1 to 25
pages and 22 to 588 sentences. Nothing asks for it yet, so nobody waits for it.

The numbers that end an affair were set by looking at those stories, by the session that
built it, and by no count. Two things it saw and left: a post that is a handle and hashtags
alone finds no page, since "ButterNetworkio" is no word of theirs, and a page whose text
holds the headlines of others brings them along.

It is wrong if what the light tells is mostly of another affair once the user reads it
under a story, or if the drafts from memory are hardly ever picked. Then the web is asked by nobody
and goes, and nothing has to be moved, since nothing was kept.
