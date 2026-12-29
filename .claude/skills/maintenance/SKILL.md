---
name: maintenance
description: How to keep a product good and make it better over the years, in any project. Evidence before work, root causes, problems that come back, issues and triage, fixes that leave fewer issues, keeping the architecture, big work done a bit at each run, rounds that ask what is badly wrong or could be far better, with prompts to start one, and how a product gets better by itself. Read it before opening, picking, triaging or closing an issue, before a second fix of one symptom, before adding a part, a copy or a new home for state, before writing work a process runs again and again, a fetch, a backfill or an index, before changing how a product chooses, finds, answers or writes, above all the words of a prompt, and when the user asks what is wrong, what could be much better or what to do next.
---

# Maintenance

A product is never finished. It withstands the test of time by being
looked at again and again: what broke is fixed at its cause, what was
built stays easy to change, and now and then somebody steps back and asks
what could be far better. All of that is maintenance.

Churn comes from habits: fixing what nobody meets, fixing the symptom
where it showed, logging every thought, a special case per fix. This
skill is the opposite habits.

**The user** is the person the agent works for, who decides what happens.
The project's instructions say where its issues, architecture and
decision records are.

## 1. Evidence first

- **Every piece of work names its evidence** (a failing check, a user's
  log, a report, code drifted from its doc) **and what gets better** for
  the people using the product. Without both, do not start.
- **Judge every problem by who it happens to,** users' reports and logs
  first:
  - **Seen in use:** a person met it. It is the product's.
  - **Seen only where tests run** (virtual hardware, a loaded machine, a
    stand-in program, a test-made file): rewritten as an issue about the
    test.
  - **Seen only by reading code,** or in a scenario nobody meets: closed,
    unless a test can force that order of events, and then kept with it.
- **Made-up data is not evidence for a product change.** Fixes for
  synthetic noise, unused file kinds or imaginary machines brought only
  risk.
- **Check the premise first** with the test that would fail as the issue
  describes. If none can, it is a cleanup at most. Check its proposed fix
  against real data and the project's rules too.
- **Remeasure an old number before designing around it:** a load time
  remembered as 24 s was 9 s. Before closing something as free, search
  users' logs for slow calls there, which a benchmark can miss.
- **Fresh evidence goes first.** A test just failed on main, or an issue
  with its trace or log, beats an older one picked by priority and age.
  Say which was picked and why.

## 2. Root causes only

- **A workaround closes nothing.** A give-up, longer wait, skipped case
  or retry ends one occurrence, and the cause returns unrecognised.
- **Nor does a change that only helps find the cause,** and it says so.
- **Close only on a proven cause,** shown failing before and passing
  after. A change to the likeliest gap says it works on the issue, leaves
  it open and says what the next failure will show. A closing keyword
  never makes a choice the user has not made.
- **When a few fixes have not found the cause, stop fixing.** The next
  change only captures it (stacks of every program involved, a log line,
  a kept trace) and changes no behaviour. One captured stack ended five
  guessed fixes.
- **When a result lacks something, follow that thing through** the kept
  data before naming a cause: was it looked for, found, kept, held back,
  handed on, left out at the end? Finding more is no use while a later step
  throws it away. A fact found rightly was missing from the result, and the
  first cause named was wrong, since only the result and the log were read.
- **No product workaround for a failure only test machines have.** A
  guard for a CI-only hang turned a hardware path off for every user.
  Remove shipped guards no real log has seen fire.
- **A diagnostic that only cries wolf comes out,** since it buries real
  signals.

## 3. Problems that come back

- **One occurrence is an incident. A second with the same cause makes a
  problem,** as in established incident management: one issue over both,
  stating the cause as known, every fix tried and why the cause stayed.
  It takes its incidents' highest priority, closes after its last, and
  reopens when the cause returns, since the named cause was incomplete.
- **Search closed issues too,** by test name, the function the stack
  stopped in and the error's words. One hang got five issues and five
  fixes.
- **One issue per flaky test,** each sighting a comment with run,
  commit, test and output.
- **Check the work in flight first** for the same cause, fix it once at
  the cause, and tell the others.

## 4. When fixes stack up

- **The second fix of one symptom names the problem. The third moves the
  decision.** A special case per state breaks on the next state. Replace
  them with one rule every state goes through, owned by the side holding
  the state, asked after every event. A layout bug returned four times
  until one shared reference replaced one per state.
- **Count what the fixes added:** flags, effects, counters, tickets,
  polls. One per fix means no rule owns the decision.
- **Two places decide one thing: delete one.** Making the second agree
  keeps the race.
- **After two or three rounds of tuning nobody can feel, stop** and reuse
  a part that solved the same shape of problem. When each fix makes new
  bugs, test the assumption that forced the design.
- **The same test fix twice means one helper,** see the testing skill.
- **Fix the instruction that misled** agents into a repeated mistake, in
  place. A new rule beside it is a second hole, and the opposite extreme
  is wrong too.

## 5. Issues

- **Open work is in the issue tracker, never in rows of a file,** where
  changes conflict, numbers collide and status drifts. A kept history
  file is frozen by a check.
- **An issue follows the template,** read by hand when using an API,
  which skips the form:
  - a title a person would say,
  - 30 words or fewer: what goes wrong, who saw it and where, what gets
    better,
  - Seen: the report, the log lines or the run,
  - Cause: a few words traced to file and name, or unknown and what
    would find it, the trace first,
  - What to build, in one place, as a plan, never as a question.
- **Read the whole rule an issue cites,** exceptions included, and search
  for a duplicate first.
- **Log only what someone can meet,** saying who and what breaks. "Can",
  "may" and "likely" are not evidence.
- **A bug or a feature goes by what the user saw,** never by who asked or
  how much new code the fix takes. Something the product already
  does, or was said to do, that goes wrong, is left out or is of no use
  is a bug, even when the code does what it was written to do. A feature is something new, or
  another way of doing what works, and nothing goes wrong without it.
  Labelled a feature, a bug is passed over whenever bugs are picked.
- **Labels from an established scheme,** priority and size, each with a
  few words why, for the user to correct. A failing test or red main is
  critical, a flaky or hanging one at least important, since an untrusted
  test checks nothing.
- **An issue shows its progress and what is known:** a checklist on top
  when it spans several pull requests, ticked as each merges. Whoever
  learns a cause, a trace or a failed reproduction (with its count) edits
  the body at once.
- **Take only free work:** check, and say, that no pull request or other
  agent holds the issue.

## 6. Triage

On a schedule, in a fixed order, most current first:

1. **Every red run on main since the last triage,** scheduled ones
   included, is matched to an issue.
2. **Missing labels** are set.
3. **Every problem is judged by who it happens to,** section 1.
4. **What can close, closes,** with one line why and the matching
   reason:
   - done on main,
   - its reason is gone,
   - a duplicate, its additions copied to the one that stays,
   - nothing to act on until it fails again, no new trace since: not
     planned, saying what the next failure will show and that it reopens
     then,
   - fixed on the way, with the count of runs passed since.
5. **What changed is rewritten:** a mostly done issue to what is left,
   changed facts to what is measured now.
6. **Incidents of the period are grouped under problems,** section 3.

Triage changes no code and none of the user's labels or words. It ends
with a linked list of every change for the user to check.

## 7. A fix leaves fewer issues than it found

- **A fix closes what it picked,** and fixes its review's findings on the
  same code path instead of logging them.
- **A small thing the user asks for on the way joins the open change**
  as its own commit, named in the description.
- **Clean up now, not later,** since later is mostly never: fields read
  by nothing, code only tests call, settings of removed jobs, debug
  commits, fallbacks that cannot run.
- **Fix every claim the change made false:** search docs, comments,
  decision records and templates for each renamed term and changed
  behaviour.
- **Log only what the change did not cause and cannot do now,** linked
  from the change.

## 8. Keeping the architecture

- **The architecture is written down** in one document read before every
  change: layers and their allowed uses, where each kind of thing goes,
  invariants, boundaries. A new kind of thing adds its line.
- **It lists what not to copy,** code breaking its rules today, each with
  its fixing issue, because agents copy what is nearby. An item leaves
  when its fix lands.
- **A change to the architecture is worked through as several candidate
  designs first,** each from its own principle: who knows whom, what
  changes together, where state lives and how long, what runs together,
  what a test must build. Count on the real code what moves and which names cross
  each new boundary. Variations count as one. The smallest, with no new
  state, is always a candidate.
- **The choice is written as a decision record,** dated, not numbered,
  so open changes never collide, ending with its cost, what it buys and
  how it would be shown wrong. A later record replaces it, never a
  rewrite, and the old one says so.
- **The drawings change with the text,** since a lying map is worse than
  none. A test fails when a path, name or drawing in the docs is gone.
- **A different life cycle is a different interface.** Ask of each kind
  of object when it is born, what changes it, who removes it and how
  long it is kept. Two kinds whose answers differ are different
  interfaces, however alike they look, and some separation is warranted.
  How much follows from how far the answers part: a field and rules of
  its own where they differ a little, a type and a home of its own where
  they differ a lot. Folded together with nothing between them, each
  change to one runs through every place that handles the other.
- **A tool, never a lane.** What the product can look up or work out is a
  tool with one way in: a question, and whom and when it is about. Its
  answer says where it comes from. Any case may ask it, and the question
  decides which tool, never the label the case wears. A kind may decide
  how a thing arrives, is shown and is kept, never how the work on it is
  done. Signs of a lane: a function that refuses every kind but one, a
  subject read out of a title, a field one kind fills, a line in a prompt
  for one kind.
- **Count the reach before building,** and before telling the user of the
  idea. One was taken back 40 minutes later, when 5 cases of 52 could have
  gained. Of the last real cases, how many
  could use it, counted by hand and not by a list of names? A reader that is
  right and that one case in twenty needs comes after what all go through.
- **A tool is done when a case it was not made for has used it.** "Not
  read" is never told as "nothing there".
- **One rule, one home.** A rule in two layers moves to one, and the
  other asks for or receives the answer. A shared table of cases between
  two copies lowers drift but keeps the copy.
- **The bottom changes least.** A type every feature edits puts the most
  changed thing under everything, so each feature owns its data behind a
  small interface. Count commits per part, replay recent ones against a
  proposed layout to see how many still touch the core, and hold layers
  with an import linter in allow-list mode.
- **Hot files are split,** as parallel changes conflict there.
- **Code that only tests call is dead.** Run the unused-code check again
  without the tests. A concurrency test of code the product never calls
  proves nothing. One moved to the real path found a race.
- **Note what you rely on inside a dependency** where its updates are
  reviewed.
- **Keep what failed and what the user settled,** with numbers, where the
  next person looks, so neither returns. An accepted exception goes into
  the rule it breaks, with the reason.
- **Now and then, review the architecture against a checkout from weeks
  before.** Mark each finding new, grew, shrank or gone, check the map,
  and open only the few issues that help most.

## 9. Work that runs again

A product that runs its work again and again, a collection several
times a day, a sync, a job at every start, has time on its side. What
is big is done a bit at each run, never all at once.

- **Big work is spread over the runs.** A history, a backfill, a long
  list to check, an index to build: each run does the part that fits in
  its room, and the next run carries on where it stopped. The most
  useful part comes first, the newest or the biggest, so the work pays
  from the first run.
- **From the first run, at every run.** A part waits for no quiet
  moment, no turn of the day and no full set. Where the product runs
  several times a day, a part goes at each run, not once a day. Work
  rationed to take weeks, where the runs could finish it in a day, is
  as wrong as work done all at once.
- **The room is worked out, never a number of its own:** from how long
  a run usually takes, how much a source usually gives and what the
  machine offers, so it grows and shrinks with them. A fixed count is a
  guess that is wrong on the next machine. A cap on how much of an
  outside answer is read is no room but a safety bound, and stays, see
  the security skill.
- **Every run has a circuit breaker.** No part of a run reads, pays or
  takes far more than it usually does. On a burst it keeps the most
  useful part, leaves the rest, and the next run goes on as usual. A
  breaker that trips says so in the log, with what it left.
- **Progress is kept,** so a stop, a failure or a restart carries on
  rather than starts over. A part that failed goes last at the next
  run, so it never holds the rest back, and one that keeps failing or
  brings nothing new is not asked again at every run.
- **What is kept is added to, not built again.** A result made from
  everything so far, a list, an index, a sum, grows by what each run
  brings. Built again from scratch at each run, it costs more every day
  the product lives.
- **Whole at once only where the goal needs it whole:** an answer that
  comes in one piece, a ranking of everything one run found, a file of
  no use until it is complete. Even then it is read as seldom as its
  news allows and kept, a download resumes after a break, and the code
  says why at the place it is done.
- **One way to batch.** The room, the breaker and the kept progress are
  one primitive every kind of work goes through, section 8, not a scheme
  per source.
- **A slow first run is the sign.** "It takes a while the first time",
  a first run minutes longer than the next, a whole history fetched
  before anything shows: each is a design to change, not a cost to
  accept.
- **It needs no asking.** Batching is the default design. The user is
  asked only where the goal itself is in question.

## 10. The next round

Fixing what people meet keeps a product as good as it is. It gets better
when somebody asks a bigger question on purpose: what is badly wrong
here, what would make this ten times better, what are we missing. **A
round** is one such question, asked, answered with evidence, and followed
until it is known whether it helped.

**The prompts are in [prompts.md](prompts.md),** one for each angle,
ready to copy. **How to pick one, run it and answer it is in
[rounds.md](rounds.md),** read before starting or answering a round. In
short:

- **Every angle finds what the others miss.** When a round brings little,
  change the angle, not the volume.
- **A prompt says** the goal for a person, the evidence to read, what
  counts as proof and where to stop.
- **Measure today before any idea,** and prove a fault by making it
  happen in a copy, with made-up data.
- **The answer is one ranked list** with one recommended. The user picks,
  and only the pick starts the work.
- **Ask later whether it helped, in use.** Merged is not better.

## 11. A product that gets better by itself

A product that chooses, finds, answers or writes with judgement should do
it better next month because it did it this month. **How is in
[learning.md](learning.md),** read before changing how it does any of
that. In short:

- **Foundational or tuning.** A change is foundational when the product's
  own work leaves something changed under the hood that the next run
  stands on: a point, a link, a kept fact, a count, a trained model.
  Another wording of a prompt is tuning, and never counts as making the
  product better.
- **The order:** it gets better by itself, then by being used as always,
  then by the user being asked, and last by somebody tuning it. The user's
  guidance and use are what is to be saved.
- **A loop is whole or it is nothing:** a signal, a grade that is not the
  product's own guess, what changes, what the next run does differently, a
  gate where it replaces a choice that works, and a gauge with a brake.
- **Ways compete inside the product,** so it learns which way of learning
  works.
- **An experiment until it held** on fresh cases, in the product, against
  a line written down before.

## 12. Rules that hold

- **A rule lives where the gate reads it:** the checklist that decides
  ready, the work's template, or best, a check. One kept in a memory, a
  brief or an unchecked doc is skipped.
- **A written rule that is still broken becomes a check,** not louder
  words.
- **Numbers hold better than qualities.** Agents keep a 30-word limit and
  drift on "short".

## 13. Where other advice says otherwise

| Common advice | Why not | Instead |
| --- | --- | --- |
| log every risk a review finds | it buries what people meet | log what someone can meet, section 5 |
| fix the bug where it showed | the cause returns on other paths | the cause, on every path, section 2 |
| close the issue when the change lands | the likely gap may not be the cause | close only on a proven cause, section 2 |
| a defensive guard can only help | a test-hardware guard reached every user | no product workaround for a test-only failure, section 2 |
| priority by a home-made questionnaire | reworded every round | an established scheme, section 5 |
| track tasks in a file in the repository | every change conflicts on it | the issue tracker, section 5 |
| refactor later, ship now | later is mostly never | clean up in the same change, section 7 |
| fetch the whole history first, then keep it current | the first run holds everything up, and one failure starts it over | a bit at each run, the newest first, section 9 |
| improve in small steps only | small steps never question the design | a bold round now and then, its result built in small steps, section 10 |
| keep improving the prompt | the model knows no more after a thousand runs | something under it that grows, section 11 |
| a batch job once a day | a product that runs all day waits a day for nothing | a part at every run, from the first, section 9 |

## Before saying done

1. The work named its evidence and what gets better.
2. It removed a cause, or says it works on the issue and leaves it open.
3. A recurring cause is one problem with its incidents under it.
4. Nothing it added is a second home for a rule or for state.
5. It leaves fewer open issues than it found, and nothing behind.
6. The docs, drawings and architecture still say what the code does.
7. Work that runs again does a bit at each run, within its room and its
   breaker, and keeps what it did.
8. A round ends with the list at the end of [rounds.md](rounds.md).
9. A change to how the product chooses, finds, answers or writes ends
   with the list at the end of [learning.md](learning.md).
