# Posts on X are where news can start

Partly replaced on 22 December 2026: a post the user bookmarked suggests
its author once two of its posts are, not by one in a brief that went
out, see `Candidates` in `internal/discover/discover.go`.

16 December 2026. Partly replaces [Finding sources is a run the user starts](2026-12-12-finding-sources-on-demand.md)
on one point: a source of a paid kind, an account on X, is suggested again.

## The problem

The user picked "Both" on 16 December 2026: the news wires' pages are
read for their links in their own pull request, and a link to an X post
counts as where a story started in Find sources, so it suggests the X
accounts the kept stories and wires cite, held to the X budget. He
worried that X is left out only because it costs money, and that
following accounts because they were linked once wastes the budget, so
the accounts suggested are judged by what they give the briefs.

Measured on the user's report of 16 December 2026, 13:43, on main at
1501f2b:

- `sources.Retellers` holds x.com, so `originOf` drops every link to an
  X post and every X item's own page. The run's end said 20 kept stories
  traced, and 16 of them had a post linking to x.com, all counted as
  left out.
- Of the 41 stories in the Brief of the six briefs, 15 had an item linking to an X
  post. Most were quotes between accounts the app reads already, and 4
  were `x.com/i/status/<number>`, which names no account. Five accounts
  the app does not read were linked, once each.
- `kinds.start` and `Finder.newest` turned down every source of a paid
  kind, and the X kind had `Suggest` 0.
- In December the 63 X accounts read cost 2.62 dollars by the 16th, 4
  cents an account, about 8 cents an account for a whole month, of a
  40 dollar budget.

## Five simulations

1. **X leaves Retellers.** The smallest change, but Exa would then be
   asked for pages on x.com, which it cannot read, and every link to a
   profile or a picture would count as a start.
2. **A post is a page, whatever site it is on.** The kind says what a
   post is, `collect.Kind.Post`, so `discover` still names no kind. A
   post is one page however its link is written, keyed by its number,
   and named by its account when any link names it. Retellers stay as
   they are for everything else.
3. **Two stories before an account is suggested.** Guards against
   survivorship, but on the report no account was linked twice, so it
   would suggest nothing for weeks, and an account costs 5 cents to try
   for a probation of 20 briefs.
4. **Read an account before it is suggested, like a feed,** so the model
   judges its posts. Every run would pay for reads of accounts the user
   may never add, and the model reads a post's text, which stays on the
   machine only as long as the source.
5. **Ask X who wrote an `i/status` post.** A cent a lookup, for a link
   the story's own items mostly name already.

## What converges

Simulation 2, with the suggestion held to the budget, and the judging
by yield left to the source's life, `Data.Age`, as it is for every
source: an account on probation in none of its 20 briefs is retired,
and one whose 20 judged stories are mostly weak is retired at once.
Simulations 3, 4 and 5 each cost more than the 5 cents they would save.

Simpler still is to let `Candidates` alone suggest accounts, by giving
the X kind a `Suggest`: on the report it finds all five accounts, and
the user's notes two more. The trace finds none of them there. What
the trace adds is which stories count as started: one that started at
a post of an account the app reads is its own, and is not asked of Exa.
So both go in. A post's account named by no link, `i/status`, could be
asked of X's oEmbed through `x.Embed`, which is free, in a later change.

## The decision

- `x.Post` reads a link to a post: its number, the link written one
  way, and whether it names the account. `collect.Kind.Post` carries it
  for X.
- `originOf` takes a post for a page, an item that is one too, unless
  that item links to another page, a post it quotes too, which is
  nearer the start. An item counts once for each page, and a link of a
  post to its own picture is the post.
- A source of a kind with `Post` counts as read first-hand, so a story
  that started at a post of an account the app reads is the app's own.
- The X kind's `Suggest` is 2, like a feed's, so an account a story in
  a brief that went out links to, or posted, is suggested. A note's
  link to a post or to an account's page suggests the account, like any
  link of a note.
- `kinds.room` holds what a run suggests of a paid API to what its
  budget leaves on course, over what one of its sources spends a month,
  less the suggestions still waiting. An account is suggested unread.

## What follows

It costs nothing in a run: no account is read before the user adds it.
It buys the accounts that are where news starts, and the stories that
started at a post of an account the app reads stop being asked of Exa.
It was wrong if the accounts added are mostly retired by their life
within a month.
