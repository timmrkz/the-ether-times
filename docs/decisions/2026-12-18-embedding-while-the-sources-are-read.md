# Embedding while the sources are read

18 December 2026, for the user's ask to make the app much faster.

## The problem

The user, 17 December 2026, 22:42 Berlin: "Let's make a list of the 5
worst offenders. Create issues for everything else along the way. And
then let's fix those one after another." The fifth was this: after
a Collect reads its last source, grouping asks the embedding model about
every new item, and nothing else happens meanwhile.

What the user's logs of 16 and 17 December show, each Collect once, the
reading as it was before the slowest sources were read first:

| Collect | Found | Texts | Reading (s) | Embedding after it (s) |
| --- | ---: | ---: | ---: | ---: |
| 16 Dec 21:22 | 339 | 448 | 28.4 | 21.7 |
| 17 Dec 12:19 | 301 | 379 | 28.1 | 19.0 |
| 17 Dec 18:29 | 265 | 281 | 29.4 | 13.7 |
| 17 Dec 21:16 | 104 | 104 | 28.1 | 5.5 |

The first count was 790 texts in 32 s. Those were runs on a build that
asked the model another way, `engine.embedWay`, so every point of the
brief was asked again. A Collect on one build asks about its new items
only, since the points are kept with the brief,
[2026-12-16-points-kept-with-their-brief.md](2026-12-16-points-kept-with-their-brief.md).

On main at 8a0c6f0:

- `collect.Collector.Collect` reads the due sources on several
  goroutines and writes each one's new items into the brief as it is
  read, `writer.write`, which tells the app through `Progress`.
- `cmd/ethertimes-app/collecting.go` runs the collection, then
  `stories.Editor.Run`, whose grouping asks `meaningsOf` for the point
  of every item. That asks the model, in one call, for the texts with
  no point kept in `points.bin`, and keeps them there.
- `engine.Embed` starts the embedding model's server, asks it in
  requests of 16 texts, and stops it. A start takes about 0.7 s on the
  Mac.
- Since the slowest sources are read first and more at once, the
  reading takes about 10 s for the first Collect of a day and about 5 s
  later the same day. The embedding after it does not get shorter.

The reading waits on the network, and the model waits for the reading.

## Five designs

1. **Who may know about whom: the collection embeds.** The collector
   gains an `Embed` and asks the model about each source's items as it
   writes them, keeping the points in `points.bin`. But the texts the
   model is asked, the instruction, which items are asked for their
   topic and the examples they are held against, are the stories'
   (`Meant`, `CryptoWords`, `topicExamples`). The collector would have
   to know all of it, or the stories would hand it a function that
   builds the texts, and two places would then decide what is asked.
   Names crossing: `stories.Embed` and a text builder into `collect`.
   The next change to what grouping asks would touch both.
2. **What changes together: the stories ask ahead, fed by the app.**
   `internal/stories` gains `Ahead`, made by the editor of the run. The
   app hands it each source's new items, `collect.Progress.New`, as the
   collection tells them. It asks the model on a goroutine of its own,
   whatever came in while the last request was answered being the next.
   When the reading ends, `Ahead.Keep` waits for the last answer and
   runs grouping's own `meaningsOf` on the same start of the model: the
   points made ahead are its answers, and it asks only what is still
   missing, like the items of queued stories a new brief carried in,
   which no source brought. It keeps them all in `points.bin`, where
   grouping finds them kept. The texts come from one function,
   `asksOf`, which grouping uses too.
   Names crossing: `Progress.New` out of `collect`, `stories.Ahead`,
   `stories.Hold` and `Editor.Hold` out of `stories`, and
   `engine.Embedding` out of the engine. `collect` learns nothing.
3. **Where state lives: points handed over in memory.** As 2, but
   `Ahead` gives its points to the editor in memory, and `meaningsOf`
   takes them beside the kept ones. No second writer of `points.bin`.
   But a run stopped while it groups loses the head start, which
   Continue would then ask again, and `meaningsOf` gains a second
   source of points with rules of its own. Writing the file once at
   `Keep`, before grouping reads it, costs a few milliseconds and keeps
   the file the one place points come from.
4. **What runs together: one model for the whole run.** The embedding
   server starts with the run and stops when it ends, and grouping and
   the marks of stories that can wait, `waits.go`, ask it too, as the
   issue proposed. It saves a start, 0.7 s, for each of those. But the
   run goes on through judging and drafting for minutes, and the server
   would hold its memory beside the language model all that time, on a
   Mac where the user has watched memory closely since 15 December. A
   server per reading, stopped once its last text is answered, keeps
   that memory free for the work that follows.
5. **Do less: ask fewer or shorter texts.** Ask only the first 1,200
   characters of a text, not 2,400, or ask for no topic and set aside
   by words alone. Each text would cost about half, or a quarter fewer
   would be asked. But it changes what grouping sees and which items
   are set aside, which is the user's to weigh, and nothing here
   measures what it would cost in stories grouped wrongly. It does not
   exclude the others and can be an issue of its own.

## What converges

Four of the five keep the texts in `internal/stories`: only 1 moves
them, and pays for it in a second place that decides what is asked. Four
keep `points.bin` the one place grouping finds points: only 3 adds a
second. Three ask the model while the network is the wait, 1, 2 and 3.
Only 4 keeps the model for the whole run, and the memory it holds while
the language model works is a cost the user did not ask for. 5 is
another lever, left for later.

## The decision

Design 2. The app feeds the stories' `Ahead` with each source's new
items, `Ahead` asks one start of the embedding model about them while
the other sources are read, and `Keep` has `meaningsOf` put every point
of the brief in `points.bin` before grouping, asking what is missing on
that same start. A collection that stopped or failed drops it all at
once, `Ahead.Drop`, since no grouping follows. Collect says Grouping while the last of them are
answered, since that wait was grouping's.

```
cmd/ethertimes-app   collecting.run: Editor.Ahead, Progress.New -> Ahead.Add, Ahead.Keep, Editor.Run
        |                      |
internal/collect      internal/stories   Ahead, Hold, asksOf, meaningsOf
        |                      |
internal/store        Points, WritePoints
        |
engine                Embedding: StartEmbedding, Embed, Stop
```

## What follows

- Replayed on the user's logs of 16 and 17 December, with the reading
  of now and the model's own rate in each Collect: from Collect
  pressed to every point made, 30 to 40 % faster, 5.5 to 9.7 s a
  Collect, one replay of each, so no spread. The whole run, judging and
  drafting with it, gets 4 to 8 % faster. The replay assumes the model
  answers as fast while the network is read as after it, that its time
  grows with the number of texts, while small requests cost more a
  text, and that every source brings as many texts per item.
- A Collect with nothing new starts no model. A model that fails ahead
  costs only the head start: grouping asks again, as before.
- The log says what was asked ahead and how long the wait after the
  reading was. If that wait is near the old embedding time on the Mac,
  the model is slower beside the reading than the replay assumed, and
  this was wrong.
