# What the app takes of the Mac is read as work begins and ends

26 December 2026.

## The problem

The user, 25 December 2026, wants to see in the app "how it's doing and which
parts are problematic", and picked a mockup of which one tab was the Mac. On
26 December: "Go ahead with the next step of the performance page."

What is known of it is in the app's log, where a line says the memory and
the processor each time the app comes back into sight. Read by
hand over the reports of 19 to 24 December, the app held 262 to 1,061 MB more
after the first Dictate of a start until it closed, on five of five starts
of the last day. Nothing in the app said so, and nobody could have told which
work it came from but by reading two logs side by side.

So two things are asked of a reading: that it says which work it belongs
to, and that it can be compared from one start of the app to the next.

## Five simulations

### 1. Who may know about whom: on the lines of the timings

A run and the steps right under it say what the app holds as they end, and a
run as it begins too. `internal/timings` reads it back with the rest.

- Layers: `cmd/ethertimes-app` asks the system and writes, `engine/trace`
  knows nothing of it, `internal/timings` reads. Names that cross: four
  fields of a line, and `Start` of the page.
- What moves: which processes are WebKit's is asked apart from what they
  used, so the one function that reads a process serves all three.
- Next changes: another number of the system, like the disk, is a field on
  the same lines. A new run is read with no line of its own.
- Cost: what changes while nothing runs shows at the next run.

### 2. What changes together: from the lines of the app's log

`internal/timings` reads `app.log` too, where memory is said already.

- Layers: the page would lean on the wording of the log, which changes with
  every feature. Names that cross: the messages of the app's log.
- What moves: nothing.
- Next changes: a log line worded better takes the page apart.
- Cost: a reading only as the app comes back into sight, so which work it
  belongs to is worked out from the clock.

### 3. Where state lives and how long: a file of its own, read by the clock

A sampler writes a line every few seconds to `usage.log`.

- Layers: a second log with its own rotation, in every report. Names that
  cross: a format of its own.
- What moves: nothing.
- Next changes: a reading between two runs is there from the start.
- Cost: work that never ends in an app that rests while nothing is asked of
  it, at 17,000 lines a day for one in five seconds, and it still has to be
  joined with the runs by the clock.

### 4. What runs together: each part counts its own

The speech model, the stories and the window each say what they hold.

- Layers: a counter in every package that holds much. Names that cross: one a
  part.
- What moves: what a process holds, into the parts of it.
- Next changes: a new part has to remember to count.
- Cost: what the system frees late, or a library keeps, is in nobody's
  count, and that is what was found in the logs.

### 5. What a test has to build: lines in, a page out

A test writes a few lines with a number on each and asks for the page.

- Layers: as in 1. Names that cross: a function that gives a reading, which
  a test, the walk and a Linux build hand in themselves.
- What moves: the asking of the system out of the writing of the line,
  `sayUse`.
- Next changes: a start that was read wrongly becomes a test.
- Cost: that the numbers of the Mac are right only a Mac can show.

## What converges

- **A reading belongs to the work it was taken at**, in 1 and 5, and 2 and 3
  have to make up for its missing.
- **Nothing looks by the clock**, in all but 3. The app does nothing while
  nothing is asked of it, and a page about what it takes must not add to it.
- **One process is one number**, in 1, 2, 3 and 5.

## The decision

```
1  frontend              MacTimes.svelte, laid out by lib/mactimes.ts
2  cmd/ethertimes-app    usage.go asks the system, timings.go writes it on a line
3  internal/timings      mac.go: a start of the app, its rests, what a run left
4  engine/trace          the spans, as before
```

- **A run says it twice, a step right under a run once**, a few dozen
  readings a run, not on the thousands of steps under those.
- **WebKit's processes are asked for on the main thread, and no step waits
  for it**: a reading takes the ones known and asks for the next. The first
  one after the app opens has no page in it.
- **A run left memory behind** when it ran with no other beside it, something
  was read after it, and the app never again held as little as before it, by
  200 MB or more. It stands out on Overview when that was so in two starts
  of the days shown, and in more than half of those it ran alone in. Such
  lines stand last, two at most, since they are of the app and not of one
  day.
- **At rest is between two runs, of 30 s or more**, and the processor is said
  as a share of one core, as Activity Monitor does.
- **Dictate is a run**, since the memory was found to go up with it, and
  what a person waits for after Stop has a card of its own.
- **The language model is named as left out.** Its server reads the model
  from its file, and how much of that macOS counts to it was not checked on a
  Mac. A number too small by gigabytes would be read as what it takes.

## What follows

- Why memory stays after Dictate is still not known. The speech model is
  loaded as the app opens, so it is not that. The page says it of every
  build from here on, so a fix can be seen to work.
- What a run and the app at rest take while the app is in the background is
  read the same way.
- Two runs beside each other share what they took, so neither is said to
  have left it.
- The memory between two readings is drawn as the first of them says.
- It was wrong if the numbers are not those of Activity Monitor at the same
  moment, or if a line of Overview names a run that a restart shows had
  nothing to do with it.
