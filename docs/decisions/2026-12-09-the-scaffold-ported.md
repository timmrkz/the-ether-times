# The scaffold ported from the video app

## The problem

The user asked to start the app from its spec, with the first batch: the
app working so that updates work, a problem can be reported, and the
scaffold works properly. The spec says the repository starts as a copy
of the video app's main, the larger of the user's two earlier apps, with
what that app lacks, the API keys and the budgets, from the other, the
contacts app. It also says: copy as it is, change only what this app
makes necessary, and name every difference.

The user picked the video app as the base on a decision card, as the spec
says, so there were no five simulations of a base. This record holds
what was copied, what was left out, and every difference, so a later
session knows which parts are the earlier apps' on purpose.

## Copied as it is

- Go 1.27, one module, Wails v3, Svelte 5 with TypeScript.
- The window, its title bar, the theme, the rail, the toast, undo,
  `Busy.svelte` and the `Confirm.svelte` box.
- Updates: the Updates page, a build for each pull request, the update
  key, patches and pieces, a build that does not start undone. See
  [UPDATES.md](../UPDATES.md).
- The release tool, `cmd/ethertimes-release/`: check, carry libraries,
  bundle, pack, sign, harden, publish, conflicts.
- The Developer ID and the hardened runtime, with the microphone
  entitlement only.
- Report a Problem with screenshots, screen recordings and Dictate, the
  zip on the Desktop.
- Dictate and the speech models, sherpa-onnx.
- The language models in Settings, llama-server built from pinned
  source, model downloads resumed and checked.
- The app's log, rotated, never naming a person.
- CI: the changes filter, the CI image, the prepare action, the macOS
  job, conflicts, Dependabot, the triage, the skills and the templates.

## From the contacts app

- The keys in files of mode 0600 beside the app's file, in
  `internal/keys/`. Five kinds instead of one: X, Exa, Neynar, GitHub and
  Paragraph.
- One JSON file for the settings, now `ethertimes.json`, written whole
  and replaced, in `internal/store/`.
- A monthly budget for each paid API, X and Exa, in millionths of a
  dollar, by the month in Berlin.

## Left out

- Everything about video: the work folders, transcripts, clips,
  captions, the frames decoder, rendering, crops and loudness.
- ffmpeg, which the app no longer builds, carries or runs. llama-server
  is the one program shipped beside the app.
- The command line `ethertimes`, the training tool, the licence key and
  its server, the checks of the app opened from outside.
- The Python parts.
- The walks and the bridge they drive the real Go side through, with
  their fixtures and the WebKit install. They tested the video
  workspace. They come back for this app's screens in a pull request of
  their own, so the first screens with behaviour of their own have a
  walk.
- The background build of ffmpeg and the decoder in a cloud session, so
  `.claude/settings.json` starts nothing as a session starts.

## Differences, named

- **One file for each brief.** The contacts app keeps everything in one
  file. Here the items of a few hundred posts a day would make every
  save slow, so each brief has a folder with `brief.json`, and only the
  settings, the sources and the budgets live in `ethertimes.json`. Each
  file is still written whole and replaced.
- **The decision log**, `decisions.jsonl`, a new file that is only
  appended to. An undo is a line of its own that names the line it takes
  back, so nothing is ever rewritten.
- **Settings in groups.** The video app's settings were the models and
  the look of a short. Here the models stay where they were, and what
  the brief and the editor take, budgets, the brief, the simulations
  and the editor, are settings of the store, each with a default, a
  description and a group, shown by Settings without a line of its own.
- **The screens.** The rail holds Today, Briefs and Sources at the top
  and Settings, Bugs and Updates at the foot. Today, Briefs and Sources
  are empty until batch 1 fills them.
- **A look of its own**, black ink on paper, Libre Caslon Text for the
  headings and Inter for the rest, colour only for status.
- **The update key and the team.** The video app's public update key and
  `build/team-id.txt` were taken out, since this app has keys and
  secrets of its own. No build is published until the user has made
  the update key and added the secrets, see [UPDATES.md](../UPDATES.md).

## What follows

The scaffold builds, updates itself and reports problems, and holds
nothing a brief does not need. What it costs: the walks are gone until
they are ported for these screens, so the interface is tested by Vitest
and svelte-check alone until then. What would show it was wrong: a part
left out that batch 1 needs back, which comes back the way it was, from
the video app's history.
