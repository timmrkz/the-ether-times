# News wires read for their links

15 December 2026, after
[the weak-story rule of Find sources](2026-12-11-finding-new-sources.md),
which retires a source whose stories are mostly weak.

## The problem

What the user asked, 15 December 2026:

- "If we are not looking into those outlets, then how are we supposed
  to find the bottom of those news? How are we then supposed to find
  the sources behind them?"
- "I want the trail without the noise."
- "How are we then flipping a switch there? Is this just a button? Or
  can this be automatically identified? Do I have to make a pick on
  every source?"

A news wire, a site that retells what others published first, is
noise on Today: of the 1,277 items of the user's last five briefs, one
item of a wire in 26 reached a brief, one of a primary source in 8.
But a wire's articles link to where the news started, and some of those
places the app does not read yet. The weak-story rule now retires a
wire, so the links are lost with the noise.

What the code at c580807 does and does not do:

- `Data.Age` retires a source with at least `WeakStories` judged
  stories since its state began, more than half of them weak, see
  `Story.Weak`.
- `discover.Candidates` counts the links of items only in stories of
  briefs that went out, so a wire's links count only when one of its
  stories was taken into a brief, which is rare by the definition of a
  wire.
- Find sources has the model read every site before it suggests it,
  `FitAsk`, so a link to another wire is not suggested as a start.

## Five simulations, and a sixth

Each works the change through from one principle of its own, see
Changing the architecture in [ARCHITECTURE.md](../ARCHITECTURE.md).

### 1. One primitive per thing: a state of a source's life

A source's life is its `State`: suggested, probation, active, retired,
paused. A wire is one more: it is read at every Collect, so `Due` takes
it, and its items are marked as a wire's when the collection writes
them, `Item.Wire`. Grouping leaves a wire's items in no story, so the
judge, the drafts and Today never see them. `Candidates` counts their
links over the same 30 days as a brief's. `Age` moves a weak source to
wire instead of retired when its items link out, and `Bring back`
moves a wire to probation, as it does a retired source. Sources shows
wires on a tab of their own. One field changes meaning, none is added
to `Source`.

### 2. What changes together: a role beside the state

A source has a state and a role, `Role: "wire"`. A wire on probation,
or active, means nothing, since a wire's items make no stories and
probation counts stories. So the role takes the state's place in every
check, and every check of a state also has to ask the role. Two fields
that move together are one field. Rejected.

### 3. Judge by the item, not the source

Every item still makes a story. The judge gives a story of a wire a
verdict of its own, "retold", and Today hides it while its links are
counted. It is the most exact: a wire's rare first-hand article would
still reach Today. But the judge reads every wire item, 288 of
mempoolbrief's alone in five briefs, minutes of the model on the
user's Mac on each Collect, for stories nobody sees. Rejected for what
it costs on the path the user waits on.

### 4. Where state lives: a list of wires that Find sources reads itself

The wires are a list in Settings. Find sources reads their pages
itself at each run and follows their links. Nothing changes in
collecting or grouping. But it is a second reader of feeds beside
`internal/collect`, the one writer of items, with its own cursors and
its own failures, and what it read is gone after the run, so a link
that two runs saw counts once. Rejected: one primitive per thing.

### 5. Keep nothing that is not shown: links, not items

The collection reads a wire's feed but keeps only the sites its items
link to, a tally on the source, and no item. A brief is smaller by
what a wire gave, up to 100 KB in a day of mempoolbrief. But the
tally is a second kind of state the collection writes, the report
shows nothing of what a wire gave, and `Candidates` gets a second input
of its own, where the first is the brief's items. Rejected for now. If
the size of a brief comes to matter, a wire's item texts can be
dropped first, the way an item's text is after 60 days.

### 6. The simplest rule: every weak free source is a wire

The review of the pull request asked for the smallest rule. Rather than
measure, at the moment a source turns weak, whether its items link out,
every weak source of a free kind becomes a wire, and a wire is judged
afterwards by what it does: one whose `WireItems` items or more since it
became one linked to no other site is retired, since it leads nowhere.
Nothing about a story's links is kept for the rule, only whether each
item links out, and a source whose feed gave no links before feeds kept
them is not retired for that. Taken, see below, with a button for the
user beside it.

## What converges

Simulations 1, 4 and 5 agree that a wire is read by the collection
like any source and that its links reach Find sources through
`Candidates`, the one path from a link to a suggestion. 2 and 3 show
what not to do: a second field that shadows the state, and model time
spent on what nobody reads. 1 is the one where every part keeps its
one job, and 6 is the smallest rule for when it applies.

## The decision

- The state is called wire, the user's own word for these sites.
  Research already calls a link it may read a lead, `store.Lead`, so
  one name stays one thing.

- `store.Wire` is a state of a source's life. `Due` takes it, so a
  wire is collected and its health shows as any source's does. On
  Sources a wire offers Bring back, and its trash can removes it.
- `Data.Age` moves a source the weak-story rule takes to `Wire` when
  it is of a free kind, and retires it otherwise, as before. A paid
  kind, X, never becomes a wire: its stories were mostly weak, and
  reading it costs money at every Collect, and the user chose on 15
  December 2026 that the rule holds for the X
  accounts they picked, with no exception. Its why says how many of its
  stories were weak and that its links are followed.
- A wire stays one. A rule that retired a wire whose items linked to
  no other site was built and taken out again, see Two wires' feeds
  below.
- Every source the user has taken in that is not a wire offers Wire on
  its row, the mark of a link, which makes it a wire at once, paused or
  retired too, and Undo takes it back. The answer to "Is this just a
  button?" is both: the rule decides by itself, and the button is
  there for a source the user already knows is a wire, like the ones
  they paused.
- Find sources tells a wire's item by its source as it is now. A mark
  on each item was built first and taken out, see Two wires' feeds
  below. Grouping and judging treat a wire's item as any item, see the
  user's choice of 16 December 2026 below.
- `Candidates` counts every link of a wire's item in a brief of the
  last 30 days, sent or not, once per item, at weight 1, which is
  half of a link from a story the user took in. What only wires point
  at needs two of their items, so one wire's aside is no trail. A link
  to a site that retells news, `sources.Retellers`, counts for nothing,
  as it does in a story. The suggestion's why says "Linked from N wire
  items".
- A feed's item keeps the links of its article that lead off its site,
  at most 20, `sources.LinksOut`. Until now a feed's item kept no link
  at all: the user's report of 15 December 2026 had none in 719 items
  of feeds, though mempoolbrief, crypto-economy and coinaconda give
  whole articles. Links to the site's own pages, its tags and other
  posts, are left out, so they tie none of its posts together. An
  article with more than three links is a roundup, like a weekly
  digest, and ties stories by none of them, so one roundup does not
  join every story it lists into one. Every
  feed gains them, so a primary blog's links now point Find sources at
  what it cites, and tie its posts to the stories that link the same.
- The model still reads every site before it is suggested, so a link
  from one wire to another is passed over.
- Sources keeps wires apart, as the user asked on 16 December 2026,
  since they mean something else: its first tab, once All, is Sources,
  what is read for stories, and Wires holds the wires, with the same
  columns, since a wire is read as any source is. Why it is a wire and
  since when are behind its Health. The mark of a link makes a source a
  wire, and the same mark crossed out on a wire makes it a source
  again, on probation. The user picks nothing per source: the rule
  decides at each Collect and Find sources, and the two marks are the
  switch by hand.
- A source the user paused keeps its pause. Resumed, it is judged by
  its stories since its state began, so a news wire with enough weak
  stories becomes a wire at the next Collect.

- Find sources no longer asks GitHub for the other repositories of a
  team the app reads. The user's report of 16 December 2026 had six such
  suggestions of eight: test suites, libraries and a Stellar project,
  none of them news, and they chose to stop them. A client's news is in
  its main repository's releases, which the app reads.

## Wires make stories again

The user, 16 December 2026: "I'm also not sure or not convinced at the
moment that taking the wires out of the news stories helps making the
brief better", "when I sort the sources table by the in briefs column,
those wires were quite at the top", and "I personally don't care where
the news is coming from. It's just that it needs to be high quality."

Their report of 16 December 2026 bore it out: of the 40 stories they
took into their six briefs, 8 had come from wires alone, among them an
Aave borrower losing 54,262 ETH, the Etherscan breach and the OCC
taking stablecoin licences. A rule that kept wires out of stories
would have lost them. They chose on a card that wires make stories
again, with their links still followed.

- A wire's item is grouped, measured by meaning and judged as any item
  is, and the judge ranks its stories on Today. A wire's item about the
  same news as a primary's joins that story.
- `Candidates` counts a wire's item in a story of a brief that went out
  once, with the story, not again as a wire's.
- What the weak-story rule does is unchanged: a weak free source
  becomes a wire, on its own tab.
- The collection still does not read what a wire's links lead to: its
  articles retell and link many pages, and would spend the
  collection's 120 reads before the sources that tell first.

## Two wires' feeds

The user's report of 16 December 2026, 13.43, had Find sources find
next to nothing on the wires, and a second run ask nothing at all:

- None of the 51 items of the six wires in that day's brief had a link
  to another site. Their feeds carry the article's text without the
  links, or cite nothing. The cloud session could not open the sites
  to tell which.
- Research had read the pages of three wire stories. Their links led
  to the wire's own tags, glossary and other posts, and to stock
  photos. Of some 30 pages, two led out to where the news started: a
  repository of Circle's and a post of Circle's on X, which is a site
  left out, `sources.Retellers`.
- The items had lost the mark `Item.Wire`: the user ran the build of
  another pull request in between, which does not know the field, and
  its save of the brief left it out.

So two parts went:

- The mark on each item, for the source's state. It cannot be lost,
  and the items a wire gave before it became one lead too.
- The rule that retired a wire whose 20 items linked to no other site.
  On these feeds it would have retired all six wires within a
  collection, and their stories with them, which the user had just
  chosen to keep. It took the index of every brief a field, and saving
  a brief 6 % longer.

Then the user chose on a card that Find sources reads the wires'
pages, and that a link to an X post may count as where news started,
the second as work of its own.

- (Replaced by the trail below.) A run reads the page of each wire item that came with no link, at
  most `MaxWirePages`, 16, the newest first, 4 at a time, through the
  public client, before it counts what the briefs point at. It keeps
  the links of the page's article that lead off the wire's site, at
  most 20, on the item in its brief, so `Candidates` counts them as it
  counts a feed's. A page read is noted in `Data.Looked`, links or
  not, and not read again within `Accepted`, the 30 days an item
  counts for. It runs only with the model, as the rest of a run.
- A link on the page whose query names the wire's own site is a
  button that shares the page, on X, Telegram, VK or WhatsApp, and is
  left out. The user's report of 16 December 2026, 14.09, after three
  runs had read 48 pages, had six on every page. The rest led mostly to
  other wires, cryptonews.net for mempoolbrief and cointelegraph for
  basisdesk, and a few times to a regulator, sec.gov and cftc.gov.
- The page reader is the one a note's links and a site with no feed
  use, `page.Reader`. The log's line of a run ending says how many were
  read.

## The trail behind a wire

Three runs on those pages suggested nothing. The user then followed one
wire story by hand: mempoolbrief.com linked to cryptonews.net, which
linked to bsc.news and bloomingbit.io, which linked to the Senate's
page of the hearing where the news was said. Find sources stopped
after the first link: it counted cryptonews.net, a site that retells
news, and asked it whether it was a source. Where the news started was
three links further.

So a run follows the trail, before Exa, as the step "trail" on its
rule, said as Following your wires' links. It replaces the reading of
wire pages above: the trail starts at the wire item's own page.

- It starts at each wire item, of the stories the user kept first,
  then the newest, with the story's headline or the item's title as
  the news it looks for. Only an item of a story the judge read as
  news of Ethereum, added on 19 December 2026, when a run suggested
  the accounts on X behind news of Solana and Bitcoin.
- Each page is read with its links, each with what the page says
  around it: the words before it and the link's own words, in
  brackets, `page.Reader.Cites`. Of those, the links off the page's
  site, but share buttons, home pages and pictures, at most 20, are
  numbered for the model.
- The model is asked Exa's question of the page, where the news
  started, a page that retold it, or other news, and in the same
  answer which of the numbered links, at most three, the page gives as
  where its news came from, `stories.JudgeTrail`. Only those are
  followed. Taking the first links of the page was the first try, and
  the user asked how a link was known to be the source, with hundreds
  of links on a page: it was not, and an advertisement or a related
  story inside the article would have been followed as readily. The
  answer names links by number, so it can only name one the page has.
- The wire's own page, and a page of a site that retells news,
  `sources.Retellers` and what the user leaves out, is never where
  news started, only a page to follow on from. Other news ends the
  branch. So does a page whose news the model says is of another
  chain, the judge's own question of a story, when the page names that
  chain too, the wire's own page included, added on 19 December 2026.
  A link of a site a kind knows, a repository, is where the
  news started without reading it. A site the app reads already ends
  the branch.
- Every site on the trail is suggested, as the user asked on 16
  December 2026: what matters is whether a site writes about the crypto
  industry and Ethereum at large, not whether it is a regulator, a wire
  or where the news started. A page that retold the news is a wire of
  its own, suggested and followed on, and a page where it started ends
  its branch. Each is suggested with how it was reached, Cited by
  cryptonews.net, telling a story your wire mempoolbrief.com told, or
  Where a story your wire mempoolbrief.com told started, cited by
  bsc.news. A site the user leaves out is only followed on.
- Each is asked at once, after Exa's starts, outside `MaxProbes`, as
  `ByWires`, said on Suggested as found behind your wires. One that a
  kind reads passes the model's reading of the site, `FitAsk`, which
  now also answers whether the site writes about crypto at all, and a
  site found behind a wire fits on that alone. Others fit when first-hand
  and about Ethereum, as before.
- A site no kind reads is suggested all the same, at the page the trail
  found, said with No reader reads it yet. The user asked for that too:
  a site worth reading that the app cannot read is work to do on a
  reader, not a site to lose. No more since 23 December 2026: of
  the five suggested this way four were single pages, a blog post, a
  press release, a notice in a project's documentation and the page of a
  bridge. The fifth, blockchainreporter.net, has a feed, which its
  article did not name, and the user took it in by hand. So a site is
  asked at its front page too, which gives such a feed, and one with
  nothing to read there either is left out, with why in the log. What a
  site found this way writes has to be news, `FitAsk`, not only about
  crypto, since documentation is about crypto too.
- A trail goes at most four links from the wire's page, reads at most
  eight pages, and a run at most `MaxTrailPages`, 8. The user asked on
  16 December 2026 that no run of Find sources grow longer: a run does
  what it can quickly, and pressing Find sources again follows the
  trails left. A trail followed
  to its end is noted in `Data.Looked` and not followed again within
  `Accepted`, nor its pages read again. A trail a stop or the run's
  pages cut short is followed again by the next run.

The cost is time: a page read and one answer of the model each, some
seconds, so up to about a minute a run while there are trails to
follow, and nothing once they are followed. The question is about 1000
tokens longer for its 20 links.

The first runs on the user's Mac, 16 December 2026, read 8 pages each
and suggested nothing: the pages the wires cite are mostly regulators
and other wires, which the reading of a site as first-hand and about
Ethereum left out. That reading is what changed above. What fills
Suggested now is more, and less sure: the user removes what is not
worth it, and a removed suggestion is never suggested again.

## A wire added by hand

Until 21 December 2026 a link added while Wires was shown became a
source, and the page went to Sources, so the user could not tell what
it had become. A link added on Wires is a wire from the start, its row
shows there, and the field says so. One listed already as a source is
refused with the tab it is on, where Wire on its row makes it one, and
one removed comes back as what it is added as.

## What follows

- The count of what a wire's links led to, by source, would show which
  wires earn their reading. Not before the counts show it matters.
- Stories that are not about Ethereum, many of them from wires, could
  be kept out of grouping or put at the foot of Rejected. The user
  asked for that as work of its own on 16 December 2026.
- A feed's links now start the collection's follows of GitHub links,
  up to three an article, from the same 120.
