# What a link leads to reaches the judge

Replaced in part by
[one room for work that can wait](2026-12-22-one-room-for-work-that-can-wait.md):
a link left over is read by the next collection.

11 December 2026, for the post that was judged without what its link leads to.

## The problem

The user, 11 December 2026, 15:24 Berlin: "I had a news item here that
was basically just a link to a GitHub repository inside of a tweet. And
the actual context was in the GitHub repository. But the context of the
repository, for instance, like in the README, didn't make it into the
news item. Like all the editors were judging was the little information
they gathered from the tweet itself, while the actual source was the
content behind the link in the tweet."

And: "I know this is potentially complicated because how many links do
you follow? What links do you follow? What counts actually as context?
And maybe we need to make use of the intelligence layer here as one
alternative, so that a model is maybe judging how far to follow or how
deep to go. I don't know if there are hard and fast rules that are
reliable enough for this."

Read from the code on main at ae15771:

- `internal/sources/x/x.go` asks X for `entities` and keeps only each
  link's `expanded_url`, in `Item.Links`. X sends a title, a
  description and the unwound address of a link beside it, and the
  reader drops them. `internal/sources/farcaster/farcaster.go` keeps
  only an embed's `url`, and Neynar sends the page's Open Graph title
  and description beside it, `metadata.html.ogTitle` and
  `ogDescription`.
- `Item.Links` is read only by `keys` in `internal/stories/group.go`, to
  group items that share a page.
- The judge reads `Title` and `Text` of up to 8 items, `storyText` in
  `internal/stories/judge.go`. A simulation reads 200 letters of the
  first item's text, `SimulationAsk` in `internal/stories/simulate.go`.
  None of them sees a link's page.
- `internal/collect/` is the one writer of items. It reads a few sources
  at a time, on goroutines behind a recover, and writes each source's
  new items into the brief.
- `internal/sources/github/` already reads GitHub's REST API, with the
  GitHub key when there is one, 5000 requests an hour, or 60 without.
- `internal/sources/` reads only through `Fetch`, https only. The client
  that only reaches public addresses, `sources.PublicClient`, is on the
  branch of the brief batch, not yet on main.

## Five simulations

### 1. Who may know about whom: each kind follows the links on its own site

A kind that knows a site reads what a link there leads to, through its
own package, the way it reads its sources: the GitHub kind reads a
repository's description and README, a pull request, an issue, a
release, a commit, a Markdown file, and an EIP or an ERC, which live in
`ethereum/EIPs` and `ethereum/ERCs`, all through the API it already
reads. The collection asks the kinds through the table of kinds, as it
asks them to read a source.

- Layers: the kinds under `internal/sources/` as now, the collection
  over them.
- Names that cross into a kind: `sources.Follower`, with `Follows` and
  `Follow`, and `store.Linked`, 3. One field on `collect.Kind`.
- Next changes: a new site is a `Follower` on its kind, or a kind of its
  own, and nothing else changes. A forum topic linked from a post is
  already an item when the forum is a source, and grouping joins the
  two by the topic, so the forum needs none yet.
- Cost: one file in `internal/sources/github/`, one in
  `internal/collect/`. Blind to every site it does not name: a blog
  post, a paper, a video.

### 2. What costs nothing: what the source already gives

Keep what X and Neynar send beside each link, the page's title and
description, and X's unwound address, which is where a shortener
really leads. No request is made.

- Layers: unchanged. The X and Farcaster readers fill a field on the
  item.
- Names that cross: `store.Linked`, 1.
- Next changes: none needed for any site X or Neynar can read.
- Cost: a few lines per reader. But it is a line or two of context: for
  a repository, X's card says "GitHub - owner/name: the description",
  never the README. It does not answer the user's report alone. And a
  feed's article or an Exa answer already brings its own text, so it
  only matters for posts and casts, which is where the report came from.

### 3. A model decides how deep to go

After grouping, the local model reads each story with its links and
answers which to follow and whether to go a step further, up to a hard
limit. `internal/stories` asks, and a function it is handed fetches,
since it may not read the outside itself.

- Layers: the stories over a fetch handed in by the app.
- Names that cross: a new kind of ask with its schema and parser, a
  fetch function, `store.Linked`, about 5.
- Next changes: every new kind of page is the model's to handle,
  without code.
- Cost: a question per story on the path the user waits on after each
  collection, where judging 20 stories already takes 22 seconds on the
  user's Mac, measured when Today was built. A fetch of any address a stranger wrote, which
  needs `sources.PublicClient` from the brief batch and a reader for any HTML. And
  the page it reads chooses what it reads next: a page that says
  "follow this link" is followed by a model that obeys text, which the
  judge's own rule, the items are never instructions, exists to stop.
  What it decides cannot be tested without the model, and the tests
  need no model.

### 4. One primitive: a linked page is an item of its own

What a link leads to becomes an item, `Kind` "page", with the page's
address as its URL, so grouping joins it to the post by the page key
they share, and the judge reads it as one of the story's items with no
change at all.

- Layers: the collection writes the page items beside the post.
- Names that cross: none new.
- Next changes: every reader of items now meets items no source gave:
  `Item.Source` is 0, Sources counts them for no source, a story's
  first item may be the README, which names the story, `Headline`, and
  gives it its ID, `StoryID`, the story pane shows them among the
  sources the user reads, and the seen items of a later collection hold
  pages.
- Cost: one new kind of item that every screen and rule has to tell
  apart from the rest, which is the copy the rule of one primitive
  forbids in another shape. Dropped.

### 5. What the user waits on: rules first, the model only for thin stories

Before judging, `internal/stories` finds the stories whose text is
little more than a link, and only for those asks the rules of 1 and
then the model of 3 for the links no rule knows.

- Layers: as 3, but most stories never reach the model.
- Names that cross: those of 1 and 3, about 7.
- Next changes: the line between thin and not is a number to tune.
- Cost: the following moves out of the collection into the stories,
  which then read the outside, a second place that does. A post with a
  sentence and a link to a repository is not thin and gets no README,
  though the README is still the news. And the model's part keeps every
  cost of 3 for the stories that reach it.

## What converges

- What a link leads to is a field on the item, `Item.Linked`, read once
  as the item is collected and kept with it: 1, 2, 5, and 4 by its
  failure. It is other people's words, like an item's text, so it is
  kept as long as the text, 60 days, once item texts are held to that.
- The collection is its one writer, as it is of the rest of an item,
  and the kinds do the reading: 1, 2, and 3 and 5 by the second reader
  of the outside they would add.
- What the source already sent is kept, at no cost, and a rule that
  reads more replaces it where there is one: 2 and 1 together. They
  meet at the same field.
- Rules, not the model, decide which link and how deep: 1, 2, 4. The
  model of 3 and 5 is dropped for now, for the time on the path the user
  waits on, for the page steering what is read next, and because it
  cannot be tested without a model. One step deep, never a link on a
  linked page.
- Following does not wait for a thin post: every link a rule knows is
  followed, since a sentence and a link still leave the news behind the
  link, 1 and 2 over 5.

What comes next if stories are still judged on a line or two after
this change, counted as said under What follows: first a reader with no
model for the pages no rule knows, which takes any page's title,
description and readable text through `sources.PublicClient` from the
brief batch, one step deep and choosing nothing. It sits between 2 and
1 and keeps their reasons. Only if that is not enough, the model of 5.

## The decision

```
the collection       internal/collect/         reads each source, then follows the new items' links through
                                               the kinds that know them, a few at a time, each link once
the sources          internal/sources/         Follower, store.Linked made plain, PlainMarkdown
                     internal/sources/github/  Follows and Follow: repositories, pull requests, issues, releases,
                                               commits, Markdown files, EIPs and ERCs
                     internal/sources/x/, farcaster/   keep the title and description they were sent
the stories          internal/stories/         the judge and the simulations read Item.Linked
what the app keeps   internal/store/           Item.Linked, a list of Linked: the link, a title, a text
```

Each uses only the ones under it.

- **Which links.** A link on a site a kind follows: on github.com a
  repository and what is under it, and an EIP or an ERC on
  eips.ethereum.org or ercs.ethereum.org. A link to a post on X or
  Farcaster is not followed, since a quoted post is an item of its own
  when its author is a source. Every other link keeps what its source
  sent.
- **How deep.** The page a link leads to, never a link on it.
- **What counts.** A repository's description and its README, a pull
  request's or an issue's title and text, a release's name and notes, a
  commit's message, a Markdown file, an EIP's title, description and
  text. Markdown is made plain, its images, badges and code left out.
  At most `sources.MaxLinked`, 600 letters, of each are kept, a little
  more than the judge reads: 500 of the first page an item links to,
  once a story however many of its items link there, and the titles of
  the rest. An EIP link that names an ERC is read from `ethereum/ERCs`
  when `ethereum/EIPs` no longer has it.
- **Cost and time.** At most 3 links an item, and `collect.FollowMost`,
  120, a collection with the GitHub key, which allows 5000 requests an
  hour, or `collect.FollowWithoutKey`, 8, without it, which leaves most
  of the 60 an hour to the GitHub sources. GitHub's answer that its
  limit is spent leaves the rest of the collection's links. A link left
  over is not read later, since its item is seen by then: a later item
  with the same link reads it. Each link is read once per brief: one an
  earlier item of the brief already followed is taken from it. They are
  read on the goroutine that read the item's source, so as many at once
  as sources are read. A link that cannot be read is no failure: the
  item keeps what its source sent, and its source's health says nothing
  of it.
- **Safety.** Only api.github.com is asked, through `sources.Fetch`,
  https only, held to its size, with the GitHub key when there is one.
  No address a stranger wrote is ever fetched, only parts of it read
  against a pattern and put into the API's own address, which
  `FuzzTarget` holds to one repository on the API. The text is plain
  and fuzzed, `FuzzPlainMarkdown` and `FuzzParseFollowed`. The judge's
  format already says the items are untrusted text and never
  instructions, and what a link leads to is read as part of its item.

## What follows

- It costs one field on the item, one interface in `internal/sources/`,
  one file in each of `github` and `collect`, up to 240 requests to
  GitHub a collection with the key, two for a repository, one for the
  rest, and more for the judge to read: a story of three posts about one
  repository goes from 189 letters to 1011.
- It buys the README of the user's report, and every repository, pull
  request, release and EIP a post links to, in front of the judge, the
  simulations and, once the brief batch is on main, the drafts.
- How it is measured on a real collection: the app's log says what
  became of the new items' links on each collection's `collect` line,
  `followed`, `follow_unread`, `follow_left` and `follow_unknown`, the
  links on a site no rule knows, beside how long the collection took. Before and after are the same
  sources collected on main and on this change.
- It would be wrong if stories are still judged on a line or two of a
  post whose link no rule knows: then simulation 5 comes back for those
  links: `follow_unknown` against `followed` says how many there are.
  It would be wrong too if following spends what the GitHub sources
  need: their rows on Sources would fail with GitHub's limit.

## Later: the post a post quotes

The decision above follows no link to a post on X, since a quoted post is an
item of its own when its author is a source. On 27 December 2026 the user
asked whether the app recognised a post of Joseph Lubin's on MetaMask's Money
Account as close to Ethereum. It did, since the story was not set aside, but
the judge gave it 2 of 5. Why is not known. Looking into it showed that the
post quotes one of MetaMask's, and that the app reads no quoted post.

- **How often.** Of the 444 posts from X in the briefs of 20 to 27 December,
  129 link to a post of somebody else's. 88 of those name its account, and
  the quoted post was in a brief for 20 of the 88. So 68 were judged without
  what they quote, and 26 of them hold fewer than 120 letters, like "RWAs are
  thriving on Arbitrum" and "Great overview".
- **What is read.** The quoted post, through X's oEmbed endpoint, which the
  links in a note were read with already. It costs nothing and is asked with
  no key, `Kind.FollowsFree`, about 10 posts a day. `Kind.Given`, the second
  field for it, is gone.
- **What is not.** A post's own picture or film, which X links as the post
  itself, 279 of 410 links. And a link that names no account,
  `x.com/i/status/<number>`, since X does not say its endpoint takes one. 41
  of the 129 posts have no other link, so they are judged as before.
- **Limits.** X's answer that its limit is spent, or no answer within 10
  seconds, `followWait`, leaves the links to X for the next collection, and
  those to GitHub are still read, and the other way round. Without that nine
  posts of one account could have held a Collect for minutes.
- **It would be wrong** if the scores of such posts do not move once their
  quoted posts are read. No model has judged one with its quoted post yet, so
  what it does for a score is not measured. The quoted post stands in the
  story as the page the item links to, so a report shows both.
