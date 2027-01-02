# Nothing works unseen

29 December 2026.

## The problem

The user, 29 December 2026: "every couple of minutes my MacBook fan goes off
and there's a kernel task doing something and Python is doing something.
[...] What should definitely never happen is that the app is doing work
without showing activity in the UI. That is very important because that has
to do about trust." And then: "this needs to be a hard rule in our skills
that activity is always indicated in the front end".

The Python was a trial build learning from past briefs. Main has four more
that show nothing, by the timings of 26 to 29 December: finding sources
after a Collect, 87 s in the middle and 22 minutes once, the load of the
language model, 2 to 9 s, the check of words the user typed, 2 to 13 s, and
the load of the speech model, which was not even timed.

Each part tells the window about itself, by an event of its own:
collecting, finding, research, drafting, dictation, laboratory, models,
updates. So a part that tells nothing is a part nobody misses, and the next
one will be missed too. How it looks is the user's pick, from mockups. What
has to be decided here is where the window learns that something works.

## Five simulations

### 1. Who may know about whom: the clock on the work tells

Every run is timed by `startTimed`, and the recorder of `engine/trace`
hears it begin and end. What is at work is what began and did not end.

- Layers: unchanged. `cmd/ethertimes-app/` keeps the list beside the
  timings it writes. Names that cross to the window: one event, `working`,
  one binding, `Working`, one type of four fields.
- What moves: nothing. Nine starts of a run name their job rather than a
  string.
- Next changes: a new kind of work is timed anyway, since a report without
  its times is of no use, and then it shows. Its words are one line.
- Cost: about 100 lines. How far a run came is not in it, which the parts
  that know it tell already.

### 2. What changes together: each part shows itself

Finding sources pulses too, the models get an event, the check of words one
more, each beside the code that does the work.

- Layers: unchanged. Names that cross: two more events and two types.
- What moves: `findShows` goes, `works` in `frontend/src/lib/` takes in two
  more.
- Next changes: every new kind of work needs its own event, its type, its
  store in the interface and its mark. The one forgotten is the one unseen.
- Cost: the least today, and the same hole tomorrow.

### 3. Where state lives and how long: every kind of work a `runner`

`runner[S]`, which Collect, Find sources and the Laboratory go through,
becomes the one way to start work, and knows them all.

- Layers: unchanged. Names that cross: as in 1.
- What moves: research, Write, Polish, Dictate, the check of words and the
  loads of the models, which are no runners: many at once, or inside a call
  the window waits on. Six starts are written again.
- Next changes: like 1, but only for work that is one at a time.
- Cost: the riskiest code of the app rewritten to learn something the clock
  knows.

### 4. What runs together: ask the programs that do the work

llama-server, the speech model and any program the app starts are asked
whether they are busy, or the system how much processor they take.

- Layers: the engine tells the app's side, a boundary more.
- What moves: the engine learns to say who asked it, or the window can only
  say that something works, not what or why.
- Next changes: a new program is one more to ask.
- Cost: it needs a look by the clock, every second, for as long as the app
  is open. It is the only one that would see work nobody timed.

### 5. What a test has to build: a list a test can hold

A test starts a run on a recorder and reads the list, with no window, no
model and no disk. A second one reads the list of jobs from the source and
the words from the interface, and fails on a job with no words.

- Layers: as in 1. Names that cross: as in 1.
- What moves: the name of a run becomes a value of a type, `job`, so a run
  with a name of its own does not compile.
- Next changes: a job added without its words fails `make unit`.
- Cost: the words are read from a file of another language, as the events
  are already.

## What converges

- **One list, read from the timings**, in 1 and 5, and in the end of 3.
- **A job is a value, held to its words by a test**, in 5, and it costs 1
  nothing.
- **What 4 alone would see**, work nobody timed, is closed where it matters:
  an ask of the language model outside of any run is made a run of its own.
  Asking the programs by the clock is dropped.
- 2 is dropped as the way to know that something works. The events it names
  stay, for how far a run came.

## The decision

```
frontend/src/components/AtWork.svelte   the ring and the panel of a page
frontend/src/lib/working.ts        each job in words, why it runs, and the page
        |  the event "working", the binding Working
cmd/ethertimes-app/working.go      the runs that began and did not end
        |  theTimes, heard beside timings.log
engine/trace/                      a run as it begins and as it ends
```

The list is told under a lock of its own, one after the other, since a list
told late would show work that is over for good.

Left out on purpose, since it is no work for the Mac: asking GitHub for a
newer build, and asking Ghost what became of a brief. Both are one small
question. So are the links of the brief, asked for once each before it goes
out. A download and a build made here have their dot already.

How it looks, the user picked the same day, from four mockups: every page
shows its own work, "basically A, but for every page separately". In the
open sidebar a ring stands at the end of the page's row, and a click on it
opens a panel with what runs, what waits, how to stop it and what ran
before, kept in memory since the app opened. Work can be over before the
user looks, so a page that worked keeps a still ring under the pointer. A
wait in line counts as no work, as on Performance. On the rail the dot pulses as
it did. Sources shows a run of Find after a Collect as one that was pressed,
which takes back the choice of 17 December that only Today pulses for a
Collect. `findShows`, `pulses` and `settingsDot` went, since one list
answers what each of them did.

The window puts that list together from two sides, `inHand`: what a press
starts is known to it before Go begins the run, and says how far it came,
and every run Go tells of that no such state covers has a row of its own. So
a state that forgets a run cannot hide it.

## What follows

- The speech model's load, sending the brief and posting its threads are
  timed, so they show, and Performance has them.
- Work started without `startTimed` that asks no model is still unseen. The
  review skill makes that a must fix, and no test can.
- It would be wrong if runs began to nest, one run started inside another
  on a fresh context: the list would name both. Today finding sources and a
  research are never inside a Collect's run.

## One time left

30 December 2026. The panel said for how long work ran, the row of the waiting
stories when the last was ready, and finding sources nothing. The user: "just
have like one estimation somewhere and it's always there no matter what's
happening". From three mockups they picked one time for all of a page's work,
at the head of its panel and beside its ring.

What is usual was known for research alone, `research.Usual`, read from the
briefs. Where it comes from for every kind, five ways:

1. **Who may know about whom: the list of runs at work says it too.**
   `cmd/ethertimes-app/working.go` hears every run end, with its time. It tells
   the window what is usual beside what runs, so one event carries both, and a
   new kind of run has its time left with no line of its own. It has to learn
   once, at the start, what ran before.
2. **What changes together: each part says its own.** A `Usual` for Collect and
   one for finding sources, beside the one of research. Three homes, three ways to
   count, and the fourth kind has none until somebody misses it.
3. **Where state lives and how long: a file.** The last 20 times of each kind,
   written as each run ends. It outlives the timings, but the timings hold the
   same numbers, and two files that say one thing come apart.
4. **What runs together: the Performance page is asked.** `Kind.Usual` is there
   already, but the page decodes every step of weeks to work it out, answers a
   different question, how the app did in the days looked at, and would be read
   again for each look at the sidebar.
5. **What a test has to build: a value and a text.** `timings.Usual` takes in
   times and gives the middle, with no clock, disk or window, and its reader is
   handed lines.

1 and 5 meet, and 2 to 4 go. So what is usual is read from the timings for all,
`timings.Usual`, and `research.Usual` is gone. It is the middle of the last 20
that were done, without their wait in line. The runs are read once, after Today
is drawn, and each run that ends counts from then on, so nothing is read again.

Tried on the user's timings of 26 to 30 December, each run against those before
it, in seconds:

| Kind | Runs | Usual | Off, in the middle | Off, nine in ten at most |
| --- | ---: | ---: | ---: | ---: |
| Research | 94 | 221 | 43 | 121 |
| Collect | 11 | 103 | 38 | 81 |
| Find sources | 13 | 85 | 35 | 62 |

Before, five researches had to have run. One run is enough now, since a rough
time was asked for over none.

## macOS hears it too

2 January 2027. An app that other apps cover may be napped by
macOS, which then gives it less of the Mac, unless the app says that it does
work the user asked for. Runs took up to six times as long out of sight, and
that is the likeliest cause, not proven: `app_fast_cpu_ms` in the log tells. So
macOS hears from the same list as the window: from the first run that begins
to the end of the last, `fullSpeed`. Two kinds of work are in no run and have a
dot of their own, the download of a model and a build made on the Mac. macOS
is not told of those, and may still slow them.
