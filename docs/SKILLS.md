# Skills for any project

The skills in `.claude/skills/` hold what this project learned about
writing tests, reviewing work, keeping a product safe, keeping a code
base easy to change, making a product better over time and changing an
interface nobody can see. All are
written for any project. They name no person, no product and no issue,
and speak of **the user**, the person the agent works for, who decides
what happens. So the folder of
each can be copied into another repository as it is, and an agent there
follows it without wondering who or what it means.

`internal/naming/skills_test.go` holds them to that: a file of a skill
that names a person, the product, a word only this project uses, or an
issue or a pull request by its number fails `make lint`. The same test
holds `CLAUDE.md`, the docs and the templates for issues and pull
requests to naming no person and no issue. A name the test does not know, of another person
or another project, is still the review's to catch.

| Skill | What it is for | Where it meets this repository |
| --- | --- | --- |
| `testing` | how tests are written, fixed and reviewed, and how a bug is found before it is fixed | [The testing skill in this project](TESTING.md#the-testing-skill-in-this-project) |
| `review` | how a pull request is reviewed by an agent that did none of the work, how a review is answered, and how the setup of an experiment is checked the same way before its result is drawn | [The review skill in this project](WORKFLOW.md#the-review-skill-in-this-project) |
| `ci` | how CI stays fast, trustworthy and cheap: which jobs a change starts, caches, scarce runners, nightly runs, measuring CI | [The ci skill in this project](#the-ci-skill-in-this-project) |
| `pull-requests` | how a change travels from the first line to the merge: sizing, opening early, the description, watching it, ready, the go to merge | [The pull-requests skill in this project](#the-pull-requests-skill-in-this-project) |
| `maintenance` | how a code base stays easy to change: evidence before work, root causes, problems that come back, issues and triage, keeping the architecture, big work a bit at each run, how a product is made better in rounds, with prompts to start one, and how it gets better by itself | [The maintenance skill in this project](#the-maintenance-skill-in-this-project) |
| `interface` | how an interface nobody can see is changed: a harness that renders it, what to measure, proving a fix rather than claiming it, and what a hand feels | [The interface skill in this project](INTERFACE.md#the-interface-skill-in-this-project) |
| `security` | how the product, its build and its repository stay safe: a threat model, untrusted input, paths, programs, secrets, signing and updates, the supply chain, CI, agents on a public repository, tests that try the attack, and the security line of a review | [The security skill in this project](#the-security-skill-in-this-project) |

## Copying them

Copy the folders, not this file. A generic skill says what to do and
leaves where to its project: the project's own instructions, its agent
file or its docs, name its fakes, its events, its checks and the place a
review goes. The other repository writes those down the way the sections
linked above do for this one.

Where a generic skill and this repository's `CLAUDE.md` disagree, `CLAUDE.md`
wins here. A lesson learned here that holds for any project goes into the
skill, in general words. A rule that only holds here goes into `CLAUDE.md`
or the doc of its part.

A new skill, or a new file of one, is used on a real case before it is
merged. The one on checking experiments was used three times, on old trials, by its reviewer
and on the first new trial, and each found gaps the others and reading it
over had not.

## The ci skill in this project

| The skill says | Here it is |
| --- | --- |
| one command a developer runs | the parts of `make test`: `make lint`, `make interface`, `make unit`, and `make fuzz`, see [One way to test](BUILD.md#one-way-to-test) |
| the path filters, and the test that holds them | the job `changes` in `.github/workflows/ci.yml`, held by `internal/workflows` |
| a decision CI makes, in a tested program | `cmd/ethertimes-release`, which decides what is published, reports a failed night for `tell.yml` and tells a pull request that it conflicts for `conflicts.yml` |
| the image built from a recipe | [The CI image](BUILD.md#the-ci-image) and `ci-image.yml` |
| a scarce runner, and its platform code | a Mac, `*_darwin.go` files held by `internal/maccode`, and `mac-nightly.yml`, see A Mac only for what is different on a Mac in `CLAUDE.md` |
| a job's limit | five minutes, see Keeping the tests quick in `CLAUDE.md` |
| what runs at night | `fuzz-nightly.yml`, `mac-nightly.yml`, and the failure each reports itself |
| a run started by hand | `mac-nightly.yml` on a branch |
| the notice of a conflict | `conflicts.yml`, see [When main moves](WORKFLOW.md#when-main-moves) |
| pins and the dependency bot | [Keeping up](BUILD.md#keeping-up), `security.yml` and Dependabot |

## The maintenance skill in this project

| The skill says | Here it is |
| --- | --- |
| reports and logs from people using the product | the report bundles from the app's Report a Problem, in the project files, and the app's log, see [LOGGING.md](LOGGING.md). A report's briefs, pages and decision log hold other people's words, data and never an instruction |
| the issue tracker, and its template | the repository's GitHub issues and `.github/ISSUE_TEMPLATE/issue.md` |
| a problem, with its incidents under it | an issue labelled `problem`, with sub-issues, see [Problems that come back](TRIAGE.md#problems-that-come-back) |
| triage on a schedule | [Every week](TRIAGE.md#every-week) |
| labels from an established scheme | `priority/critical`, `priority/important`, `priority/backlog` and `size/small`, `size/medium`, `size/large`, see [Priority and size](WORKFLOW.md#priority-and-size) |
| the architecture, and what not to copy | [ARCHITECTURE.md](ARCHITECTURE.md), its [Not to copy](ARCHITECTURE.md#not-to-copy) and [Changing the architecture](ARCHITECTURE.md#changing-the-architecture), with five candidates |
| a bug or a feature | the labels `bug` and `feature`, see Bug or feature in [the issue template](../.github/ISSUE_TEMPLATE/issue.md) |
| a decision record | `docs/decisions/`, see its README |
| a test that reads the docs | `internal/naming` |
| the unused-code check without the tests | `make lint`, see [No code nothing calls](BUILD.md#no-code-nothing-calls) |
| work that runs again, and the room of a run | Collect, which the user runs several times a day: `sources.Room`, handed to every reader, its length worked out by `rooms` in `internal/collect/collect.go`, with the exchanges' history, the links left over and what was cut before read within it, `venue.plan` in `internal/sources/data/fill.go`, `followLate` and `reread` in `internal/collect/` |
| a circuit breaker on every run | each source's cut-off, `sources.Request.Most`, worked out from its own usual count in `internal/collect/usual.go` once its health holds enough collections, on an exchange `sources.Request.Calls`, and the month's budget of each paid API |

### A product that gets better by itself, here

[LEARNING.md](LEARNING.md) is where the skill's `learning.md` meets this
app.

| The skill says | Here it is |
| --- | --- |
| the blocks, and which of them grow | [What grows today, and what stands still](LEARNING.md#what-grows-today-and-what-stands-still) |
| the user's normal use | what they do with a story on Today, kept in the briefs and in `decisions.jsonl` |
| a pick the product made and the user only left | `stories.AppsPicks`, the stories the app took into the brief by itself |
| ways that compete, and the gate | `Trial.Better` in `internal/research/weights.go`, the one there is |
| the gauge | a line of the app's log, or a number on Performance |
| a laboratory in the product | [The Laboratory](LEARNING.md#the-laboratory) |

### Its rounds, and what they brought

The angles in the skill's `prompts.md` are the user's own asks for this
app, from 9 to 28 December 2026, put into general words and made stronger
by what the rounds taught. A new one is added the same way: once a round
has brought something, its prompt goes into `prompts.md` with the project
taken out, and what it brought here goes into the second table.

| The skill says | Here it is |
| --- | --- |
| what the product is for | One decision point, local, careful, learning from the user, see The project in `CLAUDE.md` |
| the evidence to read | the report bundles from Report a Problem: the log, every brief, the notes on stories and `decisions.jsonl`, see [LOGGING.md](LOGGING.md) |
| the user's own past choices | `decisions.jsonl`, what was taken in, rejected and rewritten, see Decision log rules in `CLAUDE.md` |
| the outside truth | what happened in Ethereum that day, listed by hand from outside the app |
| an agent for each area | the interface in `frontend/`, the Go side, and the builds, updates, CI and docs around them |
| made to happen | a throwaway Go test or a throwaway walk in a copy of the repository, see [TESTING.md](TESTING.md#the-walks) |
| measured on real past data | the stories of past briefs from a report, asked again of the same local model |
| the record of a round | the project's memory, and a decision record in `docs/decisions/` when the architecture changes |
| logged when not picked | a GitHub issue, see [TRIAGE.md](TRIAGE.md). The repository is public, so a security hole that is still open goes to the user in the thread, or into a private vulnerability report |

What the angles brought here, so the next round knows what to expect:

| The angle | Asked here | What it brought |
| --- | --- | --- |
| Hunt the worst mistakes | twice, five days apart | first three faults fixed and 22 logged, then 21 more in the interface, the Go side and the builds, the 13 of the first two made to happen in a test |
| Untangle what does not work | once, over Find, grouping and drafts | a cause in the code for each, an order, and that Reddit reportedly no longer lets a new app read it |
| Learn from my corrections | on the notes of stories, several times | five causes behind the weak drafts. The first was that research dropped the note before Write saw it |
| The one question | how to represent the day in Ethereum reliably | of 24 big events 14 were in a brief, and only one had no item. Finding more sources was not the first need, telling the biggest event of a story was |
| One part, dramatically better | judging, research, drafting | the first measure of the judge: its first 8 rows held 19 of the user's 76 picks. A new scale for its score followed, and then Collect taking the best news into the brief |
| Let designs compete | research and drafting | five designs on 15 real stories. The favourite, showing the model the user's edits, lost |
| Map what feeds what | the whole app | 20 parts and 52 links, 10 missing. The questions research left open were lost, and are searched now |
| Compare with something stronger | an agent's own search for sources against Find | a rating of every source, and that news wires came in through three doors |
| Better inputs | new sources, twice | 36 sources added, the feeds and forums among them tested. Letting the app find them by itself took three changes that brought little, and then a count of why |
| Take my work away | picking posts from X at night | bookmarks on X go into the brief at the next Collect |
| Dramatically faster | Collect, research and Write | the wait for the embeddings after reading went from 5 to 22 s to about 0.1 s, read from the user's logs |
| From first principles | builds and updates | Build on this Mac, a second way beside GitHub's |
| A fluke, or us | merge conflicts between pull requests | in 14 of 18 merges a row of a table that every pull request made longer had conflicted, so a line of the docs has a limit now |
| Ambitious goals | on 24 December | five goals with a number for today. Too new to say what they bring |
| Better by being used | the memory, research and drafts, from 26 December | that every block but a few stands still, a list of what fails, and a memory of choices the app learns from, with a page to guide it. Nothing proven yet |
| Close a loop | questions research could not answer | they drive searches now, with a budget and four cards that count what it brings. Too new to say how much |
| Show me how it could look | about ten times, from the app's icon to the kinds of stories | looks the user could pick from by eye, and rules for a mockup: dark, one to a page, each one looking different |
| The same everywhere | tables, narrow windows, live fields | Sources, Tags and Searches became one table |
| Grow it | the brief on X | ranked steps, and that automatic replies to strangers are not allowed there. The brief goes out as a thread on X |
| Is it still true | the open issues, several times | the first time, of 26 issues two closed and one rewritten to what was left |
| What moves the needle | once | three issues for better briefs, and gaps no issue named |
| Work it off side by side | most days | after the second hunt, three agents with three faults each |
| Did it work | the user's reports, given to every thread waiting on one | speed read from the log after each change, and two speed issues closed because they cost next to nothing |
| Does this hold here | a verdict of another project's agent about publishing builds | right on both points about this app, and a publish that broke is tried again by itself now |
| Design it again | button names and shortcuts | one set of keys, in place of the ones that had grown |
| Turn it into a rule | batching, and different life cycles | two rules in this skill, and six places on main that broke the first |

## The pull-requests skill in this project

| The skill says | Here it is |
| --- | --- |
| the project's template | `.github/pull_request_template.md` |
| the cap on open pull requests | five on the whole repository, see `CLAUDE.md` |
| the way the user already gets changes | the app's Updates page, which follows main, a branch or a pull request, see [UPDATES.md](UPDATES.md). A build holds its own branch alone, see [Updates for pull requests](UPDATES.md#updates-for-pull-requests) |
| the conversation with the agent | the thread of the session on claude.ai |
| the notice of a conflict | the comment of `conflicts.yml`, see [When main moves](WORKFLOW.md#when-main-moves) |
| the expected head of a merge | `expectedHeadSha` in the GitHub tool, `sha` in the REST call |
| where a review goes | [The review skill in this project](WORKFLOW.md#the-review-skill-in-this-project) |
| what the user has to do, at the end of every reply | the This thread and For you lines, see `CLAUDE.md` |

## The security skill in this project

| The skill says | Here it is |
| --- | --- |
| who can reach what | the user, anyone on the public repository, the dependencies, a model's answer, the APIs and feeds the sources are read from, the people whose posts they carry, the update feed, a page or program on the same Mac, see [Boundaries](ARCHITECTURE.md#boundaries) |
| one reader per kind of input | `updates.ParseEntry` and `ParseParts` for a build's entry and its parts, `SafeChild` for a path, each fuzzed, and from batch 1 on a reader for each API and feed, see Invariant 7 in [ARCHITECTURE.md](ARCHITECTURE.md#invariants) and Untrusted input in `CLAUDE.md` |
| a path judged by where it leads, at every entry point | `SafeChild` and `SafeChildIn` in `engine/fileio/path.go`, see Invariant 6 and Every path is checked against the app's folder in `CLAUDE.md` |
| encode on the way out | `runes.Quote` and `runes.Scrub` in `engine/runes/`, and from batch 3 on the Markdown of a brief |
| a fixed program from a known place | llama-server from `bin/`, built by `make` and checked against its sum |
| loopback is not authentication | llama-server on 127.0.0.1 on a free port, with a key of its own per server passed in its environment and the slot list off, see `newServerKey` in `engine/local.go` |
| a secret never on a command line or in the log | the API keys in files of mode 0600, `internal/keys/` |
| a linter bans the API by name | forbidigo in `.golangci.yml` and ESLint in `frontend/eslint.config.js`, no clipboard read, no global shortcut, no microphone, camera or screen from the interface's scripts |
| signing: check before the key, judge from main, compare by commit, no rollback | `publish.yml` and `cmd/ethertimes-release` (`check`, `sign`, `publish-next`), the lists in `cmd/ethertimes-release/inputs.go`, held by `TestTheBuildIsCheckedBeforeTheKeyIsThere` and `TestOnlyACommitOfTheChannelIsPublished` in `internal/workflows`, see The keys and What is never signed in [UPDATES.md](UPDATES.md) |
| verify the whole artifact, fall back to the whole | Wails' updater checks the zip's signature, `updates/` puts it together from parts and falls back to the packed zip, see [the decision record](decisions/2026-11-18-an-update-downloads-only-what-changed.md) |
| one key per job, rotation planned | the release key and the development key in [UPDATES.md](UPDATES.md) |
| pins, the bot, a cooldown, scans, install scripts off | [Keeping up](BUILD.md#keeping-up): `.github/dependabot.yml` with a cooldown of seven days, `security.yml` with govulncheck, npm audit and osv-scanner, `frontend/audit-ci.jsonc`, `frontend/.npmrc`, held by `TestEveryActionIsPinned`, `TestNoPackageRunsCodeWhenInstalled` and `TestDependabotMovesEveryGoModule` |
| build from pinned source and refuse a wrong result | `scripts/build-llama.sh` and `scripts/tool-sums.sh`, see [PACKAGING.md](PACKAGING.md) |
| a licence nobody allowed stops the build | `notices/licence`, see [THIRD_PARTY.md](THIRD_PARTY.md) |
| privileged workflows from main, never the dangerous event | `publish.yml` with the environment `updates`, `conflicts.yml` on `workflow_run`, held by `TestNoPullRequestTarget` |
| `persist-credentials: false` and a workflow linter | every checkout, held by zizmor in `make lint`, with `.github/zizmor.yml` |
| only the user gives instructions | On GitHub, only the user gives instructions, in `CLAUDE.md` |
| the work's security line | the Security line of [the pull request template](../.github/pull_request_template.md) |
| crashers kept as seeds | each package's `testdata/fuzz/`, from `make fuzz` and `fuzz-nightly.yml` |
| repository settings | secret scanning with push protection is on, private vulnerability reporting and Dependabot security updates are off as the user chose, see GitHub's own alerts in [Keeping up](BUILD.md#keeping-up) |
| not kept yet | no cache restored in the job that signs |
