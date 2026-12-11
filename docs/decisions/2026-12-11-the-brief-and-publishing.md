# The brief as it goes out, and publishing it

11 December 2026, for the spec's batch 3, the brief.

## The problem

The user, 10 December 2026: "Please start an agent to get going on batch
3." The spec's batch 3 is "the brief: drafts and redraft, hand edits
kept, the checks, the preview, Paragraph draft, test email, publish and
schedule, never twice, the Briefs page". It is done when "a hand edit
survives a redraft, each check fails on a fixture made to fail it, the
preview equals the Markdown, a retry against a fake Paragraph sends
nothing twice, then one real test email to the user." The user chose Kit
over Paragraph on 10 December 2026, since Paragraph no longer emails for
free, so the brief goes out through Kit, behind one interface, so that a
switch is one file.

The user's rules for the drafts, 10 December 2026: the drafts are the
main output, cards of variants for each story that can be picked and
rewritten by hand. A headline is a couple of words a reader understands.
A blurb is 30 words or fewer and explains the headline, how the thing
works or what it is, with no fluff. The brief links each story's source.

Measured on main at ae15771:

- `store.Story` already has `Drafts`, `Picked` and `HandEdit`, and
  `store.Brief` has `Title`, `Opening`, `Post`, `Step` and `Link`.
  Nothing fills them. `Brief.Sent` counted a brief with a `Post` as sent,
  so a draft in the newsletter service would have closed the brief to
  the next collection.
- The record of batch 2,
  [2026-12-10-stories-and-review.md](2026-12-10-stories-and-review.md),
  already says where two things go: the drafts are the model's, in
  `internal/stories`, and hand edits and redraft instructions are the
  user's, in `internal/review`. It names publishing a third writer, of
  the brief's post and step, with a package of its own. It also names
  what would show it wrong: a redraft that has to change both packages.
- Nothing yet says what a brief is as it goes out: its Markdown, the
  email, its reading time, its links and its checks. Three places would
  read it: the preview, the checks and publishing.

What this record decides is that last part, and where publishing lives.

## Five simulations

### 1. Who may know about whom: the brief as a part of its own under the review

A new package, `internal/brief`, turns a brief into what goes out:
Markdown, the email's HTML from that Markdown, the reading time of each
story and of the whole, the title and the links. It knows the store and
the stories' sections and nothing above. Publishing, `internal/publish`,
sends what `internal/brief` made, through a `Service`, with Kit in
`internal/publish/kit`.

- Layers: the app's Go side, then review and publish, then brief, then
  stories and the store.
- Names that cross: from brief `Markdown`, `HTML`, `Seconds`, `Title`,
  `Links`, `Check`, about 8. From publish `Service`, `Publisher` and its
  four acts, about 6.
- Next changes: a second service is one file under `internal/publish`. A
  new check is one function in brief.
- Cost: two packages, each with one job.

### 2. What changes together: the preview and the email in the interface

The window renders the Markdown it is sent into the preview, and Go
renders it again for the email.

- Layers: as today, with a Markdown renderer in `frontend/src/lib/`.
- Names that cross: one, the Markdown.
- Next changes: every change to how a brief looks is made twice, in
  TypeScript and in Go.
- Cost: two renderers that drift, and the spec's "the preview equals the
  Markdown" can no longer be proved by one test. Dropped. The preview
  shows the very HTML Go sends, in a sandboxed frame.

### 3. Where state lives: one writer per field of the brief

The model's fields, the drafts and the opening line, are written by
`internal/stories`. The user's, the round shown, the draft picked, the
hand edit, the title and opening as typed and the brief's note, by
`internal/review`. The checks by `internal/brief`, and the post, its step,
its link and its send time by `internal/publish`.

- Next changes: a redraft is two writes, each in its own package. The
  stories add a round of drafts, only ever adding. The review makes it
  the round shown, as the user's act that Z takes back. Neither changes
  what the other writes, which is the test the record of batch 2 set.
- Cost: one more field on the story, the round shown, and one on the
  brief, the step, written before each call.

### 4. What runs together: drafting as a stage of the chain after a collection

The first drafts of each story in the brief, and the opening line, are
a stage of `stories.Editor`, after the vote. The chain runs again, with
no collection, after an act that takes a story into the brief, so a
story pulled in gets its drafts the way a collected one does. A redraft
is the user's and runs on its own, on the button it was pressed on.
Publishing runs on its own goroutine behind a recover, one step at a
time, and says each step as the collection does.

- Next changes: the checks that ask the model run with the drafts, and
  those that ask the network when the preview opens.
- Cost: none new, the chain and its recover are there.

### 5. What a test has to build: pure functions, a fake service

Everything about the brief as it goes out is a function of a brief and
the settings, tested with a brief written in a line. The check that a
blurb is backed by its items asks through `stories.Model`, and the check
that a link works through a function, each a line in a test. Publishing
is tested against a fake Kit, an `httptest.Server` that counts the
emails it would send.

- Next changes: a fixture made to fail each check is a brief in a
  table.
- Cost: none beyond 1.

## What converges

- `internal/brief` from 1, 2 and 5: one renderer of Markdown and HTML,
  so the preview and the email are one function, and the test of "the
  preview equals the Markdown" is that the preview is `HTML(Markdown(b))`.
- One writer per field from 3, which keeps the line of batch 2 where it
  was drawn: a redraft adds in stories and shows in review.
- No new queue, from 4.
- `internal/publish` with a `Service` from 1, the user's switch from
  Paragraph to Kit being the reason: the steps that make it never send
  twice are the same for any service, and only the calls differ.

## The decision

```
cmd/ethertimes-app            bindings, the chain, publishing on its goroutine
  internal/publish            the steps, never twice, Service
    internal/publish/kit      Kit's API v4
  internal/review             the user's acts, picks, hand edits, notes
  internal/brief              Markdown, HTML, reading time, links, checks
  internal/stories            grouping, judging, simulations, votes, drafts
internal/store                the brief, the log
engine                        Ask, the model on this Mac
```

## What follows

- Two new packages, with a line each in ARCHITECTURE.md. In the
  drawing `internal/publish` is a box of its own over the stories and
  the review, and `internal/brief` joins their box, since it sits
  between the two and a box of its own would have to split theirs.
- `Brief.Sent` becomes `Brief.Out`: a brief is out once a send or a
  schedule is asked for, never for a draft in the service.
- Kit has no call for a test email. The app sends the test as a
  broadcast of its own to the subscribers with a tag the user names in
  Settings, and the user tags their own address in Kit once. Kit lists it
  beside the briefs, marked as a test in its description.
- What would show it wrong: a check or a preview that has to render the
  brief its own way, or a second service that needs more than its file.
