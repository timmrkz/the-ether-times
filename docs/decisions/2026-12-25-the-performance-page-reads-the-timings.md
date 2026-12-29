# The Performance page reads the timings

25 December 2026.

## The problem

The user, 25 December 2026: "Why would the dashboard be outside the app? I
mean, that's exactly the point. Like, this thing is self-referential. Like,
just using the app tells me at a glance when I want to how it's doing and
which parts are problematic." And on the mockup of it: "I find the overview
very cool. I think this is the direction that we should go towards."

What it is read from is there, see
[every step of a run is timed](2026-12-25-every-step-of-a-run-is-timed.md):
`timings.log`, a line for each step, 3000 to 5100 a day, about 1 MB, kept for
about five weeks in four files. Nothing in the app reads it. The page has to
say for each part how it does against what is usual, what stands out, and
for one run what each second went into.

## Five simulations

### 1. Who may know about whom: a package that reads lines and nothing else

`internal/timings` is handed the lines and gives the numbers.

- Layers: it stands beside the other rules, on layer 3, over `engine/trace`
  for how a step ended. Names that cross: `New`, `Reading.Read`,
  `Reading.Page`, `Steps`, and the types of the page.
- What moves: nothing. `cmd/ethertimes-app` opens the files, which it owns,
  and adds what a source and a story are called, which the file must not
  hold.
- Next changes: another measure is a row in one table and a case in one
  switch.
- Cost: the package knows the names of 15 steps that others write.

### 2. What changes together: the page works it out

The binding sends the steps, and `frontend/src/lib/` sums them.

- Layers: unchanged. Names that cross: one type, the step.
- What moves: what is usual and what stands out would be rules in the
  interface, which is the wrong place by the map.
- Next changes: the look and the numbers change in one language.
- Cost: 25,000 steps for a week, 5 MB through the bridge each time the page
  opens.

### 3. Where state lives and how long: a sum for each day, kept

Each day is summed once into a file of the app's folder, for good.

- Layers: the store gets a file more. Names that cross: the day's sum, read
  by builds older and newer than the one that wrote it.
- What moves: a home for state beside the lines, a second copy of what they
  say.
- Next changes: a new measure has no past in the old sums, so its history
  starts the day it is built, while the lines still hold five weeks of it.
- Cost: something has to run once a day, and the app runs nothing by itself.
  It is what a view over months would need.

### 4. What runs together: sums kept as the steps end

The recorder hears of every step, so it could keep the numbers up to date.

- Layers: the page's rules inside the recorder of `timings.go`.
- What moves: the numbers live in memory for as long as the app is open, and
  have to be read back from the file at each start all the same.
- Next changes: every one is made in two places, the live one and the one
  that reads.
- Cost: work at every step, on the path the steps time, for a page that is
  mostly closed.

### 5. What a test has to build: lines in, numbers out

A test writes a few lines and checks the page.

- Layers: as in 1. Names that cross: as in 1.
- What moves: nothing.
- Next changes: a line the app wrote wrongly once becomes a test.
- Cost: the names of the steps could drift from the packages that write
  them, so one test runs a Collect and a Research and reads the page of it.

## What converges

- **Read when the page is opened, keep nothing**, in 1, 2 and 5. Five weeks
  of lines, 40 MB, take 0.45 s to read in a cloud session, and a week far
  less.
- **The rules in Go, in a package of their own**, in 1, 3 and 5.
- **Names stay out of the package**, in 1 and 5, as they stay out of the
  file. The binding adds them, for the window alone.
- 3 is dropped until the user asks for months. The lines are not lost by
  waiting: they are kept for five weeks.

## The decision

```
1  frontend              Performance.svelte: Overview, Runs, Steps, Model
2  cmd/ethertimes-app    performance.go: opens the files, adds the names
3  internal/timings      the lines read once, oldest first, and the page
6  engine/trace          how a step ended
```

- **The lines are read in one pass**, and only the steps of runs still going
  are held.
- **Usual is the one in the middle** of all there is, not only of the days on
  the page, but for the last, which is the one compared. It is said from
  three before it on.
- **Far from usual** is outside the fence of a box plot, one and a half times
  the middle half beyond it, and half as much again as usual. Both, since a
  part that never varies would else stand out by a hair. Since 26 December
  2026 a time has to be 0.15 s longer too, since nobody sees less.
- **What a step did**, the language model at work or a wait, is said by Go
  on the step, so the drawing of a run and its split never disagree.
- **What stands out** looks at every run of the days, also where a card has a
  day a point. It is six things at most, a list of rules in `outliers.go`:
  what failed or was cut off, a source that held up a Collect, one that is
  the slowest of most Collects, an ask that waited long, and a run far from usual. What cost
  the most time altogether comes first.
- **A run is one stretch of time split three ways**: the language model at
  work, something waited while it was not, and the rest. What runs beside
  each other is counted once.
- **A queue is no problem.** What stood in line, a story behind others or
  Find sources behind the research, is no waiting and none of the run's
  time, since "the question is just how quickly the items get worked on",
  as the user said on 26 December 2026. A queue gets shorter by quicker
  work alone, and that is what the page measures. A run is drawn from when
  its turn came, and nothing on the page says how long it stood in line.

## What follows

- A step that is renamed is lost to the page. The names are said in
  `timings.go` of the package, and `names_test.go` fails on one that
  nothing in the app times.
- The page shows nothing older than the lines. Seven or thirty days.
- It was wrong if the user still has to send a report to learn why a Collect
  was slow.

## Changed on 29 December 2026

The user could not use what the page made of the lines: "why is that at the top? And
what are we doing about it?" of What stands out, "I'm not sure what I'm looking at
here" of Runs, and "just a table and that's not useful" of Steps. What reads the lines
stays as decided above. What it works out of them changed:

- What stands out, `outliers.go`, and Steps are gone, and so is the drawing of a run
  step by step with its split three ways, and the second pass over the lines it took.
- A run's time is split into parts in the words of what the app does, reading pages,
  checking the facts, `parts.go`, each beside what it usually is, and a run or a day
  that was slow says which part made it so.
- Overview names as wrong only what is wrong now and can be acted on: work whose last
  runs failed with none gone through since, `Run.Stuck`, and a source no Collect could
  read for three days, `Source.Lost`. What the app got over by itself is told on its run.
- Runs is a bar for each run of one kind of work, which the user picked over a day drawn
  and a day told.
- The tab Memory came from the page Memory, where it was Progress.
- What is usual for Research, its days and its builds go by the first research of each
  story, `Run.Before`. The report of 22:14 showed why: Builds said a build had made it
  72 % faster, when the user had researched five stories of that day again.
- Overview and Runs say one usual time, that of the runs, `Kind.Usual`. A day's bar was
  held against the middle of the days before, so the two tabs gave two numbers.
- The speech model stays loaded on purpose, so Mac names no load of it as memory left
  behind.
