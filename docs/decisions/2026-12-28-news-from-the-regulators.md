# News from the regulators is read at its source, and filtered by its words

## The problem

The user, 28 December 2026, on reading the feeds of American regulators:
"I think that's great to actually get news from the source in terms of
regulation. SEC, CFTC, etc. And yeah, sure. Then the engine underneath
needs to understand how to read and filter this. Yeah, please bake this
into the app."

What was measured. The briefs of 14 to 27 December had eight stories on
regulation by their headline, and seven came from wires alone. Six feeds
were read on 28 December, two of the SEC, two of the CFTC, one of the
Federal Register and one of ESMA, 96 entries. The engine as it was would
have misread them in four ways:

- **The check for crypto passes them all.** An item is set aside only when
  its source gave three others in the brief, it has 12 words, and its
  meaning is not near the examples of crypto. A regulator gives a few items
  a day, 17 of the 96 have fewer than 12 words, and one of the examples is
  "Regulators set rules for crypto asset service providers". So whiskey
  makers and audit budgets would go to the judge, one call each.
- **"Digital asset" is no word of crypto to it**, the name the agencies
  use.
- **A source that gives mostly other news becomes a wire**, after 20 weak
  stories, and an item set aside is weak. The SEC would be a wire within
  weeks.
- **Research takes any site it does not know for a retelling.** A rule read
  on the regulator's page would count as little as a news site's words on
  it, and settle no question alone.

Counted by their words, with the agencies' own names for crypto added, 14
of the 96 name crypto. Read by hand, two that do not are about it: the
SEC's charge of 21 December over the kickbacks of a blockchain fund, and
the end of a price rule on 18 December, which the wires told as news for
tokenized stocks.
Two wires linked to the first the day after.

## Five simulations

### 1. Who may know about whom: the reader of feeds drops them

`internal/sources/feed/` would leave out an entry of a regulator with no
word of crypto. It would need the words, which are grouping's, a boundary
crossed upward, and what it drops can never come back when a wire links to
it. Dropped for the reason the record on items not about crypto gives.

### 2. What changes together: a kind of source of its own

A kind `regulator` beside `feed`, with its readers and a flag that its
items are held to their words. It reads feeds as `feed` does, so it would be
a second reader of feeds for one flag. A feed the user adds from another
ministry would be a plain feed and miss it.

### 3. Where state lives: a mark on the source

`store.Source` gains `Regulator`, set by the starting list. Grouping reads
items and never sources, so the mark would travel on every item, and
research, which reads pages that come from no source, would not have it.

### 4. What runs together: the judge

The judge already scores 1 what is not about Ethereum. It costs a few
seconds for each of the entries set aside here, and its score of 1 still
makes the source a wire.

### 5. What is simplest: the site says it

A page of `sec.gov` is a regulator's whoever brought the link. One function
of a link, `sources.Official`, answers by the ending of the host, which only
a state or the European Union is given. It needs no state, no list to keep
and no new kind, and grouping, research and the life of a source each ask it
about the link they hold.

## What converges

3 and 5 agree that three parts need the same fact, and 5 gives it with no
state. 1 and 4 each move the check to where it cannot be right. 2 is the
place to go if a regulator is ever read in another way than by a feed.

## The decision

```
internal/collect  Picked: the seven feeds, once in every folder
internal/sources  Official(link): .gov, .gov.<country>, .europa.eu
internal/stories  silent: official and no word of crypto, set aside
                  linkedByCrypto: unless an item about crypto links to it
                  vouchedLater: also when that item comes days after
internal/research KindOfficial, as close to the source as a specification
internal/discover Age leaves an official source as it is
```

The words alone decide, with no embedding model, and a title is enough. A
story set aside that a later item vouches for goes into grouping like any
other, and the link they share joins the two. One the user touched stays.

## What follows

It costs nothing a person waits on. The feeds are read beside the others,
and what is set aside is never judged.

What it cannot do: www.sec.gov refuses the app's reader of pages with 403,
on the user's Mac too, since it asks a program for a name and an address to
write to. Its feeds are open. So a story of the SEC has what the feed says,
at most about 250 letters, and what others wrote. Pages of cftc.gov,
federalregister.gov and esma.europa.eu were read in the runs of 21 to 28
December.

It was wrong if news of a regulator the user wanted lies at the foot of
Rejected with nothing linking to it, or if what is no news of crypto still
comes up through a weak word, like the CFTC's suit against California, which
says exchange and contract.
