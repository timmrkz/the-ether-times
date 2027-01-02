# A damaged file is set aside

Replaced by [the whole text of a source is kept](2027-01-02-the-whole-text-of-a-source-is-kept.md)
where it has Forget empty the damaged file after 60 days.

24 December 2026, found reading the code.

## The problem

One file that cannot be read stopped the whole app. A throwaway test
damaged one brief of two weeks before. From then on `Sent`, `ItemIDs`,
`OutBefore` and `Forget` each answered that it cannot be read, and with
them every Collect, the preview and Publish. A second test put one wrong
byte in the first of three lines of the decision log. No act was read any
more, so Today, Undo and Publish failed, and no new act could be logged.

Nothing in the app got the user out of it. They had to find the file and
move it by hand.

The store replaces each file in one step, so it does not damage one
itself. A disk, a restore from a backup, a sync or a hand in the folder
can. The app keeps every brief for good, so one is enough on any later day.

## Five simulations

### 1. Who may know about whom: each reader decides

Every loop over the briefs handles a brief that cannot be read.

- Layers: unchanged. Names that cross: 1, the error.
- What moves: the briefs are listed in 19 places, 7 in the store and 12 in
  six packages over it.
- Next changes: a new loop that forgets the rule stops the app again, and
  nothing says so.
- Cost: no new state. But the file is read and refused again at every
  start and every Collect, and a report cannot tell when it began.

### 2. What changes together: the store sets it aside

The one place that parses a brief renames a damaged one and leaves it out
of the list of briefs.

- Layers: unchanged. Names that cross: 2, the error for a caller that
  already holds the ID, and the hook that tells of it.
- What moves: `readBrief` and the list in `internal/store/`, and the
  seven loops over it that can be the first to read the damaged one.
- Next changes: a new loop over the briefs needs to know nothing.
- Cost: a brief that is gone from the list is gone from the counts too, so
  an email could take a number already sent, see 3.

### 3. Where state lives and how long: a second copy

Every write keeps the file before it, and a damaged one is replaced by it.

- Layers: unchanged. Names that cross: none.
- What moves: `fileio`, for every file of the folder.
- Cost: each act on Today writes twice. A copy one write old hides that
  something was lost, and a brief sent since would look unsent, so it
  could go out twice. The words Forget takes away would live on in the
  copy. Dropped for the whole file. What the counts need is in
  `index.json` already, and that is kept.

### 4. What runs together: checked as the app starts

A pass over every file before the window opens, with a question for each
one that is damaged.

- Layers: a new part before the store. Names that cross: 3.
- Cost: every start reads every brief whole, which the index was made to
  end, and a file damaged while the app runs is not found. Dropped.

### 5. What a test has to build: a log of its own for damage

A list of the files to leave alone, kept in `ethertimes.json`.

- Layers: unchanged. Names that cross: 1.
- Cost: easy to test, but the state of a file is then kept in two places
  that can disagree, and that file can be damaged too. The name of the
  file says it as well. Dropped.

## What converges

- What is damaged costs what was in it and nothing else: all five.
- The store decides it, in the one place that parses: 2, 3 and 5.
- The damaged file is kept as it is: 1, 2, 4 and 5.
- What was counted of a brief is still counted: only 3, and it is needed.

## The decision

```
the app       cmd/ethertimes-app/damaged.go   a line in the app's log, and a toast for a brief
the parts     stories, collect, discover,     pass over ErrDamaged for an ID they just listed
              review
the store     internal/store/damaged.go       passes over a brief, tells of it, keeps its index
              internal/store/decisions.go     passes over a line of the log
the disk      briefs/<id>/brief.damaged.json  the bytes of one that is no JSON
```

- **Damaged means that no build of this version can read it.** A brief of a
  newer build and one the disk did not give may be whole. Those are refused
  as before and stay where they are.
- **Only one that is no JSON any more is moved.** One wrong character in a
  time leaves JSON that does not fit. It is passed over the same way and
  stays, since a later build may read it, and `index.json` says so, so it is
  not found again at each start.
- **A damaged brief is no brief.** No list, no calendar and no count of
  stories reads it. Its `index.json` still says whether it went out and
  which items it told, so no email's number is given twice, its news does
  not come back as new, and the next brief starts where it ended. For that
  the index is written as a brief gets further on its way out, a few times
  a day. The items of one that did not go out reached nobody, so they are
  news again.
- **Its ID is not given again.** The decision log and the newsletter
  service know the brief by it. The next brief of that day ends in `-2`.
- **A line of the log is passed over where it stands**, since nothing
  rewrites a line. It keeps its number, so no two acts have one.
- **It is said once.** A brief in a toast with Report, and the report
  brings the file. A line of the log only in the app's log, because it is
  passed over at every start and there is nothing to do about it.
- **The words still go after 60 days.** Forget empties the file and takes
  the pages away, and the empty file still says there was a brief.

## What follows

- `ethertimes.json` stays as it was: damaged, the app says so in an alert
  and does not open. It holds the sources and what was spent, and going on
  without it would start with neither the user's sources nor the money
  counted against a budget.
- The brief the user works on can be the damaged one. Its stories are lost
  to Today, and the next Collect starts another.
- An act on a damaged line is lost to Undo and to what learns from the log.
- The queue of a damaged brief is lost with it. The next brief takes over
  that of the one before.
- A brief that went out under a build before this one says so in its index
  once the app has counted, which it does as it is opened.
- It costs one check that the bytes are JSON, only for a brief that did not
  parse, and one small file written as a brief goes out.
- What would show it wrong: a `brief.damaged.json` whose bytes are whole, or
  an email with the number of the one before.
