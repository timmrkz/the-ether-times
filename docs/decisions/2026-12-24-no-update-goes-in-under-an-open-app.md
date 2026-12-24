# No update goes in under an open app

Replaced by
[2026-12-24-one-copy-of-the-app-on-its-folder.md](2026-12-24-one-copy-of-the-app-on-its-folder.md)
in how the lock is held.

Builds on
[2026-11-28-a-build-that-does-not-start-is-undone.md](2026-11-28-a-build-that-does-not-start-is-undone.md).

In 29 words: every open app holds a lock in its folder, and whatever
moves the app's bundle needs that lock alone. An app opened again right
after quitting keeps its bundle.

## The problem

The user, 24 December 2026: "Address the first 3 issues". This is
one of them, found the same day in a hunt for flaws in the code.

A build that is ready goes in as the app quits. The step that does it
waits for the process that quit, and then starts the new program once
to see that it loads, which can take seconds. Then it moves the app's
bundle away. It never asks whether the app was opened again since. A
test opened a second copy while the build was loaded, and its bundle was
swapped under it.

That copy then runs with the files of another build around it. What it
opens later, llama-server or a library, is the new build's, whose
SHA-256 it does not know. And the next build that starts removes the
bundle it came from. The build before, put back after a build that did not start, is
moved by the same few lines and had the same hole.

The time it takes on the user's Mac was not measured.

## Five simulations

1. **Who may know about whom.** The step knows only the process it is
   told of, so it looks for others itself: every process whose program
   lies in the bundle, from `ps` or `libproc`. Moves nothing. Cost: a
   look is over the moment it ends, so an app opened between the look and
   the move is still swapped. It reads what another program prints, and
   Linux and macOS print it differently.
2. **What changes together.** The bundle and the right to move it. Every
   copy of the app holds a lock, shared, and the step takes the same lock
   alone while it moves the bundle. Names that cross: one file,
   `open.lock` in the app's folder, and one function handed to the
   step and the undo, `alone`. An app opened while a build goes in waits
   the moment that takes, and then opens the build that went in. Cost:
   one more file, and one more thing a start does.
3. **Where state lives.** Which copy is open is written in a file, its
   process id, as `trial.json` does for a build on trial. The step reads
   it. Cost: a copy that crashed leaves its id behind, and the system
   gives that number to another program later. It would then hold every
   update back until somebody clears it.
4. **What runs together.** The build goes in at the next start and not on
   quit: the app moves its own bundle first thing and opens itself again.
   No step runs beside an app. Cost: every start after an update is
   slower by the load, the move and a second opening, which is the wait
   that going in on quit was made to avoid. Two copies opened at once
   still race.
5. **What a test has to build.** The least a test could prove: the step
   asks once more, right before the move, whether the app was opened,
   through a function handed in. That is 1 or 2 behind one name, and it
   says what a test needs, folders and a copy that opens at a chosen
   moment. With a lock the copy in the test is the lock itself, taken by
   the test, so nothing is stood in for. With 1 it needs a real process.

## What converges

- **The question is asked right before the move**, in 1, 2, 3 and 5, not
  when the app quit.
- **The answer has to hold until the move is done.** Only 2 gives that,
  since an app that opens in between has to wait.
- **A crash must clear itself.** 1 and 2 do, because the system ends the
  hold with the process. 3 does not.
- **The app is left whole when somebody has it open**, in all five. The
  build is not lost: the open copy finds it again.

Dropped: the list of processes of 1, the process id of 3, and the move at
the next start of 4.

## The decision

Simulation 2, with the function handed in of 5.

```
the app       holds open.lock shared, from its start until its
(running.go)  process ends
the step      loads the new program, then takes open.lock alone,
(install.go)  moves the bundle, writes trial.json, lets go, and on
              Relaunch opens the new build
the undo      takes it alone too, in the step or in the build on trial,
(trial.go)    which holds it shared again after
```

- **Held by another copy:** the step moves nothing, opens nothing and
  clears the build it was to put in. The open copy finds that build again
  and has it ready for its own quit.
- **An undo that cannot be done** lets the build on trial start. It ended
  every start before, and no app would have opened at all. That app holds
  the lock again, like any open one.
- **A disk that knows no locks** says nothing about other copies, so the
  build goes in there as before.

## What follows

- A start takes one lock more, 0.006 to 0.007 ms in five runs of a Go
  benchmark on a cloud machine, not kept.
- An app whose program macOS started just before the move, and that asks
  for the lock just after it, is not seen. That is the time a program
  needs to reach `main`, where it was the whole load before.
- On Relaunch, an app opened by hand in the moment of the move opens the
  new build, and so does the step, so two are open.
- The lock says whether another copy is open. Two copies still write over
  each other's files, which is known and not solved here. That can build
  on it.
- It was wrong if a build still goes in under an open app: the app's log
  says when a start waited, and the step's log when it left the app
  alone.
