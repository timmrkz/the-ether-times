Partly replaced by [Finding sources is a run the user starts](2026-12-12-finding-sources-on-demand.md): sources are found when the user presses Find sources, not after each collection, and the X accounts the followed ones name are no longer suggested.

# The app finds new sources, and sources live by their yield

11 December 2026, for the spec's batch 4, Source discovery.

## The problem

The spec, Finding new sources: "The app finds candidate sources on its
own and the user confirms them with one click. Sources then live and retire
by yield, the lifecycle the earlier app uses for searches." The
candidates come from links in accepted stories (a domain linked twice
in 30 days, checked for a feed in its page's head), from links to a
Discourse forum or a GitHub repository not yet followed, from X
accounts the followed accounts quote or mention 3 times in a week or
whose post is the first item of an accepted story, from the authors
Exa's tweet search finds about accepted stories, and from the authors
of casts in the ethereum channel that join accepted stories. A story
pulled in from Left out counts double. A source is Suggested, on
Probation for 30 days, Active, Retired, or Paused by hand. An active
one with no accepted story in 60 days goes back on probation. Its
batch is done when "accepted stories from fixtures suggest the
expected feed and account". The user asked for the whole batch in one
pull request, and for what Speaker Trail has to be ported as it is.

Read from the code on main at 206df7b:

- `store.SourceState` already names Suggested, Probation, Active,
  Retired, Paused and Removed, and `Source.Due` reads only active and
  probation sources. Nothing makes a source anything but active or
  removed.
- `collect.Kinds` is the table of kinds. Each kind's `Recognise` reads
  a link as one of its sources without the network, and the feed and
  the forum each `Probe` a link over the network. `AddSource` adds what
  the user typed as active.
- A story is accepted once it is in the order of a brief that went
  out: the stories of `Brief.Out` briefs in `Brief.Order`, the same
  stories `store.SourceCounts` counts as In briefs on Sources. Its
  `Default` says whether the votes had left it out.
- `store.SourceCounts` reads each brief once a run, through the index
  it keeps, and the index has no links and no text.
- Speaker Trail's searches move from candidate to probation to active
  and retired in `Data.Ran`, after each run, in its store, and the
  user pauses and resumes one there. Its rules are about people connected,
  not stories, so its shape is ported and its rules are the spec's.

## Five simulations

### 1. Who may know about whom: a package of its own over the collection

`internal/discover` reads the briefs that went out and the week's
items through the store, asks the table of kinds what each link is,
probes the sites the kinds cannot tell offline, and writes suggested
sources. The rules of a source's life are methods on `store.Data`,
beside `Due` and `HealthAt`, so the bindings and the finder share them.

- Layers: `internal/discover` over `internal/collect` (the table of
  kinds) and `internal/store`, under the app.
- Names that cross: `discover.Finder`, `Find`, `Found`, and on the
  store `Source.Since`, `Source.Why`, `Data.Looked`, `Data.Move`,
  `Data.Age`, `Data.Costly`, 9. Two fields on `collect.Kind`, the
  weight a candidate of the kind needs, `Suggest`, and what a link
  makes a candidate of, `Candidate`, and one for the mentions a post
  holds, `Mentions`.
- Next changes: a new kind of source suggests itself by its line in
  the table. A new rule for candidates is one file in the package.
- Cost: one package of three files, a few fields, one stage after a
  collection.

### 2. What changes together: everything in the collection

The collection already reads every source and writes each one's
health. Discovery runs at its end, in `internal/collect/discover.go`.

- Layers: unchanged.
- Names that cross: the store's 6 as in 1.
- Next changes: every change to how candidates are found touches the
  package that writes items, cursors and health, and its tests build a
  whole collection to test a suggestion.
- Cost: fewer packages, a larger collection whose doc line says two
  things. The collection reads sources, discovery reads briefs that
  went out: they change for different reasons.

### 3. Where state lives: candidates as a file of their own

Suggestions in a file of their own, `suggestions.json`, so the sources
list holds only what the user chose.

- Layers: a new home for state in the store.
- Names that cross: a `Suggestion` type and its file's reads and
  writes.
- Next changes: accepting moves a suggestion between two files, and
  dismissing for good must be remembered in the second, so the same
  source is in two files, see Where state lives in ARCHITECTURE.md.
- Cost: a second copy of every source the app suggests, and a
  `Removed` state the sources list already has for "not again".

### 4. What runs together: discovery as a stage of the stories

The editor groups, judges, simulates and drafts after each collection.
Discovery is one more stage of `stories.Editor`, which knows the
stories.

- Layers: `internal/stories` would import the table of kinds and the
  network, and write sources.
- Names that cross: the kinds into stories.
- Next changes: the package that holds what the model said also holds
  the network probes of sites.
- Cost: breaks its row, "a person's act, or a call to llama-server of
  its own" is what it never holds, and its runs are redone after acts
  on Today, which would probe sites at every key.

### 5. When the evidence is new: finding sources when a brief goes out

What points at a source is a story in a brief that went out. So the app
looks for new sources when Publish sends a brief, the one moment the
evidence changes, and never after a collection.

- Layers: `internal/publish` would import discover, or the app's
  binding of Publish would run it, beside the call to Kit.
- Names that cross: the finder into publishing.
- Next changes: a change to sending, or to finding, touches the step
  that writes to the internet in the user's name.
- Cost: the week's mentions by followed accounts are new at every
  collection, not at every brief, so they wait up to a day. Probing
  sites while the brief goes out puts network calls to strangers'
  sites in the step that must never send twice, and a brief sent from
  Kit's own page, or one that failed, finds nothing. A source on
  probation would only age on days a brief goes out, which is the one
  thing this gets right.

## What converges

Four of five keep discovery out of the collection's package and out of
the stories, and out of publishing (1, 3, 5 and in effect 2's own
weakness). All five keep the
suggested source a `store.Source` in the one sources list, with the
states the store already names, except 3, whose second file is a second
copy. The rules of a source's life go on `store.Data` in 1, 2 and 5, as
`HealthAt` and `Due` are. Probes reach only the internet, since the
links come from other people's posts: `sources.PublicClient`. From 1:
candidates worked out by a pure function first, `discover.Candidates`,
tested with briefs written by hand and no network, probed second. From
5: what ages a source is the briefs that went out, so it is read from
them, not from the run that finds sources.

Dropped: 3's file, 4's stage in the editor, 5's step in publishing.

## The decision

```
the app (cmd/ethertimes-app)   binds Sources' acts, runs Find after a collection
        |
internal/discover              candidates from briefs that went out and the week's posts,
        |                      probed through the kinds, written as suggested; Age
internal/collect (Kinds)       Recognise, Candidate, Probe, Suggest, Mentions per kind
        |
internal/sources/*             x.Mentions, github.Candidate
        |
internal/store                 Source.Since, Source.Why, Data.Live, Data.TakeBack, Store.UndoLife, Data.Age, Data.Costly, Data.Looked
```

- A suggested source is a `store.Source` in state Suggested, with
  `Why` in words. Removing it is dismissing it for good: the removed
  source stays in the list, so the same address is never suggested
  again, and Put it back brings it back as suggested.
- The user's acts on Sources, Add (suggested to probation), Pause,
  Resume and Bring back (retired to probation), are `Data.Live`, which
  holds which act each state takes. Each is logged as an act on a
  source with the source's life before and after, `Source.Logged`, and
  undone by `Store.UndoLife`, which gives the source its life back as
  it was, its reason too, and logs a line of its own. A pause stops the
  source's time on probation, and Resume carries it on.
- After each collection, and only then, the app runs `discover.Finder`:
  first `Data.Age` moves sources by their yield, then the candidates are
  found and the sites among them probed, at most a few a run, each site
  once a month, `Data.Looked`. Its stage shows on Collect as Finding
  sources. Drafts asked for on Today meanwhile stop the probing, so
  they wait for no site, and the sites left are asked next time. A site
  is a host, or on a host of many authors, like mirror.xyz, the
  author's path on it.
- A source's life is counted in briefs that went out, not in days:
  probation is 20 briefs, and an
  active source in none of 40 briefs goes back on probation, `Data.Age`
  over `Store.Sent`. With a brief every day that is 20 and 40 days,
  and days with no brief, a holiday, age nothing.
  So a source no longer moves on by the calendar, which is what 5 got
  right.
- A paid source read for 30 days, in no brief in 30 days, and costing
  more this month than the average source of its kind, is suggested
  for removal, `Data.Costly`, worked out when Sources asks, never
  stored.

## What follows

- It costs one package, two fields on a source, a map of sites looked
  at, three fields on the table of kinds, and a few seconds after each
  collection when there are sites to probe.
- It buys sources found without the user's search, and a list that
  sheds what never reaches a brief.
- It would be wrong if the suggestions are mostly removed by hand: the
  decision log holds every add and remove of a suggested source, so the
  share is there to read. Or if the active sources the user relies on retire:
  a source only retires after 60 briefs without a story in one.

## Changed on 15 December 2026

The user's report of that day showed news wires filling Today: one gave
288 items and 2 stories in briefs, and was kept active by them. A source is now also retired, on probation or active, once
more than half of its last 20 judged stories or more were not Ethereum
or scored lowest, `WeakStories` in `internal/store/life.go`. Quiet
kinds, the dashboards' numbers, are exempt. Bring back puts one on
probation again, with its count started afresh.
The rule holds for every source, the X accounts the user chose by hand
too, as the user chose on 15 December 2026, so an active source the user
relies on can now retire sooner than after 60 briefs, when its stories
are mostly weak. That is wanted: such an account fills Today with
stories the user passes over.
