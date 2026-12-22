# A build made on the Mac, as a second way to update

## The problem

The user, 17 December 2026: "as soon as the commit is pushed by an agent, I
could theoretically just click update in the app for the pull request, and
then it fetches the code, builds it locally, and just runs the app and
replaces everything using the locally built source code. So that I might
be able to get an update quickly within 30 or 60 seconds. Because right
now, I'm sometimes waiting like 5, 10, or 20 minutes, if not more,
especially when the GitHub API is down." They first asked for it on 10
December, as a separate thing for them as the developer.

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
  the Go app 2.4 to 2.6 s, the interface 3.1 to 3.7 s, on 10 December.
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

### 3. What a program may do: install nothing

The programs never run a package manager, CLAUDE.md said. Held to that,
the build would be `go build` and `npm run build` over the copy, with
the interface's packages and llama-server taken from what is there, and
nothing fetched. But a commit that changes `package-lock.json` then
builds with the packages of an older one, and nothing says so, and the
version would claim a build GitHub never made. And it is a second recipe
of the build beside make, which drifts the day either changes. Dropped,
as a whole. What is kept: the arrow is offered only where `Builder.Tools`
finds Go, Node and Homebrew's Python, what `scripts/tools.sh` would ask
Homebrew for, so make never starts Homebrew. Only the packages the commit itself pins are fetched, npm's from its
lockfile and pip's cmake with its hashes. The user chose the build with
make on 17 December 2026.

### 4. What runs together: a program of its own for the build

The build could run in a helper program, so a crash in it never ends the
app. But the build is git and make already, programs of their own, and
the app only starts them and reads what they said, the way it starts a
recording or `open`. A helper would add a program to ship and a channel
to it for progress, for no failure the app does not already survive: a
job that goes wrong fails itself. Dropped. What is kept: the build runs
on the controller's own goroutine, under the check's context, so picking
another channel or quitting stops it, and only one runs at a time.

### 5. One state machine: two getters under one check

`checkOnce` decides, for a download, whether the build is the one
running, already ready, to be swapped, not to be taken again or ready
now. A build here needs the same decisions. So one check could make them
once, over a getter, Wails' updater or the builder, each with "the
newest" and "get it". The two modes could then not disagree at their
seam, where a build made here was once replaced by an older download.
But the two getters are not one shape: Wails' check reads the list and
hands back a signed release with a size to count down, a build here asks
git and has steps and no size, and the list is only its check of trust.
Folding them means reshaping the check every update goes through, the
one the user relies on every day, in the same change as a new way to
update. Not now: `checkBuild` beside `checkOnce`, with the seam held by
a test, and the fold as a refactoring of its own, once both run.

## What converges

- From 1 and 4: a package under `updates/` that knows git and make,
  and nothing of the app. The controller keeps the state, the held
  build, Relaunch and the way out for both modes.
- Where state lives: the pick is what Updates follows, so it goes in
  `updates.json` beside the channel. The copy of the code can always be
  fetched again, like the downloads in the user's caches, so it is
  `~/Library/Caches/The Ether Times/source`, outside the app's folder,
  and a report or a backup never carries it. A build is staged beside
  the app, as Wails stages its downloads, so it goes in by a rename.
- What a test builds: the builder takes a `Runner` and an `afero.Fs`, so
  a test runs no git or make and goes to no disk. In the app the runner
  is `engine/tool`'s, each program in a process group of its own, so a
  build called off ends with every program make started. The controller
  takes a `builder` interface, which its tests hand in.
- From 3: make never starts Homebrew, since the tools it would install
  are required before the arrow is offered. `INSTALL=0` was tried and
  left out llama-server, which make's install step builds.
- From 5: two checks for now, and in the mode from GitHub a build made
  here is replaced only by GitHub's build of the channel's newest commit,
  as git names it. Since 22 December 2026 that holds on its own channel
  only: another channel picked gets the build GitHub has of it at once.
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
`make`, which fetches the commit's npm and pip packages, never
Homebrew. A build here is signed ad hoc, as make signs it today, so macOS
may ask again for the microphone after one. Signing it with the
Developer ID in the keychain is the next change, in the builder alone.
Dropped since: on 22 December 2026 the user chose to leave these builds
signed ad hoc, since a build made here is there for speed.

It would show it was wrong if a build here took much longer than 60 s
after the first, or if the copy of the code drifted from what GitHub
builds, which the shared version would then hide.

## Later: the open pull requests from GitHub's API

On 18 December 2026 the workflows used up their hourly calls to GitHub,
"API rate limit exceeded for installation", and every publish run
failed from 13:12 UTC. No build of the newest pull request was published, so
the channel list did not name it, Updates did not offer it, and Build on
this Mac would have refused it for lack of a claim. The user: "we don't
need a workflow in order to know which pull requests are up, in order
to know which commits to fetch." And: "the mechanism of just going via
the available pull requests should only be used if I select the build
on this Mac option in the updates page. Updating via the GitHub builds
should just stay as it is."

What was measured that day. The 4 open pull requests were all of this
repository's branches. `git ls-remote` named 139 `refs/pull/N/head` and
13 branches. Of the 8 pull requests whose head was a branch's head, 4
were closed, their branches never deleted.

### Five simulations

1. **Who may know about whom.** `updates/build` learns which pull
   requests are open from GitHub's API, beside the commits it asks git
   for, and the app asks it in the mode build. What crosses: `Pull`,
   with its number, title, head and `Ours`, `Builder.Open` and `Find`.
   The app lists and trusts from that in the mode build and from the
   list in the other. One package, one field, one method on the
   builder's interface.
2. **What changes together.** `updates.Source` reads the pull requests
   too and lays them into the one `List` as builds with no zip, so both
   modes list the same. Dropped: Update from GitHub would change, which
   the user ruled out, and builds that are not builds would cross the
   one check of trust every download passes.
3. **What a program may reach: git alone.** `git ls-remote` on the
   branches and the pull request heads, a pull request being ours when
   its head is one of the branches' heads. No API and no key. Dropped:
   git does not say what is open. It offered the 4 closed pull requests
   above, and missed one whose head had moved on from its branch for a
   moment.
4. **Where state lives.** The pull requests read are kept in memory
   only, read again on every look, with GitHub's ETag so an answer of no
   change costs no call. What is ours never changes, so it is kept in
   memory as before, and a pull request found ours is built while the
   API cannot be asked. Nothing new in the app's folder. Kept.
5. **What a test has to build.** The app reads the API itself in
   `cmd/ethertimes-app`, with `net/http`. Dropped: an API answer is
   untrusted and needs a reader made for it and a fuzz target, which
   belong in a package, and the app's tests already hand in a fake
   builder, which can answer the pull requests too.

### What converges

From 1, 4 and 5: `build.Pulls` reads `GET /repos/timmrkz/the-ether-times/pulls?state=open`
with the GitHub token from Settings, whose 5,000 calls an hour are the
user's and not the workflows', and `ParsePulls` reads the answer,
fuzzed. A pull request is ours when GitHub says its head's repository is
this one. With no token an answer is used again for two minutes, since
GitHub allows an address 60 calls an hour and the app looks every
minute. In the mode build the page lists main and the open pull
requests of our own branches, the build's trust is that, and the
channel list is still read, at the same time, but only for what the
API's list does not say: whether a pull request that has gone was merged
or closed, and whether one conflicts with main. It is never asked what to
trust. A token GitHub refuses, one that has expired, is left out and the
API is asked with none. From GitHub, nothing changed. `List.Ours` is
gone, since nothing asks it any more.

Two more were weighed after the review. A pull request found ours only
by the list's claim is no longer built while the API cannot be asked
and the list can: a second path of trust for a case that needs both
GitHub's API down and Actions up is not worth its upkeep. And the
build could fetch `refs/heads/` and the branch the API names, in place
of `refs/pull/N/head`, so git could only ever fetch code that is in
this repository. Not chosen: the head repository of a pull request
never changes, so the check already holds, and a branch name is one
more untrusted text to hold to a schema and pass to git.

It costs one small call a minute in the mode build, an answer of no
change on most. Its trust is GitHub's API over HTTPS in place of the
update key's claim. Both come from GitHub in the end, since publish.yml
gave a claim to the branches the same API named, and only someone who
can push to the repository can make a branch in it.
