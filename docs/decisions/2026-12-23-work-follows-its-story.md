# Work on a story follows the story, not the brief it began in

23 December 2026, for research on a queued story lost at Publish.

## The problem

The user queues a story for tomorrow while it is researched, and
publishes today's brief. A move never ends the research of a story, as
the user asked on 18 December 2026, so it runs on. When it has what it
was asked for, minutes later, all of it is thrown away, and a toast says
the brief has already been sent. The story goes into the next brief with
no research and no drafts.

Made to happen on main at 1512e62 by a test that holds the first ask of
the research, and read from the code:

- What work on a story writes, its drafts, what research found and its
  place, went through `Store.UpdateOpen`, which refuses a brief that went
  out, one Publish holds and one not the newest.
- So the same research is lost in three ways: the brief went out, the
  brief is being sent this moment, and the next brief began, also when
  the last one never went out.
- `carryQueued` copies a queued story into the next brief under the same
  ID, with whatever it had by then.
- The app knew its running work by brief and story, so in the next brief
  Stop did not find it and Today showed the story with nothing running.
- The research a Relaunch ends is marked on its story through
  `UpdateOpen` too, so on a queued story of a sent brief the mark was
  refused and nothing started it again.

## Five simulations

**1. Where state lives: the store says where a story is now.** The store
is what moves a queued story, so it remembers in memory which story went
into which brief, `Store.Home`. A new update, `Store.UpdateWork`, takes
the brief the work began in and the story, finds the brief that holds it
now, and writes there. On a brief that went out it takes a story that
was not sent and refuses one that was, by the compare `UpdateUnsent`
already makes. Names that cross: `Home` and `UpdateWork`. What work
writes changes its call from one update to the other. The work the app
knows is kept by story and asks `Home` which brief it is in. About 150
lines.

**2. Who may know about whom: the running work holds its story.** The app
hands each research a handle that knows its brief, and every write asks
it first. The store stays as it is but still refuses the write on a sent
brief, so `UpdateUnsent` has to be opened to work too. Between the ask
and the write the next brief can begin, so every caller tries again, and
there are nine of them.

**3. What runs together: opening the next brief tells the work.** The
collection, as it opens a brief, tells the app's work which stories went
along, and the work takes the new brief. The two run on their own
goroutines, so a write in the moment between finds the wrong brief, or
the work waits on the opening. It says nothing about a brief that went
out with no next one yet, which is the case in the issue.

**4. What changes together: Publish ends the work and the next brief
starts it again.** As a Relaunch does with its marks, `MarkResume`.
Nothing new crosses a layer. But minutes of the language model are
thrown away and paid again, the story has nothing until the next
Collect, a day later, and that Collect waits behind it.

**5. What a test has to build: what is found is kept beside the brief.**
Work writes what it found into a file of its own, and whoever opens the
story next puts it in. A second home for what a story has, two places to
read on Today, in the preview and in the carry, and an order in which
they win over each other.

## What converges

In 1, 2, 3 and 5 the work is kept and lands on the story, which has the
same ID in both briefs. In 1, 2 and 4 the store goes on being the one
that says what a sent brief takes. 2 and 3 both end up asking the store
where the story is, and both have a moment between the ask and the write.
Only 1 asks and writes under one lock. 4 throws away what the user
waits for, and 5 brings a second home for state, both dropped.

## The decision

Simulation 1, drawn as layers, each using only the ones under it:

    bindings    redrafts, liveReads           work kept by story, asks Home which brief it is in
    review      landing, Researched, placed   the drafts and the file land, logged on the brief that holds the story
    stories     Editor.Redraft                reads the story where it is, writes a round there
    store       Store.UpdateWork, Store.Home  finds the brief and writes under one lock, what went out stays

What the user presses, Research, Draft or Polish, still goes through
`UpdateOpen`: only what lands later follows the story. Where a story went
is kept in memory alone, since no work outlives the app, and a mark a
Relaunch left goes along on the story itself.

## What follows

It costs a compare of what went out, twice, on each write of work on a
sent brief, and a look in a map on each other write. It buys that no
research of a story still waiting is lost, whatever its brief does. A
story that was sent, or that stayed on its day, takes nothing more, as
before. It would be wrong if a story were ever carried under another ID,
or if a resend of a sent brief came out different after work landed on a
story it did not send.
