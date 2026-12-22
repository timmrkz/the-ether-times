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
- Still open: which apps moved a chain growthepie names no apps of, like
  Ink and Fraxtal. DefiLlama's fees and trades stay the only word on
  them.
