# The Ether Times

A Mac app that turns the day's Ethereum news into a daily email brief. It
collects new posts from curated X accounts, forums, GitHub, feeds,
Farcaster and a few Exa searches, the posts its editor bookmarks on X, and what stands out in the numbers of
a few dashboards, groups them into stories, judges them with a
language model that runs on the Mac, drafts a headline and a blurb for
each story its editor takes in, and publishes the brief
through Ghost, which emails every subscriber and keeps it on its page of
past briefs, once its editor has reviewed it. No paid language model.

Batches 0 to 4 of the spec are in: the scaffold, collecting, Today with
the judge, the brief with its drafts, preview,
checks and publishing, and the new sources the app finds when asked. How it began, and what came from the earlier apps
it is built like, is in
[the decision record](docs/decisions/2026-12-09-the-scaffold-ported.md).

## The parts

| Part | Folder | What it is | Docs |
| --- | --- | --- | --- |
| `ethertimes-app` | `cmd/ethertimes-app/`, `frontend/` | the desktop app, Go side and interface | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| collecting | `internal/collect/`, `internal/sources/` | reading every source into the brief of the day | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| finding sources | `internal/discover/` | new sources suggested from what went out in briefs, and sources that live by their yield | [the decision record](docs/decisions/2026-12-11-finding-new-sources.md) |
| stories, the brief and the review | `internal/stories/`, `internal/brief/`, `internal/review/` | grouping, judging, drafts, the email and its checks, and the editor's acts | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| publishing | `internal/publish/` | sending the brief through Ghost, never twice | [the decision record](docs/decisions/2026-12-24-the-brief-goes-out-through-ghost.md) |
| store | `internal/store/`, `internal/keys/` | the app's files: settings, sources, briefs, the decision log, the keys | the package comments |
| engine | `engine/`, `asr/` | the models: dictation and the local language model | [docs/PACKAGING.md](docs/PACKAGING.md) |
| `ethertimes-release` | `cmd/ethertimes-release/` | makes the update key, signs and publishes builds. Not part of the app | [docs/UPDATES.md](docs/UPDATES.md) |

## Working on it

Changes arrive as pull requests from Claude's cloud sessions. The app brings
them in from its Updates page, following main or a pull request. Once, on
the Mac:

```
make install   # installs what is missing, builds the app, puts it in /Applications
```

Then open The Ether Times, pick main or a pull request on Updates, and
every change after that arrives by itself.
[docs/WORKFLOW.md](docs/WORKFLOW.md) sets this up.

## Getting started

```
make run       # installs what is missing, builds everything, starts the app
```

The first run takes a while, because it installs the tools this machine
lacks and builds llama-server, which the app ships beside itself. After
that it is an ordinary build. The app fetches the speech model and the
language model itself, from Settings.

`make check` lists what the machine still needs. [docs/BUILD.md](docs/BUILD.md)
explains every target, and [docs/INSTALL.md](docs/INSTALL.md) has the manual
steps.

## The repository

```
README.md             this page
CLAUDE.md             rules and context for Claude
Makefile              builds everything, see docs/BUILD.md
.github/workflows/    CI for every pull request, builds, publishing
go.mod, go.sum        one Go module for everything, Go 1.27
scripts/              the checks, tool installs and model downloads make runs
cmd/
  ethertimes-app/     the desktop app, Go side
    dist/             the built interface, made by make, not in git
  ethertimes-release/ makes the update key, signs builds to update to
internal/store/       the app's files, no database
internal/keys/        the API keys and the sign-in to X, one file each
engine/               the models, and the small libraries under it
asr/                  the speech recogniser, the only native code
updates/              the builds the app updates itself to, and their entries
notices/              the licences of what the app is made of
frontend/             the app's interface, Svelte and TypeScript
bin/                  the built programs, made by make
docs/
  ARCHITECTURE.md     where each kind of thing belongs, and what must stay true
  decisions/          each architectural change, its five simulations and its choice
  mockups/            the scripts that make the mockups, to make them again
  BUILD.md            building with make, and without
  WORKFLOW.md         working with Claude through GitHub
  TRIAGE.md           looking over the issues, and problems that come back
  INSTALL.md          tools and models
  PACKAGING.md        what ships, and what the user installs
  UPDATES.md          how the app updates itself, to the next release and,
                      while it is being made, to any pull request
  TESTING.md          how the tests are written and run
  INTERFACE.md        how the interface is changed without seeing it
  LOGGING.md          the app's log
  SKILLS.md           the skills, and copying them
  THIRD_PARTY.md      licences of everything included
```

Go code lives in `cmd/`, `internal/`, `engine/`, `asr/`, `updates/` and
`notices/`. JavaScript and TypeScript live only in `frontend/`. The one
meeting point is `cmd/ethertimes-app/dist/app/`, which make builds from
`frontend/` and the app embeds, because Go can only embed files from its
own folder. Build output, the built interface included, never goes into
git.

## Tests

```
make test
```

The tests need no model and no network.

## Licences

The third-party work used by every part, and what has to ship with a build,
is listed in [docs/THIRD_PARTY.md](docs/THIRD_PARTY.md).
