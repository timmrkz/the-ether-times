# A build made on the Mac, as a second way to update

## The problem

The user, 17 December 2026: "as soon as the commit is pushed by an agent, I
could theoretically just click update in the app for the pull request, and
then it fetches the code, builds it locally, and just runs the app and
replaces everything using the locally built source code. So that I might
be able to get an update quickly within 30 or 60 seconds. Because right
now, I'm sometimes waiting like 5, 10, or 20 minutes, if not more,
especially when the GitHub API is down." It is issue #19, which they asked
for on 10 December as a separate thing for them as the developer.

On the mockup they chose one split button over a switch in Settings: "why
not just have a dual button like we have for publish, where you can select
the option and then you just update that way, or like check that way, etc.
So that the mode is just switched and everything else works the same.
Then we also don't need a second row." Then: "Build it like this, please."
That is also their yes to the app running `make`, which installs the
interface's packages with npm when its lockfile changed.

What was measured on the code as it is.

- A push reaches the app in about 5 minutes when nothing waits, on 16
  December: the build about 196 s on GitHub's Mac, publishing about 90 s,
  then the app's next look. GitHub took up to 12 minutes more when it
  found no Mac.
- The channel list that tells the app a newer commit exists is written by
  `publish.yml`. When Actions stops, the app does not even learn that a
  commit was pushed.
- A warm build after a one-line change, in a cloud session on 4 cores:
  the Go app 2.4 to 2.6 s, the interface 3.1 to 3.7 s, issue #19.
- `make app` already builds the bundle the user runs, signed ad hoc. A
  build made by make has no channel and follows nothing, because
  `buildVersion`, `buildChannel` and `buildCommit` are only set by
  `builds.yml`.
- `updating` in `cmd/ethertimes-app/updates.go` holds the build that is
  ready as a `*updater.Updater`, and `install.go` puts in place only a
  folder Wails unpacked, named `wails-update-*`.

## Five simulations

### 1. Who may know about whom: a builder under the app

A package `updates/build` knows git, make and a folder, and nothing of
the app, the page or Wails. The app's `updating` holds one more thing, a
`builder`, and in the build mode asks it for the newest commit of the
channel and for a build of it, where it would ask Wails' updater for a
release and a download. What crosses the new boundary, counted: `Builder`,
its `Newest` and `Build`, `Built` with `App`, `Version` and `Commit`, and
`Runner` for the programs it starts. The state, the held build,
Relaunch and the way out stay the controller's, so both modes share them.
Next changes, signing with the Developer ID or a step shown on the rule,
touch only the builder. Cost: one package with its tests, a field and a
branch of `checkOnce`, the held build as an interface. One pull request.

### 2. What changes together: the build as a provider of Wails' updater

A second `updater.Provider` whose `Check` answers the newest commit as a
release and whose `Download` runs make and writes the built app as a zip
into the updater, which unpacks it beside the app. Nothing else in the
controller changes. But Wails checks every download against the update
key's signature, whose private half lives only in GitHub, so a build
here would need a second key on the Mac or a way round the check. And a
zip packed to be unpacked again costs a few seconds of the 30. Dropped:
it bends the one check of trust there is, which `updates/` must never
hold a second of.

### 3. Where state lives: the copy of the code in the caches

The question is where the copy of the code and the pick of the mode
live. The pick is what Updates follows, so it goes in `updates.json`
beside the channel, written whole the way a pick is. The copy of the
code is a file that can always be fetched again, like the builds already
downloaded, which live in the user's caches, `~/Library/Caches/The Ether
Times/builds`. So the copy is `~/Library/Caches/The Ether Times/source`,
outside the app's folder, and a report or a backup never carries it.
Go's and npm's own caches stay where they are, shared with any make the
user runs. A build is staged beside the app, as Wails stages its
downloads, so it goes in by a rename. Cost: none beyond 1.

### 4. What runs together: a program of its own for the build

The build could run in a helper program, so a crash in it never ends the
app. But the build is git and make already, programs of their own, and
the app only starts them and reads what they said, the way it starts a
recording or `open`. A helper would add a program to ship and a channel
to it for progress, for no failure the app does not already survive: a
job that goes wrong fails itself. Dropped. What is kept: the build runs
on the controller's own goroutine, under the check's context, so picking
another channel or quitting stops it, and only one runs at a time.

### 5. What a test has to build: a runner handed in

A test of the build mode must not run git or make, nor go to the network
or the disk. So the builder takes a `Runner`, which in the app starts
programs and in a test answers from a table, and an `afero.Fs` for its
few files: whether the copy exists, the engine's version in it, the
folder a build is staged in. The controller takes a `builder` interface,
which its tests hand in, the way they hand in Wails' updater today, and
which says when each step is reached, so a test holds a build in hand
without a clock.

## What converges

- From 1, 3, 4 and 5: a package under `updates/` that knows git and make,
  and nothing of the app. The controller keeps the state, the held
  build, Relaunch and the way out for both modes.
- From 3: the pick in `updates.json`, the copy in the caches, the staged
  build beside the app.
- From 5: a `Runner` and an `afero.Fs` handed in, and a `builder`
  interface in the controller.
- From 2, only the lesson: the build here never passes through Wails'
  updater or the update key. It is trusted because the user's own Mac
  made it from a commit git fetched over HTTPS from GitHub.
- Only a pull request of this repository is built. A pull request from a
  fork has the same `refs/pull/N/head`, so before it builds `pr-N` the
  app checks that the channel list names `pr-N` with a claim signed by
  the update key, which only builds of this repository's branches get.
  Main is always `refs/heads/main`.
- A build made here is stamped with the same version GitHub's build of
  that commit gets, `updates.VersionOf`, so when GitHub's build comes
  the app sees it already runs it and downloads nothing. It also says it
  was built here, `buildHere`, which the version line shows.

## The decision

```
the interface    Updates: one split button, its arrow picks the mode
      |
the app          updating: one state, one held build, Relaunch, the way out
      |                 \
updates/         updates/ (the list, Wails' source)   updates/build (git, make, stage)
      |                                                   |
programs         Wails' updater                       git, make, ditto
```

- `updates/build` takes a channel, finds the newest commit with `git
  ls-remote`, fetches it into the copy with `git fetch --depth=1`, checks
  it out, runs `make app` with the version, channel and commit, and moves
  the bundle into a folder `ethertimes-build-*` beside the app.
- `updating` gains the mode. In the build mode a check reads the list for
  the claim, asks the builder for the newest commit, and builds it when
  it is not the one running, the phase `building` in place of
  `downloading`. A commit whose build failed is not built again by itself,
  only by Check, so a broken commit does not take the processor every
  minute.
- The held build is anything with a staged path, a Wails updater or a
  build made here. `install.go` takes a folder named `wails-update-*` or
  `ethertimes-build-*`.
- The arrow offers Build on this Mac only where the tools are there: the
  Xcode command line tools, Go and Node. A customer's Mac has none of
  them and sees a plain button.

## What follows

It buys an update in about 20 to 30 s after a push, estimated from the
times above and not yet measured on the user's Mac, and one that comes
while Actions is down, as long as git on GitHub answers.

It costs the processor a build for every push while the mode is on, a
first build of a few minutes, llama-server included, and the app running
`make`, which may install npm packages, and Homebrew's tools when one is
missing. A build here is signed ad hoc, as make signs it today, so macOS
may ask again for the microphone after one. Signing it with the
Developer ID in the keychain is the next change, in the builder alone.

It would show it was wrong if a build here took much longer than 60 s
after the first, or if the copy of the code drifted from what GitHub
builds, which the shared version would then hide.
