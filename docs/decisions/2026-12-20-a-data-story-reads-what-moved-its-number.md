# A data story reads what moved its number

20 December 2026, for the user's ask to make research and drafting much
better.

## The problem

The user, 19 December 2026: "Look again at all of the notes from the
latest report where I tried to correct the model, where I tried to
suggest improvements, where I noted insufficiencies." On 20 December they
chose the spec that came of it, and asked for its first three fixes in
one pull request.

A finding says a number moved: Fraxtal's weekly transactions rose.
The drafts said no more, because nothing the app read said why. Research
went looking on the web and drifted: the Base fees story read pages of
Fraxtal, Solana, Pump and an Arbitrum forum, the Fraxtal story read
Abstract and tokenized stocks, report of 19 December 2026. DefiLlama's
API says which apps of a chain took its fees and trades in the last
week and the week before, and what a protocol is, its category and
whose it is. On 20 December its overview of Fraxtal's fees said Frax
Swap took $4,145 in a week, $1,723 the week before.

What the code did on main at ca1d7ae:

- The data reader, `internal/sources/data`, reads DefiLlama, growthepie
  and ETHBEAT at Collect for findings. It reads DefiLlama's overviews of
  Ethereum alone, no other chain's.
- Research, `internal/research`, reads pages through `Run.Read`, the
  app's page reader, and holds no network of its own. It already imports
  `internal/sources/data` for one pure function, `Told`.
- A Collect brings about 20 new findings, and a brief researches 1 to 3
  data stories.

## Five designs

1. **What runs together: at Collect, on the finding.** The data reader
   asks DefiLlama for the breakdown of each finding it brings and keeps
   it as the item's `Linked` page, which research and drafting already
   read. No new boundary, but every Collect pays 20 asks of 0.2 to
   0.5 s for findings that are never told, and the user waits on Collect.
   Rejected for its cost.
2. **Who may know about whom: research asks through Read.** Research
   puts the API's address on the frontier and the app's page reader
   reads it. The page reader would have to know DefiLlama's JSON, a rule
   of one source in the reader of any page, which its row in
   ARCHITECTURE.md rules out. Rejected.
3. **Where state lives: a field of the finding, filled when taken in.**
   Taking a data story into the brief would fetch the breakdown and keep
   it on the story. A taking in is an act of `internal/review`, which
   would then call the network. Rejected.
4. **What a test has to build: a function research is handed.**
   `Run.Numbers`, beside `Run.Read`, is what the dashboard's API says
   behind a finding. The app hands it `data.Breakdown` with the client
   the collection uses. Research puts the page it gives first on the
   frontier, given whole, never read from the web, once a run. A test
   hands research a function, and the data package's test serves the
   recorded answers, as every reader's test does. Only researched data
   stories pay, one or two asks each.
5. **What changes together: drafting asks for it.** The drafting of a
   data story would fetch the breakdown before it writes. `internal/
   stories` makes no call of its own but to the model, and a breakdown
   read there would never be a page research notes facts from, with its
   words and its link. Rejected.

## What converges

Designs 1, 3 and 4 agree that the knowledge of DefiLlama's answers
belongs in `internal/sources/data`, beside the reader that already reads
them, and 2 and 5 show it belongs nowhere else. Designs 4 and 2 agree
that research reads it as a page, so its facts carry their words and
their link like every other fact, and the drafts take them from the
research file. Only 4 adds no work to Collect and no network to a part
that has none.

## The decision

Design 4.

- `data.Breakdown(ctx, client, finding)` in
  `internal/sources/data/breakdown.go` gives a `store.Linked`, the
  existing type of a page read for an item: for a finding of a chain of
  growthepie or ETHBEAT, the five apps of the chain with the most fees,
  then the most DEX volume, of the last 7 days, each with the 7 days
  before and its category and parent, and for a finding of a protocol of
  DefiLlama, its description, category, parent and chains. It asks only
  DefiLlama's API, by a chain name or a slug checked against a pattern,
  and gives nothing when DefiLlama knows nothing of it, as of most chains
  of ETHBEAT, for which it answers 500.
- `research.Run.Numbers` is handed it by the app. `state.numbers` puts
  the page first on the frontier of a data story, given whole, once.
- Research's row in ARCHITECTURE.md says so.

## What follows

- Drift onto other chains is measured in the next report: pages read
  per data story, and how many name another chain. A guard that drops
  such facts waits for that measurement.
- A breakdown for the kinds of DefiLlama's lists, like the protocols of
  one kind of DEX, uses the same function, and is the next likely
  change.

## Later: the hours of a spike of the base fee

- On 21 December 2026 the user asked that the app link a spike of the
  base fee to what happened in its hours by itself: ETH's price, the
  trading on the DEXs, what burned the most. The spike of 4 December
  2026 is the case: 192 gwei in the hour from 23:00 UTC, against 0.12
  in the usual hour, the hour after ETH's largest fall of the day on
  Coinbase, -6.3 %, while the DEXs traded 2.47 times their usual day.
- `Breakdown` gives a finding of the base fee of ultrasound.money that
  page, `spikeBreakdown` in `spike.go`: the hours of its day over 10
  times the median hour of the 30 days, from the site's hourly
  averages, followed up to 12 hours past the day while they stay over
  it, since that spike ran on to 03:00 on the 5th. Then ETH's move in
  each on Coinbase, or on Kraken when Coinbase does not answer, and its
  largest move of an hour over the day and the spike. Then the day's
  DEX volume on Ethereum against the median of the 30 before on
  DefiLlama. Last the blocks of the day among those that burned the most
  in the last 7 or 30 days, the span that holds the day, and what
  burned the most over that whole span, said as the whole span so the
  usual names, Tether and USDC, are not read as the spike's.
- It reads four answers at once, about 285 KB as they come compressed,
  0.4 s from the cloud, one run each, only for research of a base fee
  story. The page has the finding's own link, so research joins it onto
  the ultrasound.money page, about 1,500 characters more to read.
- It says what happened when, side by side, and never why. A contract
  ultrasound.money does not name is given by its address, for research,
  and later the trace to its project, to look up.
- The base fee's hours have one source, ultrasound.money. Where it does
  not answer there is no page, and research goes on without it, as it
  does for a spike older than the 30 days of hours.

## Later: what moved a chain, and what moved with it

- The breakdown of a chain said which apps took its fees and trades and
  nothing of its transactions or addresses, the numbers most findings of
  a chain are about. In the report of 21 December 2026 Arbitrum One's
  weekly operations were down 51 % and Ink's transactions up 30 %, and
  the drafts of both only said so again. The user had asked on 19
  December, of Fraxtal's rise, which other platform has a high usage
  too, and which protocols are used most.
- `movers`, in `movers.go`, reads both from growthepie for a finding of
  a chain of growthepie or ETHBEAT. The apps are the five whose
  transactions, addresses, fees paid or stablecoins changed the most in
  growthepie's latest week, up or down, not the five largest: what moved a number is
  what changed. The other chains are those whose same number moved the
  same way over the finding's own days, a week or 30 days, by 10 % or
  more, or by half as much as the chain itself when that is less but
  never under 3 %, the largest first, with how many did and how many went the other way.
- On that rule 14 of the 24 other chains fell with Arbitrum One in the
  week to 16 December, Base by 26 % and Robinhood Chain by 34 %, so its
  fall was not its own news. 18 of 23 rose with Base's fees in the week
  to 10 December. Ink rose alone but for two small chains.
- growthepie names the apps of 12 chains, and only for its latest week,
  so only a move of a week that ends within 2 days of that one is read
  with them, and only when the apps together moved the chain's way by at
  least half as much. Else the page gives a reason that is none: Arbitrum
  One's transactions were down 19 % to 19 December, and those of its apps
  stood still in the week to the 21st. Its apps made about a third of
  Base's transactions, and the page says it is about those, and its week.
- What a transaction costs and how much gas a chain used are read with no
  apps: growthepie says only the fees they paid, which is another number.
  Base's cost fell 14 % in a week while the fees of its apps rose 19 %.
- An app is said with the first sentence growthepie writes of it, whole,
  and not with its kind, which is often wrong: it calls the exchange
  Metric an oracle and Binance a decentralized exchange.
- The two are pages of their own, on the page of growthepie that shows
  them, so a fact links to where a reader finds it. `Breakdown` gives a
  list of pages for it, and research puts each on its frontier the way
  it put the one.
- It reads four answers beside DefiLlama's two, all at once, about 1 MB
  as they come compressed, the slowest in 0.4 s from the cloud, and
  parses them in 0.1 s, only for research of a data story of a chain.
  Collect asks for nothing more.
- Which apps moved a chain growthepie names no apps of, like Ink and
  Fraxtal, was still open. Since 27 December 2026 the chain's own blocks
  say it, see the last section.
- DefiLlama is asked by its own name for a chain, `llamaKeys` in
  `breakdown.go`, since 22 December 2026. It was asked by the name of
  the dashboard, "worldchain", and answers 500 for one it does not know,
  so research of World Chain's rise of 27 % that day read nothing of its
  apps. The same went for Polygon PoS, and on ETHBEAT for ZKsync Era,
  Ronin, Arbitrum Nova and more.

## Later: what took the gas of a spike's blocks

- Most contracts that burned the most in a spike have no name anywhere.
  Of the 7 behind the spike of 4 December 2026, ultrasound.money names
  none, Sourcify has the code of 2, and only one of those says whose it
  is, CoW DAO. On 22 December 2026 five designs were measured on that
  spike, each from a principle of its own, in [a doc for the
  user](https://claude.ai/artifact/B8L9xh1YWjgLWRDEyDCQMZ):
  1. **Names only**, use what is published: ultrasound.money's name,
     else the name of the verified code on Sourcify. It explained 1 of
     the 7.
  2. **What it did**, describe the behaviour where there is no name:
     the transactions of the spike's top blocks, the methods they
     call, the tokens they name, with design 1's names inside.
  3. **Who deployed it**, follow the account that made the contract.
     Bots are made from fresh accounts, so it often ends at another
     unnamed one.
  4. **Label lists**, borrow the tags of explorers. Etherscan's are not
     in its free API, Blockscout's need a key, and the open lists were
     out of reach of the cloud.
  5. **Research looks it up**, the addresses as questions for the web
     search. A search for 5 top burners on 21 December found nothing,
     and Exa costs money.
- They converge on design 2, the only one that says something true of
  every contract, with 1 inside it. 3 and 4 can be later sources of
  names inside it. The user chose it on 22 December 2026.
- `traceText` in `trace.go` reads the receipts of the 3 blocks of the
  spike's day that burned the most, whole, from a public node that
  keeps old blocks, eth.drpc.org, and from rpc.mevblocker.io when it
  does not answer. It adds up the transactions by contract, and tells
  the 4 whose transactions used the most gas: in how many of the
  blocks, from how many accounts, how many failed, what the contracts
  they reached logged, by name and how often, and the tokens they
  moved. A contract is named by ultrasound.money, as a token by
  DefiLlama, or by its verified code on Sourcify, with the title and
  author the code gives and the code behind a proxy, and an event by
  Sourcify's list of event names, which knows an event by the whole of
  its hash.
- The first build read the blocks and not their receipts, since
  ethereum-rpc.publicnode.com gives no receipts of a block that old:
  the methods the calls named and the tokens in their words, ranked by
  the gas a transaction may use. The user read what it made of 4
  December and said on 22 December 2026 that it missed the story: it
  could not say Aave, so it could not get to liquidations. The
  receipts can, as a fact and not a guess: in them Aave's Pool V3
  logged LiquidationCall 16 times. Of 8 free nodes tried from the
  cloud, two gave them with no key.
- Different from the doc: Routescan answered "too many requests" to
  the cloud, so two nodes take its place. No key is read: Blockscout
  and Etherscan with a key of the user's would be a third source.
- The trace may take 15 s in all, receipts and names. Each call may
  take 30 s, so two nodes and the names that all hang would otherwise
  hold research a minute and a half.
- On 4 December it says that the contract 0xd1c6…c7eb, whose code
  Sourcify does not have, used the most gas in all 3 blocks, 23.6
  million in 8 transactions from 5 accounts, and that in them Aave:
  Pool V3 logged LiquidationCall 16 times, beside swaps on Uniswap's
  PoolManager, while they moved USDC, WETH, USDT, WBTC, cbBTC and
  aEthcbBTC. That ETH fell 6.3 % the hour before is on the same page.
  The page states no cause: research and the drafts may join them.
- It costs about 3.5 MB of receipts, 3 calls at once, then up to 10
  calls for names at once, 1.7 s from the cloud, one run, only for
  research of a base fee story with a spike, 11 stories in two years.

## Later: the days that made the move

- Since 24 December 2026 `Breakdown` also says how the number moved day
  by day, and research reads the news of the day that made it, see [why a
  story happened](2026-12-24-why-a-story-happened.md).

## Later: who made a chain's transactions, from its own blocks

- On 27 December 2026 the user said: "We need to figure out what the
  reason for data is on chain. The data is there. The app is just not
  able to look for it in the right place." The app read a chain itself
  only for a spike of the base fee. This is design 4 with one more page
  through the same function, first of the pages, no new design.
- `senders`, in `senders.go`, reads it for the transactions, operations
  and active addresses of 14 chains, `chainNodes`, each from its free
  public node. It reads blocks spread over the days the number compares,
  or over the one day that made the change, until about 1,600
  transactions of either time are read, half of that of the
  four chains with a pace, see below. It says which contracts were called more and which less, by name
  where Sourcify or DefiLlama has one, from the receipts of up to 200
  transactions of either time whether they traded, moved tokens, failed
  or left nothing, and which accounts sent much of it.
- A wrong reason is worse than none, so what it says is held down:
  - A sample is off by chance. Its whole change has to go the number's way
    and stand out from how much the blocks differ, and a contract, an
    account or an outcome is told only when its own change is over 3 times
    what chance makes.
  - The transactions have to move by half as much as the dashboard says at
    least, of the week or of the one day. Active addresses are held to the
    direction alone, since the accounts of a few blocks are those that
    send often, and so is a title that tells no change, like a record.
  - What fell is told beside what rose, and a share is of all that rose or
    of all that fell. The first build gave shares of the change between
    the two, and four contracts of Ink made 203 % of it. That was turned
    round on 28 December, see the last part.
  - None in the blocks read is said as that, never as none. A trade is one
    only by the whole name of its event. Why somebody sent what they sent
    is never guessed.
  - Contracts come first: in a second sample of Ink they were the same,
    while of four accounts one was. An account is told alone only when it
    made a tenth of the change.
- Where there is no page the log says why as `senders`: `moved otherwise`,
  `too few read` or `no answer`. A page the time ran out on is `read in
  part`.
- Tried on the 12 past findings of 12 to 27 December it was made for: 9
  say what moved, Mantle only when its slow node gives enough in time,
  two whose change was small say nothing, Ethereum's addresses and World
  Chain's, and BOB is too quiet to sample. Of Ink's rise of 30 % in the
  week to 15 December it says that one contract with no call in the
  earlier blocks read had about 1.4 million, while another lost about
  1.2 million.
- A contract is called by its token's symbol on DefiLlama, else by the
  label growthepie has of it, else by the name of its verified code on
  Sourcify, and the page says which functions were called, by Sourcify's
  list of their hashes. The user asked on 27 December 2026 for the
  services that look these up. Of the 41 contracts that moved the most in
  the 9 findings, 11 had a name before, 14 do with growthepie's labels,
  17 have their function named and 21 have either.
- The other 20 have no name on these: most are private bots whose
  functions stand in no list, and growthepie does not follow Ink,
  Fraxtal, Gnosis Chain or Mantle in its labels. Blockscout and the whole
  list of the Open Labels Initiative give more only with a free key,
  Etherscan's tags only with its highest plan. People send growthepie's
  labels in and some are wrong, the oracle of Arbitrum One has a token
  manager's name on Base, so the page says whose word a label is.
- Left out: Starknet, Aztec, Paradex, Lighter and other chains that are no
  EVM chain, and BOB and Scroll, too quiet for what a free node gives in
  25 s.
- It costs 5 to 9 s from the cloud with the other pages, 16 s on
  Robinhood Chain, 23 s on Arbitrum and 26 s on Mantle, one run each,
  only for research of a data story of a chain. The chain is read for
  25 s at the most.
- The nodes are public and free, and they know the user's address, which
  they may block for a while when it asks too much. The user asked about
  that on 27 December 2026. One research makes 20 to 134 calls to one
  node. Arbitrum's, Base's, Mantle's and Robinhood Chain's refused some
  of them, so those four are asked a call at a time, at a `pace` just
  under what they gave. A run of each then had 1 call refused in all,
  after 131 before. Any node that refuses is left alone for 1, 2 and
  4 s, by every call of that research, and when it refuses once more it
  is asked nothing more until the next research.

## Later: who moved it goes straight to the drafts

On 27 December 2026, after the first evening with the section above, the
user said that nothing of the work on data stories helped. ZKsync Era's page
was right and named both accounts, and one draft of four said "One account".
RFQ, a sum the app makes itself, was not covered at all. The page went the
way of any page of the web: notes, the thirty facts of the story, then the
drafts. They chose "who moved the number goes straight into the drafts. If
nobody is worth naming, the app tells you there's no story yet", with RFQ
in it.

- `Course` is extended, not copied beside: `Research.Who` is a second
  thing the app works out itself in `sources/data`, kept on the story and
  handed as it stands to the drafts, `whoText`, and to the fact check.
  Addresses are cut short as wallets do, 0xde36…e537, the page keeps them
  whole.
- Worth naming is decided in code, never by the model: a contract a source
  has a name for, or an account that alone made a tenth of the change where the
  blocks say what it did, it gathered tokens from many addresses or most of its
  transactions went to something with a name. One nothing is known of is named
  only when it made a third. A contract with no name that many small accounts
  called is not, and a token everybody moves makes no story by itself.
- Each one named has a line of its own that says how much of the change it
  made, and that a part is a part. ZKsync Era's two accounts made 12 % and
  10 % of its rise, and told as who moved the number they would be a reason
  that is not true. Of the rest nothing is said: told that who made it is not
  known, a draft wrote "unknown sources". The counts are vouched for, the names
  others gave a contract are not.
- `Research.Nobody` is said only when every source of names answered and
  none named anybody, and it holds what there was to see, a click away in
  the line of research. A chain with no node, a source that is down, a page
  cut short, a number that moved otherwise or a look for the reason that
  failed says nothing, and the drafts are written as before.
- A story of numbers alone with `Nobody` has no story yet, `NoStoryYet`: no
  draft is written and the line of research says so. It still has one when a
  page gave a reason, when a question of the user's note was answered, or
  when the note says something itself. It ends the way a story without words
  does, `StepWords`, with a step of its own, `StepStory`.
- A kind of DEX, like RFQ, is added up from its members once more, from
  DefiLlama's days of each, on Ethereum alone, and said only when the days
  give the change the title tells. RFQ's 219 % was PancakeSwap X, $1.66
  million of its $1.88 million on 22 December 2026. The Weighted Pool AMMs'
  235 % was Balancer V2. That takes 0.5 to 1.2 s of a research.
- Tried on the chains of 12 to 27 December, when a tenth was enough: ZKsync
  Era, Fraxtal and Arbitrum One name somebody, Ink on two days, Gnosis Chain
  and ZKsync Era's active addresses name nobody.
- A change of any flow spread over the days names its highest day, or its
  lowest in a fall, where that was a third of the change or more: ZKsync
  Era's 18 December was about half.
- Read by a draft in words alone, it reached 12 of 16 drafts in the user's
  test of 28 December 2026, against 0 of 16 before, and 2 of 16 headlines.
  The others told a record or a rare move, or gave the place to a bridge. So
  each draft is given one of the lines to tell, `movers`, after the reason or what answers the note, and the
  angles that held a number against itself ask for who moved it, `Moved`.
- A DEX that made nearly all of a kind's change is told without its own
  weeks: $1.88 million of PancakeSwap X stood beside $1.87 million of RFQ.
- In the user's second test the same day all 13 drafts named somebody and five
  headlines did, but six said it twice, and Fraxtal had one draft of four, the
  others copies of its long line. So a mover is told as an answer to a note is,
  once in a blurb of one piece, `moverRule`, and its line is as short as a brief
  would say it, with what it was counted from on the page alone.
- In that test two accounts were told with nothing of what they did, 0xacc8…2a0e
  on ZKsync Era and 0x917f…51b2 on Fraxtal, which says nothing to a reader. So
  a tenth is no longer enough by itself, and Fraxtal has no story yet.
- In the third test all 12 drafts named somebody, four headlines did and none
  said it twice, and Ink and Fraxtal had no story yet. One headline said that
  0xde36…e537 "drives ZKsync Era growth", though its own draft said 12 %. The
  angle had asked for the name in the headline. So it asks for it there only
  where who is told made at least half of the change, `madePart`.

## Later: from the hour it began

On 28 December 2026 the user said: "let's figure out creative ways on finding
out why data changes on chain." Two weeks held against each other hide who
moved a number, since the days before it moved are in both.

- It is `senders` with other times, no second reader. `jumpIn`, in `hour.go`,
  finds the hour a chain's transactions jumped, in the answer of growthepie the
  course is read from, which has each hour of the last 14 days. The chain is
  read from that hour to the end of the finding's days, against as long before
  it at the same hours of the day. Active addresses, and the chains growthepie
  gives no hours of, Gnosis Chain, Shape, Abstract and BOB, are read by their
  days as before.
- The first build read the 6 hours of the jump alone, and was wrong: of Ink's
  rise it named two contracts with 38 % of those hours, which were gone the next
  day and made 3 % of the rise. The review of the pull request found it. So a
  share is always of the whole time.
- A jump is 6 hours with 1.3 times the hours before them and the same hours the
  day before, since every chain has busy hours, and what came of it up to the end
  of the finding is half of the finding's change, or the days say more.
- The accounts that surely sent more are told together where they are 30 or fewer
  and made a third of the change, `fewOf` in `appeared.go`. No one of them has to
  be large: 28 accounts made nearly all of Fraxtal's rise of 22 December, and 24
  of them sent their first transaction since. That a handful of new accounts is
  behind a record is a fact a reader can use, whatever they are called.
- What an account sent is the chain's own count of it, `exactly`, before and
  after, where the node keeps it. A sample gave one of Linea 4,200 transactions
  and it sent 7,642.
- A share is of what the number itself moved by, as growthepie counted it, no
  longer of all that rose. The few blocks read catch other accounts each time, so
  thousands count as risen and as many as fallen, and 17 accounts of Ink that made
  88 % of its rise were told with 53 %. One that made more than all of it is told
  beside how much the whole chain rose, never with a number over 100 %.
- Each contract and account told is asked about once more, `seenOf`: whether it
  was there as the rise began and a day, a week and 30 days before, told as a
  date, "made on 22 December or later", and what came of up to 60 of its
  transactions. That is known of a contract whatever it is called, so one with
  no name is worth telling from 15 % of a change once its age is known, those of
  one date together, and from a third where only its transactions say something.
  An account handed to a contract, EIP-7702, is no contract.
- In the user's Laboratory run of 28 December every one of the 15 drafts said who
  made the change, and two said something false. "Single account drives ZKsync
  Era growth" was of one with 19 % of it, so one of the few is told with them and
  has a line of its own only from half of the change. "2.3 million transactions
  went to the contract since 17 December" took the day the contract was made for
  the one the calls began, so that day is a sentence of its own.
  Tried again on those two moves, twice, all 16 drafts say who and none says
  either of these. One says that the accounts of OP Mainnet "sent most of this
  volume", which was 5.6 of 17.9 million.
- What a contract is for, and why anybody called it, is not said. Nor is a number
  that is no count of transactions or accounts read this way: none of the five
  data stories of 28 December was, they were fees and a token's market cap.
- Tried on 12 chains from the cloud, 3 runs each, on moves of 18 to 27 December:
  Ink, Fraxtal and OP Mainnet name somebody and did not before, Linea and ZKsync
  Era did before too, and 7 name nobody. It took as long as before, with 8 % more
  questions to the nodes. What contracts were called is still from a sample:
  against 200 to 1,000 other blocks of the same days 3 of 4 were within 10 %, and
  one of Ink was told with 3.7 million calls where they gave 3.1 million.
- The nodes of Ethereum, Arbitrum and Robinhood Chain keep nothing that old, so
  there it says no age and counts by the sample.
- Not in it yet: which coin the calls were after, and the news of that coin.
- The fees of a fund are a rate on its size, so who made them rise is who bought
  into it, read since [what a story names is read on the chain](2026-12-28-what-a-story-names-is-read-on-the-chain.md).
  The log's `senders` says how that ended too.
