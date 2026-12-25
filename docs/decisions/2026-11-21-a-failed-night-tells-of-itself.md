# A run at night that fails tells of itself

An issue on the runs at night that fail unseen. Builds on
[2026-11-14-update-decisions-in-go.md](2026-11-14-update-decisions-in-go.md)
and
[2026-11-20-a-mac-only-for-mac-code.md](2026-11-20-a-mac-only-for-mac-code.md).

## The problem

Since a Mac runs only for Mac code, a change that breaks the Mac's disk, the ffmpeg built for
the Mac or the app opened from outside fails no pull request. It fails
`mac-nightly.yml` on main the next night, a run nobody waits on. The
same was true of `fuzz-nightly.yml`, `walks-nightly.yml` and the weekly
`security.yml` before. On a failure they keep an artifact and nothing
else. Sessions hear only the events of their own pull requests, and the
weekly look at the issues in [TRIAGE.md](../TRIAGE.md) reads main's
runs once in seven days. So "found the next morning", which the record
of that change promised, held only if someone looked.

The user, 21 November, on a card in the thread of that change: "Yes, one issue, in a
new PR", a failed nightly opens or updates one issue by itself.

## Five simulations

1. **Who may know about whom.** The workflow that failed knows it
   failed, so it tells: a last job, `tell`, needs every other job, runs
   when one failed on main, and calls `tell.yml`, one workflow that
   every workflow on a schedule calls, the way they call
   `ci-image.yml`. It runs a command of `cmd/ethertimes-release`, the
   program the workflows already run to ask GitHub, through its
   `gitHub` interface, its REST client and the fake its tests use. The
   command opens one issue for the workflow, or adds the run to the open
   one as a comment. A guard in `internal/workflows` holds every
   workflow on a schedule to it. Written out in each workflow instead,
   the same 24 lines four times, the pins, the time limit and the step
   would drift apart, which the first round of this pull request did
   and the review caught.
2. **What changes together.** Telling of a failure is not about a
   build, so a program of its own, `cmd/ethertimes-ci`, holds it. But it
   needs what `ethertimes-release` has already: the token, the REST
   call, the errors, a fake for the tests. A second client is a copy
   that drifts, which CLAUDE.md's one primitive per thing forbids, and
   moving the client into a package both share is a refactoring bigger
   than the change.
3. **Where state lives.** What failed is in GitHub's record of runs
   already, so nothing is added: GitHub mails whoever last changed the
   schedule of a workflow when its run fails. It costs nothing, but it
   reaches one inbox, the user's, since sessions push as them, and they do not
   work from mail. No session reads it, and nothing of it is an issue,
   which is where the order of work in CLAUDE.md starts.
4. **What runs together.** One watcher workflow, on `workflow_run` of
   the workflows at night, tells of any that failed. One job in one
   file, but its list names the workflows it watches by their names,
   which a new workflow at night has to join by hand, and every run of
   them starts a run of it, failed or not.
5. **What a test has to build.** No code: an action from the
   marketplace that opens an issue from a template, or updates the open
   one. It writes the issue's body again each night, so the nights
   before are lost, it holds a token that writes issues while being code
   we did not write, and what it decides is tested by no `go test`.

`security.yml` kept an issue of its own already, for the tools the app
ships that are behind their newest release, in 17 lines of shell around
`gh`, from before the rule that a workflow decides nothing in shell.
That is the same thing, one issue a workflow keeps, done a second way.
So it moves into the same program as a command, `behind`, beside
`failed`, in this pull request.

## What converges

1 and 4 both tell from GitHub's own word that a run failed, with one
issue per workflow. 1 keeps the telling beside what it tells of, needs
no list of names, and its `needs` reaches every job, which the guard
holds. 2 is 1 with a copied client. 3 reaches no session. 5 loses the
history of the nights.

## The decision

```
every workflow on a schedule   a last job tell: needs every other job,
                               if: failure() && github.ref == 'refs/heads/main',
                               issues: write, actions: read
tell.yml                       called by tell, runs ethertimes-release failed
ethertimes-release failed      the open issue "<workflow> failed on main" a
                               workflow opened: a comment with the run, the
                               commit and the failed jobs. None open: a new
                               issue, tests, priority/critical, size/medium
internal/workflows             TestAScheduledRunThatFailsTellsOfItself
ethertimes-release behind      the weekly issue of tools behind upstream,
                               from security.yml, in place of its shell
```

A run stopped by a newer one is no failure, `failure()` is false for it.
A run by hand on a branch is its session's to read, and tells nobody. The
command never closes an issue: a run that passes the next night says
nothing about why one failed, see A test that fails now and then in
CLAUDE.md. The fix closes it. Only issues a workflow opened are looked
through, so an issue a person gave the same title is never written into.

## What follows

A failure at night is an open issue the next morning, labelled the way a
failing test is, so a session picks it before older work. A failure
that comes again lands in the same issue, one line a night. A run that
fails costs one Linux job of about a minute more, to compile the command.
A run that passes costs nothing, `tell` is skipped.

A run that fails before any job starts, a startup failure, runs no
`tell` either. The likely cause is a called workflow asking for more
than its caller grants, which the guard checks for `tell.yml`. Any other
such run is found by the weekly look at main's runs.

It was wrong if a failure on main reaches no issue, or if issues opened
this way are closed without a fix more than once a month because what
failed was not ours to fix.

## Since: a job no runner took, 17 December 2026

On 4 of 16 nights in December 2026 GitHub found no arm64 Mac for a
job of `mac-nightly.yml` or `fuzz-nightly.yml`, cancelled it after 15
minutes with no step run, and called the run failed. `tell` needs that
job, so it was skipped, and nothing tested the Mac those nights without
anybody hearing. Five ways to run it again:

1. **A second `cron`**, as the issue had it, later the same day, that
   runs only when that day's first run left a job no runner took. But
   GitHub started the 02:37 nightly anywhere between 08:46 and 22:02 UTC
   from 10 to 17 December, so no fixed hour is sure to come after the
   first run has ended.
2. **`tell` starts a new run** of its own workflow by
   `workflow_dispatch` when a job found no runner, and that run tells
   at once if it finds none either. No list of names, but it runs every
   job again, Linux and the Mac job that passed, and every workflow on
   a schedule hands its `tell` a token that starts workflows. A run
   cannot run its own jobs again, since GitHub only reruns a run that
   has ended.
3. **A watcher on `workflow_run`**, `again.yml`, which runs when a run
   ends and asks GitHub to run its failed jobs again, once. This is 4
   above, turned down for telling because its list of names has to be
   kept by hand. Here it is the only place that sees a run end, so it
   is taken, and `TestAScheduledRunThatFailsTellsOfItself` holds the
   list to every workflow on a schedule.
4. **`timeout-minutes` or another runner** for the Mac jobs. The wait
   for a runner is GitHub's own and no limit of the job shortens it, and
   `macos-26-intel` is not the arm64 Mac the app is built for.
5. **Tell it at once**, with `tell` running on a cancelled job too. It
   is seen, but every night GitHub is short of Macs becomes a critical
   issue nobody can fix.

3 with 5 for the second try converges. `tell` now runs when a job it
needs failed or was cancelled, unless the run itself was stopped,
`!cancelled()`. `ethertimes-release failed` takes the run's try: a
first try on the schedule whose only trouble was jobs no runner took says so in its log
and tells nobody. `again.yml` runs `ethertimes-release again`, which
asks GitHub to run the failed jobs again only for such a first try. A
second try runs `tell` again, and a job no runner took then is told,
with the commit the workflow last passed on, since nothing tested it
after. A job no runner took beside one that failed of itself is told on
the first try, and so is one in a run started by hand, which nothing
runs again. When GitHub refuses to run the jobs again, `again` tells of
the run itself, so no answer of GitHub's leaves it unheard. The second
try starts as soon as the first ends, which costs at most one more Mac
job a night and may meet the same shortage.

An issue for a second miss opens like any other failed night, but it
has no fix in our code: it says the Mac has not been tested since a
commit, which a session reads before trusting main on a Mac. It is
closed by hand once a night passes on a Mac again, with that run named.

A job its own time limit ended is called cancelled by GitHub too, but it
has a runner and steps. Since 22 December 2026 it counts as one that
failed of itself, told as out of time: that night the fuzzing ran out of
time beside a Mac no runner took, so both were run again, the fuzzing ran
out of time again, and the issue named no job.

Since 23 December 2026 `again` tells of the second try, not `tell`. GitHub
skips `tell` whenever a job no runner took is all that went wrong, also
with the condition above, so on 18, 22 and 23 December a nightly found no
Mac twice and nobody heard. `ethertimes-release failed` now leaves such a
run on the schedule to `again` on every try, so one of the two tells. A
run started by hand on main is not told then, and is its starter's to
read.

It was wrong if a run whose Mac was missing passes neither try nor
reaches an issue, or if such issues come more than twice a month, when
the Mac jobs want a runner GitHub has more of.

## Since: five tries, 25 December 2026

Such issues came twice in two days, on 24 and 25 December, so by the line
above it was wrong. From 22 to 25 December four of eight nightly runs had
a job no Mac took on either try, half an hour in all. In three of the four
another job got a Mac within 65 minutes of the run's start, so it was the
half hour that was too short. A runner GitHub has more of, the Intel
Mac, is not the one the app is built for, and the user chose on 24
December to stay on Apple silicon, with more of those Macs planned by
GitHub for January. What a try without a Mac costs is a minute of
`again.yml` on Linux.

So `again` runs the jobs again up to five tries in all, `nightTries` in
`failed.go`, about an hour and a quarter, and tells of the last. The third
try is the first that a run again starts from a run again. GitHub ends a
chain of `workflow_run` after three levels, but a try of a scheduled run
is still that scheduled run, and the second try's end already starts
`again.yml` like the first's. Should it not start for a later try, the
night stays unheard but for the weekly look at main's red runs.

It was wrong if a night whose third or later try ends without a Mac
starts no `again.yml`, or if an issue about a missing Mac still comes more
than twice a month.
