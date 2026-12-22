# What the counts read of a brief, kept beside it

22 December 2026, for the performance issue about the first Collect after
a launch.

## The problem

The issue, found in the code by a session and filed as the user asked on
21 December 2026: "The first Collect after each launch reads every brief
folder whole just to learn each brief's window. One more brief each day."
Its rule is Big work is done a bit at every Collect in CLAUDE.md.

On main, the store works out an index of each brief, `briefIndex`: the
source, the time and the place of each item, which stories ran, and
whether words are left to forget. It is a few bytes an item. It was kept
in memory alone, so an app just opened had none and parsed each brief
whole. Not only Forget asks for it. A source's life, `Sent`, and the bars
of the data stories, `Bars`, read the index of the briefs behind them at
every Collect too, so Forget alone could not be fixed.

Measured in a cloud session, on 30 briefs of 570 items of 1,500 letters
held in memory, six runs: 91 ms for the counts of the first Collect,
about 3 ms a brief. A year of briefs is then about 1.1 s, and the read
from the drive comes on top. That sum is reasoned, not measured.

## Five designs

1. **Who may know about whom.** Only the store knows what an index is, so
   the store alone keeps it: a file beside each brief,
   `briefs/<id>/index.json`, as the points and the pages of research have
   theirs. It names the size and the time of the `brief.json` it was made
   from. Nobody outside `internal/store/` changes, and no name crosses a
   boundary. It costs one small file a brief, and a rule for when the file
   is out of date.
2. **What changes together.** The index changes with its brief, so it is a
   part of `brief.json`, or read from it by a decoder that skips the
   texts. Then nothing can be out of date. But the whole file is still
   read from the drive and scanned, which is most of the cost, and a
   brief written by an older build would carry the old index along
   without knowing it.
3. **Where state lives.** One file for all briefs, `index.json` in the
   app's folder, read once as the app opens. That is one read in place of
   one a brief. But it is a second place that lists the briefs, it is
   written whole for one brief that changed, and a brief removed or put
   back by hand has to be found out.
4. **What runs together.** No file. Forget reads a few briefs at each
   Collect, the oldest first, as the issue offers. It is the smallest
   change to Forget and removes nothing: `Sent` and `Bars` need every
   brief behind them at the same Collect, and a count of half the briefs
   is a wrong count.
5. **What a test has to build.** Every write of a brief writes its index
   too, so a test needs no rule for an index out of date. But each key
   pressed on Today writes the brief, and would then write two files. An
   older build, which the app can go back to on Updates, writes no index,
   so the rule is needed all the same.

## What converges

Designs 1, 3 and 5 keep the index on the drive, and 1, 2 and 5 keep it
with its brief. All that keep it have to notice a brief written without
it, so the file names the brief it was made from, by size and time, from
design 1. From design 4 comes that no work is added where a person waits:
the file is written only when a count had to read a brief whole, never by
an act.

Size and time are enough here. Only the app writes the file, whole and in
one step, so each write has a time of its own. A sum of the contents would
need the whole file read, which is the cost to be rid of.

An index also goes out of date when the code that makes it changes, like
the score under which a story is weak. A version raised by hand can be
forgotten, and two branches can raise it to the same number for different
changes. The user runs builds of open pull requests, so one would believe
the other's files. So the code carries an example, what an index says of
two made-up briefs, and the file names the example's sum.
`TestTheExampleIsWhatAnIndexSays` fails when an index says something else
of those briefs, until the example says it too.

## The decision

```
internal/stories, internal/collect, internal/discover, internal/review
        |            ask for counts: Sent, Bars, SourceCounts, Forget
internal/store       indexOf: the index in memory, or the one beside the
        |            brief, or the one of the brief read whole, which is
        |            then written beside it
engine/fileio        WriteUnflushed
```

`brief.json` stays the truth. The index can always be made again, so it is
written without a flush, one that cannot be read or is out of date is no
index, and one that cannot be written fails nothing.

## What follows

- The first launch of a build with this reads each brief whole once more
  and writes the files. Each launch after it reads the small files.
- A brief worked on is read whole once at the next launch and gets a new
  file then. That is the newest brief, or the few of the last days.
- The file holds the IDs, sources, times and places of the items and the
  handles tagged, none of the words Forget takes out. Forget leaves all
  of these in the brief too.
- Three things still read old briefs whole, since they need more than an
  index holds. The search for new sources after each Collect, and the
  Searches page, read the briefs of the last 30 days for their links.
  Research reads every brief at its first run after a launch, since it
  searches their words, see
  [its record](2026-12-21-the-archive-kept-a-brief-at-a-time.md). The
  calendar reads every brief as it opens.
- It would be wrong if a count after a launch differed from the count
  before it. `TestAfterALaunchTheCountsReadNoBriefWhole` compares every
  one of them.
