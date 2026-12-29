# What a story names is read on the chain

28 December 2026.

## The problem

Once the app could say who made a chain's number jump, see
[a data story reads what moved its number](2026-12-20-a-data-story-reads-what-moved-its-number.md),
the user asked to "apply the lessons to all stories. So we can make all
stories better together." The lesson was that one fact read at its origin,
handed to the drafting by itself, reached every draft, 16 of 16, where the
same fact among thirty of pages reached none.

A news story has an origin too, wherever it names one. Of the stories of ten
days about ten name an address or a transaction of Ethereum, or link one on an
explorer, and nothing read them:

- A post had the money of a theft go to an address. The drafts had about $100
  million arrive there. The chain has $2.6 million, sent on within a day.
- A headline told of $85.6 million stolen from 40 wallets. What the wallet the
  story names got, $3.52 million, and where it sent it, no draft said.
- A post told of a hack as news and linked its transaction, which was a year
  old.

And of the five data stories of 28 December one was a fund's rank among the
fees, which is what its holders earn on what they hold. What had happened,
that one buyer had put half a billion dollars into it in a month, was in no
draft.

## Five simulations

### 1. A page like any other

The principle is that research reads pages. `data` makes a page of the
transaction, `Behind.Pages`, and the model takes facts from it. Nothing new
crosses a boundary. It costs an ask of the model for each, and what it finds is
one fact among thirty: BUIDL's own growth was such a fact, of 31, and no draft
used it.

### 2. The model asks for it

The principle is that whoever needs a fact asks for it. The plan of a turn gets
a tool, "read this address". The next kind of lookup is one more tool. The
model has to see that an address is worth it, which it did not in ten days, and
`internal/research/` lets no model pick a tool.

### 3. Only the check reads it

The principle is that the chain is there to catch what is wrong. The fact check
gets it and the drafting does not. That marks a wrong sentence red and writes
no better one, and the user has said a brief of red sentences is an hour of
their own work.

### 4. The source reads it at Collect

The principle is that an item is whole when it comes in. Each post is given its
transactions as it is collected. The judge would see them too. It asks free
nodes about 300 items a day to use ten, and a story typed in by hand, or a note
with an address in it, never gets any.

### 5. Read beside the pages, told by itself

The principle is that what is read at the origin is no page. `data.OnChain`
takes a story's items and its note, finds what they name in code, reads it and
gives back sentences. Research asks it as the run begins, keeps it on the
story as `Research.OnChain`, and `internal/stories/` puts it before the
drafting and the check, as it does `Who`. It costs a field.

## What converges

In all but the third what a story names is found by code, from its links and
its words, never by the model. In 3, 4 and 5 what the chain says is no fact of
a page, so it is not weighed against pages. Only 1 and 2 need the model to read
it. Only 4 leaves research.

## The decision

The fifth, in the layers there are:

```
internal/stories/    Research.OnChain among the sources of the check, and the
                     first line of it the story does not say one draft's to tell
internal/research/   Run.OnChain, asked beside the pages, kept for the story
internal/sources/data/
    named.go         what a story names, read on Ethereum
    fund.go          who bought into a fund, from the breakdown of its fees
```

- `handlesOf` finds transactions and addresses, from links to an explorer and
  from the words. One on another chain is left out, by its explorer or the chain
  said right after it or before it. Where nothing says one, it is on the chain
  most of the story's links are on: an address of Arbitrum was read on Ethereum,
  where it holds other coins.
- Of a transaction it says when it was made and which coins went to whom, with
  their worth that day by DefiLlama. Of an address, which coins came to it, which
  it fetched by transactions of its own, as a thief does, and which it sent on,
  from three weeks before the news, and whom the most of them came from or went
  to where somebody knows whose that is.
- A fund's buyers go the way there is, `Behind.Who`, since they are who moved a
  number. `fund` reads every transfer of the fund's coin over the finding's
  days, takes each account's balance, and finds a buyer's name where one of the
  investors DefiLlama lists holds that much more.
- What was not read is never told as not there. A transaction or an address the
  chain gave no answer for says nothing, nor does an address coins came to in
  more than 30 transactions, whose list would be a part. One found in a link or
  on a page an item leads to says nothing without a coin the story speaks of
  either: an article links more than its news.
- What the line leaves out stands before it, trades, ETH and the smaller coins,
  and that a larger sum in the news may be of others beside this address. The
  fact check reads all of it. The drafting is given one line, and only one that
  says more than the story: an amount none of its items and pages has, or a day
  long before it. One draft of four gets it, the one that tells the best fact, asked for by itself
  so no other reads it. So it is beside the news and
  never in place of it. Where the note asks something the sources answer, every
  draft tells that.
- It says nothing of where a hack was. The app reads Ethereum where nothing says
  another chain, so its line must not make a hack one on Ethereum.
- A fund's buyers are told with their share of its coin on Ethereum, never of the
  fund: BUIDL grew there by more than in all, since it shrank on other chains.
- Every reading asks the public nodes through one client, `data.Nodes`, for the
  life of the app. It spreads the calls to Ethereum's nodes, and leaves one
  alone for ten minutes that refused four times in a row, whoever asked.
- Three nodes are asked one after the other. One that refuses is not waited for,
  the next is asked at once, and one that gives nothing twice in a row is asked no
  more for that story. The log names each that did not give everything, with what
  it did.
- A coin nobody prices is told with no worth, and one worth under $1,000 is left
  out, since any address written about is sent worthless ones.

## What the first run on the user's Mac said

On 28 December the user ran five past stories in the Laboratory, each drafted
without the chain and with it. It failed twice over:

- Four of five came back with nothing, though the same code read all five from
  the cloud minutes later. The times fit the first node refusing the Mac for its
  limit better than any other failure played through. That is worked out, not
  seen, since the log did not say. So there is a third node, no wait for
  one that refuses, and a log that names them. With the first node refusing, or
  the first two, all five are now read.
- In the fifth all four drafts ended with the chain's sentence word for word,
  hash and all, and it said nothing the articles had not. All four read it among
  their sources. So the drafting has it no more, but for one line in one draft
  that says what the story does not. Of the five stories two of news have such a
  line, two have none, and the fund has its buyers.

A second run that evening read all five. Its log confirmed the cause: the first
node had refused the Mac in each of the four that ask it, and the next went on.
Drafts of three were as they should be, and it found two more faults:

- The line was given to one draft of four, in the one ask that writes all four.
  The model named it the core of the story, and every draft tells the core. So
  the draft that tells it is now asked for alone, after the others, and the core
  is held to the story without it. That is one more ask of a few seconds, for a
  story with such a line.
- Of the theft at Coinbase the wallet with the news was not read in time. The
  other address is an exchange's, whose transfers the node never gives, and
  waiting for it used up the time. A call for transfers is now given 2.5 seconds
  and no longer 4: of 48 answers the slowest took 2.2.

A third run on 29 December gave the lone draft what it asked for and found three
more faults:

- The draft of the theft told what the main wallet got, in the very words of the
  line: "from Coinbase10 of Coinbase (0xa9d1…3e43)", with a second sentence of
  routers. So a line is a sentence of its own for each coin and way, fit to stand
  in a brief, with an owner's name in place of one of its contracts, and an
  address only where the story names it too.
- The draft of the $100 million never said the amount, in three asks. The app now
  looks whether the draft says it, and where not puts the line at its end itself.
- The fund came back with nothing, though every node had answered. The log does
  not say what was wrong with which answer. So an answer nothing can be read from
  now counts as none and the next node is asked, a price is asked for twice, and
  the log says what nobody gave.

The transfers of a coin come from one node alone, `rpc.mevblocker.io`, since the
others give none or, worse, an empty list. Where it refuses, an address is not
read.

## What follows

- On ten past stories of 8 to 28 December, tried from the cloud, it says what
  happened on five and nothing on the other five, where nothing named was the
  news. It took 5 to 25 seconds, beside pages that take minutes, and is held to
  45.
- Of three funds, BUIDL and USTB have their buyers named, one of them Grove
  Finance, with what each held before and after, in 5 to 12 seconds. Of Midas
  it says that its size did not make the change, one day did.
- It asks the two nodes the trace of a gas spike asks since 22 December and
  `cloudflare-eth.com`, with no key. A story sends them 18 to 45 requests, each of up to 4 questions. One of
  them gives up to a quarter of its requests no answer at all, so one is given
  four seconds and asked again.
- A story about a fund waits for it before its first page and loads about 36 MB
  of DefiLlama's lists.
- ETH an address got is not counted, since a node lists only the transfers of
  coins. What a transaction sent in ETH is.
- An address on another chain, a name such as `vitalik.eth`, and one only a page
  names are not read.
- Fees of a trading app still have no origin. That needs the trade.
- It is wrong if the drafts of stories that name something are no truer for it,
  or if a line of it is told where it was not the news.
