---
name: improvement
description: How to make a product dramatically better in rounds, in any project, with a library of prompts to start a round from. Hunting for what is wrong, ambitious goals, one question about the purpose, mapping what feeds what, comparing with something stronger, speed, better inputs, less work for the user, and checking later whether it helped. Read it when the user asks what is wrong, what could be much better or what to do next, when they want a prompt for such a round, and before answering one.
---

# Improvement

A product gets better in two ways. Somebody meets a problem and it is
fixed, which the maintenance skill covers. Or somebody steps back and asks
a bigger question: what is badly wrong here, what would make this ten
times better, what are we missing. This skill is the second way.

**The user** is the person the agent works for, who decides what happens.
**A round** is one such question, asked, answered with evidence, and
followed until it is known whether it helped.

**The prompts are in [prompts.md](prompts.md),** one for each angle, in
the user's voice, ready to copy and fill in. The angles are a user's real
asks. The wording is not: their project was taken out, and what the
rounds taught was put in, so it is itself untried. Take it as a start.
The angle matters more than the words.

## 1. Pick the angle

Every angle finds what the others miss. A hunt for mistakes never finds a
missing idea, and a list of goals never finds a race. Start from what the
user feels:

| What the user feels | The angle |
| --- | --- |
| something in here must be badly wrong | [Hunt the worst mistakes](prompts.md#hunt-the-worst-mistakes) |
| many things annoy me, and I cannot sort them | [Untangle what does not work](prompts.md#untangle-what-does-not-work) |
| I keep correcting the same things | [Learn from my corrections](prompts.md#learn-from-my-corrections) |
| this keeps happening | [A fluke, or us](prompts.md#a-fluke-or-us) |
| it works, and it is not great | [Ambitious goals](prompts.md#ambitious-goals) |
| are we doing what this is for | [The one question](prompts.md#the-one-question) |
| this part is not good enough to trust | [One part, dramatically better](prompts.md#one-part-dramatically-better) |
| the idea is right, but how do we build it | [Let designs compete](prompts.md#let-designs-compete) |
| I would know it when I saw it | [Show me how it could look](prompts.md#show-me-how-it-could-look) |
| it grew, and nobody designed it | [Design it again](prompts.md#design-it-again) |
| I have lost sight of how it all fits | [Map what feeds what](prompts.md#map-what-feeds-what) |
| what we learn here is lost there | [Close a loop](prompts.md#close-a-loop) |
| somebody else does this better | [Compare with something stronger](prompts.md#compare-with-something-stronger) |
| we polish what we have, and it is not enough | [Better inputs](prompts.md#better-inputs) |
| I do this by hand every day | [Take my work away](prompts.md#take-my-work-away) |
| it is slow | [Dramatically faster](prompts.md#dramatically-faster) and [From first principles](prompts.md#from-first-principles) |
| it behaves differently on every screen | [The same everywhere](prompts.md#the-same-everywhere) |
| nobody knows about it | [Grow it](prompts.md#grow-it) |
| the list of open work is a pile | [Is it still true](prompts.md#is-it-still-true) and [Work it off side by side](prompts.md#work-it-off-side-by-side) |
| which of all this brings us closer | [What moves the needle](prompts.md#what-moves-the-needle) |
| another project learned something | [Does this hold here](prompts.md#does-this-hold-here) |
| did any of this help | [Did it work](prompts.md#did-it-work) |
| we should have known this before | [Turn it into a rule](prompts.md#turn-it-into-a-rule) |

- **Change the angle, not the volume.** When a round brings little,
  asking the same thing again more loudly brings little again.
- **Repeat a hunt when the code has moved,** with another list of faults
  to look for. The second one can bring as much as the first.
- **Suggest an angle nobody has used** when the user asks what is next.
  The last section of the prompts has some.

## 2. What a strong prompt says

A short prompt works when the agent can find the rest. These eight parts
are what it otherwise guesses, and each wrong guess costs a round:

| Part | Weak | Strong |
| --- | --- | --- |
| **The goal,** for a person | make search better | a person finds the order they mean on the first try |
| **The area,** and who takes it | the app | one agent for the interface, one for the server, one for the build |
| **The kinds of thing to look for** | mistakes | unsupported assumptions, ideas built the wrong way, deadlocks, waste |
| **The evidence to read** | have a look | the last three reports, my notes in them, the log, what I changed by hand |
| **What is known already** | nothing | what was tried, what is being worked on, what was ruled out |
| **What counts as proof** | make sure | made to happen, or measured on real past data |
| **What comes back** | tell me | a ranked list, the three worst first, and what is not worth fixing with why |
| **Where to stop** | nothing | change nothing yet, I pick, or fix the three worst and log the rest |

- **"Dramatically" is worth saying.** It gives the agent leave to question
  the design instead of tuning it. Say with it what would count, or tuning
  comes back under a bigger name.
- **Kinds of fault beat "find bugs".** A list of kinds sends the agent
  through the code once for each.
- **Say when only an answer is wanted.** Without a stopping place, a
  question comes back as a finished change nobody asked for.
- **Ask for the list of what is fine.** It shows what was looked at, and
  the next round does not look there again.
- **An agent helping with a prompt fills in what it can find itself** and
  asks the user only for the goal, when it is not clear.

## 3. Run the round

- **Read what is known first:** the records of earlier rounds, the open
  issues, the open pull requests, the user's own words. An idea that was
  rejected comes back only with new evidence, and says so.
- **Measure today before any idea.** How often is it right now, how long
  does it take now, on real past data, counted by hand where nothing
  counts it. A cause everybody believed in is often not the cause: what
  looks like a missing input may be an input the product had and buried.
- **Prove a fault by making it happen, in a copy:** a throwaway test, a
  replay, a command and its output, with made-up data and keys, never on
  the product people are using. What was only read is listed apart, as
  suspected, and what turned out fine is listed as fine.
- **Judge by the user's own past choices** where there are any. What they
  kept, dropped and rewrote is the best measure of quality a project has.
- **Bold ideas, sober claims.** Mark every number as measured, counted or
  estimated, with how many cases stand behind it.
- **Split by area, not by task,** when several agents take a round. Each
  gets one area, the same goal and the same form of answer, so the lists
  can be ranked as one. Agents changing code at once keep to files the
  others do not touch.
- **Let designs compete on real cases** when the choice is hard to undo:
  the candidates the maintenance skill asks for, run on the same cases,
  then scored by an agent that made none of them.

## 4. The answer

- **The finding first, in a sentence the user can check.** "It had 23 of
  the 24, and showed 14" says more than a page about approach.
- **One ranked list,** the biggest effect for the people using the
  product first, each with its evidence, its cost and what it would
  change on screen.
- **Say how an idea works in steps, with real examples from the product:**
  what runs, when, what comes out, how it gets better. A menu of
  strategies with abstract names cannot be decided on.
- **Recommend one, and say why.** The rest are there to compare it with.
- **Say what gets worse:** slower, more expensive, more to look at.
- **Stop where the prompt said to stop.** A round that asked for a list
  changes no code. The user picks, and the pick starts the work, the way
  the pull-requests skill says.
- **What is worth fixing and not picked is logged,** in the way the
  maintenance skill asks, so the round is not run twice for it.
- **A security hole that is not fixed yet never goes into a public
  issue,** where it tells everyone how to use it. It goes to the user or
  into a private report.

## 5. After the round

- **Ask whether it helped, in use.** The same measure as in section 3, on
  data from after the change. Merged is not better.
- **When rounds change nothing the user can notice,** the maintenance
  skill says when to stop. Then ask whether this way could ever reach the
  goal, even done perfectly. If not, start from the goal with another.
- **Keep a record of the round** where the project keeps its decisions:
  the question, what was measured, what was picked, what was tried and
  did not work, what is only suspected. The failures save the most time.
- **Turn what holds in general into a rule,** in a skill or the project's
  instructions, and what only holds here into its docs.
- **Keep a prompt that worked.** Take the project out of it and add it to
  [prompts.md](prompts.md) under its angle, or as a new one.

## 6. Where other advice says otherwise

| Common advice | Why not | Instead |
| --- | --- | --- |
| improve in small steps only | small steps never question the design | a bold round now and then, its result built in small steps |
| the prompt says how to do it | the agent stops looking for a better way | the goal, the proof and the stopping place, section 2 |
| ask for as many ideas as possible | a long list is work for the user | a ranked list with one recommended, section 4 |
| the agent that had the idea judges it | it defends it | an agent that did none of it scores it, section 3 |
| done when it is merged | nobody knows whether it helped | measured in use, section 5 |

## Before saying a round is done

1. The question was answered, not one next to it.
2. Today was measured before anything was proposed.
3. Every finding was made to happen or is marked as suspected.
4. The list is ranked, with one recommendation and what it costs.
5. What was ruled out, and what is fine, is written down.
6. Nothing was changed that the prompt did not ask for.
7. It is said when and how it will be known whether it helped.
