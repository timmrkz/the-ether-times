# How the app gets better by itself

The app is to run on its own, and to be better at making the brief next
month because it made one every day of this month. The way there, written
for any project, is
[learning.md](../.claude/skills/maintenance/learning.md) in the
maintenance skill. This page says what that means here: what grows today
and what only stands there, what each part would have to learn, what
failed, and how a new mechanism is tried in the Laboratory. Read both
before changing how stories are found, grouped, judged, researched,
remembered or written.

The user, on 29 December 2026: "just tinkering with prompts isn't
considered making the app better." And: "the goal should be that my
guidance is minimized", "because the primary goal of the app is to be
autonomous".

## Foundational or tuning

A change to how stories are made is **foundational** when the app's own
work leaves something changed under the hood, and the next brief is made
differently because of it. Another wording of what the language model is
asked is **tuning**, and so is one more example or a threshold set by hand.
Tuning is right where a prompt says something false or a new part needs
it, and is never handed over as a better app. Two more kinds of change are
neither: a **fix** takes a bug away, and a **guard** refuses what is wrong
and learns nothing, like the check that a sentence is traced to its page.
The pull request says which of the four it is.

The label `foundation` on an issue asks another question, whether the issue
matters whatever way stories are made, see
[Priority and size](WORKFLOW.md#priority-and-size). An issue about how
stories are made never carries it, however foundational its answer.

When something about the stories is not good enough, the question is how
the app gets better at it, and the first of these that works is built:

1. **By itself,** as it collects and researches.
2. **By the user making the brief as always:** what they take in, reject,
   reword, drag, merge, split, connect and send. Those acts are in
   `decisions.jsonl` and in the briefs already.
3. **By the user being asked,** one short question at a time, never in
   the way of the brief.

## What grows today, and what stands still

Read from the code on main and from the user's report of 28 December 2026.
A change that makes one of these grow, or finds that it does not, changes
its row.

| The block | What it is here | Does it get better with use |
| --- | --- | --- |
| the number space | where the embedding model puts each post, story, page and question, for grouping, for keeping other news out of research and for what lies close, `internal/stories/memo.go` | No. It fills up, and nothing in it ever moves. How close is close enough is set by hand |
| the links between stories | which story goes on from which. The language model says it once for each story researched, `internal/memory/before.go`, pages research read say it, and the user connects and takes out | They become more, and each lets the next story find chapters it lies too far from by itself, for the sentence Write is handed. Weights learn from Memory which picks to doubt. A story taken out, and a sentence the user removes from the draft, would grade them |
| which posts tell one event, told days ago too | the pairs in doubt of every Collect, `internal/memory/events.go`. The language model answers for those in most doubt | Yes. Weights settle every other pair and learn from the answers, a merge or a split by hand counting for five. What they learned is used once it does better on briefs they never saw than the start. The gauge is the log's line "the posts in doubt are settled": `right` beside `start`, and `off` of `asked` |
| the kept facts | the posts, the stories told and the facts found for every story, asked first by the next research, `research.Archive` and `internal/graph/` | It grows for 60 days, by [every page research opens, whole](decisions/2026-12-30-research-asks-memory.md), asked about or not, then only what a sent brief ran stays, `internal/store/forget.go`. Nobody counts apart how often what comes from it ends in what is sent |
| questions and answers | each question a story raises is asked of memory, `internal/research/remember.go`, and held against the four sentences closest to it and up to two that answered [a question like it before](decisions/2026-12-30-a-question-leads-to-its-answer.md), `answers.go`, and what stays open is searched for, `internal/store/openquestions.go` | It is to, by the row under this one. Without the user nothing grades an answer but the model that gave it |
| what the user says of a link | the presses on the page Memory, `internal/memory/guide.go`, and storylines put right on Today | It is to. Each press puts one link right at once, on Same news with the next Collect. Together they teach when to go by the model's pick, `internal/memory/trust.go`, used once that is right more often on briefs it never saw. The gauge is the tab Memory of Performance, `learnt.go`, right with the lessons beside right without. Nothing is learned in use yet |
| where in a sentence the answer stands | the reading model marks it, `research.Run.Mark`, and the first of the closest sentences it marks is the answer, `internal/research/takein.go` | Nothing moves it yet. Two ways of teaching its last layer were tried, see its [record](decisions/2026-12-30-a-small-model-that-reads.md). The gauge is the card Marked words on the tab Memory of Performance |
| which tool answers a question | what research can look up, 21 tools, each asked of what it knows, and what they say held against the question, `internal/research/tools.go` | It is to. What the language model and the presses on Answers said of each sentence decides whose comes first, once that does better than nearness alone on briefs it never saw. The gauge is the log's line "what was learned of the tools was tried": `right` beside `by_nearness`. Nothing is learned in use yet |
| which questions a story asks | code picks three of those [made of a gap](decisions/2026-12-30-a-question-is-made-of-a-gap.md), or without the reading model of [the plan's](decisions/2026-12-30-the-best-of-six-questions-is-asked.md) too, `internal/research/raising.go`, and what came of each grades it | It is to. New answers, ones the story had already and the presses on Memory teach weights, used once they pick better on briefs they never saw. The gauge is the card Questions on Performance. Nothing learned yet |
| which pages pay off | a count for each form of page, and weights trained after every brief, used only once they win on briefs they never saw, `internal/research/learn.go` and `weights.go` | Not yet. The counts are used and [brought nothing when tried](decisions/2026-12-25-research-learns-which-pages-pay-off.md), the weights have not won. See under the table |
| which sites refuse | two refusals, and a site is left alone for five days, `internal/research/learn.go` | Yes, and it needs nobody |
| where to look for numbers and sources | the draw of a dashboard's places by what was sent, `internal/sources/data`, searches written from stories taken in, `internal/discover`, and the life of a source, `internal/store/life.go` | Yes, by what the user sends and takes in |
| what is usual | a number held against its own history, `internal/store/maps.go`, and how much a source gives, `internal/collect/usual.go` | Yes, and it needs nobody |
| the decision log | every act of the user, `decisions.jsonl` | It grows and hardly anything learns from it. The judge gets up to 12 stories taken in and 12 rejected as examples in its prompt, read from the briefs, which is tuning. The log only tells it which of them the app took in by itself |
| the writer | the language model and its prompts, `internal/stories/draft.go` | No. What the user rewords is counted on Performance and changes nothing in the next draft |

**What is learned reaches back.** A story nobody worked on is grouped again as
new posts come in, `internal/stories/regroup.go`, so a pair settled another way
since takes a story apart that was put together wrongly. Without that the app
learned for tomorrow and kept the mistake of today. How often it happens is
`moved` in the log's line "the work on the stories ended".

**The first part that trained had not won by 28 December 2026.** That day the
weights had 225 pairs of pages to be tried on. They put the better page
first 106 times, and the weights set by hand 110 times, so the app rightly
did not use them. Of the pages research chose, 12 % gave a fact that was
sent in the first seven briefs counted and 10 % in the last six. So
research picks its pages no better than a week before. The
log line `the briefs taught research which pages pay off` says how it
stands today.

Copy its gate: it learns again after every brief, is held against the plain
way on briefs it never saw, and is left unused until it wins. Its grade is
the weak part and not to be copied as it is. A page counts as paid when the
story was sent telling its fact, and it was mostly the language model that
put the fact there. What the user kept, reworded or took out is not told
apart, and neither are the stories the app took in by itself.

## What each part would have to learn

Open questions, not plans. Whoever takes one up checks first what failed,
below, and what is being tried in the open pull requests.

| The part | What could grade it with nobody asked | The question |
| --- | --- | --- |
| the memory | authors who link two stories, a later page that names the page of the older one | Which links are wrong, found by what comes later, since the language model gives them all and the user, on Memory and on Today, takes out only a few |
| research | a question a page answered, a fact that was sent, a question open for days that a later story answers | How does an answer found once say where to look for the next question of its kind. What maps a question to its answer, and can that be kept |
| the story of the day | what was sent and in what order, without the stories the app took in by itself, and what others still tell of days later | How does the judge get a memory of what mattered, in place of 24 examples |
| the writer | the sentences the user kept, reworded and took out, about 15 pairs a brief | What can the drafts of tomorrow take from them, since training the model on what was sent made it write worse, see below |
| grouping | posts whose authors link the same page, stories merged and split by hand, which are few | What puts the language model's own mistakes right, since its answers teach the weights and the user's are few |
| finding sources | which source told a story first that was later sent | Which kinds of place bring such stories, before a source has been read for 20 briefs |

**When it learns** is inside a Collect or a research. The user quits the app
a few minutes after Publish, so nothing long can wait for that moment.

**How they feed each other** is a question of its own. Research leaves
questions open that could drive what is collected. A storyline could say
what to ask of the next chapter. What was sent could say which facts are
worth keeping close. The app learns to learn where several ways of doing
one thing run beside each other and the better one is used, as the weights
of research do.

**The number over all of it** is what the user still did by hand for one
brief, beside how right the brief was. The tab Briefs on Performance
counts what they changed and what stayed red. What it does not count is how
long the brief took them, and how often a draft they left alone was wrong.

## What failed

Small trials, most of them read by one agent alone, and few had their setup
checked by another, as every trial has to now, see
[experiments.md](../.claude/skills/review/experiments.md) in the review
skill. So each row is a hint, and closes no idea. The ones looked at again
that could not have told stand under [Open ideas](#open-ideas) too. A new
try brings something new.

| Tried | What came of it |
| --- | --- |
| seven wordings of the judge's prompt, 39 hard stories | 58 to 66 of 100 pairs in the right order, none better than the one there by more than chance |
| a memory of storylines that takes its own guesses for links, 60 cases | 9 right, where one that learned nothing had 16 |
| weights learned from 28 pairs of stories the session connected itself | 22 right, without them 21 |
| learning which questions of research pay off, 791 questions, by the app's own word for it | which get an answer, right 62 times in 100, and which answer is used, 44, chance is 50 |
| a small reader trained on questions authors answer themselves | from 20 to 37 of 200 on theirs, from 15 to 4 of 73 on those of research |
| moving questions and answers closer in the number space | as good after 50 lessons as after 1,348, and with wrong ones too |
| links that are questions, long ones, made by the language model on the user's Mac, 96 read by hand | 15 right and 7 partly. It says nothing of short ones, see [What is settled](#what-is-settled) |
| training the language model on 93 stories the user sent, on their Mac, 24 stories written both ways, read by three who were told nothing | it came 28 % closer to the user's words, its drafts were preferred on 1 of 24, and 59 of 96 said something false, 14 without it, see [its record](decisions/2026-12-29-the-writer-is-not-trained.md) |
| walking from a piece of news up to its pages and names and down to their sentences, for the facts behind it, setup checked | 58 of 99 news with such a fact in the first 12 sentences, 64 by closeness and words alone, so a gain of 1 in 10 is ruled out for this path. On the days it was picked on it had won 16 and lost 2. Paths that start at a question over whole pages were not tried |
| eight sentences of memory for the language model in place of four, setup and outcome checked | of 195 new questions something helps among the first four for 27, and at place 5 to 8 alone for none, so it was not asked. A gain of 2 in 100 is as good as ruled out, a better sentence behind a part is not |
| searching GitHub, or handing whole pages over, for the open questions | see [the Laboratory's record](decisions/2026-12-27-a-laboratory-in-the-app.md) |

## Kept, and not shown yet

In the app since 29 December 2026 on a trial too weak to say that it helps.
None of it is a proof to build on. A row leaves once its last column is
answered, and what did not help goes out.

| Kept | What is known | What would settle it |
| --- | --- | --- |
| the weights for which posts tell one event get better with use | not shown: as the language model said on 69 of 104 pairs after the lessons, and on 72 with the start alone, which was fitted to 61 pairs that are likely among them. Weights without that start, taught by the other days, beat the old rule, 45 of 61 right against 32 | the log's line "the posts in doubt are settled", `right` beside `start`, once they have 100 answers from other briefs |
| the language model's links between stories, and the sentence from before they bring to Write | the links find more, right on 27 of the user's 36 answers against 20. Only 7 of the 36 were a No, and 4 of those were let in. That drafts get better is not shown | drafts of the same stories written with the sentence and without, read by somebody told nothing |
| rare words beside closeness, to find an answer | 35 of 76 against 32, which can be luck, and several mixtures were tried on the same 76 | questions no trial has used |
| the two surest answers handed to Write word for word | before, 21 of 51 answers never reached Write. That drafts get better is not shown | as for the sentence from before |
| every question asked of all the app has kept, whatever story brought it, `internal/research/remember.go` | of 63 left open it answered 2, as the looks before it did, and had something that helps for 22 against 15. More of it is about somebody else, so Write is handed none before the user says so | the presses on Memory: they teach when to go by one, as for every other answer, and it is used once that is right more often than never |
| the news of a story settled once, before its drafts | it keeps them on the subject. Fewer false drafts are not shown: 6 of 28 before, then 7 of 30, 3 of 8 and 5 of 20. Most arise while writing, a cause made up or two facts joined | false drafts of a few days more, counted by somebody told nothing |
| each question the app raises, taken apart in Go: what is asked for, of what, who does it and to whom, `internal/grammar/` | setup checked. On 47 questions nobody had used, two Claude readers: all five parts right on 30, and 95 of 100 parts it is sure of. Nothing reads the parts yet but the report | the idea under it, matching part by part, on new days |
| the things a sentence speaks of, found without its capital letters, `grammar.Things` | setup checked, 105 unseen sentences by lot, two readers, found and right in one number. In small letters the app's rule has 11 of 100, the grammar 68, and with the capital and the number space 80. As written 83, 74 and 84. The grammar and the number space miss different names, so both stay | the names the graph holds, looked up in the text |
| whether two verbs mean one act, by the number space and a dictionary, `grammar.SameAct` | setup checked, 200 verbs of kept facts, each way's best one among 754. The two together had the same act for 50, the number space for 38, the dictionary for 33. In the app each verb is one point, of one short sentence with it: 56, a later look whose setup was not checked | what the graph learns of two verbs, weighed in by its odds, and marks of the user |
| the words of a sentence that answer a question, cut out by the grammar, taken out again | on 7,188 questions people asked of 1,000 public sentences it showed 2,440 right and 2,614 wrong, the reading model 2,462 and 1,299, see [its record](decisions/2026-12-30-a-small-model-that-reads.md) | nothing, the reading model took its place |
| the reading model's last layer, taught by public answers | setup and outcome checked: on 7,102 unseen public questions 39 % fewer wrong ones shown and 1 % fewer right. On the app's own sentences no gain shown, so left out | new sentences research really read, with and without an answer |
| the same layer, taught by the user's marks | not shown: marks at random were let in for a while in 4 of 10 rounds, line 1 | a gate that looks less often, and a count of how many marks the user makes |
| facts that confirm themselves without the user | practice on cases used before, four ways, [none enough alone](decisions/2026-12-30-one-graph-asked-by-every-part.md#can-it-confirm-itself). How many origins give the same answer is a hint of the choice of an answer by now, `Run.voices` | what the presses on Answers teach that hint is worth, and an outcome that comes by itself, like a later fact that has to be so if the first one was |
| who does what, when, and whether it is denied, `grammar.Things` | held for denials, setup checked, 150 unseen sentences, two readers: 35 of 40 seen, 22 of 37 before. The time is right in 118 of 143 acts, who does it in 91 of 141 | two facts held against each other in the graph |
| the best three of six questions asked, in place of the first three, and weights that learn which are best | not shown, neither that the three are better nor that they get better with use. The signs come from pairs a reader marked. Learning it from the parts of 614 questions gained too little to tell, 64 of 100 pairs against 62 | the three asked beside the first three the model named, both kept with every story, read by somebody told nothing, by the rules for trials |
| a question made of the gap in a fact, with no language model, `graph.Gaps` and `grammar.Pose` | 64 of 134 stories get one. How they do beside the plan's is not tried yet, the setup was checked | the trial in the project's files, then what came of each kind, which moves the two signs that say who made a question |
| a question asked before gives its answer with no language model, `internal/research/same.go` | setup checked. 161 new questions worded again: 94 known, none given another's answer, [but 24 of 161 lookalikes taken](decisions/2026-12-30-a-question-leads-to-its-answer.md#is-it-the-same-question), a failed line. Taught on those too, set stricter, and only for answers that cannot have moved since, not tried anew | how many `answered_before` the log counts in real research, and the presses on them |
| the time of a fact, on the thing it stands before, else on the act nearest to it, `grammar.Facts` | setup checked, 113 unseen sentences, two readers: 99 of 133 times stand on the right word, 70 before, with 25 wrong against 18. Rules that asked the tree had 104, too little more to keep. "The May 2 exploit" on the exploit: 80 of 100 new sentences right, 6 before | the numbers no fact holds, which `grammar.Left` names. One rule to put them back failed |
| learning which tool to hear first | not shown: 26 to 29 of 33 with it, 29 without, too few to tell. The setup was not checked | the log's line "what was learned of the tools was tried", `right` beside `by_nearness` |
| what the presses on Memory teach | nothing learned in use yet, and that a brief gets better by it is not shown | the tab Progress of Memory, right with the lessons beside right without |
| every tool asked, and what they say held against the question | the right sentence among the four shown for 29 of 33, chosen on those same 33 and marked by one session | questions no trial has used, and a draft that says who moved a number because a tool found it |

**What limits the tools is which questions research asks.** Of 409 left
open, a tool could have answered 37, and 5 of the 301 on news.

## What is settled

Decided by the user, so no trial asks it again.

- **Links between stories are short questions,** one story opens it and a
  later one answers it. On 29 December 2026 the user called it settled as
  the direction. What is left is to build it. The first step is the issue
  "Research takes wrong answers for its long questions".
- **The next experiments are about structure:** the number space, the graph
  and the links together, ways to find and follow a path up, over and down,
  and several layers.
- **A draft may tell its own side of a story.** It is wrong only when it says
  something false or mixes facts up, never for leaving out the main news.
- **Shape before speed,** said of the 22 s learning adds to a Collect: it is
  made faster later. A new cost still waits for the user's yes, as every one
  does.

## Open ideas

Tried in a test that could not have told, so neither held nor failed. Best
first, by how likely it is to work and what the brief gains by it. An idea
leaves this list when it held or failed in a trial whose setup was checked.

| Idea | What a fair test needs |
| --- | --- |
| asking the questions sent sentences would answer, a stock that grows with every brief | marks that pass their own control. Setup checked, 47 sent stories, 963 questions in seven ways: readers marked those planted to be good so only 17 times in 100, so nothing is shown. By a mark chosen afterwards the stock did no better than the app |
| learning which sentence answers a question | the questions asked of every hack or law first, where it won 10 and lost 1 of 62. The free ones hardly come back, and their lessons were right for 22 of 51 |
| learning which sentences the user keeps inside one draft | the comparison with a sentence's place in the blurb, on the briefs that are there |
| a fact checker that learns | about 100 false sentences of the app's own writer, each with what is wrong. Errors made up for the purpose looked like none of the real ones. How close a sentence lies to its sources, and the rare words it shares with them, told a false one from a right one in 64 to 71 of 100 pairs on two days, so they are weak hints and no check |
| a memory of storylines that goes by its own guesses | a limit for how sure a guess must be. The one tried took the nearest story of every day |
| asking whether anything happened since, to tell a next step from news told before | the same words on new days, about 15 stories where it and the question of today differ. In December it freed 12 new stories from being called old and lost 4 told ones, one matter short of its line, see [the record](decisions/2026-12-22-news-of-a-recent-brief-comes-back.md) |
| news told before as the choice "same event", better than the fixed lines it replaced | new days with every pair asked that the app asks, and the pairs of the day beside them. In December right on 12 matters the lines had wrong, and wrong on 8. That it learns is not tried |
| the graph's degrees as hints of whether two posts tell one event | read from whole posts, not single sentences. Read so they told a next step from a told one no better than luck on 264 pairs |
| looking back, whether a new story stands near the top of the older story's own list, to tell if it goes on from it | about 40 running stories of new days. Setup checked: the better order for 15 stories and the worse for 3, but among the 67 surest pairs 28 right against 25, and two stories held 26 of the 67 |
| matching a question to a sentence part by part in the number space, doer to doer and object to object | about 180 answered questions of new days. Setup checked, 96 answered questions of 23 to 29 December 2026: the answer among the first four for 70, 62 by the whole question, 57 by the rule of today, a gain of 0.06 in the mean of one over its place, p 0.04. On 52 stories kept for the end 36 against 35, too close to tell |
| walking from fact to fact | an exam of questions whose answer is made of several facts. For answers of one sentence, reading more of the closest ones was better |

Weights learned from the stories the user connects are no trial of their
own. They are one more lesson for whatever learns which stories belong
together.

## The Laboratory

A page of the app where a new mechanism is tried on the user's Mac, with
their language model, their keys, their connection and their stories. Why
it is built as it is stands in
[its record](decisions/2026-12-27-a-laboratory-in-the-app.md).

**When it is the right place.** Only when the Mac or the user is the point:
the language model over many stories at its real speed, a site or an API a
cloud session cannot reach, a day's news as it comes in, training on that
machine, or an answer only the user can give. Counting in a report, a
replay in Go, a small model on the points of a report: the session does
that itself, and asks the user for nothing. The language model runs in a
cloud session too, far slower, and is enough for a few asks.

**How it goes:**

1. The session drops what a replay of old reports can already show does
   not work, if the check of its setup says it could have shown it. A
   replay that looks good proves nothing yet.
2. It opens a pull request with the mechanism as it would run in the app,
   and its test in `lab.Tests`, `internal/lab/tests.go`. The page is in
   the app only in a build that has one. Each pull request brings its own
   test and runs no other.
3. The pull request says, before anything ran, what would show that it
   works, what would show that it does not, and what is taken out then. An
   agent that did none of it checks the setup now, before the user presses
   anything, since a run costs their time.
4. The user updates to the pull request, opens the Laboratory and presses
   one button. The app does the work, about ten minutes of it, and says
   before how long it takes and what it costs. Then they send Report a
   Problem, which carries what came of it.
5. The session reads the report, says how it came out against the line it
   drew, and pushes the next try to the same pull request.
6. What holds goes into the app's daily work and its test goes out before
   the merge. By then it is an architectural change: its five candidates,
   its decision record and the home of what it learned are written, see
   [Changing the architecture](ARCHITECTURE.md#changing-the-architecture). What fails goes out whole, and its record keeps the numbers.
7. The reports of the weeks after say whether it still turns. A mechanism
   that learns names the log line or the number on Performance to read.

The user does no homework there. A question to answer is step 3 of the
order above, and comes only once the app has done what it can by itself.
The words of a prompt are not tried there.
