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
it, and is never handed over as a better app.

The label `foundation` on an issue says something near to this and not the
same: that the issue matters whatever way stories are made, see
[Priority and size](WORKFLOW.md#priority-and-size).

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
| the links between stories | which story goes on from which, as research finds it and the user connects them, `internal/research/continues.go` and `internal/review/running.go` | They become more. Only the line of research on Today reads them, nothing research or Write does goes differently for it |
| the kept facts | every post, page and fact of every story, searched by the next research, `research.Archive` | It grows with every brief. Nobody counts apart how often what comes from it ends in what is sent |
| questions and answers | what research asks of each story and which facts answered it. What stays open is searched for, `internal/store/openquestions.go` | An open question drives a search. What answered one kind of question teaches nothing about where to look for the next |
| which pages pay off | weights trained after every brief on whether a page's fact was sent, used only once they win on briefs they never saw, `internal/research/weights.go` | Not yet. See under the table |
| which sites refuse | two refusals, and a site is left alone for five days, `internal/research/learn.go` | Yes, and it needs nobody |
| where to look for numbers and sources | the draw of a dashboard's places by what was sent, `internal/sources/data`, searches written from stories taken in, `internal/discover`, and the life of a source, `internal/store/life.go` | Yes, by what the user sends and takes in |
| what is usual | a number held against its own history, `internal/store/maps.go`, and how much a source gives, `internal/collect/usual.go` | Yes, and it needs nobody |
| the decision log | every act of the user, `decisions.jsonl` | It grows and hardly anything reads it. The judge gets up to 12 stories taken in and 12 rejected as examples in its prompt, which is tuning |
| the writer | the language model and its prompts, `internal/stories/draft.go` | No. What the user rewords is counted on Performance and changes nothing in the next draft |

**The one part that trains has never won.** On 28 December 2026 the
weights had 225 pairs of pages to be tried on. They put the better page
first 106 times, and the weights set by hand 110 times, so the app rightly
did not use them. Of the pages research chose, 12 % gave a fact that was
sent in the first seven briefs counted and 10 % in the last six. So
research picks its pages no better than a week before. The way it is built is the
one to copy all the same: it is graded by what was sent, it learns again
after every brief, it is held against the plain way on cases it never saw,
and the log line `the briefs taught research which pages pay off` says how
it stands.

## What each part would have to learn

Open questions, not plans. Whoever takes one up checks first what failed,
below, and what is being tried in the open pull requests.

| The part | What could grade it with nobody asked | The question |
| --- | --- | --- |
| the memory | authors who link two stories, a later page that tells the older news again | How do links form by themselves, and how does a storyline carry what is known into the next chapter without lending one story the facts of another |
| research | a question a page answered, a fact that was sent, a question open for days that a later story answers | How does an answer found once say where to look for the next question of its kind. What maps a question to its answer, and can that be kept |
| the story of the day | what was sent and in what order, without the stories the app took in by itself, and what others still tell of days later | How does the judge get a memory of what mattered, in place of 24 examples |
| the writer | the sentences the user kept, reworded and took out, about 15 pairs a brief | Can the model itself be trained on them on the user's Mac, and what teaches it truth, which edits do not |
| grouping | posts whose authors link the same page, stories merged and split by hand, which are few | Can a small model weigh names, links and closeness together, where a closeness set by hand joins right and wrong ones alike |
| finding sources | which source told a story first that was later sent | Which kinds of place bring such stories, before a source has been read for 20 briefs |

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

Small trials, most of them read by one agent alone, so each is a hint. Do
not try one again without something new.

| Tried | What came of it |
| --- | --- |
| seven wordings of the judge's prompt, 39 hard stories | 58 to 66 of 100 pairs in the right order, none beyond chance |
| a memory of storylines that takes its own guesses for links, 60 cases | 9 right, where one that learned nothing had 16 |
| weights learned from the stories connected, 28 cases | 22 right, without them 21 |
| learning which questions of research pay off, 791 questions | right 44 times in 100, chance is 50 |
| a small reader trained on questions authors answer themselves | from 20 to 37 of 200 on theirs, from 15 to 4 of 73 on those of research |
| moving questions and answers closer in the number space | as good after 50 lessons as after 1,348, and with wrong ones too |
| links that are questions, made by the language model, 96 read by hand | 15 right and 7 partly |
| searching GitHub, or handing whole pages over, for the open questions | see [the Laboratory's record](decisions/2026-12-27-a-laboratory-in-the-app.md) |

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
   not work. A replay that looks good proves nothing yet.
2. It opens a pull request with the mechanism as it would run in the app,
   and its test in `lab.Tests`, `internal/lab/tests.go`. The page is in
   the app only in a build that has one. Each pull request brings its own
   test and runs no other.
3. The pull request says, before anything ran, what would show that it
   works, what would show that it does not, and what is taken out then.
4. The user updates to the pull request, opens the Laboratory and presses
   one button. The app does the work, about ten minutes of it, and says
   before how long it takes and what it costs. Then they send Report a
   Problem, which carries what came of it.
5. The session reads the report, says how it came out against the line it
   drew, and pushes the next try to the same pull request.
6. What holds goes into the app's daily work and its test goes out before
   the merge. What fails goes out whole, and its record keeps the numbers.
7. The reports of the weeks after say whether it still turns. A mechanism
   that learns names the log line or the number on Performance to read.

The user does no homework there. A question to answer is step 3 of the
order above, and comes only once the app has done what it can by itself.
The words of a prompt are not tried there.
