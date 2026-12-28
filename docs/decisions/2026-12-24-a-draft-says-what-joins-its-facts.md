# A draft says what joins its facts

Decided on 24 December 2026, with trials on the user's own stories. Taken out on
28 December 2026: of 17 false drafts 12 said what one of the model's own sentences
had wrong, bridges among them, see
[a story is written from its start and its pages](2026-12-28-a-story-is-written-from-its-pages.md).
Why a story happened stays, in its page's words.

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

## Later: the thing in between

The user tried that build and said, on 25 December: the drafts of Eigen
Labs got only somewhat better. The bridge is EigenDA, the data
availability service it runs: it closes EigenDA to work on AI, and so the
customers of EigenDA move. No draft named it. They also asked what happens
to a story with no bridge, and said that a bridge must be based on facts
and true.

More was tried, on the same question and the same model, one run each:

| Try | What the model writes | What came of it |
| --- | --- | --- |
| 10 | on the way to the drafts, each bridge as the thing it goes over and a sentence | sentences that hold one fact, never EigenDA |
| 11 | the same, with both facts and an example | one easy bridge, told by all four drafts, never EigenDA |
| 12 | asked by itself, before any draft: what lies between the news and the facts a reader would not see belong to it | finds EigenDA, and on other stories also gives sentences that join nothing |
| 13 | drafts given the bridges of 12 in one list | 3 of 4 name EigenDA, none says what it is |
| 14 | drafts given one bridge each, beside its angle | one says what EigenDA is and why it closes, none why the customers move |
| 15 | the same, the bridge says first what its fact tells, and reads the user's note | the bridge goes from the move to AI over EigenDA to the six customers, one draft tells it whole, 3 of 4 say what joins their facts, counted as strictly as above |

A small model that has to find a bridge and write four drafts in one
answer takes the first tie it meets. Asked for nothing else, it finds the
right one. The note is read because it often asks for just this, as the
user's on Eigen Labs did.

## The decision

- Research finds the bridges, in an ask of its own once its facts are
  sorted, `internal/research/bridges.go`. A story has up to three, each a
  sentence from the news over a thing, a product or a plan, to a fact, that
  says what the thing is. Where the sentence leaves that out, Go puts it
  after it. They are kept with the story, `store.Bridge`.
- A bridge is true or it is not there. Go leaves out one that does not name
  what the story is about, goes to no fact of the file, states a number the
  facts do not, gives a reason in passing that they do not, like "fueled
  by", or only sets two things side by side with a while. The rest
  are held to the facts by the check the drafts get, `stories.LookAt`, and
  one in doubt is left out too. They are held to the facts and the story's
  items, never to the core or the background: the model reads those to find
  a bridge, but it wrote them itself, so what it made up there is no source.
  Held to the facts alone, the right bridge of Eigen Labs was dropped, since
  only an item says when EigenDA launched. Where just the words on what the
  thing is are in doubt, the bridge stays without them. Of six wrong bridges put in by hand for
  Securitize and Eigen Labs it dropped the five that gave a false reason or
  owner outright, and let "growth is fueled by managing BlackRock's BUIDL
  fund" through, which is why Go looks for such words. Told to hold the tie
  itself to the sources first, it still let that through and doubted the
  right bridge of Eigen Labs, so it is asked as it asks of the drafts.
- A look that fails, an answer that does not fit, is no story without a
  bridge. The bridges there were stay as long as the facts hold them, and
  with none the history says that the look failed.
- A bridge that only says the core again is left out too,
  `stories.AddsAsk`. A draft tells the core and then its bridge, so such a
  one made it say its news twice. Of the 21 sentences found for 9 stories
  on 25 December 2026, asked once each whether it adds a fact to the core
  or says it again, the model picked out 6. Read by hand all 6 do, and 5
  more that add little stayed. Counting the new words in each did not
  tell them apart. It reads the core and the sentences alone, a few hundred
  tokens, and answers with a word for each. A reason the core tells already stays with the
  story for the history, and the drafts are not asked for it again.
- What one part of a draft says and the other says again in other words is told
  once, `onceTold`. Word for word was not enough: "I still see it once in a
  while that drafts repeat themselves", the user wrote on 27 December 2026
  beside a draft that opened and ended on seventy-nine jurisdictions exchanging
  tax data. A part says it again where it has 70 percent of the words that say
  what it is about, every name and number of it, the same not, and no rise or
  fall of its own. CARF counts as said where the Crypto-Asset Reporting
  Framework is. The second part goes where the first says it already as a whole.
  The last sentences of the first part go where the second says them. On the
  1,497 blurbs kept by 27 December, their last sentence taken for the second
  part, one reader found 10 repeats in other words, all since the 25th. 7 of
  them go, and nothing else does. In the other 3 a sentence like "This allows
  users to move assets" leans on the one said again, so both stay.
- A bridge that gives a thing of the news to another is left out,
  `stories.WhoseAsk`. The check of the facts let "Lido's breach forces
  Launchnodes to exit" through twice, though the breach was at Launchnodes,
  and so did a question that showed the model the sentence and asked
  whether it gives a deed to another. So Go takes each thing a sentence
  gives to somebody by name, the model hears the core and the thing alone
  and says whose it is, and Go compares the names. On the same 9 stories,
  one run each, both false ones go and no right one does. It is asked only
  where the core names both the owner and something of the thing: of "Frax's
  founder", by news of Fraxtal alone, the one name there would take a true
  reason away. A reason worded so is left out, but what its page says stays
  a reason for the next run to word. It does not see a wrong word for a right
  owner: "Q3 adjusted EBITDA: Coinbase's quarterly operating profit" stays.
- The user's note comes before a bridge. Where the note says no to anything,
  the model is asked first which bridges it calls wrong or does not want,
  and the drafts are not given those, `internal/stories/unwanted.go`. It
  copies the note's words that say so, and Go looks for them in the note.
  Told of it as it drafts, it told the bridge the note called wrong in four
  drafts of four. Asked for one word a bridge, it had the user's own note on
  Eigen Labs against the bridge that note asks for. Asked this way, one
  run each, it took away the right one for two notes of three that refuse
  one, and missed "No, this has nothing to do with AI". It took none away
  for the user's note and two others that ask for more, and one too many
  for a note that corrects a number.
- With no bridge the drafts are asked for none, and told to make no link of
  their own. Before, every draft had to say one, so the model made one up
  where the story had none.
- With one, a blurb comes in two parts, `tells`, the news as its angle puts
  it, and `joined`, the bridge of its angle in the draft's own words. A
  part the answer has to hold is one the model cannot leave out. Go puts
  the two together, also where the second goes on with the first one's
  sentence, so the cards, the check of the facts and the email read one
  blurb.
- A story told from a dashboard's numbers is asked for no bridge here. The
  dashboard gives no reason for its numbers, and asked for one the model
  wrote that Pendle V2's volume "fell so sharply because it was $613
  million just one week earlier". Its bridge is a reason a page states.
- What research found or missed on the way is said in its history at the
  foot of the story's pane, and nowhere else on screen, as the user asked:
  each bridge in brief, a click on it opening it whole with the page of its
  fact, Not found, or that the look failed,
  and on the row of a page how many facts of other news were left out.
  These are steps of a run, `store.Step`, one list for all that a run
  comes to that is no page.
- The core is the story's own news. Research keeps facts of other news
  beside the story, and one draft in four told a competitor's.
- Two drafts of a story with a bridge are compared for echoes with their
  last sentences and without them, since there two may say the same bridge.
- The question no longer holds the links of the facts. The model copied
  them into its answer. Over 122 stories of a real report the question is
  11 % shorter.
