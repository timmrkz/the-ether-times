# The app asks GitHub what is happening, and the channel list goes

Builds on [a build made on the Mac](2026-12-17-a-build-made-on-the-mac.md),
Later, and changes part of
[how a build reaches the app](2026-12-14-how-a-build-reaches-the-app.md).

## The problem

On 18 December 2026, from 13:09 UTC, every workflow of the repository was
refused by GitHub: "API rate limit exceeded for installation". The first
refusal was the `list` job of `publish.yml`, then CI's `changes` and the
`which` of `builds.yml`. All workflows share one allowance of calls an
hour on the workflows' own token.

The user: "Why is this publish step running at the start and at the end
for every commit?" And: "it sounds like we could maybe just do this in
general for everything and just drop the first step altogether", meaning
what Build on this Mac does since that record's Later: the app reads the open pull
requests from GitHub's API itself.

What was measured that day, from GitHub's run history:

| Busiest hour | builds.yml runs | workflow runs that did work |
| --- | --- | --- |
| 17 December, from 20:59 UTC | 34 | 151 |
| 18 December, from 12:27 UTC | 59 | 261 |

Of the 261, 124 were `publish.yml`. It runs on every start and every end
of a build, a build that built nothing too, and every run reads every
channel again. Its read alone, `publish-waiting`, made 14 calls with main
and 4 pull requests, run by hand that day. From the code, not measured:
`list` adds about 25 to 45 calls, re-downloading every entry and every
kept parts file, asking each pull request whether it conflicts, reading
the 200 pull requests closed last and uploading the list three times. A
publish job adds its uploads. So about 150 to 200 calls a build, against
a handful for CI, conflicts.yml and builds.yml each. GitHub shows one
counter for all workflows, so the split is reasoned, not seen.

The run at a build's start exists for one fact. The channel list is the
only thing the app reads, and `publish.yml` the only thing that writes it,
so to say "a newer commit is being built" it has to run when a build
starts. Four more facts in the list are of the same kind, none signed,
all read from GitHub's API by the workflow and passed on: `Newest`,
`Failed`, `Conflict`, `Merged` and `Closed`.

## Five simulations

### 1. Who may know about whom

The list says what was signed, GitHub says what is happening. The app
reads both and puts them together, the workflow only signs and lists.
`build.Pulls`, which Build on this Mac reads them with, moves to a package of its own,
`updates/github`, since both modes use it, with two readers beside it:
the build of a commit (builds.yml's run by `head_sha`, and the commit's
Ready to update to) and one pull request (state, merged, mergeable).
Crossing into the app: `Pulls`, `Pull`, `Coming`, three types. Leaving
the list: the five fields. The release tool loses `becameOf`,
`noteNewest`, `endedPulls`, `conflicts` and its reads of them. Next
likely change, a new fact about a pull request on Updates: one reader in
`updates/github`, no workflow. Cost: two pull requests.

### 2. What changes together

The facts change when GitHub's state changes, on a push, an end of a
build, a merge. The signed builds change when publish ends. Today both
are written together, so every change of the first kind costs a publish
run. Variant kept for comparison: leave the facts in the list but have
the workflow read them with ETags, whose answers of no change GitHub
counts against no limit. Dropped: runs stay two a build, each still
downloads every entry and parts file, which ETags on the release's assets
do not spare, and the list is still a copy that lags. Converges on 1.

### 3. Where state lives

The truth of a pull request and its build is on GitHub, and a copy of it
in a list goes stale. It already did: on 14 December the page said "a
newer commit is being built" for five hours, because a lost run never
wrote the list again. The app keeps what it read in memory only, read
again on every look with GitHub's ETag, as Build on this Mac does. Nothing new in the
app's folder, nothing new on the release. The list holds the signed
builds and `Written`. Converges on 1. Changed on 20 December 2026: the
open pull requests GitHub named last are kept, see Later below.

### 4. What runs together

`publish.yml` runs only when a build ends, and one run at a time: one
concurrency group for the workflow, so GitHub keeps one run waiting and
drops the one it replaces, which the design of 14 December already
allows, since every run does all that is left to do. A burst of ten
builds ends in two or three runs, not twenty. `list` writes the list only
when an entry was added or a pull request's entry has to go. On the app's
side, a look reads the list and asks the API at the same time. Variant
weighed: drop the matrix of publish jobs too. Dropped: it is what puts up
a burst's builds side by side, and it costs no calls a run
would not make anyway.

### 5. What a test has to build

API answers are untrusted, so each reader is a parser made for it, held
to a schema, fuzzed, and tested against GitHub's real answers recorded
in `testdata/`, the way `pulls_test.go` is. The rule of what a build's
state means moves from `becameOf` in the release tool to `Coming` in
`updates/github`, tested once, in a table. The app's tests hand in a fake
of the three readers, as they hand in a fake builder now. The release
tool's tests lose the cases of the facts.

## What converges

All five: the app asks GitHub for the facts, the list holds only what is
signed, publish runs once a build ends. From 1, 3 and 5: one package,
`updates/github`, with Build on this Mac's `Pulls` and two readers beside it, and the
rule `Coming` in Go there, not in the release tool. From 4: no publish
run at a build's start, its queue turned down later, see What follows.
From 2, only the measure: ETags on every API call the app makes.

The list then held only the signed builds and their names, which the
next section takes further.

### Then: no channel list at all

The user, on the list holding only signed builds: "Why do we still need
this file if we are asking the API anyway?" Once the app asks GitHub
which pull requests are open, the list says only which channels have a
signed build, and each build's signed entry is already a file of its
own on the release, `channel-<channel>.json`, uploaded with its build.
The app reads the entry of the channel it follows from that file today,
see `Source.fresher` as it was then, by an address it can work out, through
github.com's downloads, which take no token and count against no limit
of the API. So the list is a copy of the entries plus the facts, and
both have a source of their own now. It goes, and with it the `list` job,
the two copies `channels-a.json` and `channels-b.json` kept because
GitHub cannot replace a file in one step. The clean-up of old files
stays in a job of its own, `tidy`, after the publish jobs, see What
follows.

## The decision

```
interface   Updates page: the channels, Building, Failed, Conflicts, Merged or closed
app         cmd/ethertimes-app: puts the entries and GitHub's answers together
updates     updates (a channel's signed entry)    updates/github (Client: Open, State, Coming)
outside     the release dev, its downloads        api.github.com, the user's token
```

Which channels there are: main and the open pull requests of this
repository's branches, from the API, as Build on this Mac lists them in
Build on this Mac. A pull request with no entry yet says so beside its name. What
can be installed: the channel's signed entry, read by its address,
checked against the update key as today.

With a token from Settings, each look of the app, once a minute:

- the open pull requests, mostly an answer of no change, counted against no limit,
- the followed channel's entry, a download that is no call of the API,
- when the channel's newest commit is not the entry's: the build of that commit,
- for each pull request listed: whether it conflicts, or was merged or closed, with an ETag.

The answers of no change count against no limit, and they are most of
them: an answer changes only when a pull request, its checks or main
change. About 2 counted calls a minute while something is being built,
and one more for each pull request a push or a merge into main moved,
of the token's 5,000 an hour. With no token, GitHub allows 60 an hour, so the
app reads the open pull requests every two minutes, as Build on this Mac does, and
the followed channel's entry every minute, and says nothing of a build
being built.

`publish.yml`: `types: [completed]`, no `list`, and `tidy` in its place.
`ListCopies`, `ListURL` and the release tool's `channels` command go,
and `updates.List` holds only the builds read from entries.

## What follows

- Cost: six pull requests. First `updates/github`, the client the app
  owns, with the reader of the open pull requests moved into it, used by
  Build on this Mac as before. Then the app asks GitHub itself whether
  the followed channel's newest commit is being built, with `Coming`
  beside the reader, and goes by the list only when GitHub cannot be
  asked. Then publish runs only at a build's end. Then the app asks
  GitHub what became of each pull request, with `State`, whether it
  conflicts and whether it was merged or closed. Then the app takes its
  channels from GitHub and its entries by their address, in both modes,
  and reads the list no more. Last, publish stops writing the list, and
  `becameOf` goes with it, so the rule of a build's state lives in one
  place. In that order, since every app built before the second reads
  Building only from the list, and every app before the fifth reads only
  the list.
- The clean-up was to move into the publish job that just uploaded. It
  stays a job of its own after them, `tidy`, run once a run and only
  when a publish job ran: in a job a channel it would read the release
  once for every channel of a burst, and a run that put nothing up has
  nothing to take away but the entry of a pull request just closed,
  which the next build's run takes, while the app lists only the open
  ones. The patches' bases are read from the entries. The last list
  written stays on the release, since a build of a pull request whose
  branch is older than the fifth step reads only the list and the entry
  of the channel it follows, and so still finds main. The app's own
  reader of the list went in a pull request after, with `ListURL`,
  `ListCopies`, `fetchCopies`, `fresher` and `Parse`, so the app reads
  entries alone. The list's files on the release go once no open pull
  request has a branch older than the fifth step.
- A queue for the runs of `publish.yml`, one plan at a time with a run
  waiting replaced by a newer one, was the second step for a while. It
  cut calls only where plans overlapped, and made a publish in a burst
  wait behind the plan before it, up to 41 seconds. The user turned it
  down: "every build has to be as fast as possible, and it's actually
  exactly those moments when many things happen at once where the builds
  should be faster."
- Buys: about a third of the calls per build or fewer, far fewer in a
  burst, and no job after the plan in a run that publishes nothing. Building shows the moment GitHub
  creates the run. One rule for a build's state, not two, and no copy to
  go stale, as the list did on 14 December.
- Costs the user: Updates needs the GitHub token in Settings to say a
  build is coming. An app built before the last pull request finds no
  updates once the list is gone, so the user takes a build of the last
  before its change to the workflow merges.
- Security: the same. What is installed is still only an entry signed
  with the update key, its claim naming its channel, read as today. The
  facts were never signed and came from the same API, now read by the
  app over HTTPS and parsed as untrusted. The token goes only to
  `api.github.com` and is never logged.
- It would show it was wrong if the workflows ran short of calls again
  with builds at today's rate, or a look took longer than the slower of
  its reads.

## Later: the open pull requests kept over a restart

On 20 December 2026 GitHub's API answered 503 to the open pull requests
for about a minute. The app had kept them in memory only, and it reads
the entries only of the pull requests GitHub named, so every start in
that minute listed main alone. A Check, a pick of main and a relaunch
changed nothing, and nothing on the page said why. The user called it too
unreliable. Five designs, each from the principle of one simulation
above:

1. **Who may know about whom.** Ask GitHub again within the look, a
   few seconds later. Nothing new is kept. The log rules it out: the
   503s ran from the start through a Check 6 s later and a pick 18 s
   later. The look every minute already asks again.
2. **What changes together.** List the channels of the builds already
   in the cache in the user's caches folder. No new state, but no
   titles, no pull request without a build, and a cache that is pruned
   as builds go.
3. **Where state lives.** Keep the open pull requests GitHub named last
   in `updates.json`, beside the channel followed, read through the
   same `github.Clean` as its answer, and list them only until GitHub
   answers again, with the page saying it did not. This is a copy of
   GitHub's truth, which section 3 refused, but unlike the stale list
   of 14 December it is shown only while GitHub cannot be asked, and
   the page says so.
4. **What runs together.** Keep the GitHub client's answers with their
   ETags on disk, about 1 MB, so a restart asks with If-None-Match. It
   saves calls, but keeps raw answers in the app's folder to parse
   again, and does nothing while GitHub answers 503.
5. **What a test has to build.** Keep nothing and only say GitHub did
   not answer. Honest, and testable with no file, but the user still
   cannot pick the pull request to update to.

They converge on 3: the only one that lists what the user needs while
GitHub is down, from the app's own folder, through the parser its answer
already goes through. A pull request found to be this repository's
stays trusted over a restart, as it already did within a run, and a
pull request's branch never moves to another repository.
