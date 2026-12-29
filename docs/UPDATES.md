# Updates

How the next version of The Ether Times reaches the Mac. This page was
the research behind the updates of the app this one began as, written
before any code, so the decisions at the end are made once. The packaging it
builds on is in [PACKAGING.md](PACKAGING.md).

## What an update is

An update replaces `The Ether Times.app` as a whole, and nothing else. The app
checks whether there is a newer version, downloads it, checks that it is
really ours, and swaps it in the next time the app starts. Everything the
customer made stays where it is.

**It downloads only what changed.** Each build is also published as a
zip that stores its files as they are, and beside it the build publishes
its parts: that zip in order, as its few bytes of headers and each file
named by its SHA-256. Every file is also published on its own, packed
with zstd, as a piece named by that SHA-256, once, whichever build holds
it. A piece published by an earlier build may have been packed by an
older zstd package into another size, so the parts name the size the
release holds. The app puts the stored zip together from the files it already has
with the same bytes and the pieces it downloads for the rest, and Wails'
updater checks that zip against its own signature as it checks any. A
usual update is the app program alone, about 7 MB of the 67.5 the whole
zip once weighed. A file that changes in the app while the update is put
together is downloaded as its piece. When the pieces it lacks weigh more
than the stored zip packed with zstd, about 33 MB, or the parts do not
work, a piece is gone or a panic stops the putting together, the app
downloads that packed zip instead. The stored zip itself is never
uploaded. The deflated zip stays at its address, signed as before, for
the apps from before parts. See
[the decision record](decisions/2026-11-18-an-update-downloads-only-what-changed.md).

**And of a changed file, only the bytes that changed.** A change to the
code moves addresses in the app program, not its whole size. So each
build also publishes a patch of each changed file, in bsdiff's format,
made by the release tool's own bsdiff in `updates/diff.go` and packed
by the system's bzip2, against the
same file of the builds an app is likely to run: every build a
channel's entry names, and the newest build of up to three channels
whose entry names it no more, a pull request just merged above all. The parts name
each patch by the SHA-256 of the file it starts from. An app that holds
that file downloads the patch, a few hundred kilobytes in place of a 7
MB piece, and makes the file with code of its own, which is checked
against the file's SHA-256 like a piece. A patch that cannot make its
file costs only its piece. The patches go up before the entry, and a
build has at most 60, fewer once the release is nearly full. The app's
log says for each update how many files it kept, patched and fetched.
See [the decision record](decisions/2026-11-28-an-update-downloads-the-bytes-that-changed.md).

That is the same on every platform and in every app that updates itself.
The differences are in who hosts the file, who signs it, what the person
sees, and whether a licence decides who may have it.

## What can be updated and what cannot

| What | Where it lives | How it changes |
| --- | --- | --- |
| The program and the interface | `Contents/MacOS/ethertimes-app`, the interface embedded in it | the update |
| llama-server | `Contents/MacOS/` | the update. It is ours and inside the app, so a newer llama.cpp ships the same way as a change to the interface |
| The speech libraries | `Contents/Frameworks/` | the update |
| `Info.plist`, the icon, the licence notices | the app | the update |
| The speech model and the language models | `~/.ethertimes/models/` | not by the update. The app fetches them itself, as it does on the first run. A new version that wants another model says which, with its checksum, and fetches it with consent, the way it does today |
| The settings, the briefs, the log of decisions and the keys | `~/Library/Application Support/The Ether Times` | never replaced. A new version reads what the old one wrote, and an older one leaves a file a newer one wrote as it is |

And what an update cannot do:

- **Change the machine.** The app needs macOS on Apple silicon. A version
  that needs a newer macOS than the customer has must not be offered to
  them. The feed says, per version, which macOS it needs, and the check
  leaves out what cannot run.
- **Replace a running app.** The swap happens after the app has quit, by a
  small helper, and the new version starts in its place. So an update
  never interrupts work in hand: it waits for the app to quit, the same way
  Cmd+Q waits for a search.
- **Replace an app it cannot write to.** An app started from the disk
  image, one macOS has moved to a hidden place because it was never
  dragged into Applications (App Translocation), or one in a folder the
  person has no right to write. Each needs its own answer: say where to
  move it, or ask for an administrator's password.
- **Go back.** An update is a step forward. A bad release is fixed by the
  next one, not by stepping customers back, because a newer version may
  already have written files the older one cannot read.
- **Change what was sold.** Whatever the licence promised on the day of
  purchase holds for that customer.

## How it works behind the scenes

Every self-updating app in use today does the same five things.

1. **A feed.** A small file on a web server lists the newest version, what
   it needs, where to download it, its size, its checksum and its
   signature. Sparkle calls this an appcast, an RSS file. Tauri calls it
   `latest.json`. The app fetches it now and then.
2. **A comparison.** If the feed's version is newer than the running one,
   and this machine can run it, there is an update.
3. **The download**, to a staging folder, with progress.
4. **Two checks of trust.** The download is signed with a key only we
   hold, and the app carries the public half, built in, so a file that
   was swapped on the server or on the way is refused. And the new app
   inside it is signed with our Apple Developer ID and notarised, as the
   first download was, so macOS runs it without a warning. Two keys, two
   jobs: Apple's says who made it, ours says this update belongs to this
   app.
5. **The swap.** When the app quits, a helper moves the old app aside,
   puts the new one in its place and starts it. It throws the old one
   away once the new one says it started. If anything fails on the way,
   or the new one never says so, it puts the old one back.

**The update key must never be lost.** Every copy of the app in the world
carries its public half. Without the private half, no update can ever
reach those copies again, and every customer would have to download the
app by hand once more. It lives in the release workflow's secrets and in
one offline backup, and nowhere else.

## The ways it is done

### Sparkle

The standard for Mac apps sold outside the App Store, open source, in use
for twenty years. It does all five steps and more: delta updates, which
download only what changed, phased rollouts, where one group of customers
is offered a release a day before the next, channels such as beta, a
critical flag, an administrator prompt when Applications is not writable,
and the standard update window every Mac user has seen. It signs with
Ed25519, `generate_appcast` writes the feed and the signatures, and the
public key goes in `Info.plist`.

For us it has two costs. It is an Objective-C framework, so the Go app
would reach it through cgo and a small bridge, the way `chrome_darwin.go`
reaches the window. And its window is its own, drawn by AppKit, not the
app's interface. It is macOS only. Windows has WinSparkle, which speaks
the same feed.

### Wails' own updater

The Wails we pin ships an updater,
`pkg/updater`, reachable as `app.Updater`. Read in the module source:

- It is Go, on every platform, with no bridge.
- It reads its releases from any of four sources: a **Sparkle appcast**,
  unchanged, **GitHub Releases**, **Keygen**, a licensing service, or an
  endpoint of our own.
- It verifies a SHA-256 or SHA-512 digest and an Ed25519 or ECDSA
  signature against a public key set when the app is built. A release
  that carries a signature and meets no key is refused, not installed.
- It unpacks a `.zip` or `.tar.gz` holding exactly one `.app`, refuses
  paths that escape the archive, and unpacks it beside the app, so the
  swap is a rename on one disk. After the app quits, a helper checks the
  build against the app it replaces, keeps a backup, swaps the bundle,
  and restores the backup if the new one fails its check or does not
  start. The app quits only once the helper says it is ready.
- It can check on a timer, and it has channels.
- It comes with a window of its own, with release notes, progress and
  Install, Skip, Remind and Cancel. It can also run with no window at all,
  `WindowNone`, and report every step as an event, so the update can be
  drawn by our own interface, with our own rule.

What it does not do, as far as the source shows: ask for an administrator's
password, update an app that macOS has translocated or that runs from a
disk image, or download only what changed. Because it unpacks beside the
app, an app that may not write to its own folder already fails at the
download, and the Updates page says to move it to the Applications
folder.

### The Mac App Store

Apple hosts, signs, sells and updates. The licence is the App Store
receipt, and there is nothing of ours to run. Apple takes 15 percent under
a million dollars a year, 30 above.

The price for this app is the sandbox. Every bundled program has to run
sandboxed too, llama-server included. Possible, and a project of its
own, and not the way for an app made for one Mac.

### No updates in the app

A download page and an email. Customers stay on old versions, and every
fix waits for them to notice. Not a real option for a paid app.

### How other apps do it

Nearly every Mac app sold outside the App Store uses Sparkle. Apps built on
Electron use its `autoUpdater` over Squirrel, which will only install a
signed app. Apps built on Tauri use its updater plugin, which will not
work at all without a signature, and checks it against a public key built
into the app. Chrome and Microsoft run updaters of their own. The shape is
the same everywhere: a feed, a signed file, a swap on restart. The choice
is only who wrote the code that does it.

## What the person sees

What the common apps do, bent to [the interface rules](../CLAUDE.md#interface-rules):

- **The app checks by itself**, once when it starts and then once a day,
  in the background. Nothing is shown while it does. What the app can do
  by itself, it does.
- **An update available is a quiet mark**, in one place, never a box: the
  box over the workspace is only for what cannot be taken back, and an
  update can always be put off. Where the mark sits is a design question
  for the batch that builds it.
- **Clicking it says what is new**, from the release notes, with **Update**
  and **Later**. Update downloads with the rule every download in the app
  already wears, filling along the foot of the control it was started from.
- **It installs when the app quits**, or at once with **Relaunch** if the
  person asks. Never while a search, a render or a transcription runs.
- **Check for Updates** in the app menu, where every Mac app has it.
- **A setting** to turn the daily check off, for someone who wants to be
  asked.
- **An update that failed** says why in words, and the app carries on as
  the version it was.

## Releases

A release is a tag, and everything after the tag is a workflow.
[PACKAGING.md](PACKAGING.md#who-builds-the-disk-image) already has the
steps up to the disk image. Updates add three:

| Step | What happens |
| --- | --- |
| 1 to 5 | Build, assemble, sign inside-out, make the `.dmg`, notarise and staple, as in PACKAGING.md |
| 6 | Pack the same signed, notarised `.app` as a `.zip` that stores its files as they are, with its parts and a piece for each file, what an update downloads. The `.dmg` stays the first download |
| 7 | Sign the `.zip` with the update key, a secret of the workflow |
| 8 | Write the feed entry: version, release notes, the macOS it needs, size, checksum, signature, channel |
| 9 | Publish the `.dmg`, the `.zip` and the feed where the app looks |

- **Version numbers** are `1.2.3`, one number in one place, `engine.Version`,
  set from the tag by the workflow. A patch fixes, a minor adds, a major
  is what a paid upgrade would be, if there ever is one.
- **Channels**: stable for customers, beta for the user and anyone who asks,
  from the same workflow with a different tag.
- **Release notes** in plain words, written with the pull requests that
  make them, because they are what the person reads in the app.
- **A bad release** is taken out of the feed at once, so nobody else gets
  it, and fixed by the next version.
- **What it needs before it can be tried for real**: batch 5.5, signing
  and notarisation. An update cannot be tested end to end without an app
  macOS will open.

## Updates for pull requests

The user's idea: run the app once, and whenever a pull request gets a new
commit, update the running app to it from inside the app, the way a
customer will update to a release. No terminal, no checking out a branch,
no `make run` again.

It is worth doing, and doing first, for two reasons. It uses the update
path every day, long before any customer does, so whatever is wrong with
it shows up on the user's Mac and not on the customers'. And it is most of the release
workflow already: build, assemble, pack, sign the update, write the feed,
publish. Only Apple's signing and notarisation, the stable channel and the
licence come later.

How it would work:

- **Every push to a pull request builds the app**, in CI, on a macOS
  runner, the same workflow a release will use. It builds
  llama-server, kept in the Actions cache between runs. The
  repository is public, so the runner costs nothing. It is built on the
  push itself, which finds the branch's open pull request, and not on
  the pull request's own event: GitHub runs no workflow for a pull
  request while it is in conflict with main, and a commit pushed to a
  pull request in that state got no build. A branch with no open pull request builds
  nothing. Opening or reopening a pull request builds it too, because
  its branch is pushed before it is opened, and that push finds no pull
  request. A commit is built by its push or by the opening, never both:
  a push builds only for a pull request opened before it, by GitHub's
  record of when it was pushed, and the opening builds the rest, see
  `buildPlan` in `cmd/ethertimes-release/plan.go`. When both built, a
  Dependabot pull request, pushed and opened in the same second, was
  built twice and the second build stopped the first. A pull request
  opened in conflict with main waits for its next push, and so does a
  commit pushed in the same second as the opening, just after it.
  The build is of the branch as it is, not merged with main, so a
  pull request in conflict can still be tested. It also means that
  updating to it takes away what main or another pull request brought
  since the branch began. Before a session sends the user to one, it
  looks up the build they run, named in their last report, and says what
  would go.
- **A commit gets one build.** One that is built already, or that only
  changes the docs against the build there is, gets none of its own.
  `needsBuild` in `cmd/ethertimes-release/needs.go` decides it, for the
  build and for its publish alike. It measures against what is built, not against the push before,
  so a push of the docs that stops the build of a push of code before it
  does not leave that code without a build.
- **Each pull request is a channel**, `pr-N` after its number N, and main is one too. All
  their builds are files of one pre-release, `dev`. A version reads like
  `0.3.0-prN.a1b2c3d`, where `a1b2c3d` is the commit it was built from,
  shortened the way git and GitHub shorten it. It used to end in the
  workflow's run number, which said nothing about what was in the build.
  Nothing orders builds by their version: the app installs whatever build
  its channel has when it is not the one running.
- **Only a development build sees them.** A build made for the user shows, next
  to Check for Updates, which channel it follows: main or one of the open
  pull requests, by number and title. A customer's build is made without
  that list and only ever reads the stable feed.
- **Switching is allowed to go sideways.** Moving from one pull request to
  another is not an upgrade by version number, so a development
  build installs whatever the chosen channel's newest build is, whether its
  number is higher or not. Wails' updater can be given a small source of
  our own that does exactly that.
- **The running build says which it is**, pull request and commit, in the
  About box, so a report from testing always names what was tested.
- **Pull requests from forks are never built for it.** Only branches of this
  repository, which only the user and Claude push to. A development build runs
  whatever a pull request contains, so nothing from outside may get in.
- **Its own key.** The development builds are signed with an update key of
  their own, a different one from the customer key. A leak of it reaches
  development builds and nothing else. See the keys below.

What it can start with and what it cannot:

- **It needs no notarisation.** A file the app downloads itself carries
  no quarantine mark, so macOS runs it without asking Gatekeeper. Each
  build is signed with the Developer ID all the same, see The Developer
  ID below, so macOS knows it as the same app after every update.
- **It takes a few minutes per push.** The build runs in CI after each
  commit, so an update is ready a few minutes after Claude pushes, not at
  once. The pull request says when it is ready: the status Ready to update
  to turns green on the commit that was built.
- **The app lives in one place.** It is installed once, to
  `/Applications`, and updates itself there. An administrator can write
  there without a password prompt, and the user's account is one. `make run`
  still works, for a change the user wants to build themselves.
- **Every build shares one set of settings and briefs.** A pull request
  that changes a file format can leave a file another build cannot read.
  That is rare, it is the same rule a release lives by, and it is the risk
  of switching back and forth between pull requests that are not yet
  merged. Nothing is lost that the newer build does not read again.

### The keys

An update key is a pair of numbers made together, the way an SSH key is:
a private half that signs and a public half that checks. Ed25519, the
same kind Sparkle and Wails' updater use. They are not bought and not
issued by anybody: they are made once, on the user's Mac, with one command.

| Key | Signs | Private half lives | Public half lives |
| --- | --- | --- | --- |
| The release key | what customers download | a GitHub secret only the release workflow can read, behind an environment that waits for the user's approval, and a backup in the user's password manager | in the repository, built into every customer build |
| The development key | the builds of `main` and of pull requests | `ETHERTIMES_UPDATE_KEY`, a secret of the GitHub environment `updates`, which only main can enter, and the password manager | in the repository, built into every development build |
| The development Developer ID | the programs of every build of `main` and of pull requests, for macOS, see The Developer ID | `ETHERTIMES_DEVELOPER_ID` and its password, secrets of the environment `updates`, and the password manager | Apple's certificate, in every signed program |

- **The private half never leaves those two places.** It is not in the
  repository, not in a chat, not on a cloud session's disk. The user makes the
  pair, pastes the private half into the repository's secrets on GitHub's
  settings page, and keeps a copy in their password manager.
- **No branch can read it.** A push runs the workflow file of the branch
  pushed, so whatever the build workflow is given, any branch can take,
  by rewriting that file. So the build, `builds.yml`, asks for no secret
  and no token that can write, and leaves only the zip. `publish.yml` signs it.
  GitHub runs that one from main whatever branch was built, and the key
  sits in an environment only main can enter. Which channel, commit and
  version a build is, it works out again from GitHub's record of the run,
  not from anything the build wrote. The build once signed itself
  with the key in its own environment, and a branch could also have
  replaced main's entry.
- **The record of the run is checked too.** It names the branch, but a
  tag called `main`, pushed by a branch whose own `builds.yml` runs on
  tags, gives a record that reads like a push to main, at any commit. So
  `publish.yml` publishes only a run of `.github/workflows/builds.yml` for a push or an opening,
  and only a commit that main's history holds, or the history of the pull
  request's newest commit, by GitHub's compare, which
  `ethertimes-release publish-next` asks. main is compared by its commit, never by
  its name, which the tag takes. A commit main does not hold is not
  published, and its commit says it is not in main's history, so look
  at the tags.
  A commit older than the build its channel has, a run of it run again
  or a tag named `main` at an old commit of main, is not published
  either, so a build never takes a newer one's place.
  "No token that can write" is how main's `builds.yml` is written, not a
  wall: a branch's copy can ask for one. What holds is the environment,
  the signatures and this check.
- **The public half is not a secret.** It sits in the repository and is
  built into the app, which is what lets the app check a download without
  asking anybody.
- **A workflow started by a pull request from a fork gets no secrets**,
  which is GitHub's rule, and ours on top: fork pull requests are not
  built at all.
- **A development build does not trust a release, and a customer build
  does not trust a development build.** Each carries one public half. A
  customer can never be handed a pull request's build, even by mistake.
- **The Developer ID is a certificate of its own for development
  builds.** A customer release will be signed with a separate Developer
  ID certificate of the same team, behind the release environment, so a
  development one that leaks is revoked without touching what customers
  run.
- **Losing the release key** means no update can reach the copies already
  sold. Losing the development key costs nothing but a new pair and one
  install by hand. That is why only the release key needs the approval
  step.

### What is never signed

A build that could read input meant for other apps, watch the screen or
the camera, or ask for administrator rights, is refused before it is
signed, so no app is ever offered it. `ethertimes-release check` reads every file of the zip
first, see `cmd/ethertimes-release/inputs.go`, with Go's `debug/macho`, so
it needs no Mac. It runs in a step of its own, before the step that holds
the update key, because the zip is a branch's code that nobody has
reviewed yet, and `sign` runs only once it passed:

- **Every file.** Each file's bytes are read for the names below, a
  script or a licence as well as a program, since the app could run a
  script through `/bin/sh`. A file that starts like a program but that
  Go cannot read as one fails, because its imports, libraries and
  entitlements cannot be checked and macOS may still run it. A zip that
  says it unpacks to more than 4 GB fails before anything is read, since
  every file is read whole and at once. A build holds about 160 MB.

- **Imports and names.** No program imports, or names anywhere in its
  bytes, what taps every key, reads other apps' windows, records the
  screen or opens the camera: `CGEventTapCreate`, `IOHIDManagerOpen`,
  `AXIsProcessTrusted`, `CGWindowListCreateImage`, `SCStream`,
  `AVCaptureDevice` and the rest of the list. A name in the bytes catches
  a function looked up while the program runs, with `dlsym` or
  `NSClassFromString`.
- **Administrator rights.** No program imports or names what asks for an
  administrator's password or runs something as the root user:
  `AuthorizationExecuteWithPrivileges`, `AuthorizationCreate`,
  `AuthorizationCopyRights`, `SMJobBless`, a daemon of `SMAppService`,
  AppleScript's `with administrator privileges` and `/usr/bin/sudo`. No
  file of the build is marked set-user-ID or set-group-ID, which would
  run it as its owner. What looks alike stays: `setuid` and `setgid`,
  which Go's own `os/exec` imports and which only give rights up, and
  `SMAppService`'s `mainAppService`, with which Wails opens the app at
  login as the person.
- **Linked libraries.** Every program links what is on its own list and
  nothing more, strongly, weakly, re-exported, lazily or upward. A new
  framework, ScreenCaptureKit or AVFoundation, or a program the list
  does not know, fails.
- **Info.plist** gives reasons for the Desktop, where a report goes,
  and the microphone, for dictation, and for nothing else.
- **Entitlements**: the microphone and nothing else. The build is signed
  ad hoc without any, and `harden` adds the microphone after the check,
  from main's `build/entitlements.plist`.

A refused build says so on the commit that was built, as a failed
Ready to update to with the first thing found, so the pull request shows
why its build never reached the Updates page. It stays refused until the
channel's next push, since a check that refused it once refuses it every
time. When publish.yml is started by hand with retry, it is tried again.

Only what is wrong with the build itself is a refusal, the type `refusal`
in `cmd/ethertimes-release/plan.go`. A publish that breaks for any other
reason, mostly GitHub or Apple's time-stamp server not answering, but also
a signer that fails or a certificate that is missing, says nothing about
the build, so it is tried again without being asked:

- **The request.** What reads from GitHub, or may reach it twice, is
  asked again after 2, 10 and 30 seconds, see `steady` in
  `cmd/ethertimes-release/github.go`.
- **The run.** When a job of a run fails all the same, the run's last job
  starts one more run, which looks at every channel again. It does so
  only after a run that the end of a build started, so a failure that
  stays starts no run after run.
- **The next runs.** The commit says Not published, where a refused one
  says Not signed, and that tells the two apart. Every run after it
  tries the build again, three times in all, and then once an hour,
  since a burst of builds uses up three tries in minutes.
- **The hour.** A run every hour finds what an outage longer than all of
  that left, like GitHub's request limit used up for an hour, though no
  other build ends. So no error that passes leaves a build unpublished
  for good.

While a build is tried again its commit says Being published again, until
the publish ends, well, badly or cancelled, so the Updates page says it is
coming and not that it failed.

The signer runs from main, so the lists are main's, and a branch that
changes them changes nothing about how its own build is judged. Each
change to a list is a line in a pull request that says why. The linters
warn earlier, in the pull request itself: forbidigo in `.golangci.yml`
holds that our Go code registers no global shortcut and reads no
clipboard through Wails, and ESLint in `frontend/eslint.config.js` that
the interface's scripts open no microphone, camera or screen and read no
clipboard by themselves. And a change to the bundle, `bundle.go` in `internal/appbuild`,
runs the signer's own test of the Info.plist it writes.

A list made stricter would judge no build until its merge, and if it
refused main's own build it would refuse every build after, so nobody
got an update until it was fixed. So a pull request that changes the
release tool runs its own check on the build main published last, in
the job `published` of `ci.yml`, `make published`, which downloads it
the way the app does and verifies its entry and its SHA-256 first. A
refusal there names main's build and what was found, before the merge.
It judges main's build, not the pull request's own, so a pull request
that makes the check stricter and changes the app to pass it, or adds a
library to the list with the app that links it, is passed or refused for
main's build. Such a change is two pull requests, the app first.

The step that checks holds no key and no token, but that is no wall.
GitHub hands a job's secrets to its runner when the job starts, not to
one step, and `harden` and `sign` read the zip again while they hold
the keys, so a zip that took over the reader could reach them. What
keeps them is who can make a build at all: a push to a branch of this
repository, never a fork's. That includes the pull requests Dependabot
opens, whose new modules are code their authors wrote. A job of its own
for the check would keep the keys from the first read only, since
`harden` and `sign` have to read the app they sign.

What it cannot catch is code that hides the name it looks up, built from
pieces while it runs. Then macOS is the wall: none of these inputs works
until the person allows it in System Settings. The check makes sure the
app never asks.

### The Developer ID

Every build the user updates to is signed again with their Developer ID
and Apple's hardened runtime, by `ethertimes-release harden` in
`publish.yml`, see `cmd/ethertimes-release/devid.go`. The hardened
runtime keeps other programs from putting their own code into the app:
macOS ignores the `DYLD_` settings it is started with, refuses debuggers,
and loads only libraries signed by Apple or by the same developer. The
app is signed as entitled to the microphone and nothing else,
`build/entitlements.plist`, because under the hardened runtime an app
without it hears only silence on Dictate. macOS still asks the first
time.

A Developer ID also makes every build the same app to macOS. A build
signed ad hoc looks like a new app after each update, so macOS asks
again for Documents and for the keys the app keeps in the keychain. The
first build signed with the Developer ID asks once more, then no update
does.

The job that publishes runs on Linux. `harden` signs with `rcodesign`,
from [apple-codesign](https://github.com/indygreg/apple-platform-rs),
which writes Apple's code signatures on any system, so a publish waits
for no Mac. On 14 December 2026 GitHub found no Mac for a publish,
cancelled it after 15 minutes before its first step, and the build was
never published, see
[the decision record](decisions/2026-12-14-how-a-build-reaches-the-app.md).
`ethertimes-release get-rcodesign` puts it on the runner, the release
and the SHA-256 that `cmd/ethertimes-release/rcodesign.go` names, and
nothing else. What only a Mac can say, that macOS takes what rcodesign
wrote, the job `app` of `mac-nightly.yml` checks with Apple's own
`codesign --verify --strict`, see `hardened_real_darwin_test.go`. A pull
request that changes the signing starts it on its branch.

Each part is signed with a time stamp from Apple's server, which misses
a request now and then: three builds in four days of December 2026 were
left unsigned by one miss. So a part whose time stamp alone
failed is signed once more, after a pause as long as the failed try
took, and the run says so in a warning. A second miss in a row fails the
build, since Apple's server is then down.

The build to update to still needs a Mac. From 30 November 2026
GitHub's Apple silicon Macs often kept a job waiting, and GitHub said on
each such job that they queue for want of capacity. On 9 and 10 December 2026, 14 of 40 jobs on the Apple silicon
Macs, `macos-latest`, waited 303 to 701 s before they started, at five
and ten minutes and a few seconds, which is a Mac that never came up and
GitHub trying again five minutes later. On the Intel Macs 1 of 22
waited, 268 s, while Dependabot held all five of the account's Macs. So
the build to update to in `builds.yml` runs on `macos-26-intel`, and
builds for Apple silicon there: `BUILD_ARCH=arm64` has make hand Go
`GOARCH=arm64`, `scripts/build-llama.sh` hands cmake
`CMAKE_OSX_ARCHITECTURES=arm64`, and the release tool's build steps
take it from make, so carry-libs carries the speech library for Apple
silicon, and the bundle step reads back every program and library in
the app and refuses one built for any other processor. Nothing in the
build runs what it builds, so the llama-server built there is first
started on the user's Mac, and the nightly `app`, which builds it on
Apple silicon, is what starts one in CI. It says in `--version` that it
was built for Darwin x86_64, since cmake names the Mac it runs on, while
its code is for Apple silicon. With no cache, llama.cpp took
about 505 s to build on the Intel Mac when it was moved there, against
about 212 s on Apple silicon, which happens again whenever what
`scripts/build-llama.sh` does or the cmake pins change, and never for a changed comment. CI's Mac tests and the nightly `app` of
`mac-nightly.yml` stay on Apple silicon, since they run it. The nightly
fuzzing of paths stays there too, as the user chose on 24 December 2026.
GitHub ends its Intel Macs in 2027, and what runs on them goes back to
`macos-latest`: `llama` and `build` in `builds.yml`, which then need no
`BUILD_ARCH`.

Until then they stay where they are: from 15 to 24 December 2026 GitHub
had no Mac at all for 40 of 97 jobs on `macos-latest`, every try
counted, and for 2 of 1114 on `macos-26-intel`, and more Macs were
planned for January. They move once, when the jobs on `macos-latest` get
their Mac at once again, and not to another Intel image on the way.

The Intel Macs differ in speed: seven builds that compiled llama-server
on 22 and 23 December 2026 took 882 to 1196 s, most of it for
llama-server, under a limit of 1200 s. One cut off kept nothing, so the
next compiled it again. So the job `which` looks on Linux whether the
cache has llama-server, and only when it has none, a job of its own,
`llama`, builds and keeps it before `build` starts. A newer push of the
branch waits for that job and finds what it kept, and the older one
builds no app any more, which the job `still` asks. GitHub shows a cache
to its own branch, and main's to all, so main compiles it once more
after the merge. The opening of a pull request is no push to its branch
to GitHub, so the next push compiles it once more too.

An Intel Mac goes silent now and then: 6 of 619 builds from 18 to 23
December 2026 stood still while they were set up, until GitHub ended them
after 25 minutes with no log. GitHub's record of such a job shows it: the
job has ended and a step of it is still in progress. When that is all
that went wrong and the commit is still the newest of main or of an open
pull request, `again.yml` runs the build once more. A second silent Mac
leaves the build red.

The signer puts Apple's time stamp into every signature, so a library
signed again is a new file even when its code did not change, and an
update would download llama-server and the speech libraries
every time. So `ethertimes-release signed-before` first downloads the
libraries and programs of main's build and of the channel's, as they
were signed then, read the way the app reads a build. `harden` keeps
such a copy in place of the one it just signed when the two are the same
signed code: the same bytes up to the signature, nothing after it, the
same blobs in the signature but the CMS one, which holds the time, and
the same certificates in the CMS. The rest of the CMS is not compared,
since it is the signer's own, made a moment before. A library signed before a
certificate was renewed is never kept. The kept copy is checked against
the team like every other, and the app is sealed around it. See
`cmd/ethertimes-release/kept.go`.

The app runs a tool beside it only when it carries the tool's SHA-256,
which make builds in, see `engine/tool/find.go`. Signing a tool makes it
a file of another SHA-256, so once the tools are signed and kept,
`harden` writes their new sums into the app's own program in place of
the ones make built in, and only then signs the app, whose signature
then covers them. A build whose program lacks the sum of a tool it
carries is not signed at all, because the app would refuse that tool.
See `cmd/ethertimes-release/sums.go`.

Builds made on the Mac with `make` stay signed ad hoc, without the
hardened runtime, like Xcode's Sign to Run Locally. Under it an app
signed ad hoc may load no library but Apple's, and the speech libraries
are not Apple's.

Until `build/team-id.txt` names the team, builds go out signed ad hoc,
as they are made, and the run says so. Once it does, a build is
published only when it is signed with that team's Developer ID, and a
missing secret fails the run on main and on the commit, never quietly.
To set it up once:

1. In [Certificates](https://developer.apple.com/account/resources/certificates/add),
   choose **Developer ID Application**. Apple asks for a certificate
   request: on the Mac, in **Keychain Access**, choose **Keychain Access,
   Certificate Assistant, Request a Certificate From a Certificate
   Authority**, enter the email address, choose **Saved to disk**, and
   upload that file. Download the certificate and double-click it. It
   shows in Keychain Access under **My Certificates**, with its private
   key under it. Make one for this app's development builds alone, so it
   can be revoked without the certificates of other apps or of a
   customer release. Apple allows five.
2. In Keychain Access, right-click the certificate, **Export**, and save
   it as `developer-id.p12` on the Desktop with a new password. Keychain
   Access packs it with RC2 and triple DES, which rcodesign reads. One
   made with OpenSSL 3 needs its `-legacy`, since rcodesign does not read
   its AES. The file
   holds the private key too, which Apple cannot give out again, so it is
   the backup. Put it and its password in the password manager.
3. In Terminal, `base64 -i ~/Desktop/developer-id.p12 | pbcopy` puts the
   certificate on the clipboard as text.
4. On GitHub, in the environment `updates`, add two **environment
   secrets**: `ETHERTIMES_DEVELOPER_ID` with the clipboard, and
   `ETHERTIMES_DEVELOPER_ID_PASSWORD` with the password. Then delete
   `developer-id.p12` from the Desktop.
5. The team ID, ten letters and digits under **Membership details** in
   the [account](https://developer.apple.com/account), goes in
   `build/team-id.txt`. It is not a secret: every app the team signs
   carries it.

From then on `ethertimes-release sign` reads the team from
`build/team-id.txt` itself and refuses a build in which
any program is signed ad hoc, without the hardened runtime, or by
another team, or whose app is signed as anything but
`com.ethertimes.app`, or any other program or library as anything but
its part of it.

Every build of a pull request is signed with the Developer ID too, so
the user can try it. Its zip comes from the pull request's branch and is
unpacked on the runner that holds the certificate, so `harden` trusts
nothing in it:

- It runs after `check`, unpacks the zip itself, and only files and
  folders inside `The Ether Times.app`. A link, or a name that leads out of
  the .app, stops it before anything is written.
- It runs only `rcodesign`, by the full path `get-rcodesign` wrote it to
  once its SHA-256 was checked, never a program found through `PATH`,
  and packs the zip again in Go.
- It reads both secrets once and takes them out of its environment, so
  no program it starts sees them. Every step that holds a key runs the
  release tool built before them, so `go` and its compiler never see
  either key. The certificate and its password go to rcodesign in files
  only the runner's user can read, never on its command line, and both
  are deleted at the end, also when signing fails.
- rcodesign adds Apple's certificates between the Developer ID and
  Apple's root itself, so nothing is fetched.
- It signs each program and library in the app as a part of it, by its
  file name, like `com.ethertimes.app.llama-server`, and refuses an app
  signed as anything but `com.ethertimes.app`, which rcodesign takes from
  its `Info.plist`. macOS gives code of the
  team the microphone and the keychain items of the app it is signed as,
  so no build, and nothing in one, can be signed as another app of the
  same team.
- It refuses a build with a program anywhere but `Contents/MacOS` and
  the libraries of `Contents/Frameworks`, which it signs itself.
- Once signed, it reads the certificates every program and the app are
  signed with and takes them only when one is the team's, for signing
  code, and leads to Apple Root CA, kept in the repository by its
  SHA-256, not only the team the signature names, which is a string.

The job `app` of `mac-nightly.yml` signs a bundle the same way, with
rcodesign and a certificate the test makes, has Apple's codesign verify
it, strict and deep, and has the release tool read what rcodesign wrote,
see `hardened_real_darwin_test.go`.

If a build signed this way does not open, the app cannot update away
from it. `make install` in a checkout puts a build made on the Mac back
in `/Applications`, and Updates works again from there. Removing
`build/team-id.txt` on main sends builds out signed ad hoc again.

The certificate runs out on the date Keychain Access shows, which the
weekly run of `security.yml` says in its log too, and from then on no
build is published. From sixty days before, every publish warns of it in
its log, and the weekly run opens an issue, `ethertimes-release
certificate`. Both read the day from the certificate itself, the weekly
run from main's published build, see `cmd/ethertimes-release/ending.go`.
A new one is made with steps 1 to 4, and the issue closes itself once main
has a build signed with it. Every signature carries Apple's time stamp, so
a build signed before then stays good after.

The builds are not notarised. Notarising is what lets a downloaded app
open past Gatekeeper on any Mac. The app downloads its updates itself,
and macOS asks Gatekeeper only of files a browser or mail marks as
downloaded, so nothing here needs it. The first download for customers
does, see [PACKAGING.md](PACKAGING.md).

### How the app knows the pull requests

The app no longer reads the channel list. It asks GitHub's API which
pull requests are open, as Build on this Mac does, see below, and reads
the build of main and of each open pull request of this repository's own
branches from that build's own entry, `channel-<channel>.json`, a file of
the release called `dev`, through github.com's downloads, which take no
token and count against no limit of the API. A pull request whose entry
is not there has no build yet, and its name in the list says so, **PR
#N, no build yet**. It says so only once a look has found the entry
missing, and until a look finds it there. Just after a switch back from
Build on this Mac, which reads no entry, and for a pull request opened
since the last look, the name stands alone until a look has read its
entry. Followed, the page never calls it up to date: it
says No build yet, or with the GitHub token that its first build is
being built, or failed, and its first build comes in by itself. The
publish workflow uploads the new entry under a name of its own, deletes
the old one and gives the new one its name, since GitHub cannot replace a
file in one step. An upload that fails is tried twice more and leaves the
old entry there. Between the last two steps there is none, so a look that finds no entry
of a channel it read a build of the look before keeps that build, and so
does one whose entry could not be read. A pull request no longer open is
the exception: its entry is gone for good, so its build is not kept,
followed or not. The entry of the channel
followed with no build kept has to be read, or the look fails, since
what is installed is decided by it. The cache keeps the builds of the
channels there are, and is pruned only after a look that read every
entry, see `fetchEntries` in `updates/source.go` and
[the decision record](decisions/2026-12-18-the-app-asks-github.md).

GitHub's API answers 503 now and then. The open pull requests it named
last are kept in `updates.json`, so a look whose ask fails lists those,
after a restart too, and Up to date under the build turns into GitHub
not answering, with the warning's triangle and colour. Any other state
keeps its own words and says it in a short note under them. The next look, a minute later or on
Check, asks again. On 20 December 2026 GitHub answered 503 for a minute,
the app had kept nothing over its restart, and the user saw main alone
with nothing saying why.

Once a run of the publish workflow has put a build up, its job `tidy`
takes away the entry of a pull request that is not open any more, and
every file of a build no entry points at, an hour after it went up,
keeping the builds a new build is patched against, see `tidyRelease` in
`cmd/ethertimes-release/tidy.go`. A run that put nothing up runs no
`tidy`: the entry of a pull request just closed waits for the next
build's run, and the app lists only the open ones anyway.

Until 19 December 2026 the workflow also wrote a channel list,
`channels.json` and its two copies `channels-a.json` and
`channels-b.json`, and the builds made before the entries read only
that list, with the entry of the channel they follow beside it. The
workflow writes it no more, and the app has no code that reads it. The
last list written stays on the release, so such a build, of a pull
request whose branch is older, still finds main and the channel it
follows by their entries. Why the list went is in
[the decision record](decisions/2026-12-18-the-app-asks-github.md).

An entry is one small public file, a few hundred bytes, and names one
build:

```json
{
  "channel": "pr-N",
  "name": "#N How the app updates itself",
  "version": "0.3.0-prN.a1b2c3d",
  "commit": "a1b2c3d4e5f6",
  "url": "https://github.com/timmrkz/the-ether-times/releases/download/dev/app-pr-N-0.3.0-prN.a1b2c3d.zip",
  "size": 187000000,
  "sha256": "…",
  "signature": "…",
  "claim": "…",
  "published": "2026-09-25T20:54:46Z",
  "made": "2026-09-25T20:41:10Z",
  "order": "…"
}
```

- **Whether a newer commit is being built, or failed, is GitHub's to
  say.** With the GitHub token in Settings, the app asks it on every
  look, `Coming` in `updates/github` by the rule `github.Became`. The
  page says **A newer commit is being built** and names it, rather than
  offering the build before as the newest, which can still be
  installed. It says **The build of** it **failed** in red, rather than
  Up to date, until a build of the channel comes or its next commit is
  being built. A commit that needed no build, or whose build GitHub has
  not started or cannot say, is named as neither, so the page never says
  for good that a build is coming.
- **How long that build still takes** is said beside it, About 4 minutes
  left, and the rule along the foot of Check fills as far as the build is,
  while Check can still be pressed. GitHub says when the build began, when
  a Mac took it and when it ended, two calls a look. How long a whole one
  usually takes is the median of the entries read anyway, from `made` to
  `published`, `Usual` in `updates/updates.go`, so it keeps up as builds
  get slower or faster. `Left` in `updates/github/left.go` puts the two
  together on every look. What is left never goes up: a part that runs
  over its time holds it at what comes after that part, and more than a
  minute over, the page says Longer than usual, with only what comes after that
  part, or Waiting for a Mac at GitHub. Tried on
  the 154 builds of 25 to 27 December 2026, which took 6 minutes in the
  middle and from 4 to 26 in all, half of what it says is less than 30
  seconds off, and nine in ten less than about three minutes.
- **What became of a pull request is GitHub's to say too.** With the
  token, a look asks what became of each pull request the page lists and
  of the one followed, `State` in `updates/github`, so a merged or
  closed one leaves the page and says which at once. A pull request in
  conflict keeps its entry, because its build is of the branch as it is
  and can still be tried, and the page names it **PR #N, conflicts**, in
  the list and on the trigger when it is followed. GitHub runs no CI on
  such a pull request, so the mark says its build was not tested:
  followed, the list wears the colour of a warning, and the line under
  the build starts with the warning triangle and says CI has not tested
  it. While GitHub works the answer out again after a push, the app
  keeps what it said last. With no token, no pull request says it
  conflicts, and one that has gone is said to be not open any more.
- **The zip goes up before its entry.** One upload of both sent them
  side by side, and the entry named a build for a minute before its zip
  could be downloaded. An app that read it then would have said the
  download failed. GitHub takes a few seconds to answer for a new file,
  and the entry has that wait after the zip, not before it.
- **Nothing in it is trusted.** Anybody on the way could change the file.
  What makes a build safe is two signatures, made with the development key
  and checked against the public half built into the app. The
  `signature` is over the zip's checksum, which Wails' updater checks
  before anything is unpacked, so an entry that points somewhere else can
  only point at a file that fails. The `claim` is over what the entry
  says the build is, its channel, version, commit, size and checksum
  together, and the app checks it before it downloads anything. Without
  it, any zip ever signed could be offered as any channel and any
  version: an old build of main as the newest, or a pull request's as
  main, by anybody who could write the release. With it, a build can only
  be offered as what it was signed as. The name and the time are left
  out: a pull request's title can change after its build, and neither
  decides what is installed. An entry with no claim is not installed.
  See `ClaimMessage` in `updates/updates.go`.
- **No step back within a channel.** The claim says which build an entry
  is, not when it was made. So whoever can write the release could put
  back an older entry of a channel, signed as it was then, with a bug
  fixed since. Each entry carries `made`, when the run that built it was
  created, which a run made again keeps, and `order`, Ed25519 over the
  claim of the stored zip and that time together. The app keeps the
  newest `made` it took of each channel in `update-order.json` beside
  `updates.json`, and refuses a build of that channel made before it,
  see `Order` in `updates/order.go`. Picking another channel is never
  refused. The publish refuses an older commit too, by its git history,
  see `publishPlan`, so this is the same rule where the build is
  installed. An entry from before orders were signed is taken only
  while nothing of its channel was taken with one. An entry that names
  an older build of the running build's own channel is an entry behind,
  not a failed check, since GitHub may serve an older copy for a while.
  The check then offers nothing, a build ready stays ready, and the log
  says so, see `Behind` in `updates/source.go`. The older build is still
  not installed.
- **A customer build will have no entries of pull requests.** It will
  know the stable feed and nothing else.

### End to end

1. **Once, the key.** The user runs `make update-key` on their Mac. It puts the
   public half in `cmd/ethertimes-app/update-key.txt` and the private half
   on the clipboard, never in a file. They paste the private half into the
   secrets of the GitHub environment `updates` as `ETHERTIMES_UPDATE_KEY`,
   with the environment's deployment branches set to main only, and into their
   password manager, and the public half into the pull request, where
   Claude commits it. Until then nothing is built to update to, and the
   app says it has no key.
2. **Once, the app.** `make install` builds the app on the user's Mac and copies
   it to `/Applications`. Built on the Mac, it carries no quarantine mark,
   so macOS opens it. From then on it is started like any other app, not
   from the terminal.
3. **The user picks a pull request** in the list on the Updates page. Updates is the last row of
   the sidebar, and it names the pull request or branch of the build running. The app reads the
   build's entry, downloads its build with the rule filling along the foot of the Check button,
   checks it against the key, and says it is ready. Updates on the rail
   wears the pulse while it works, as the page's line does, and a dot in the accent once the build is ready. The user clicks **Relaunch**, and the app comes back as that pull
   request. The sidebar says `PR #N`, and the page gives the whole
   version, `0.3.0-prN.a1b2c3d`, and the commit, which opens on GitHub.
4. **Claude pushes to that pull request.** Once GitHub starts its build,
   the app hears it from GitHub with the token in Settings, and the page
   says a newer commit is being built, naming it, and about how long it
   still takes, the next time it looks. A few minutes later the workflow
   has built `0.3.0-prN.e4f5a6b`, signed it, and put up its entry.
   The app looks by itself the moment it starts and every minute after,
   and every twenty seconds while a commit is being built, so the build
   is found soon after it lands. It looked every ten minutes, and heard
   of a push only at that look, so a build could wait up to ten minutes
   on GitHub before the app saw it. It downloads it quietly and puts
   the dot on Updates. One click,
   one restart. **Check** looks at once, and reads the entries again
   first, whatever else is going on, so a pull request whose first build
   has just been published is on the list the moment Check is clicked. It
   used to wait for a check already running, a download among them.
   A look that ends on a fault of the app's own says so on the page, never
   Checking for good, and the next look starts over.
5. **The user picks another pull request**, or main. The app downloads that channel's newest
   build, sideways, and says it is ready. A pick while another channel's
   build is downloading takes over at once, and the page shows the new
   channel from the moment of the pick. A pick is always looked for, also
   one that lands just as the check before is ending: it used to leave
   word that check had already stopped reading, and the page said
   Checking until the next look. The download before goes on, out
   of sight, to the end: every build goes into the cache first,
   `~/Library/Caches/EtherTimes/builds`, under its SHA-256, and from there
   to the updater, so a download nobody waits for any more still arrives,
   see `updates/fetch.go`. It used to be stopped with the wait, and what
   it had was thrown away, so a look at another channel cost the whole
   download again. Whatever the download before says on the way, its
   progress or that it finished, is not shown: every pick starts a round
   of its own, and a check only speaks for the round it began in. Going
   back to a channel finds its build kept and ready in the time it takes
   to unpack, or still on its way, and the rule goes on filling from where it is.
   The rule only ever fills forward. Handing a build that has just arrived
   over from the cache is not more of the download, so it says only that
   the build is whole. It used to count from nothing again, and the user saw
   the rule run back towards empty just before the end, then jump to
   full.
   A download that brings nothing for a minute, `fetchQuiet`, is given
   up on and says so, a connection that went away without closing. It
   used to wait for the whole half hour a download may take, and every
   check after waited on it.
   A build is never downloaded twice at once. A kept build is used only
   while it still hashes to what its entry says, and the updater checks it
   again, checksum and signature, as it checks a download.
6. **The pull request is merged.** GitHub's API no longer names it open,
   and an app still on it downloads nothing. The page says **PR #N is merged** after the
   warning triangle, the list names it, merged, in the colour of a warning, and nothing
   downloads until another channel is picked. One closed without a merge
   says **PR #N is closed** in red, and one GitHub was not asked about,
   with no token, says **PR #N is not open**, in the colour of a warning.
   The build kept for it is removed after the next look that read every
   entry, and so is any build a newer push has replaced: nothing is kept
   that no entry names. It
   used to follow main by itself, and the user, meaning to pick another pull
   request, watched main download without having asked for it.
   The page says so whenever the channels read do, whatever the last
   check said: the channel being gone and the line under the build are one
   thing in the state, see `settle` in `cmd/ethertimes-app/updates.go`.
   Reading the channels for the page, without checking, once marked the pull
   request closed in the list while the line under it still said Not
   checked yet.

**A build that is ready is replaced by a newer one.** The app always
holds the newest build of the channel it follows. While a build waits for
a relaunch, the looks go on, and a newer commit's build downloads quietly
beside it. The page keeps saying **A newer build is ready**, or **The
build of Branch main is ready** when main was picked on a build of
another channel, since that one may be the older of the two, with
Relaunch, and quitting puts the waiting build in place, for as long as
the newer one is on its way. Once the newer one has fully arrived and
passed every check the first one passed, checksum, signature and
unpacking, it takes the waiting one's place in one step, the page names
its commit, and the waiting one is removed. A newer build that fails, or
is cut off, changes nothing, and the next look tries again. This works
because every build is downloaded by an updater of its own, see
`download` in `cmd/ethertimes-app/updates.go`: Wails' updater throws away
the build it holds before it downloads another, so the waiting build used
to be gone the moment a newer one began, and for good if that one failed.
A build that Relaunch or quitting has begun to put in place is never
removed, whatever arrives after it.

**Relaunch carries research over.** Relaunch quits whatever runs. A
Collect and Find stop the way any quit stops them, see
`closeDown` in `cmd/ethertimes-app/quit.go`. Research, running or waiting its turn, is ended the way Stop ends it,
keeping what its whole turns found, and its stories are marked on the
brief, `Story.Resume`. As the window of the new build first asks for
Today, that research starts again by itself, the user's own ahead of the app's
own, as the user asked on 21 December 2026, see `relaunched` and
`researchAtStart` in `cmd/ethertimes-app/researching.go`. A quit with
Cmd+Q marks nothing, so opening the app after it starts nothing.
Following another channel only downloads, so it stops nothing.

**Quitting with a build ready puts it in place**, the way Chrome does:
the next start is the new build, and nothing opens by itself in between.
Relaunch does the same at once and opens it. Both go through a step of
our own, `install.go`: the same program, started again with five
variables in its environment, which waits for the app to be gone, up to
a minute on quit and as long as quitting takes on Relaunch, so Relaunch
never ends with no app open, starts the new build's program once, told only to load and end,
moves the app aside into `update-before` in the app's folder, and moves
the new build into its place. When the new build does not go in whole,
the old app is put back. It only ever replaces a `.app`, only with a
build the updater unpacked, and never an app that is still running. An
app opened again while the step was at work is left whole, by a lock
every open app holds, `running.go`. It finds the build again by itself,
and it goes in when that app quits.

**A build that did not go in says why.** A step that goes wrong leaves
why in `update-ended.json` in the app's folder, before it opens any app,
since it runs before the app's log is open. The app takes it up at its
next look, `takeStep`, and removes the file: all of it goes into the
app's log, and so into a report, and when the build is not in, the
step's own words stand on the page under where the build stands, The
last update did not go in, until Check or a pick. At every look, not
only the first, since an app opened again while the step was at work is
open before the step gives up. A step that goes right leaves the file
too, with nothing gone wrong in it, so an older one nobody took up is
never taken for the last.

**A build that does not start is undone.** Under the hardened runtime
macOS ends a program whose library it refuses before any of our code
runs, so the step loads the new program first, and a build that does
not load never goes in. One that goes in is on trial, in
`update-before/trial.json`, until its window has asked where updates
stand, and then the build before goes. On Relaunch the step opens the
new build and waits a minute for that. When it does not come, the step
ends the new build, puts the build before back and opens it. Put in place
on quit, nobody waits, so each start counts itself, and the third start
after two that did not say they started puts the build before back. With
another copy of the app open it does not, and a later start does.
The settings and the library stay as the new build left them. The build
is written down in `update-failed.json`, the app does not take it again
by itself, and the Updates page says The newest build did not start.
Check takes it all the same, and the next build of the channel goes in
as usual. See
[the decision record](decisions/2026-11-28-a-build-that-does-not-start-is-undone.md).

While it is kept, the build before is a whole app with the name of the
new one, so macOS can open it in the new one's place. It then opens the
build on trial and ends, `handOver` in `trial.go`, and is known by the
folder it runs from, never by its version. When that build is gone,
or two of these did not bring it to say it started, the build before goes
back in its place. An app that runs on from `update-before` all the same
says on Updates that it cannot update itself, since the step empties that
folder first.

**Wails unpacks a build beside the app**, in a `wails-update-` folder in
`/Applications` when the app is there, so moving it into place is a
rename on one disk. A build that is ready and then replaced by a newer
one is removed at once.

**The app clears what updating left** when it starts, in the temporary
folder and in the folder beside the app. macOS clears the temporary
folder by itself only of what has not been touched for days, and the
folder beside the app not at all, so every app is meant to tidy up after
itself. Removed: a log of a step on quit that went wrong, after a week,
and after a day Wails' log of a Relaunch and a build Wails unpacked and
never used. Wails names those the same for every app made with it, so
only the ones about The Ether Times go.

A build made by `make`, and `make install` and `make run` are, starts out
following nothing, whatever `updates.json` says. It is a build somebody
made on purpose, not one that came from a channel, so a channel picked by
an earlier build is not carried over to it: the user made one and found it
following the pull request an earlier build had picked. `updates.json`
stays as it is, for the builds from a channel that read it. Following
nothing, the build does not look, so every `make run` does not fetch a
build to replace itself with. The line under the build says **Built on
this Mac**, that it stays as it is until a channel is chosen to follow,
and offers no Check, since there is nothing to look for. Check for
Updates in the app menu reads the channels and looks for nothing.

Following nothing is where such a build starts, not a choice: the list
offers only channels, main and the open pull requests, and a closed one
while it is still followed, and its trigger says **Choose a channel**
until one is picked. Picking one follows it fully, the way a build from a
channel does: it looks at once, downloads the channel's newest build by
itself, Relaunch puts it in, and until then it looks again every ten
minutes. Once a channel is picked, another channel is what follows it.

### Built on this Mac

A push reaches the app in about five minutes through GitHub, and in
twenty or more when Actions waits for a Mac or stops. So the button on
Updates has a second half, the way Publish has, that a click turns over
between the two ways a newer build comes: **Update from GitHub**, as above, or **Build on this Mac**.
It wears the icon of the way picked, an arrow down onto a line or a
laptop, so the button says which way checks and relaunches. The
pick is kept in `updates.json` beside the channel. Everything else works
the same in both: the app looks every minute and on Check, gets the
channel's newest commit by itself, holds it ready and offers
**Relaunch**. Where a download says Downloading, a build says Building.

- **It hears of a push from git, not from the entries.** `git ls-remote`
  asks GitHub's git server for the commit of `refs/heads/main` or of the
  pull request's `refs/pull/N/head`. That answers while Actions and the
  entries stand still.
- **It lists the open pull requests GitHub's API names,** not those
  with a build published, so a pull request whose build GitHub never published can
  be built here. On 18 December 2026 the workflows had used up their
  calls to GitHub, no build of the newest pull request was published, and
  the user could not pick it. The app asks `api.github.com` with the GitHub
  token from Settings, whose calls are its own and not the workflows'.
  An answer of no change costs no call. With no token GitHub allows an
  address 60 calls an hour, so the answer is used again for two minutes.
  A token GitHub refuses is left out and the API asked with none. Whether
  each pull request conflicts, and whether one that has gone was merged
  or closed, GitHub says too, see above. Update from GitHub lists the
  same pull requests, and names one with no build published yet as
  such.
- **It builds only this repository's own commits.** A pull request from
  a fork has a `refs/pull/N/head` too, so a pull request is built only
  when GitHub's API says its branch is in this repository, see
  `build.Pull`. A fork's is not listed. Once found to be ours it stays
  ours, and is built while the API cannot be asked.
- **It builds with make,** in a copy of the code of its own in the
  user's caches, `~/Library/Caches/The Ether Times/source`, one commit
  fetched at a time. `make app` is stamped as `builds.yml` stamps it,
  with `BUILD_HERE=1` beside, so the build has GitHub's version of that
  commit. While the app builds here, it does not look at GitHub's
  builds at all. In the mode from GitHub, a build made
  here is replaced by GitHub's build of the same commit, signed with the
  Developer ID, so macOS keeps the app's permissions, as the user asked
  on 19 December 2026, `updates.Source.Here`. Of another commit of the
  same channel it is replaced only by GitHub's build of the newest
  commit, as git names it, since a build an entry names before that may
  be older, and the app cannot tell. Picking another channel gets the
  build GitHub has of that one at once, even while its newest commit is
  still being built, and the newer build once it is there, as the user
  asked on 22 December 2026. Once GitHub had a build that may take the
  place of the one made here, every later one may, whatever is pushed
  after it, so a build that is ready stays until GitHub's next one
  takes its place. The
  first build takes a few minutes, llama-server included. After it make
  builds only what changed. make fetches the packages of the commit,
  npm's for the interface and pip's for cmake, which the user chose on 17
  December 2026. The first build also builds llama-server in the copy,
  through make's own install step, and tries again at the next build when
  that failed. That step starts Homebrew only for
  Go, Node or Python missing, and the pick is offered only where they
  are there, so it never does.
- **A build that is stopped stops whole.** Picking another channel or
  mode calls it off, and so does quitting the app, before a build that
  is ready goes in place, see `quitting` in
  `cmd/ethertimes-app/updates.go`. make runs in a process group of its own, so
  its compilers and npm end with it, through `engine/tool`'s runner,
  at a lower priority than the work the user waits on. One build at a
  time uses the copy, git's own tidying with gc included, which runs
  in the foreground. A git that is stopped is killed and leaves its
  lock files in the copy, `index.lock` or `shallow.lock`, and git stops
  on any it finds. So each build clears the locks in the copy's `.git`
  before it fetches. When git still fails in the copy, and the build
  was not called off, the copy's `.git` is made again and the commit
  fetched once more, while what make built stays. After every checkout
  `git clean` removes each file that is neither the commit's nor named
  in `.gitignore`, since a `.git` made again knows nothing of the files
  an earlier commit left, and Go would compile them. Git works in the
  copy alone, `GIT_CEILING_DIRECTORIES`, never in a repository the home
  folder is kept in. So nothing left
  there, after a stop, a crash, a lost connection or a power cut, stops
  every build after it or gets into one.
- **It goes in the way a download does.** The bundle is staged beside the
  app in a folder `ethertimes-build-*`, which the step that puts a build
  in place takes as it takes Wails' `wails-update-*`, with the same trial.
- **A build that failed** says so in the line, with what make said on the
  field under it, and is not made again by itself, only by Check, so a
  commit that does not build does not take the processor every minute.
  When an older build made here is ready, it stays ready, and the line
  says after it that the newer commit did not build.
- **The line says what the last look found.** One that could not reach
  GitHub says so, and the next that did takes it back: the build that is
  ready stands alone again, or the commit that did not build is named
  again, with why.
- **Only a Mac with the tools offers it**: Xcode's command line tools, Go
  and Node with npm, looked for in Homebrew's folders and Go's as well as
  the app's own path. A customer's Mac has none of them, and its button
  has no second half.
- **It is signed ad hoc**, as make signs every build made here, so macOS
  may ask again for the microphone after a build. Signing it with the
  Developer ID is left out on purpose, as the user chose on 22 December
  2026: a build made here is there for speed, to get round a failure or a
  lag of GitHub's.

See `updates/build` and `cmd/ethertimes-app/building.go`, and
[the decision record](decisions/2026-12-17-a-build-made-on-the-mac.md).

## What is built

- **The entries and the source**, `updates/`: reads and checks the
  entries of the channels the app names, picks the channel followed, and hands Wails' updater the build,
  its checksum and its signature. A build with parts is put together
  from the running app's own files, the patches of a file it holds an
  older copy of, `patch.go`, and the pieces it lacks, `assemble.go`, and
  downloaded as the stored zip packed with zstd when that fails or
  weighs less, `whole.go`. A build without parts is downloaded whole.
  `parts.go` holds what the parts are and how a build is packed in them.
  A channel that has gone is followed by nothing, never by main by
  itself. Every build downloads into the app's caches first and goes on
  to the end whoever still waits for it, so a channel picked again has
  its build at once or on its way, and whatever no entry names any more
  is removed after a look that read every entry, unless it is still
  arriving.
- **The download and the swap**, Wails' `pkg/updater`,
  `cmd/ethertimes-app/install.go` and `trial.go`: Wails' updater
  downloads, checks the checksum and the signature and unpacks the
  `.app`. Our own step puts it in place, on quit and on Relaunch alike,
  once its program loads, keeps the build before until the new one says
  it started, and puts it back when it never does.
- **The app's side**, `cmd/ethertimes-app/updates.go`: whether this
  build can update at all and why not, the check the moment it starts
  and every minute after for a build from a channel, every twenty
  seconds while the channel has a commit being built, a newer build in
  place of one that is ready once it is whole, the picked channel in
  `updates.json` beside the settings, the newest build taken of each
  channel in `update-order.json`, the build that last did not start in
  `update-failed.json`, which a check by itself does not take, when the
  last check ended, the restart into a new build, which waits for work
  in hand.
- **The interface**, Updates, the last row of the sidebar, and its own
  page: the row says which build is running and wears a dot whenever the
  page marks something, in the colour the page wears it in: work on a
  newer build, looking, downloading or a newer commit being built, is the
  pulse, `.dot.busy`, on the rail and before the page's line alike, both
  from `updatesDot`, while the page's Check carries the rule along
  its foot, and a newer build ready is a dot standing still in the
  accent, a pull request followed that was merged or that conflicts with
  main stands still in the colour of a warning, the dot of work on it in
  that colour too, and a pull request followed that closed without a
  merge, a check that did not get through, a newest build that did not
  start, or a newest commit whose build failed, stands still in red. Up
  to date, a build made on the Mac and a build that does not update
  itself wear none. Both read the one state and the one mark, in
  `frontend/src/lib/updates.svelte.ts`, so the row never says less than
  the page or something else. The page is one card: the build and its
  commit, which opens on GitHub, and the list of channels, which names
  the channel and nothing more, Branch main or PR #N, says Choose a
  channel while a build made on the Mac follows none, opens from its
  right edge, and its info mark says what it is for. Under it one line
  says where things stand, up to date and when it last looked, a newer
  build downloading with how far, or ready, with the one thing to do at
  its end: Check while a channel is followed, or Relaunch, Chrome's word
  for it, which restarts into the new build. The dot on the row only
  comes once the build is on disk, so Relaunch never waits. A check or a
  download that did not get through says why in words a person uses,
  from `updateProblem`, no connection to GitHub, GitHub busy, nothing
  found, a build that could not be verified or a disk that took nothing,
  in one short sentence, and asks to check the internet connection only
  when the error was the network's, a certificate the Mac does not trust
  among them, which is what a hotel's Wi-Fi or a company's proxy shows
  it. What the system said is under it apart, in a field at the height
  of a control on one line that scrolls sideways, with a button at its
  end that copies it for a report, and Retry stands on the same row as
  the field. Looking is shown for at least 1.4 seconds, on the page and
  on the row alike, because a check that finds nothing is over before
  anybody can read that it happened. Check for Updates in the app menu
  opens it.
- **The key and the signing**, `cmd/ethertimes-release`: every decision
  the two workflows make, one command a step. `key` makes the pair,
  `build-plan` says what a push is a build of and whether it needs one,
  and stands down for a push its branch has moved past,
  `publish-waiting` which channels' newest finished builds are not up
  yet, `publish-next` whether one channel's still is and what it is
  published as, and refuses a commit its channel's history does not
  hold, `pack` writes the build
  again with each file stored as it is, its parts, its pieces, its
  patches against the builds `publish-next` named and the zip packed
  with zstd, `check` refuses a build that could reach past the app,
  before the key is there, and with `-channel` judges the build a
  channel published, `sign` signs a build `check` passed, and the
  stored zip `pack` wrote beside it, and refuses a key that is not the
  app's, `publish` uploads the pieces and patches the release lacks, the
  zip, the stored zip packed, its parts, then its entry, then marks the
  commit, `not-published` marks a commit whose publishing failed and
  says why, and `tidy` takes away the entries of pull requests that
  are not open any more and what no entry reaches. What they
  ask GitHub is in `github.go`, behind an interface the tests replace.
  Every workflow of the repository shares one budget of calls to
  GitHub's API, so a command reads the release once and each upload
  is one call, a channel whose build is up is not asked what its run
  left, and the command's last line says how many calls it made and
  what is left of the budget. A
  decision about a build goes here, never into a script, see [the
  decision record](decisions/2026-11-14-update-decisions-in-go.md).
- **The build**, `.github/workflows/builds.yml`: builds main, every push
  to a branch with an open pull request of this repository, and the
  opening of such a pull request on macOS, and leaves the zip as an
  artifact. It runs the branch's code, so main's copy asks for no secret
  and no token that can write, which a branch's copy could, so what
  holds is the `updates` environment and the history check in
  `publish.yml`. A commit built already, or one that only changes docs
  against the build there is, gets no build, decided by `needsBuild` in
  `cmd/ethertimes-release`.
- **The publishing**, `.github/workflows/publish.yml`: four jobs on
  Linux, run from main whenever a build ends, and every hour. Each run looks
  at every channel, publishes the newest finished build of each that is
  not up yet, every one in a job of its own at the same time, in a queue
  of its channel, and then tidies, so a run GitHub dropped or
  cancelled loses nothing the next does not do, see [the decision
  record](decisions/2026-12-14-how-a-build-reaches-the-app.md). It works
  out which channel, commit and version a build is from GitHub's record
  of the run, packs the zip
  in parts, signs it and the stored zip, uploads the pieces and patches
  the release lacks, the zip, the stored zip packed, its parts and its
  entry to the `dev` release, takes away the zips, packed zips, parts,
  pieces and patches no entry reaches, keeping the parts and pieces of
  the builds a new build is patched against, and marks a pull request's commit Ready to update to the moment its
  entry is up. The job `plan` fetches and checks the release tool, and
  hands it to the jobs after it as an artifact of the run, which they
  take only when it is the very file `plan` checked, see [the decision
  record](decisions/2026-11-24-the-release-tool-built-once.md#later-one-check-a-run).
- **The make targets**, `make install`, `make update-key`: the app into
  `/Applications`, and the key.

The signature is Ed25519 over the SHA-256 of the zip, which is what Wails'
updater checks, the claim is Ed25519 over the entry's channel, version,
commit, size and checksum, and the order is Ed25519 over the claim and
when the build was made. The app checks the last two itself. Sparkle signs the file itself, so a Sparkle appcast and
these entries could never have shared a signature, and an entry is a
small JSON file of our own rather than an appcast.

Still to come, in the order they are needed:

- **Tried on the Mac.** That a downloaded build runs, that the swap
  works in `/Applications`, and what Updates says when it does not.
- **macOS asks for Documents again after every update.** It remembers a
  folder it let an app into by the app's signature, and a build signed ad
  hoc is known only by the hash of its own program, so every new build
  is an app it has never seen. Signed with a real certificate, macOS
  knows the app by its bundle identifier and the certificate, and asks
  once for good. Developer ID, batch 5.5, ends it. Until then a new build
  asks once. The user accepted that for now.
- **Installing when the app quits, tried on the Mac.** Built, see below,
  and not yet seen working on the user's Mac.
- **Customers.** The stable channel, Apple's signing and notarisation, the
  release key, and a release build that knows no entries of pull requests.

## Decisions

1. **The mechanism**: decided. Wails' updater, drawn by our own
   interface, with an entry of our own for each channel.
2. **Where builds live**: this repository's releases, which are public
   like the code.
3. **The channels**: main, a branch or a pull request, picked on the
   Updates page. Channels for people other than the user come with the
   first download for them.
4. **Updates for pull requests first**: decided and built, see
   [What is built](#what-is-built).
