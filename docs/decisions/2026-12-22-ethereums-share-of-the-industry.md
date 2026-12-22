# Ethereum's share of the industry

22 December 2026, after
[stories that tell the same news](2026-12-13-stories-that-tell-the-same-news.md),
which took out the stories of other chains, and
[stories told by numbers](2026-12-12-stories-told-by-numbers.md).

## The problem

The user, 22 December 2026: "tokenization itself is most of the time a
story that concerns Ethereum. And the question is, do the numbers support
Ethereum's majority here? Because then it's relevant. So it's not just
about reading the text and looking for the word Ethereum. It's about
understanding the context in which the news resides."

What was found in the report of 22 December and in DefiLlama's answers of
the same day:

- The judge reads a story's items and the editorial brief, and nothing
  else. It has no number that says how much of anything runs on Ethereum.
- "$300 Million: Tokenized Stocks Nearly Catch Tokenized Gold on Market
  Cap", in the brief of 17 December, never names Ethereum in its text. The judge
  named BNB Chain, which one article mentions, so it went out as another
  chain's. The user queued it by hand.
- Another item of that story says Ethereum holds the most tokenized
  assets, $18.8 billion, and that its share falls. Research never lifted
  it, since nothing asked, and no draft said it.
- Ethereum itself holds 55 % of DeFi, 47 % of stablecoins, 55 % of
  lending, 31 % of what decentralized exchanges hold, where BNB Chain
  comes next with 18 %, and 76 % of liquid staking. Of the prediction
  markets it holds 1 %, and Polygon 93 %. So industry news is not
  Ethereum's as such: the number decides.
- Perpetual futures and options have no share worth telling. DefiLlama
  counts the $5.4 billion on Hyperliquid's exchange as a bridge, so its
  category of $1.5 billion names Solana as the first, and 93 % of what
  options hold is one protocol's.
- No free answer counts tokenized assets by chain. DefiLlama serves it to
  paying readers, and its free category counts $2.2 billion of about $50
  billion. rwa.xyz wants a key.

## Five simulations

### 1. Who may know about whom: the model looks it up

The judge says which part of the industry a story is news of, and the app
asks a dashboard for the share while it judges. `internal/stories` would
then reach `internal/sources`, which nothing in it does today, and
judging would wait on the network, once for each part. The first half is
good: only a reader of the whole text can say what a story is news of.
The second is dropped.

### 2. What changes together: a table in the editorial brief

The shares written into the default editorial brief by hand, beside the
rest of what the judge is told. No new type, no new call. But the numbers
move and nobody would change them, a brief the user wrote would
never get them, and a draft may only state what a source states, with who
says it and when. Dropped: a number with no source and no date is what
the app never prints.

### 3. Where state lives: a file of its own

`shares.json` in the app's folder, written by the collection and read by
the judge. It outlives a brief, so it is there when DefiLlama is down on
the day a brief opens. But the reader keeps the answers it read for a
week already, `store.Map.Kept`, so a new file would be a second home for
the same fact, with a writer, a cut-off and a line in Report a Problem of
its own. Dropped.

### 4. What runs together: the shares as findings

Each share an item of the brief, like every other number the app reads.
Judging and research read items already, so nothing new crosses a
boundary. But an item is news: it is grouped, judged, shown and rejected,
and six that say nothing new would come at every Collect. To hide them
everywhere, every reader of items would need to know them. Dropped: a
kind of its own hidden under another's name.

### 5. What a test has to build: a value handed in

The shares are worked out by one function from the answers, and the judge
is handed them like the user's earlier decisions. A test hands in three
shares and reads the ask. What is left is who carries them from the
reader to the judge, and those two already meet at the brief: the
collection writes it, the stories read it. Kept.

## What converges

- The model says what the story is news of, one answer of a fixed list:
  1, 4 and 5.
- The app says how much of it runs on Ethereum, from a dashboard, with
  its name and the day: all but 2.
- The numbers reach the judge with the brief it judges, and no call is
  made while it judges: 2, 3, 4 and 5.
- The answers are kept where the reader keeps its others: 3 and 5.

## The decision

    internal/research     asks where Ethereum stands, where none counts it
          |
    internal/stories      the subjects, the judge's answer, what a draft is told
          |
    internal/collect      puts the shares read on the open brief
          |
    internal/sources/data works them out from DefiLlama's answers
          |
    internal/sources      Result.Shares
          |
    internal/store        Share, Brief.Shares, Story.Share

- **A share** is one part of the industry, how much of it Ethereum, its
  layer 2s and the next chain hold, who counts it and when. Six have
  one: DeFi, stablecoins, lending, decentralized exchanges, liquid
  staking and prediction markets. A subject is only one whose category
  holds what people would name first in it.
- **The judge** answers `subject` beside the chain, and leaves it out for
  every story of one chain or one protocol, which most are. It reads the
  list with the shares in the turn that is the same for every story. News of a
  part most of which Ethereum and its layer 2s hold counts as Ethereum's
  own. Where another chain holds more it scores one lower. A part whose
  share was not read is weighed by the items alone, but for tokenized
  assets, which count as Ethereum's until the items say otherwise.
- **News of a part of the industry goes out** as another chain's only
  when one of its titles names that chain, the rule Today's list has
  since the same day for what the wires told, or when its texts name that
  chain three times or more and Ethereum less than half as often.
- **The story keeps its share**, so its drafts and their fact check read
  it as a source with a name and a day, and are told to say where
  Ethereum stands, also when it is losing, where the news is of the
  whole of that part and not of one project.
- **Tokenized assets** have no share. The judge is told the subject and
  weighs what the items say, and research asks how much of it is on
  Ethereum. Only a fact that names Ethereum answers that.
- **What fails, fails alone.** An answer not read leaves its shares out,
  the brief keeps the one it had of each, `Brief.TakeShares`, and an
  answer kept serves for a week.
  Sources says so in the row of DefiLlama.

A hack without a chain already works this way: its items' chain is told
to the draft, and research asks when none names it. This is the same
primitive for another question.

## What follows

- Two calls more a day to DefiLlama, 20 KB compressed. The shares by kind
  of protocol come from the list the reader fetches once a day already.
- The judge reads about 400 tokens more, once a run. It writes 8 more for
  a story of one of the parts and none for the rest.
- Another dashboard that counts a subject gives it through
  `Result.Shares`, and nothing above the collection changes. One that
  counts tokenized assets would retire the question to research.
- It was wrong if stories of other chains that only mention a part of the
  industry come up in Rejected's top, or if drafts state the share where
  it says nothing about the news.
