# Every step of a run is timed

25 December 2026.

## The problem

The user, 25 December 2026: "let's just make sure that everything is just
traced properly so that we have the timing information that we want to
render later. [...] What we need to have a good idea for is what happens
with the language model, what happens around the language model, which
processes feed into it, how long do those take. This needs to be traced
with all of the steps in between. And then everything that's tied to
research and writing and polishing and collecting and finding sources.
Definitely the strictly quantitative facts, like how long does something
take. And then we also should then be able eventually to figure out how the
qualitative things can be measured."

A page over it, inside the app, comes after, and so does the quality of the
briefs. Both are left out here.

What the code is before it, read in the logs of 19 to 24 December:

- About 40 lines of the log carry `ms`, each a total of its own: a
  collection, a source, an ask, the work on the stories. None says what it
  was part of. An ask names its kind and not the story, the page or the run
  it was for.
- The wait for a slot of the language model is said without what held it.
  One ask waited 271.6 s, and nothing says behind what.
- Loading, reading the prompt and writing the answer are one number.
- A page fetched for research, grouping apart from judging, and the wait
  for research's turn on its own have no time at all.
- A day has 700 to 1000 asks and 400 to 630 sources read. With the steps
  round them that is 3000 to 5100 lines of about 235 bytes, 0.7 to 1.2 MB,
  as much as the whole log of 24 December, 1.3 MB.

## Five simulations

### 1. Who may know about whom: the standard, OpenTelemetry

The Go SDK with an exporter that writes to a file.

- Layers: a tracer in the context, the SDK beside the app, no package of
  ours. Names that cross: `Tracer.Start`, `Span.End`, `SetAttributes`,
  `RecordError`, `SetStatus` and an attribute type for each kind of value.
- What moves: nothing. 19 modules more in the build, `go.mod` has none of
  them now.
- Next changes: sending the spans to a collector is a line, and nobody
  asked for one, since everything stays on the Mac.
- Cost: one line of its file exporter is 860 bytes, measured, against 235.
  An error recorded the usual way puts its text in the span, and an error
  may hold an address or a page's words.
- Go's own `runtime/trace` needs no library, but keeps every switch between
  goroutines of a few seconds, to be looked at with Go's tools, not weeks a
  page in the app could read.

### 2. What changes together: fields on the lines there are

Each line of the log says which piece of work it is and what it is part of.

- Layers: unchanged. Names that cross: the log's own.
- What moves: `internal/` packages have no log and would need one handed
  in, each through a field of its own as `research.Run.Told` is.
- Next changes: a step more is a line more in the log.
- Cost: it doubles the log, so what the user did is pushed out twice as
  fast. The steps of llama-server did that before, and got a file of their
  own for it, see
  [the log hears an act](2026-12-22-the-log-hears-an-act-where-every-act-passes.md).

### 3. Where state lives and how long: a file of its own

The timings go beside the log, with a cap of their own.

- Layers: unchanged, the writer is `applog.go`. Names that cross: none new,
  Settings counts it, its trash can removes it and a report takes it by
  `appLog.files`, as they do the steps of llama-server.
- What moves: nothing.
- Next changes: a page in the app reads one file of one shape.
- Cost: a third file. 10 MB in use and three older ones are about five
  weeks.

### 4. What runs together: a tree in memory, written as the run ends

One file for each run, whole, its steps inside each other.

- Layers: a store of runs. Names that cross: the tree's type, to whoever
  writes and reads it.
- What moves: something has to remove old runs.
- Next changes: a page reads one run from one file, and all of them for
  how a step went over a month.
- Cost: a run that a crash or a quit cuts leaves nothing, and those are
  the ones to look at. Dropped.

### 5. What a test has to build: a recorder in the context

A step is started on the context it runs in, and a function hears it end.

- Layers: a small library everything may use, `engine/trace`, that imports
  nothing of the app. Names that cross: `Start`, `Know`, `End`, `Took`,
  `EndWith`, `ID`, `Run`, and the three kinds of value, `Int`, `Yes`, `Word`. The app alone
  puts the recorder there.
- What moves: nothing. The context goes down to every step already, since
  Stop ends the work by it.
- Next changes: a new step is two lines where it runs, whoever calls it.
- Cost: without a recorder a span is nil and does nothing, so no test and
  no caller changes. A test reads the tree with its own clock.

## What converges

- **The context carries the step** in 1, 4 and 5. What a step is part of
  is then never handed along, and an ask knows the story it is for without
  the engine hearing of stories.
- **A file of its own** in 3, and the numbers under 2 and 4 ask for it.
- **One line for each step, written as it ends**, in 1, 2 and 3. A run cut
  by a crash keeps every step that ended.
- **Numbers, IDs and the app's own words only.** A value is one of three
  kinds and none is an error, so the reason of a failure stays in the log.
- Only 1 needs a library, for a collector nobody has.

## The decision

```
2  cmd/ethertimes-app    timings.go: the recorder, the runs and their
                         names, the lines of timings.log
3  collect, stories,     their steps, started on the context they are
   research, discover    given
5  engine                an ask's wait, its loading, its reading and
                         its writing
6  engine/trace          a span, the context it goes along in, who hears
```

- A **run** is a span that is part of none: collect, work on the stories,
  research, write, polish, check the user's words, find sources. It says
  the build, the press that began it, and the story.
- An **ask** of the language model is a span wherever it is made, with
  which ask it is and whether the answer fitted. Its own steps are the
  wait for a slot, with how many asks went before it and of which runs,
  known only as the wait ends, the loading, and the reading and writing as
  llama-server timed them.
- **A run is told as it begins too**, so one that a crash or a quit cuts has
  its name.
- **Work that panics failed.** A span ended with defer hears of the panic,
  since the error is still nil then.
- `engine/trace/tracetest` gives a test the spans as a tree.
- The log's line of an ask names its span. The line `the ask waited` goes,
  since the span says it with what held the slot.

## What follows

- A step costs 3 µs, written to the disk included, so the 5100 of the
  busiest day cost about 17 ms of it.
- A step that a crash cuts has no line. Its run has, and so have the steps
  that ended.
- The names of the steps are read by a page over weeks of lines, so one that
  is renamed breaks its own history.
- The text of a page's address is not in the file. Which page was slow is
  read from the story, which keeps when each page was read.
- It was wrong if a report cannot answer what a slow run waited on, or if
  a word of an item, a story or a note is ever found in the file.
