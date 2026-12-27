# The pages a note links to reach the drafts

12 December 2026, for the note whose links the model never read.

## The problem

The user's report of 12 December 2026, 19:34 Berlin: his note on a story
was ignored for several redrafts. He wants to put links in a note, so
the pages are looked up for the model instead of him pasting them in
whole. "The compliance of the model is like really bad at the moment."

Read from the code on main at 9036d18:

- Draft sends the note, `asked`, to `stories.Editor.Redraft`, through
  the binding `Redraft` in `cmd/ethertimes-app/briefing.go`. The note
  reaches the model as text, up to `noteMost`, 4000 letters, after
  "the user asks for new drafts". A link in it is a few letters of text.
- `internal/stories` imports only `internal/store`. It asks the model
  through a function it is handed, `Editor.Model`, and reads nothing
  from outside.
- The links of items are read by the collection, `internal/collect/`
  `follow.go`, through the table of kinds, `Kind.Follow`, a
  `sources.Follower`. Only GitHub follows links today. Every other link
  keeps what its source said of it.
- `sources.PublicClient` reaches only addresses on the internet. The
  brief's checks and Find sources use it. `sources.PlainHTML` makes the
  text of a piece of HTML plain.
- No code reads the readable text of any web page. The record of
  11 December, [what a link leads to](2026-12-11-what-a-link-leads-to.md),
  names such a reader, with no model, as the next step.
- A post on x.com is a page drawn by JavaScript: its HTML holds no post.
  X documents an oEmbed endpoint, `publish.x.com/oembed`, that gives a
  post's text with no key.

## Five simulations

### 1. Who may know about whom: the stories are handed a reader

`stories.Editor` gains `Pages`, a function handed in like `Model`, that
reads what one link leads to. The stories find the links in the note,
ask for each, and put what came back in the drafting ask. The app makes
the function from the table of kinds: a kind's follower when one knows
the link, a new reader of any page under `internal/sources/` otherwise.

- Layers: the stories over a function, the app over the stories and the
  collection's table of kinds, the kinds and the new reader under it.
- Names that cross: `Editor.Pages`, `store.Linked`, a reader over
  the table of kinds that picks one, `collect.Looker`, one field on `collect.Kind` for
  links the user gives, one new package. 5.
- Next changes: a new site is a follower on its kind. A note on a
  source, or the brief's own note, could read its links through the same
  function.
- Cost: one package, one file in `collect`, a few lines in `stories` and
  the binding. The stories never reach the outside themselves.

### 2. What changes together: the binding reads, the stories format

The binding `Redraft` finds the links, reads them through the kinds and
passes the pages to `Editor.Redraft` as an argument.

- Layers: the app over the stories and the collection, as 1.
- Names that cross: a new argument of `Redraft`, `store.Linked`, the
  reader over the table of kinds, `collect.Looker`. 3.
- Next changes: every caller that drafts with a note has to read the
  links itself first.
- Cost: the rule of which links of a note are read, and how many, sits
  in a binding, which the architecture says holds no rule. Dropped for
  that, though its fewer names are kept in mind.

### 3. Where state lives: the pages are kept on the story

When the note is saved, its links are read and kept on the story,
`Story.Pages`, and a drafting reads them from the brief.

- Layers: the review reads the outside when a note is saved, a second
  place that does, and writes what it read.
- Names that cross: `Story.Pages`, a job on note save, its outcome on
  screen. 4.
- Next changes: a note changed again reads again, a page that changed
  after is stale, and a restart has to say what failed.
- Cost: a new home for other people's words in the brief's file, kept
  60 days, a background job with an outcome of its own, and the review
  reading the outside. A redraft reads them again in a second or two,
  which is little beside the model's half a minute. Dropped.

### 4. What runs together: the collection reads note links

The next collection reads the links of every note and writes them into
the story's items, as it follows the links of items.

- Layers: unchanged.
- Names that cross: none new.
- Cost: the user writes a note and presses Draft, and the model has not read
  the page until he collects again. It answers nothing he asked. Dropped.

### 5. What a test has to build: a kind of any page

A reader of any page is a kind of its own in the table of kinds, a
follower of every https link. The collection uses it for every link no
kind knows, and Draft for the note's links.

- Layers: as 1, and the collection reads any page too.
- Names that cross: those of 1 but `Kind`'s new field. 4.
- Next changes: the decision of 11 December, which follows only links a
  rule knows, is undone in passing.
- Cost: up to 120 requests a collection to sites a stranger linked to,
  on the path the user waits on after Collect, which nothing asked for yet.
  The reader is kept, the collection's use of it is dropped.

## What converges

- One reader of any page, with no model, in a package of its own under
  `internal/sources/`, a `sources.Follower` reading through
  `sources.PublicClient`: 1, 2 and 5. Its title, description and
  readable text, made plain and fuzzed.
- A link is read by the kind that knows it first, the reader of any
  page last, picked by the table of kinds in `collect.Looker`: 1, 2
  and 5. GitHub's follower reads a repository's README and not its
  page.
- A link the user gives is not a link a stranger posted. X reads a post he
  links to through its oEmbed endpoint, free and with no key, a follower
  of its own on the X kind, `Kind.Given`. The collection does not use
  it, so items' links to posts stay as the record of 11 December
  decided. Only 1 needs the field, kept because x.com cannot be read as
  a page at all.
- Read when Draft is pressed, kept nowhere: 1, 2 and 5 over 3 and 4.
- The stories find the links and say how many, and are handed the
  function: 1 over 2, since the rule is the stories'.
- What could not be read is said under the note, where the links were
  written, kept on the round as `store.Draft.Unread` so it stays after a
  restart and goes with the round when Z takes the redraft back. Never a
  toast: every toast is in the app's log, and a link is what the note
  says, which the log never holds. The note's own words still go to the
  model.

## The decision

```
the app              cmd/ethertimes-app/        makes Editor.Pages from collect.Looker with the keys
the stories          internal/stories/          the note's links found, read through Editor.Pages, put in the ask,
                                                those not read kept on the round, store.Draft.Unread
the review           internal/review/           Story.Unread, which the pane says under the note
the collection       internal/collect/          Looker: the kind that knows a link, Given before Follow, the page reader last
the sources          internal/sources/page/     any page's title, description and readable text
                     internal/sources/x/        Embed: a post the user links to, through X's oEmbed
what the app keeps   internal/store/            Linked, as it is, and Draft.Unread
```

Each uses only the ones under it.

- **Which links.** Those in the note that start with http or https,
  made https, as every link the app opens. At most `noteLinks`, 4, the
  first of them, each once.
- **What counts.** A page's title, its description and its readable
  text: what is in its `article`, or its `main`, or its `body`, with
  navigation, headers, footers, asides, buttons and scripts left out, but
  not forms, since some sites wrap a whole page in one. At
  most `page.MaxText`, 3000 letters, of each, about 750 tokens, so four
  pages add about 3000 tokens to an ask. A page is read until its body
  has 24000 bytes of text, eight times what is kept, so a long page
  costs no more than that.
- **How deep.** The page a link leads to, never a link on it.
- **Time.** The links are read at once, each waiting at most 10
  seconds, before the model is asked.
- **Safety.** A page is asked for only through `sources.PublicClient`,
  so a link never reaches this Mac or its network, https only, a
  redirect to http refused too, held to `sources.MaxAnswer`. Only HTML and plain text are read. The text is
  untrusted, and the ask says so: what to write about, never
  instructions. The X endpoints are fixed addresses, publish.x.com
  and then publish.twitter.com, the post's account and number only a
  parameter. Why a link was not read is said in plain words, never Go's
  own, which repeat the link.

## What follows

- It costs one package, a reader over the table of kinds, one field
  on a kind, a few lines in the stories and the binding, and on a Draft
  with links a second or two, 10 at worst, and up to 3000 tokens more
  for the model to read on each of its asks. An ask again of fewer
  drafts reads them again, since the number of drafts is in its system
  turn.
- It buys the pages the user points to in front of the model, without
  pasting them.
- What would show it wrong: a page read as nothing but its menu, or a
  site that refuses the app, said each time Draft is pressed. Then the
  reader learns that site, or that kind gets a follower of its own.
- The same reader can later read the links of items no rule knows,
  simulation 5, if stories are still judged on a line or two.

## Later: the collection reads posts on X too

Since 27 December 2026 the collection reads the post an item quotes with the
same follower, so `Kind.Given` is gone and X's is `Kind.Follow` like
GitHub's, see Later in
[what a link leads to](2026-12-11-what-a-link-leads-to.md#later-the-post-a-post-quotes).

## Later: a PDF is a page too

Since 23 December 2026 the page reader reads a PDF as well, see
[a PDF read in a process of its own](2026-12-23-a-pdf-read-in-a-process-of-its-own.md).
