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
of the 96 name crypto. Read by hand, more are about it and do not say so in
what the feed gives. The CFTC's 20 entries are titles alone, and its approval
of an exchange built on a blockchain, on 16 November, is called "Statement on
American Innovation and the Future of Market Infrastructure". The SEC's
charge of 21 December over the kickbacks of a blockchain fund, and the end
of a price rule on 18 December, which the wires told as news for tokenized
stocks, name nothing of it either.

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
                  lede: a title alone gets the first lines of its page,
                  and any item the lines where its page comes to crypto
internal/sources  Official(link): .gov, .gov.<country>, .europa.eu
internal/stories  silent: official and no word of crypto, set aside
                  CryptoPassage: where a whole page is about crypto
                  linkedByCrypto: unless an item about crypto links to it
internal/research KindOfficial, as close to the source as a specification
internal/discover Age leaves an official source as it is
```

The words alone decide, with no embedding model, and a title is enough.
Since the evening of that day a whole page counts too, see Later below.

- **A title alone gets the first 300 letters of its page**, about what the
  SEC's feeds say of theirs. Of the CFTC's 20 entries, 4 name crypto there, 2
  by their title. In their first 3,000 letters 12 do, the remarks to
  the makers of beer among them, since every speech comes to crypto at some
  point. It is read by the reader of a note's links, on the internet alone,
  and counts as one of the links a collection reads.
  Where a page comes to crypto further down, see Later.
- **An item about crypto vouches for a page it links to**, when the two are
  grouped at once. Bringing one back that was set aside before was built and
  taken out after the review: a Collect of a later day starts a new brief,
  which the item is not in, so it failed for the very case it was built for.
  Little is lost. The item that links to the page is a story of its own, and
  research follows its link.
- **Research settles a question by one page of an authority**, but takes it
  for being about the story only when it names it, as it does a news site. An
  article on a coin links to a rate decision or a tax form too.

## What follows

The feeds are read beside the others, and what is set aside is never judged.
What comes through is, about 2 s for each story.

What it cannot do:

- www.sec.gov refuses the app's reader of pages with 403, on the user's Mac
  too, since it asks a program for a name and an address to write to. Its
  feeds are open. So a story of the SEC has what the feed says, at most about
  250 letters, and what others wrote. Pages of cftc.gov, federalregister.gov
  and esma.europa.eu were read in the runs of 21 to 28 December.
- Regulators on a host that ends otherwise are not known by it: fca.org.uk,
  bafin.de, finma.ch, fsa.go.jp. A feed of one the user adds is held to the
  checks of any other source, and becomes a wire once 20 of its stories are
  weak. Adding one of them to `Picked` is the time to give `Official` a list.
- The OCC's feed was in the user's folder before, and was read there without
  a fault. It is not among the 96, since the cloud does not reach it.

It was wrong if news of a regulator the user wanted lies at the foot of
Rejected with nothing linking to it, or if what is no news of crypto still
comes up through a weak word, like the CFTC's suit against California, which
says exchange and contract.

## Later: news in other words than ours

The user, the same evening, on "first lines name crypto": "Well, is this
just a string equality match, or are there actually also other synonyms?
[...] it's not always given that regulators call it crypto. So how are we
not missing articles or posts that are talking about us but don't comply
with our terminology?"

It was a match of about 300 words and names. It was held against 286 documents
of the Federal Register since January 2025, found by 20 words the agencies
use, and against the titles of the SEC's own statements. It missed three
kinds of news, each from its own cause:

- **Words of the agencies' own.** Meme coins, proof-of-work mining, protocol
  staking, DLT, CASPs, e-money tokens, stable value coins, and to tokenize.
  They are words of crypto now, with MEXC, Huione, Paxos, Grayscale and
  Hedera, which orders and approvals name. 166 of the 286 name crypto, 148
  before. Of the 7,227 items of the briefs of 10 to 28 December five more do,
  all five about crypto.
- **A question too narrow.** The Federal Register was asked for five words,
  and an order against the exchange MEXC of 8 December, which speaks of
  virtual currency, was not among its answers. It is asked for twelve.
- **A page that says it further down.** A list is never whole, but a page
  that is about crypto names it again and again, and in some word the list
  has. So the page of a regulator's item whose feed names nothing is read
  whole, and one with three such words, and one in 200 at least, gives the
  item the lines where it comes to crypto. Of the 30 entries of the CFTC and
  ESMA, 7 came through by title and first lines, and 4 more do: a year's
  account of the CFTC's rules, a speech with a part on tokenizing
  commodities, the speakers of a roundtable on trading around the clock, and
  one of ESMA's that names it only in the list of its other news.

20 of the 96 entries come through, 16 before.

Tried and left out: **the meaning**, by the embedding model the app has, with
the point every other item gets. It put the order against MEXC and the
approvals of Paxos under a proposal on the audit trail of the stock markets,
so no bar parts them. **The judge** would cost 2 s for each of the 76 entries
left aside, and gave retold news with nothing of crypto in it, like a safe
harbor for the records of brokers, a 3 of 5 in the briefs of December.

What is missed still: a page of the SEC, which refuses the app, when the title
and the two lines of its feed say nothing, like "Statement on the Commencement
of Overnight Trading on U.S. Exchanges", and a rule that matters to crypto and
never says so, like the end of the price rule. News of crypto that links to
such a page is what brings those.
