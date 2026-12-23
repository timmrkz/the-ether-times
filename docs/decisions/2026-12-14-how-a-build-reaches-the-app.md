# How a build reaches the app

Status: accepted by the user on 15 December 2026. The first of its two pull
requests, the Developer ID on Linux, came with this record and was merged
on 16 December. The second, publishing that converges, was merged the
same day and is written up at the end, and so is a third, which publishes
the builds of a run side by side, as the user chose after the second was
measured.

## The problem

In the user's words, after the report of 22:22 and the first fix:

> I already don't like that there's like a fairly long chain of jobs that
> have to be run in sequence in order to publish something, and it's just
> not getting better adding like more to this pile of complexity. And I
> would think that this needs to be like re-architected or rethought from
> the ground up in order to just have a more robust design and solution
> at the end.

What went wrong at 22:22: a pull request's newest commit, afa7ea1, was built, but
GitHub found no Intel Mac for its publish. It cancelled the job after 15
minutes, before any step had run. Nothing marked the commit, so the
channel list said for five hours that afa7ea1 was being built.

### The chain as it is

A push goes through two workflows and six jobs, two of them on a Mac:

| Step | Workflow | Machine | What it does |
| --- | --- | --- | --- |
| which | builds.yml | Linux | decides whether the push needs a build |
| build | builds.yml | Intel Mac | builds the app from the branch's code |
| announce | publish.yml | Linux | writes the list again when a build starts |
| plan | publish.yml | Linux | decides again whether there is anything to publish |
| publish | publish.yml | Intel Mac | Developer ID, packs, signs, uploads, marks the commit |
| list | publish.yml | Linux | writes the list again, cancels stuck publishes |

The state of one build is kept in four places: the run history, the
release's files, a status on the commit, and the channel list. The list
works out from the other three whether a build is still coming, by rules
in `ended` in `channels.go`. Each hole in those rules has been one more
rule: a build run again, a failed publish, a publish stuck before its
environment, and now a publish that never found a machine. The first fix
added three more steps and a workflow, which is why it was closed.

The chain is edge-triggered. Each event does one piece of work once, and
a lost event loses that piece for good. GitHub loses events by design: it
keeps one pending run per concurrency group and cancels the rest, and it
cancels a job it finds no machine for.

### Measured

From GitHub's record of the last 40 builds of a push that succeeded,
25 of them published. Seconds, from the push to the commit's Ready to
update to:

| | Median | Fastest | Slowest |
| --- | --- | --- | --- |
| The build job alone | 196 | 115 | 3,033 |
| Push to ready | 378 | 207 | 17,027 |

About 145 seconds of the median go after the build: a second Mac to
find, the Developer ID, the packing and the hops between jobs. The
slowest is afa7ea1.

## Five simulations

### 1. Where state lives: the list says only what happened

The list holds the builds that were published and, for each channel, its
newest commit and what GitHub says of that commit's build: queued,
running, failed or none. Nothing is inferred. No commit status is ever
read, and `ended` goes.

- What moves: `ended`, `ready`, the statuses as state. The list's
  `newest` and `failed` become one field, the newest commit and its run's
  state, read at the moment the list is written.
- What it leaves: the list is only right as of its last writing. If the
  writing after a build is lost, it stays wrong until the next event.
- Cost: one pull request, mostly removal.

### 2. What runs together: one job per push

Build, Developer ID, update-key signing and upload in one Mac job of
`builds.yml`. One machine, no hops.

- It fails on security. That job runs the branch's code, and a branch's
  code could read any key handed to the same job, or leave a process
  behind that does. The keys are behind the environment `updates`, which
  only main may enter, and a pull request's run cannot. This is why the
  chain is split, and it stays split.
- What it teaches: the split is needed at one point only, between running
  a branch's code and holding a key. Everything else on either side of
  that point can be one job.

### 3. What runs where: a Mac only to build

The Developer ID signature is made on Linux with `rcodesign`, from
apple-codesign, which signs Mach-O programs and app bundles with a
Developer ID `.p12` and the hardened runtime, `--code-signature-flags
runtime`, on Linux. Then publish needs no Mac at all.

- What moves: `harden` in `devid.go` calls `rcodesign` in place of
  `codesign` and `security`. The keychain steps go. `codesign --verify`
  stays in `mac-nightly.yml`, which already runs on a Mac.
- What it buys: one Mac job per push instead of two. The Mac that never
  came at 22:22 was the second one. Linux machines are rarely missing.
  The 145 seconds after the build should fall to under a minute. That is
  reasoned, not measured.
- What it risks: a second signer. Its signature has to pass the same
  `codesign --verify --strict` on a Mac, and the kept bytes of unchanged
  libraries, which make updates small, have to survive it. Both are
  checked once on the Mac before the switch.
- Cost: one pull request.

### 4. What happens when an event is lost: publishing that converges

Publishing becomes one command that looks at what should be and makes it
so. Each run looks at every channel: main and each open pull request.
When a channel's newest commit has a finished build that is not
published, it publishes it. When everything is published, it only writes
the list. It does not matter which event started it, or how many were
lost or cancelled before it.

- What moves: `announce`, `plan` and `list` become one job that runs on
  every start and end of a build, in one queue. GitHub keeps only the
  newest pending run, which is now exactly right, since that run does
  the work of all the ones it replaced. `unstick` and the re-run rules
  have nothing left to do and go.
- What it leaves: a run is still needed after the last event. A build
  that ends always starts one, so only a run lost after the day's last
  build stays lost, until the next push. With publish on Linux, that is
  rare.
- Cost: one pull request, and `publish.yml` shrinks from 439 lines.

### 5. Who may know about whom: the app reads GitHub itself

The app asks GitHub's API for its channel's newest commit and that
commit's run, and the list holds only published builds.

- What it buys: the app is never told something stale about a build.
- What it costs: the app learns about GitHub's API, its rate limit of 60
  requests an hour without a token, and its outages. Every person
  running a development build makes those calls. The engine and the
  updater gain a dependency they do not have now.
- It moves the problem rather than removing it: the app would still
  have to decide when a run that GitHub calls queued will never start.

## What converges

- Simulations 1, 3 and 4 each remove a kind of state or a kind of job,
  and none adds one. They fit together: 3 takes the second Mac away, 4
  makes a lost run harmless, and 1 makes the list say only facts.
- 2 is kept for its lesson. The chain splits once, at the key, and no
  more.
- 5 is dropped. It puts GitHub into the app to fix what 1 and 4 fix in
  CI.
- A failure read while a publish runs again has nothing left to happen
  in: no status is read.
- An older build cancelling a newer one keeps its one small fix in
  `which`: a push its branch has moved past is not built.
- Two pull requests that break main together is CI and not publishing.
  It is not part of this, and stays a choice for the user.

## The decision

Two workflows, three jobs, one Mac:

```
builds.yml   (the branch's code, no key)
  which      Linux   needs a build? not when the branch has moved past
  build      Mac     builds the app, leaves the zip

publish.yml  (main's code, the keys, no branch code)
  publish    Linux   on every start and end of a build, one queue:
                     for each channel, publish its newest finished build
                     if it is not up, with rcodesign and the update key,
                     then write the list from what GitHub says now
```

The list holds, for each channel, the build that is up, the channel's
newest commit, and that commit's build as GitHub reports it. The app
reads it as it does today.

## What follows

- Two pull requests, in this order. First, the Developer ID on Linux
  with `rcodesign`, checked once on the Mac. That alone removes the cause
  of 22:22. Then publishing that converges, which removes `announce`,
  `plan`, `list`, `unstick`, `ended` and the statuses as state.
- What it costs: a second signer to trust, and a test on the Mac before
  the switch.
- What it buys: one Mac per push instead of two, about a minute and a
  half less from push to ready (reasoned), and fewer jobs and lines than
  today.
- It was wrong if a build that finished is ever not on the Updates page
  after the next build of any channel, or if a channel says a build is
  coming that GitHub no longer runs.

## What the first pull request found

Read in apple-codesign's own code, release 0.29.0, and tried on Linux on
a bundle of programs built for a Mac:

- Signing a bundle, rcodesign signs again every program and library in
  it, unlike codesign. `--exclude '**'` makes it seal them as they are,
  the way codesign does without `--deep`, so the libraries signed first,
  and the ones kept from an earlier build, stay as they were. Tried: a
  second signing kept both earlier copies, byte for byte.
- It signs the app's own program as the `CFBundleIdentifier` of its
  `Info.plist`, whatever it is told. The program is read back after, and
  an app signed as anything but `com.ethertimes.app` is refused, as
  before.
- It adds Apple's certificates between a Developer ID and Apple's root by
  itself, so nothing is fetched from apple.com any more.
- It reads a `.p12` packed with the ciphers Keychain Access exports with,
  RC2 and triple DES. A `.p12` made with OpenSSL 3's defaults, AES, it
  does not read, and publishing says so.
- codesign checked each program against the user's team with a
  requirement. On Linux the same is checked in Go: the certificate the
  signature carries is the team's, for signing code, and leads to Apple
  Root CA, kept in the repository by its SHA-256.
- Its signature of the same code is the same bytes but for its CMS, so a
  library kept from a build rcodesign signed is kept again. Whether one
  codesign signed is kept too is not known: at worst every library is
  downloaded once more, about 45 MB, with the first build it signs.
- Its release is fetched by the release tool from the project's own
  releases and taken only by its SHA-256. Its last release is from
  November 2024, though its code still moves: a risk to watch, not a
  reason to wait.

What is checked before the merge and what only after it:

- Before, on a Mac, in `mac-nightly.yml` on the branch: Apple's codesign
  takes what rcodesign wrote, strict and deep, with a certificate the
  test makes, and a library rcodesign signed twice is kept.
- Before, in Go: the team check takes a Developer ID Application
  certificate Apple really issued, under Apple's real root.
- Only after: the user's own `.p12`, Apple's time stamp, and whether
  libraries codesign signed are kept. `publish.yml` always runs from
  main, and the Developer ID is main's alone. If the first publish after
  the merge fails, reverting the merge on main publishes with codesign
  on a Mac again.

## What the second pull request does

`publish.yml` is one job on Linux, `publish`, in one queue that is never
stopped half way. Every request, start of a re-run and end of a build
runs it, and so does a run started by hand. It does what is left to do,
whatever started it:

```
publish   Linux   publish-next    which channel's newest finished build
                                  is not up yet, main first, then the
                                  pull requests by number
                  check, harden, pack, sign, publish, as before, for it
                  not-published   when any of those failed
                  channels        the list, from what GitHub says now
                  publish-again   when another build waits, and this one
                                  is up
```

Three choices the record left open:

- **One build a run.** The step that reads a build holds no key, and the
  steps that hold one come after it, as before. Several builds in one run
  would need each step to loop over every build, or one process that reads
  them while it holds a key. So a run publishes one, and when another
  waits and its own is up, it starts the workflow once more,
  `workflow_dispatch`, which GitHub's own token may start. The newest run
  waiting in the queue does the same, so either way nothing waits for the
  next push.
- **A failed publish is said on its commit, and read.** Ready to update
  to is the publish's own word on the commit, not a rule about it, so
  the one status the record meant to drop as state stays, read as a
  fact. The list names such a commit as failed, and `publish-next`
  leaves it alone until the channel's next push, or until a run is
  started by hand with retry, which tries it after every other. A
  refusal fails the same way every time, and tried on every run it
  would cost each run a minute and a red mark.
- **What cannot be read says nothing.** `becameOf` says a newest commit
  is coming only when GitHub says its build is queued, running, or ended
  well with a build that is not up yet. No run yet, a run that left no
  build and an answer that could not be read say nothing at all, where
  every doubt said coming before. A page that says Up to date for one
  run is wrong for a minute, and one that says a build is coming that
  never comes was wrong for five hours.

What goes: the jobs `announce`, `plan` and `list`, `unstick`, `ended`,
and `needsBuild` in the list. `builds.yml` keeps one small change: a push
its branch has moved past is not built, so an older push whose build
started late no longer stops the newer one's.

What it leaves:

- A run that waits to enter the `updates` environment holds the queue.
  On 7 October one waited for good, which `unstick` was for, and no run
  in the same queue can cancel it. It has not happened since, and a run
  cancelled by hand loses nothing now, since the next run does its work.
- The first build after a quiet spell is published by the run its end
  starts. If GitHub drops that one too, it waits for the next build of
  any channel. A run started by hand publishes it at once.

## What the third pull request does

The second pull request was measured on 16 December, in the first burst
after its merge: eight builds ended between 14:40 and 14:52 UTC, and
every one was published with no step by hand. But each run took about
3.3 minutes, the packing alone 78 seconds, and the runs went one after
the other, main first and then the pull requests by number. Measured
from the end of a build to its entry going up, in one burst, one run
each, so with no spread:

| build    | waited, s |
| -------- | --------: |
| main     |       139 |
| pr-121   |       315 |
| pr-137   |       649 |
| pr-144   |      1135 |
| pr-139   |      1179 |
| pr-138   |      1205 |

A single publish before the second pull request took 117 to 205
seconds. The estimate of five to eight minutes for the last of a burst
was wrong by more than half. The user chose, when shown these, to
publish the builds of a burst side by side again.

Five ways to do it, each from a principle of its own:

1. **Change least: keep the queue and tune it.** Oldest build first,
   and a build of main that a newer one has replaced skipped. The order
   is fairer, but the last of eight builds still waits for seven runs,
   about twenty minutes.
2. **Fewest jobs: one run publishes every build that waits, one after
   the other in one job.** Every step loops over the builds. The step
   that reads a build would hold a key while it reads the next one, or
   every step would have to be repeated in the file for each, and the
   time is the same sum as now.
3. **One writer: every build that waits in its own job, under one queue
   for the whole run.** The builds a run finds go up together. One that
   ends while a run works waits for that run and then its own, up to
   seven minutes, and a run stuck entering the `updates` environment
   still holds every channel.
4. **Nothing waits on what it does not need: every build in its own job,
   in a queue of its channel, and the list in a queue of its own.** A
   build waits only for the build of its own channel before it, which
   must go up first anyway. Two builds of one channel never go up at
   once, so an older one never goes up after a newer one. GitHub keeps
   one job a queue waiting and cancels the one before it, which loses
   nothing: a job asks what to publish only once it holds its channel's
   queue, so the one that waits publishes the newest build, as the ones
   it replaced would have.
5. **The event is the work: each build's end publishes that build, with
   no planning.** Simplest to read, and no job looks at other channels.
   But a run GitHub drops loses its build again, which is what happened
   at 22:22 on 14 December and what the second pull request ended.

They converge on the fourth. It keeps what the second pull request
bought, every run looks at every channel, and adds back only a short
job that names the channels, which holds no key and writes nothing:

```
plan      Linux   publish-waiting   which channels' newest finished
                                    builds are not up yet
publish   Linux   one job a channel, side by side, a queue a channel
                  publish-next      whether the channel's newest build is
                                    still not up, asked once it holds the
                                    queue
                  check, harden, pack, sign, publish, not-published, as
                  before
list      Linux   channels          once every job that publishes is
                                    done, whatever became of it, in a
                                    queue of its own
```

What goes: `publish-again`, and the right of the publish to start
workflows. A run publishes every build it finds, and a build that ends
while one works starts a run of its own, so no run needs to start
another.

A run that failed needs it after all, see Later below.

What it costs: every run starts two machines more than before, the plan
and the list, about 20 and 35 seconds each, on Linux, where the
repository's runs cost nothing and wait for no Mac. A run whose plan
finds nothing, as at the start of every build, starts the plan and the
list alone.

What it changes in what the second left: a job stuck entering the
`updates` environment holds only its own channel's queue, not every
channel's.

A sixth way came up in the review, the fourth and the fifth together:
the build that just ended starts its own publish job at once, in its
channel's queue, beside the plan, which still looks at every channel.
It would save the plan's 25 seconds for almost every build, and still
converge. It needs the publish job twice in the file, or in a workflow
of its own that both call, so it waits until the fourth is measured.

The plan's job is not where most of the time goes. In a publish of 16
December, 180 s in all, packing took 73 s and the earlier copies of
the libraries 42 s. The copies are now downloaded four at a time.

## Later: a publish that broke is tried again

On 23 December 2026 the record above turned out wrong in one point. A
failed publish was left alone whatever failed it, because a refusal comes
out the same every time. But of about 5000 runs of `publish.yml`, 66 had
failed, most of them because GitHub did not answer, answered 503 or had
no requests left. One such error was as final as a refusal,
and the channel's build waited for its next push or for somebody to start
a retry. An error on the way to GitHub in `publish-next` was even marked
as a refusal.

Now a commit's Ready to update to tells the two apart, by how it begins:
Not signed for a refusal, Not published for a publish that broke. The
first is left alone as before. The second is tried again by every run,
three times, and then once an hour: in a burst every run tries it, and
three tries are over in minutes. The statuses GitHub keeps of a commit
are the count and the time, so nothing new is stored.

Something has to start that run. Four ways were weighed:

1. **Wait for the next build's end.** Nothing to add, but on a quiet
   evening that is the next day.
2. **Run the failed jobs again, from `again.yml`.** It runs from outside
   the run it looks at, so it would start for each of the hundreds of
   publish runs a day, only to find nothing failed.
3. **A schedule.** A build waits up to an hour for it, but it comes
   whatever happened. A run that finds nothing asks GitHub about 20
   times, of 5000 an hour.
4. **A last job in `publish.yml`, only when a job before it failed.** It
   starts the workflow once more, on main.

The third and the fourth were taken together. The fourth is fast and ends
after one more run, within minutes, and GitHub was out for longer than
that on 18, 19 and 20 December. The third, every hour, finds what is left
then. It is the one workflow on a schedule that does not tell of itself in
an issue when it fails, since the next hour's run does what it left.

The fourth brings back `publish-again` and the right to
start workflows, for that one job alone, which holds no key and cannot
write the release. A run it started does not start another, so a failure
that stays ends after two runs.
