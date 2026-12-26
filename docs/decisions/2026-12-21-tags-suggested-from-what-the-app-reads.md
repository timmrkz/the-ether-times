# Tags suggested from what the app reads

## The problem

Tags > Suggested listed only the authors of the posts and casts of the
brief's stories, as [Tags in the brief](2026-12-20-tags-in-the-brief.md)
decided, which this record changes. On 21 December 2026 that was 2 of the 9 stories in the
brief: most stories are articles, findings and releases, and their
people and organisations came up in other ways the app threw away. The
user asked on 21 December 2026 that the app keep every account on X and
Farcaster it meets while it collects, researches and drafts, people and
organisations, from the sources it already has and from data sources like
DefiLlama, and suggest them when they are about a story being tracked.
Nothing is tagged by itself: the user tags by hand, as they chose the same
day.

Where the app meets an account, and what it kept of it before:

- The author of a post or a cast. Kept as a handle. Their own name, which
  X's lookup of a source and Neynar's cast give, was thrown away.
- An account a post or cast mentions, `@name` in its text. The text is
  kept, the mention never read.
- A link to a profile on a page an item links to, read while collecting,
  or on a page research reads. Collect kept no link of such a page,
  research kept the 40 it showed the model.
- The account DefiLlama gives a protocol, the `twitter` of its summary,
  which research already reads for a protocol's finding. Thrown away.
- An X source whose name or handle a story says, "Lido" for
  @LidoFinance. The source's own name was never kept, only its user ID.

## Five simulations

### 1. A list of profiles of its own, `Data.Profiles`

Every account met is a row in `ethertimes.json`, with where and when it
was met. Suggested reads the rows met in the brief's stories.
It is a new home for state that grows with every Collect, and a second
list of the same handles beside the tags, whose rows need their own
forgetting after 60 days and their own decision on what a row met in
an unsent brief means. A row says where it was met, which is the item
or the page, so the list only copies what the brief holds.

### 2. Tags gain a state, Met

A met account is a tag in the state Met, the way a source found is a
source in the state Suggested. One list, one primitive.
Tags hold what the user chose to tag. Thousands of met accounts would be
read for every token in every draft, and the tags' life, named and
tagged, is not an account's, met once and mostly never again, the
lesson of 20 December 2026 on different life cycles.

### 3. Profiles on each story, `Story.Profiles`

Collect, research and a data story's breakdown write the accounts they
meet onto the story.
Three writers of one field, and the story then holds a second copy of
what its items and its research hold, which drifts when a story is
merged or split.

### 4. The model names the people and organisations of a draft

Draft returns the subjects of the story, and Suggested looks them up.
It costs a model ask a story, the user wanted the drafts' prompts kept free
of tags on 20 December 2026, a name is not an account, and a looked up
name was wrong for 4 of 44 organisations, Gala as Galaxy.

### 5. Read them where they are met, keep only what is lost otherwise

Each account stays where the app met it. An item keeps its author's own
name, `Item.Name`. A page an item links to keeps the profiles it links
to, `Linked.Profiles`, and so does DefiLlama's summary of a protocol. A
page research read and took a fact from keeps the profiles it links to
on the trail, `Read.Profiles`. An X source's cursor keeps the name its
lookup gave. Suggested reads the brief's stories for them, `store.MetIn`,
as it read their authors before.

## What converges

The accounts that matter are the ones met in a story being worked on,
and the story already holds its items and its research. 1, 2 and 3 each
keep a copy of that in a new place. 4 adds a model where reading is
enough. 5 keeps no copy and adds no home for state: four fields on
things the app already keeps, forgotten with them after 60 days.

## The decision

5. Suggested lists, for each story the newest brief tracks, Brief in its
order and then Queued, the accounts met in it, the surest first,
`store.Suggest`:

1. Posted: the authors of its posts and casts, by their own names.
2. Mentioned: the accounts its posts and casts mention.
3. Linked: the profiles its items link to, the pages they link to link
   to, DefiLlama gives its protocol, and the pages research took a fact
   from link to. A page that gave no fact was not about the story, so
   its accounts are not kept.
4. Named: sources whose own name the story says in that name's case, or
   whose handle of 5 letters or more it says in any case. A name of one
   word and a handle count only in the story's headline and draft, since
   an article says "base fees" of no Base, and a name of several words,
   Danny Ryan, in the titles of its items too. The texts of its items
   are not read for names: an article names many in passing, and
   reading every text for every source cost 3 ms on a large brief. A name every story says,
   Ethereum, names nothing. Which sources read an account is the kinds'
   table's to say, `collect.Kind.Account`, so the binding names no kind.

Each account once, none that is a tag or that the user rejected, named by
its own name where the app knows it. The row says how it came up and in
which story, "Mentioned in Aztec's Alpha goes live".

## What follows

- The 53 X sources looked up before 21 December 2026 have no name until
  they are looked up again, $0.01 each. The app does not spend that by
  itself. X's oEmbed answer for any of their posts carries the author's
  name for free, which `x.Embed` already reads, a way left for later.
- A profile link research shows the model is still a link it may read.
  Whether it should skip them is research's question, not this one.
- Drafting meets no account of its own: what it writes from is what
  collecting and research found.

## Later: only accounts met in English, on 26 December 2026

Tags suggested @sbivc_official, an account that posts in Japanese:
research had read two notices of SBI VC Trade in Japanese on a story of
the brief, and both link to it. Nothing looked at the language. The user:
"Probably doesn't even check that it's about English content, which would
be a requirement actually."

So a post, cast or article in another language gives no account, not its
author nor whom it mentions or links to, and neither does a page. The
words alone tell it, `runes.NotEnglish`, with no model and no request. It
says so only when it is sure, since an account left out is not seen again.
Tried on the 6,265 items and pages of that report, it named 7, and none of
them was English.

One way stays open: an account an English page links to, which itself
posts in another language. Only its posts tell, and reading them costs
money on X.
