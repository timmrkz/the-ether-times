# A draft says what joins its facts

Decided on 24 December 2026, with trials on the user's own stories.

## The problem

A draft on Eigen Labs told that 60 million tokens are burned and then that
six customers move to another service. Both are part of one change, the
company moves its people to products for AI, and the draft did not say so.
The user, on 24 December: somewhat related facts make a story better, what
is missing is the bridge between the core and the facts.

The bridge gets lost in two places:

- Research keeps single sentences of a page. What the page says of how a
  fact belongs to the story stands in another sentence, and is not kept.
  How it is kept now is in
  [research on a story](2026-12-15-research-on-a-story.md), under facts of
  other news.
- The drafting was told in words to say how a sentence follows from the one
  before. A small model names the bridge in its aim and leaves it out of
  the drafts.

## What was tried

Each on the whole question the app asks, with Gemma 4 26B, one run each, on
Eigen Labs, on Securitize's record year or on Aragon's multisig. A draft
counts when it says what joins the facts it tells.

| Try | What the model writes | What came of it |
| --- | --- | --- |
| as it was | told in words only | 2 of 4 name the move to AI |
| 1 | in each draft, facts with a kind of bridge each | told other companies' news in Aragon's story |
| 2 | in each draft, one or two facts and how they belong | 1 of 4 |
| 3 | one bridge for the story, then the drafts | the bridge is right, 1 of 4 drafts tells it |
| 4 | the same, and a last sentence kept for it with one more fact | made a cause up, burning tokens to pay for AI |
| 5 | the same, the last sentence says only the bridge | 4 of 4, but on Securitize the same sentence in all four |
| 6 | several bridges, a last sentence that brings a second fact | the bridges are right, 1 of 4 drafts says one |
| 7 | a bridge as two facts and a tie picked from a list | loose facts again |
| 8 | a last sentence that opens on "The reason is" or the like | made reasons up in 3 of 4 |
| 9 | several bridges, the last sentence is one of them, the core the story's own news | the best so far, 3 of 4 on Securitize, all four on Aragon's own news, Eigen Labs below |

One run each is little, so the last was asked of Eigen Labs three times,
twice with the least lengths of the two parts, and counted strictly: does a
draft say that the burn or the end of EigenDA goes with the move to AI? One
of 4 did before, 7 of 12 do now. The draft with the burn and the six
customers does in each of the three. The others say a smaller bridge, that
no new tokens take away the pressure to sell, or none. A small model does
not say it every time.

## The decision

- After the core the model writes up to four bridges, `joins`, each one
  sentence that ties two of the story's facts: the reason, one plan, what
  led to what, a share, more or less than, or what it was before. That
  facts share a topic or their days ties nothing.
- A blurb comes in two parts, `tells`, the news as its angle puts it, and
  `joined`, one of the bridges in the draft's own words. A part the answer
  has to hold is one the model cannot leave out. Go puts the two together,
  also where the second goes on with the first one's sentence, "as Eigen
  Labs moves its focus to AI", so the cards, the check of the facts and the
  email read one blurb.
- The core is the story's own news. Research keeps facts of other news
  beside the story, and one draft in four told a competitor's.
- A story told from a dashboard's numbers has no bridges and is drafted as
  before. The dashboard gives no reason for its numbers, and asked for one
  the model wrote that Pendle V2's volume "fell so sharply because it was
  $613 million just one week earlier".
- The check of the facts reads the bridge as it reads every sentence, since
  a bridge is where a small model makes a cause up.
- Two drafts are compared for echoes with their last sentences and without
  them, since there two may say the same bridge.
- The question no longer holds the links of the facts. The model copied
  them into its answer. Over 122 stories of a real report the question is
  11 % shorter, which pays for most of what the bridges add to the answer.
