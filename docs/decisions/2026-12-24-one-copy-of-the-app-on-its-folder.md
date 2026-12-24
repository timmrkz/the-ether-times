# One copy of the app on its folder

24 December 2026, found reading the code.

## The problem

Nothing stopped a second copy of the app on the same folder. macOS brings
the running app forward when the same app is opened again, but not when it
is started from another place, by `make run`, `open -n` or another `.app`.

`store.Open` reads `ethertimes.json` once, and each `Store.Update` writes
the whole file from memory. A throwaway test opened two stores on one
folder: a setting changed in the first took away the source the second had
added and the money it had counted against X's budget. What is being sent is
known only in memory too, so both copies could send the same brief.

A record of the same day,
[no update goes in under an open app](2026-12-24-no-update-goes-in-under-an-open-app.md),
gave the folder a lock on `open.lock`: open copies held it shared, beside
one another, and the step that moves the app's bundle held it alone. It
said that two copies still write over each other, and that this can build
on it.

The store is not the only one in the folder. The app's log, the trial of a
build and `updates.json` are written there before or beside it.

## Five simulations

### 1. Who may know about whom: Wails' single instance

Wails has an option for it, `SingleInstance`: a locked file in the
temporary folder, and a message to the first copy.

- Layers: unchanged. Names that cross: none.
- What moves: `application.New` comes after the log, the trial and the
  store are opened in `main`, so what it is made of would move over
  them. A second copy would count a start of a build on trial until then.
- Cost: few lines. But macOS clears files of the temporary folder nobody
  touched for some days, and an app left open longer loses its lock with
  the file. The lock says a name is taken and not a folder, and no test of
  ours reaches it. And a copy that shows an alert holds it, so the next one
  opened ends without a word, which a test on Linux showed. Dropped.

### 2. What changes together: the store refuses

`store.Open` takes the lock, as the issue asked.

- Layers: unchanged. Names that cross: `Store.Close`, 1, called wherever a
  store is opened.
- What moves: 21 test files open a store, 65 times, many twice on one folder in
  memory, as a restart. A folder in memory has no lock of the system's, so
  the store would need a second kind of lock for it.
- Cost: the most, and the log and the trial come before the store and stay
  open to both copies. Dropped.

### 3. Where state lives and how long: a lock as long as the process

`main` locks a file in the app's folder first of all, and holds it until
the process ends. The system lets go of it however that happens.

- Layers: only the app's Go side. Names that cross: none.
- Next changes: whatever else comes into the folder is held by it too, as
  the step that moves the bundle is.
- Cost: one file of about 200 lines, and the system's own lock, `flock`.

### 4. What runs together: both copies run and share

Every `Update` reads the file again under a lock, changes it and writes it.

- Layers: unchanged. Names that cross: none.
- What moves: 53 calls of `Store.Read` would go to the disk, and the
  briefs, the index, the maps and the queue kept in memory each need the
  same.
- Cost: every act slower, and publishing still needs to know that the other
  copy is sending. Two windows on one brief is nothing anybody asked for.
  Dropped.

### 5. What a test has to build: a save that sees it is late

The file carries a number that goes up with each write, and an `Update`
that finds another number than its own is refused.

- Layers: unchanged. Names that cross: 1, the error every save can give.
- Cost: testable in memory. But it is seen only after both copies did
  their work, one of them loses it, and the decision log and a send are not
  covered. Dropped.

## What converges

- One copy, not two that share: 1, 2, 3 and 5.
- A lock the system holds, so a crash leaves nothing behind: 1, 2 and 3.
- It is on the folder, since the folder is what is hurt: 2, 3, 4 and 5.
- It comes before the first file of the folder is opened: only 3.

## The decision

```
the app       cmd/ethertimes-app/main.go      onlyCopy, first of all that main does in the folder
the step      cmd/ethertimes-app/install.go   aloneIn, while it moves the bundle
both          cmd/ethertimes-app/running.go   the lock, what its holder says it is, the refused copy
the system    open.lock in the app's folder   flock, let go of as the process ends
```

One holds the folder at a time, and writes into the file what it is and its
process: an open app, an app on its way out, or a build going in. Nobody
holds it shared any more. What a start does depends on the holder:

- **An open app** is called forward with a signal to the process it wrote,
  and the second copy ends. It writes nothing, not even the app's log. The
  signal is `SIGCONT`, which does nothing to a program that does not listen
  for it.
- **An app on its way out** is waited for, up to a minute, since quitting
  takes a moment and the app opened again in it should open. On Relaunch
  the app does not say it is on its way out, since the new build is opened
  by itself.
- **A build going in** is waited for too. When the app finds another file in
  the place of its program after the wait, it opens that build and ends.
- **None of them in time, or one of a build before this**, and an alert says
  which it is.

An app that opens another build in its place, or undoes its own, says it is
on its way out and keeps the lock until it ends, so nobody comes between.
The step is refused by any holder, and the open copy finds the build again.

**The copies of the program that are not the app**, one that reads a PDF or
checks that a build loads, never ask for the lock. **A disk that takes no
lock** is a line in the log, and the app opens and updates as before.

## What follows

- It costs one file opened and locked as the app starts.
- `make run` while the app is open brings the open app forward and says in
  the terminal to quit it first.
- On Relaunch, an app opened by hand while the build goes in no longer
  leaves two open: one of them calls the other and ends.
- What would show it wrong: the app not opening while no copy of it runs,
  or a new build that does not come up after Relaunch.
