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
