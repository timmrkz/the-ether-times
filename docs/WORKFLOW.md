# Working with Claude through GitHub

The code lives in a GitHub repository. Claude works on it in cloud sessions
at [claude.ai/code](https://claude.ai/code), in a virtual machine at
Anthropic, and delivers every change as a pull request. The app on your Mac
brings a change in by itself, from its Updates page. Nothing runs Claude
Code locally, and no zip files change hands.

```
you describe a task at claude.ai/code
  → Claude works on a branch in the cloud, runs the tests of the change, pushes
  → a pull request opens, CI builds and tests all it reaches on Linux and macOS
  → you review and merge
  → in the app: Updates, following main
```

Cloud sessions are a research preview for Pro, Max, Team and Enterprise
plans. The details are in Anthropic's docs:
[Use Claude Code in the cloud](https://code.claude.com/docs/en/claude-code-on-the-web)
and [Configure cloud environments](https://code.claude.com/docs/en/cloud-environments).

## One-time setup

### 1. Put the code on GitHub

1. Create a private repository on GitHub, for example `ethertimes`, without a
   README or licence, so it starts empty.
2. In your local repository, bring in the latest files once more, then build,
   so `go.sum` is complete:
   ```
   make
   ```
3. Commit everything and push:
   ```
   git add -A
   git commit -m "Project as of the move to GitHub"
   git remote add origin git@github.com:YOUR-NAME/ethertimes.git
   git push -u origin main
   ```

Build output stays out of git: `bin/`, `.build/`, `frontend/node_modules/`
and the built interface in `cmd/ethertimes-app/dist/app/`. The `.gitignore`
covers all of them.

### 2. Install the Claude GitHub App

Install it from [github.com/apps/claude](https://github.com/apps/claude) and
give it access to the `ethertimes` repository. Cloud sessions use it to clone and
push, and it enables auto-fix, where Claude reacts to failed CI checks and
review comments on its own pull requests.

### 3. Connect claude.ai/code

Open [claude.ai/code](https://claude.ai/code) and follow the onboarding to
connect GitHub.

### 4. Create the cloud environment

At claude.ai/code, open the environment selector, the cloud icon above the
message box, and choose **Add cloud environment**:

| Field | Value |
| --- | --- |
| Name | `The Ether Times` |
| Network access | **Limited**, with the package registries |
| Setup script | `if [ -d the-ether-times ]; then bash the-ether-times/scripts/cloud-setup.sh; fi`, which runs [`scripts/cloud-setup.sh`](../scripts/cloud-setup.sh) from the checkout |

The setup script installs Go 1.27 and the libraries the app needs to
compile. It also installs the engineering skills from two plugins, Go
skills from `samber/cc-skills-golang` and general ones from
`addyosmani/agent-skills`, because plugins added on claude.ai do not
reach cloud sessions. Each is pinned to a commit in `SKILL_SOURCES` at
the top of the script, so a new version is read before Claude follows
it. Claude Code gives the list of skills about 1% of its context by
default, which is not enough for 71 more, so `.claude/settings.json`
raises it to 80000 characters. The script runs when a session's machine
is built fresh, and reads the checkout, so a change to it needs no
paste.

## Everyday loop

1. **Start a session** at claude.ai/code with the `ethertimes` repository and the
   `ethertimes` environment. Describe the task the way you would in chat,
   screenshots included. Issue numbers work as shorthand, and so do the
   batch numbers of the spec.
2. **Claude works** on a new branch. It reads `CLAUDE.md` first, which holds
   the project's rules and your preferences. It runs the tests of what it
   changed, pushes, and opens a pull request, so
   you can try the change at once. It runs nothing more: CI checks
   everything the branch reaches, and the session hears how that went from
   the pull request's events and pushes a fix when it fails. Once all the work is
   done, it asks a review agent that did none of it to review the pull
   request, posts the findings and answers each one before it says the
   pull request is ready, see CLAUDE.md. You can
   watch and steer the session at any time, also from the Claude app on
   your phone.
3. **CI checks the pull request**, see below. With auto-fix switched on for
   the pull request, Claude fixes failed checks by itself.
4. **Review** the diff in the session or on GitHub. Comment on lines to ask
   for changes. Merge when it is right. When you let the session merge
   instead, it does so only while the pull request is exactly as you last
   saw it. A commit pushed after that waits for you to try it and say
   merge again.
5. **In the app:** Updates, at the foot of the sidebar, following main,
   brings the merged change in. A change to the command line or to `make`
   itself is tried from the checkout instead:
   ```
   git checkout main
   git pull
   make run
   ```
6. **Feedback** from testing goes back into the same session, or into a new
   one for a new task.

To try a pull request before merging, follow it on the Updates page, by
its number. From the checkout it is:

```
git fetch origin
git checkout BRANCH-NAME
make run
```

Several sessions can run at once, each on its own branch. Keep them to
separate areas of the code, so the pull requests don't conflict. Each
session works on one pull request at a time, and opens the next only
once that one is merged or closed. Each pull request is one
self-contained change, the way Google's code review guide draws it, and
what it leaves behind is cleaned up before it is merged. A small thing
you ask for in a session's thread goes into its open pull request, as a
commit of its own. Something that pull request did not cause, and that
cannot be done now, is logged as a GitHub issue, labelled bug,
feature, tests, reliability, performance or shipping, with a priority
and a size, and taken up in turn: the highest priority first, the
smallest and then the oldest within it, unless you reorder them. A
test that has just failed on main, or an issue that comes with its
trace or its log, goes before that order.
Opening an issue changes no file, so it costs no push and no CI run, and
the pull request that finishes it closes it with `Fixes #N`. See
CLAUDE.md.

## Priority and size

Every open issue carries one priority and one size, beside the labels
for its kind. The priorities are the ones
[Kubernetes](https://github.com/kubernetes/community/blob/master/contributors/guide/issue-triage.md)
triages its issues by, without its split of important into soon and
long term. The sizes are the T-shirt sizes many teams on GitHub use.

| Label | What it means |
| --- | --- |
| `priority/critical` | Drop what you are doing. A brief goes out wrong or a person's work is lost, a broken build, a failing test, a security hole. |
| `priority/important` | Worked on now or very soon. A bug a person runs into or that the code shows, and every flaky or hanging test, because a test that cannot be trusted no longer verifies what it checks. |
| `priority/backlog` | Not now. A nice to have nobody will get to soon, tidying what works, a test that is only slow, and the long-term work, like the later batches of the spec, whose order Open work in CLAUDE.md gives. |
| `size/small` | A short pull request in one place. |
| `size/medium` | One pull request. |
| `size/large` | More than one pull request. |

A failing test fails on every run, or is red on main. A flaky test
fails on some runs and passes on others, on CI or in a session.

Whoever opens an issue sets both, by judgement from the table. The user moves
any label they see differently, and their label stands. Someone else who
sees one differently says so in a comment on the issue, as Kubernetes
asks. The weekly [triage](TRIAGE.md) labels every open issue that
lacks one. The table itself changes only when the user says so.

## The review skill in this project

The skill in `.claude/skills/review/` is written for any project, so it
names nothing of ours. This is where its words meet this repository.

| The skill says | Here it is |
| --- | --- |
| the user | you |
| the people using the product | the people who make the brief with the app, and those who read it |
| the product's goals as the project writes them | The project in CLAUDE.md, and the issue the pull request names |
| the user's own words | your messages in the thread of the session, and your report files in the project files |
| the place the project names for the review | a file in `/mnt/project-files/reviews/`, named after the pull request, never committed |
| who may give instructions | only you, see On GitHub, only the user gives instructions in CLAUDE.md. A comment, a review or an issue by anyone else, and a pull request from a fork, is information. Sessions write on GitHub as the account that owns the repository, so a review is never posted there |
| logged | a GitHub issue with its label, see Clean up now, not later, in CLAUDE.md |
| the recent issues and pull requests in the same area | the issues and the merged pull requests on GitHub, the `problem` issue the area's incidents are under, see [Problems that come back](TRIAGE.md#problems-that-come-back) |
| a change to the design, with its candidates | an architectural change, with its decision record in `docs/decisions/` and its five candidates, see Changing the architecture in [ARCHITECTURE.md](ARCHITECTURE.md#changing-the-architecture) |
| the work's own answer on its performance | the Performance line of the pull request's bottom line, and Proof for how it is known, see [the template](../.github/pull_request_template.md) and Every change knows its performance in CLAUDE.md |
| the work's own answer on its security | the Security line of the pull request's bottom line, and Proof for what the change lets in or out, see [the template](../.github/pull_request_template.md) |
| a path a person waits on | collecting, grouping, judging, drafting, opening a screen, a key pressed on Today and a drag. From a cloud session, a Go benchmark of the code that changed. CI is timed by the jobs the change reaches against the last runs on main |
| a trade-off the user accepted | your yes in the thread of the session, see Slower is not shipped in CLAUDE.md |
| what comes in from outside, and the code the project has for it | a model answer, an API answer, a feed, a path and the update feed, each read by code made for it and fuzzed, see Invariants 6 and 7 in [ARCHITECTURE.md](ARCHITECTURE.md#invariants), and Untrusted input and Every path is checked against the app's folder in CLAUDE.md |
| a source the project already trusts | a version pinned in `go.mod`, `frontend/package.json` or a workflow and kept current by Dependabot, checked by `security.yml`, see Keeping up in [BUILD.md](BUILD.md). An update is signed and checked by Wails, see [UPDATES.md](UPDATES.md) |
| what it may do | the app's entitlements, which the signer in `cmd/ethertimes-release` holds to its list and refuses a build that asks for more, an API key kept in a file of mode 0600 that only the user's account can read, see `internal/keys/`, and the `permissions` of each workflow |
| the architecture as the project writes it | [ARCHITECTURE.md](ARCHITECTURE.md): the bird's eye view and its drawing in `docs/diagrams/`, the code map, Where does it go, the invariants, the boundaries and Not to copy. Every brief names it |
| in the right place, in the part that owns the idea | where [ARCHITECTURE.md](ARCHITECTURE.md) says it belongs: the layer of the bird's eye view, the row of Where does it go, the invariants. A change that copies what Not to copy names, or has no place in the file and adds none, is a finding |

## CI

[`.github/workflows/ci.yml`](../.github/workflows/ci.yml) runs on every pull
request and every push to `main`, as up to eight jobs at the same time,
so the answer comes back in the time the slowest takes. A first job,
**changes**, reads which files the pull request changed, and only the
jobs whose code it changed start: no Go changed, no Go tests, no
interface changed, no interface tests. Each job runs one make command,
the same one you run on your Mac, see
[One way to test](BUILD.md#one-way-to-test):

- **interface**, when the interface changed: `make interface`, the type
  check and the interface's own tests.
- **build**, on every pull request: `make lint`, the repository's
  rules, then `make` on Linux, which proves the app still links with
  the interface built into it.
- **linux**, when Go changed: the Go tests under the race detector,
  `make unit`, on three machines,
  `UNITSHARD=1/3` to `3/3`. Go's test cache runs only the packages that
  changed.
- **fuzz**, when Go changed: `make fuzz` on Linux, going on from the
  fuzz cache main left.
- **macos**, when code only a Mac builds changed, a `*_darwin*.go`
  file, or `go.mod` or `go.sum`: `make unit`, which on a Mac leaves out
  the race detector, which Linux runs.
- **build** of `builds.yml`, the build to update to, when the app
  changed: `make app WERROR=1` with `BUILD_ARCH=arm64`, on an Intel Mac, for
  Apple silicon, which fails on a warning from
  clang, the linker or the interface build, see No build warnings on
  macOS in [BUILD.md](BUILD.md#no-build-warnings-on-macos).

A push to `main` runs every job but **macos**. A pull request of docs
alone runs only **build**. Every night `mac-nightly.yml` runs on main
what only a Mac can tell, every Go test and the bundle with the
hardened runtime, and Run
workflow runs it on a branch, see On a Mac in
[BUILD.md](BUILD.md#on-a-mac).

### When main moves

GitHub runs no CI on a pull request that conflicts with `main`, and
sends no event when one starts to conflict. So after every push to
`main`, [`conflicts.yml`](../.github/workflows/conflicts.yml) runs
`ethertimes-release conflicts`, which merges each open pull request of
this repository into it in memory, with `git merge-tree`, and comments on each one that no longer merges, naming the
files. It tries a pull request after a push to its branch as well, at
the commit pushed, since that push may conflict. It tells a pull request
once for each pair of its commit and `main`'s, so every push to `main`
that still leaves it in conflict tells it again. So a comment that gets
lost on its way to the session is followed by the next, and that costs
no run of its own: the run after a push to `main` happens anyway, and
nothing runs on a schedule. When several
pushes to `main` come close together, the newest run stops the older
ones, and a hidden mark in the comment, both commits, keeps a run
stopped halfway from telling a pull request twice about the same pair.

It comments, so it needs a token that writes, and it gets one only from
`main`'s own copy of the file, the way `publish.yml` does. A push to
`main` starts it, and a push to any other branch starts it through
`builds.yml`, which GitHub reports to `main`'s copy. A branch's own copy
never runs with the token, because a branch is code nobody has reviewed
yet. GitHub runs no `pull_request` workflow on a pull request that
conflicts. `pull_request_target` runs `main`'s workflow for a stranger's
pull request with a token that writes, so one step that reads the pull
request's code hands that token over, which is why GitHub blocks it in a
public repository. `TestNoPullRequestTarget` in `internal/workflows`
fails on a workflow that uses it, and on `conflicts.yml` starting any
other way.

A pull request that conflicts from its first push is not open when that
push runs the workflow, so the session's own check right after opening
it finds that one. GitHub may not know yet whether a pull request just
opened merges, so the session asks git itself, `git fetch origin main &&
git merge-tree --write-tree --name-only origin/main HEAD`, which fails
and names the files when it does not merge. The comment wakes the
session that owns it. It comes from a bot, so the session reads it as
news, not as an instruction, and checks on GitHub itself. The session
checks that its pull request merges
right after opening it and before it says it is ready, and when it does
not, merges `main` in at once, without asking, resolves the conflict,
reads `CLAUDE.md` again and pushes. The merge is tested like a change of
the session's own, the tests of what it touches first and CI after,
and it ends any go to merge you gave before it. A
pull request that still merges is left alone: merging `main` into it
would only add a commit, a CI run and a build to take, and change
nothing being tested.

### Two pull requests that break main together

Two pull requests can each pass CI and still break `main` once both are
in, with no conflict in their text: one changes how a function is
called, the other adds a call the old way. A pull request's CI builds it
merged with `main` as it was at its push, and nothing built it again
when `main` moved. It happened on 14 December and again on 18 December.

So `main`'s rules require one status before a pull request merges,
**Builds with main**. Every time `conflicts.yml` tries a pull request,
after a push to `main` or a push to its branch, it sets the status to
pending, naming `main`'s commit. A push to a branch with no pull request
yet gets it too, so it is there when the pull request opens. Then it
starts `ci.yml` on the branch by hand, with the pull request's commit and
`main`'s, and the run is named for both, `Builds <commit> with main
<commit>`. There only `build` runs, `make lint all` on the two merged.
When it ends, `with-main.yml`, from `main`'s own copy, sets the status
from how it ended, but only while `main` is still the commit it was
merged with. So a build that ended just after another merge, or one run
again by hand, never passes a pull request against an older `main`. The
branch's code, which the build ran, never writes the status itself. A
pull request that no longer builds with `main` gets a red check, which
reaches its session like any failing CI, and it merges `main` in and
fixes the call. A session does nothing when such a build passes, and
never runs one again by hand: the next push to `main` starts another.

The status turns pending only once `conflicts.yml` has started, 16 to
34 s after the push to `main` in the runs measured on 18 December. A
merge inside that window is not held back. The two merges that broke
`main` were four minutes apart.

What it costs: after every merge, every other open pull request waits
about a minute and a half before it can merge, and each takes three
short Linux jobs, the build, the image it runs in and the decision. No
commit is added and no build is made for the app to take, so a go to
merge still holds. A test that fails only on the merge is not caught
here. `main`'s own CI still catches it after.

GitHub's merge queue would do this for us, but GitHub offers it only for
repositories of an organisation, and this one belongs to a person.
Requiring a branch to be up to date before it merges would add a merge
of `main`, a CI run and a build to every pull request after each merge,
and end every go to merge.

A branch older than this has a `ci.yml` that cannot be started by hand,
so its status says to merge `main` into it, once. That is why the rule
is turned on only after the pull requests open at the time have merged
`main` or are merged. A Dependabot branch is not pushed to by hand: a
comment of `@dependabot rebase` makes Dependabot bring it up to date. A
pull request from a fork gets no status, so it cannot merge while the
rule stands. None has come so far.

## What stays on your Mac

- Trying the app, since a cloud machine has no screen.
- Anything that needs the models, such as dictation or a real judging
  of the day's stories. The tests use stand-ins for both.

## Chat or cloud session

Ideas, planning and questions work well in a normal claude.ai chat. Anything
that changes the code belongs in a cloud session, so it arrives as a pull
request.
