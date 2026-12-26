# A build is named where a time moved

26 December 2026.

## The problem

The mockup the user picked for the Performance page has a tab Builds, "Did a
pull request make it faster?": every Collect in a row, the pull requests
between them, and before and after in a table. On 26 December: "Go on with
the builds page then."

Drawn as it was, each build would be compared with the one before it. The
logs of 19 to 25 December hold 90 starts of the app on 62 builds, and 14
Collects, each on a build of its own. So a build has one Collect, and one
Collect against one says nothing: reading the sources took anything from
10.2 to 35.9 s within four days.

So the question is asked the other way round: where did a time move and stay
there, and which build came in at that moment.

## Five simulations

### 1. Who may know about whom: worked out where the runs are read

`internal/timings` has every run with its build already, and gives the page
the moves beside the measures.

- Layers: the package learns nothing new but that a run has a build, which is
  on its line. Names that cross: `Builds` of the page.
- What moves: nothing.
- Next changes: a part measured later is looked at with the others.
- Cost: the page of five weeks takes 9 ms more to work out.

### 2. What changes together: in the interface

The page is handed every run and the interface finds the moves.

- Layers: a rule about numbers in the layer that draws them, while every
  other rule of the page is in Go. Names that cross: none new.
- What moves: what is far from usual would be said in two languages.
- Next changes: each has to be made in both.
- Cost: tests over made up times, in the tests of the interface.

### 3. Where state lives and how long: a line for each build, kept

As a build ends, the app writes the middle of each of its times to a file.

- Layers: a second file read back beside the timings. Names that cross: its
  format.
- What moves: what is usual, from the reading into the writing.
- Next changes: a rule made better never reaches the builds before it.
- Cost: a build of one Collect is a line of one number, and those are nearly
  all of them.

### 4. What runs together: measured on purpose

A new build runs the same Collect a few times by itself.

- Layers: work nobody asked for, against the rule that opening the app
  starts nothing. Names that cross: a job.
- What moves: nothing.
- Next changes: every part needs a run made up for it.
- Cost: money on X and Exa, and minutes of the Mac at every update.

### 5. What a test has to build: times in, moves out

A test hands a list of times to a function and gets back where they moved.

- Layers: as in 1. Names that cross: none, the function is inside the
  package.
- What moves: nothing.
- Next changes: a move that was missed or made up becomes a list in a test.
- Cost: that the rule fits real runs has to be tried on real ones, once.

## What converges

- **No build is measured alone**, in 1, 2 and 5. In 3 and 4 it is, and they
  have to pay for it, with a number that says nothing or with work.
- **What is known is read again and nothing is kept**, in 1, 2 and 5, as for
  the rest of the page.

## The decision

```
1  frontend              BuildTimes.svelte, laid out by lib/buildtimes.ts
2  cmd/ethertimes-app    OpenBuildChanges opens what a build changed
3  internal/timings      builds.go: the levels of a time, and its changes
   updates               ChangesURL, the page of two commits
```

- **A time moves where splitting its runs in two leaves much less of their
  variation**, at least five runs on either side and a tenth between their
  middles. How far a run is off counts as it is and not squared, so one held
  up by a site moves nothing. Two splits more are tried where one is not
  enough, or a time that rose and was mended would never be named.
- **It was tried on the 57 Collects of the user's logs since 9 December.** It
  finds three moves, 4.6 to 9.1 to 28.1 to 17.8 s, where a person reading the
  list puts them. A rule by the order of the times alone, the usual test for
  this, found two, one of them a run off, and mixed the last two levels.
- **It is wrong about once in a hundred lists of times that only vary**, one in
  ten of them far longer. A test holds that at two.
- **A small step is often missed, and named a build off**: from 40 % on, five
  runs on either side are found in six of ten tries and nearly always put on
  the right build. Of a step of 20 %, three in ten are found after ten runs and
  half of those are a run or more off. The mark on the card says so.
- **No build is made up**: where a time moved while the build stayed, the row
  says No new build.
- **The newest build is said beside them, and never as a move**, for each part
  with three runs before it: what it took, against the runs before, with how
  much those vary and how many there were. That is what a person asks for
  after an update, and it is not known yet.
- **Only parts with a time for each run are looked at.** The memory, the wait
  in line and what the language model does in a day are not of one build.
- **The builds are named as Updates names them**, by the pull request and the
  commit in the version on the line. What one is about is a click away on
  GitHub, all that lies between it and the build before. The titles of pull
  requests are not in the timings, and Updates forgets those that are merged.

## What follows

- Without another run the page cannot tell a build from what else changed at
  the same moment, like twenty new sources. It names the moment, and the user
  knows what else happened.
- Runs before the last 500 of a part are not looked at, about two weeks of
  Research.
- It was wrong if a build the user knows made something faster is not named
  after ten runs, or if a build is named that changed nothing there.
