# Prompts to start a round

Each is one angle on "make this better", see [rounds.md](rounds.md) for how
to pick one, run it and answer it. They are written the way a user would
say them, so "I" and "me" are the user.

Copy one, fill in what stands in `<angle brackets>` and strike what does
not fit. A shorter version often does, as long as the goal, the proof and
the stopping place stay in it.

This closing fits under every prompt that asks for an answer. A prompt
that ends in work says so, so leave the last line off there, or put it in
to get the list first:

```text
First read what earlier rounds found, what is open and what is being
worked on, and do not repeat it. Tell me what you measured, what you only
suspect, and what you looked at and found fine. Rank the result by what it
changes for the people using the product, and recommend one place to
start.

<Change nothing yet, I pick.>
```

## Finding what is wrong

### Hunt the worst mistakes

When things mostly work, and you suspect the code hides something bad.

```text
Go on a hunt for the most serious mistakes in this project. There are
probably places where we do something dramatically wrong and nobody has
noticed. Look for:
- what is supposed to happen and provably does not
- assumptions nothing supports
- good ideas that were built the wrong way
- security holes, lost or damaged data, work done or paid for twice
- deadlocks, races, things that never recover without a restart
- flawed algorithms, bottlenecks, and parts that contradict each other

Start one agent for each area: <the interface, the server, the build and
everything around it>. Prove each finding by making it happen, in a copy.
Give me one ranked list over all areas.

<Fix the three worst and log an issue for every other one worth fixing.>
Tell only me about a security hole that is not fixed yet. List what is
not worth fixing too, and explain why it is not a problem.
```

- **Comes back:** a ranked list where each fault has its proof, what a
  person would notice, and its size, then the suspected, then the fine.
- **Learned:** "supposed to do, and provably does not" is the sentence
  that keeps opinions out. Scan first and pick across all areas, or each
  agent fixes the worst of its own while a worse one waits elsewhere.

### Untangle what does not work

When the list in your head is long, mixed and partly a feeling.

```text
These things do not work well at the moment: <everything, in any order, as
it comes to mind, with what I expected instead>.

Untangle this. Make a list, find out for each why it is that way, and
tell me which share a cause. Then work out what to do first. Do not write
code yet. Let us settle the priorities.
```

- **Comes back:** the causes, fewer than the complaints, the order, and
  what turns out to be impossible, said at once.
- **Learned:** say what you had expected. Some entries are ideas that
  were built differently from how you meant them, which no test finds.

### Learn from my corrections

When the product makes something and you keep fixing it by hand.

```text
Look at everything I corrected in <the last reports>: the notes where I
said what was wrong, and every place where I changed <what the product
made>, next to what it had made. What are the few causes behind most of my
corrections? Rank them by how many each explains. Then tell me how each
can be fixed at its cause, so that I correct less next time.
```

- **Comes back:** a count for each cause, two or three examples in the
  user's own words, and the place where it starts.
- **Learned:** an edit says more than a note, since it shows what better
  looks like. Look for rules of the product that forbid what the user
  keeps adding. Look also for a correction that never arrived where the
  work is done.

### A fluke, or us

When something fails for the third time and was fixed twice.

```text
<This> keeps happening, and every time we talk about it nobody seems to
be able to work out why. Go through every time it happened. Were these
flukes, or are we doing something wrong? If it is us, tell me the one
thing that has to change so that it stops, and how we would know.
```

- **Comes back:** each case with its cause, how many share it, and one
  change, or the evidence that they really are unrelated.
- **Learned:** counting all cases beats explaining the last one. The
  cause can be a habit or a rule of the project, not a line of code.

## Aiming higher

### Ambitious goals

When nothing is broken, and the product should become something more.

```text
Suggest ambitious goals or changes that would make this product
dramatically better at <what it is for, in two or three aims>. Think
bigger than the open issues. For each, tell me what a person would notice,
what stands in the way today, how we would measure that we got there, and
the first step we could take this week.
```

- **Comes back:** few goals, about five, each with a number for today.
- **Learned:** name the aims. "Better" alone brings features, while an
  aim like "a source people can rely on" brings a direction.

### The one question

When there is much going on, and you want to know whether it leads
anywhere.

```text
Research one question: what do we have to do for <the product> to most
reliably and most conveniently <do the one thing it exists for>?

Do not start from our code. Start from what really happened <on the last
days>, taken from outside, and check how much of it we got right, what we
missed, what we got wrong, and at which step each was lost.
```

- **Comes back:** a count against the outside truth, and the step where
  each miss was lost.
- **Learned:** the outside truth is the point. Without it, the answer is
  what everybody believed already. It often moves the work to another
  step than the one being worked on.

### One part, dramatically better

When one part holds everything back.

```text
I need somebody working on making <the part> dramatically better. It has
to become good enough to <run without me>, and today it is not: <what I
still have to do myself>. Consider everything: the architecture, the
mechanisms, the algorithms, how efficient it is, and whether it should
work this way at all. Take in the work already done and the work going on
right now. Be creative.
```

- **Comes back:** how good it is today on real cases, what holds it back,
  and ranked ways forward tried on those cases.
- **Learned:** give the bar it has to pass, like running without you. Ask
  for quality and speed in separate rounds, since each hides the other's
  losses.

### Let designs compete

When the analysis is right and the solution is not clear.

```text
The analysis sounds right. The question is how to build it. Write a spec
and stress test it from different angles. Work out several designs, each
from a principle of its own, and let them compete on <our real cases>
until they converge on the best one. Have an agent that made none of them
try to break the winner. Then show me the one design, what the others
taught it, and what was thrown out and why.
```

- **Comes back:** one design, the scores, and ideas that sounded good and
  lost.
- **Learned:** run it on real cases, not only on argument. The favourite
  may lose there. Keep the losers in the record.

### Show me how it could look

When it is about something you see, and you decide by looking.

```text
<This on the screen> bothers me: <what I notice, and what I am trying to
do when I notice it>. It must not cost <room, calm, speed, what people
know already>. Show me several ways this could look, each from another
idea, drawn inside our real screen with real content. Say which one you
would take and why. Build nothing yet, I pick.
```

- **Comes back:** variants one after the other, one to a page, with the
  recommended one marked.
- **Learned:** each variant has to look different, not be the same
  picture with other words under it. Name what must not get worse, or the
  prettiest one takes the room. For something that moves or is dragged,
  ask for one you can try.

### Design it again

When a part grew by additions and nobody ever designed it whole.

```text
<This part> grew historically. We kept adding to it and never took a step
back to design it for how it should work. Take that step now. Forget what
is there, look at what people do with it every day, and propose how it
should ideally work. Then compare that with what we have, and show me the
way from one to the other. Show me the proposal before you change
anything.
```

- **Comes back:** the whole set at once, every name, key or step, and
  what changes for somebody used to the old one.
- **Learned:** good for names, shortcuts, menus, settings and folders,
  where each addition was right and the sum is not.

## Seeing the whole

### Map what feeds what

When you no longer know how the parts work together.

```text
Draw a map of the parts and mechanisms of this product and how each one
feeds into the others, from the code as it is, not from the docs. I mean
<the parts I know>, and everything I missed or have no good insight into.
For each link, show how well it does its job, with a number where there is
one. Show me what works, which links are weak and which are missing. Where
do we have a flywheel, where one part makes the next better? Which
feedback loops are not there at all?
```

- **Comes back:** a picture with every link rated, the loops marked, and
  the missing links ranked by what closing each would bring.
- **Learned:** "everything I missed" is worth as much as the list. Count
  what really passed along each link, since a link that exists in the
  code may carry nothing. Not every missing link should be closed, so the
  user picks.

### Close a loop

When one part finds out something another part needs.

```text
<This part> regularly finds out that <something is missing or went
wrong>, and then that is lost. Can we feed it into <that part>, so that
the one makes the other better and it keeps turning? How would that work,
step by step, what would it cost, and how would we see that it turns?
```

- **Comes back:** the steps, a limit on what the loop may spend, and a
  number that shows whether it brings anything.
- **Learned:** a loop needs a brake and a gauge from its first day.

### Better by being used

When the product works every day and is no better for it.

```text
<This part> does its work every day, and it is as good as on the first.
Work out how it gets better by itself, only by being used. If that does
not work, by what I do anyway. Only then by asking me something, and as
little as possible.

Rewording prompts does not count, and neither does putting my answers in
as examples. Something under the hood has to change: <points, links, kept
facts, counts, a trained model>. For every idea tell me technically what
changes, who says whether it was right, and what the next run does
differently, with a real example of ours. Say what was tried before and
failed. Then build the smallest one where I can try it, and write down
before the first run what would show that it does not learn.
```

- **Comes back:** for each part what grows today and what stands still,
  and one loop to try, with the line it has to pass.
- **Learned:** first ideas are menus of names. Ask how it works until each
  step has an example. What an agent marked itself is a hint, so let the
  product prove it in use. See [learning.md](learning.md).

### Compare with something stronger

When you do not know how good the product could be.

```text
Do <the product's job> yourself, once, as well as you possibly can, for
<a real case>. Then compare it with what the product did for the same
case. Where are the differences, and why? From those, tell me how to
improve the product.
```

- **Comes back:** both results side by side, and for each difference
  whether the product could close it, and how.
- **Learned:** a stronger agent, a careful person, a rival product or a
  past result the user loved all serve. Do the job before looking at the
  product's answer, or its answer sets the bar.

### Better inputs

When everything after the first step keeps being tuned.

```text
We keep making better use of what we already have. My question is another
one: are we getting the right things in at all? Find more and better
<sources, data, examples>, that we do not have today. Test each on real
cases before you suggest it. And tell me what comes in today that has
never been of use.
```

- **Comes back:** tested additions, removals, and a count of what each
  input of today has brought.
- **Learned:** say plainly that handling the inputs better is not the
  ask, or that is what comes back. Then ask the opposite once too:
  whether the good things are there already and get lost.

## Less work, less waiting

### Take my work away

When your own routine has become part of the product.

```text
This is what I do by hand every day: <the steps, honestly, with the silly
ones>. How can this be as easy as possible? Give me the quickest way we
can have now. And then again: how can the product do it by itself, so that
in a perfect world I would not have to do it at all?
```

- **Comes back:** two answers, a shortcut soon and the end of the task
  later, and what the product must learn in between.
- **Learned:** describe the routine rather than the feature you imagine.
  The shortcut's own data then teaches the full solution.

### Dramatically faster

When people wait.

```text
Make this product dramatically faster. Consider every layer: <the steps a
person waits on>. Maybe things can be reworked, paths shortened, work
skipped, kept, done earlier or done side by side. Measure first where the
time goes. Make a list of the five worst offenders and an issue for
everything else you meet on the way. Then fix those five one after
another, measuring each before and after.
```

- **Comes back:** where a person's wait goes in seconds, the five, and
  what each fix brought.
- **Learned:** measure on the user's own machine, from its logs, since
  theirs is the wait that counts. Check the logs again after each fix.
  Look first for work that nobody needed.

### From first principles

When something is slow and every explanation is a chain of reasons.

```text
Why is <this> so slow? There are so many steps in a row. Forget how it
works today. What has to happen, at the very least, for <the result>, and
how long would only that take? What is all the rest for? Tell me what we
would have to do to get there. If this way can never be fast, what would
be another way beside it?
```

- **Comes back:** the shortest time possible, each step above it with its
  reason, and which reasons no longer hold.
- **Learned:** a second, shorter way for the common case can beat more
  tuning of the long one.

### The same everywhere

When one place got it right and the others did not.

```text
<This place> does it right: <what it does>. Find every other place in the
product that should do the same and does not, and close the gap. Do it by
sharing one thing, not by copying it. Tell me which places you checked and
which you left alone on purpose.
```

- **Comes back:** the full list of places, each changed or left with a
  reason, and one shared part.
- **Learned:** one report of an inconsistency usually stands for several.
  Ask for all of them at once.

## Reaching people

### Grow it

When the product is good and few people know.

```text
How does <the product> reach many more people? What makes a thing like
this spread on <the channels>, what are the moving parts, which of them
can we improve and which can we automate without annoying anybody? How
could it pay for itself? Check today's rules and prices of each channel,
and tell me what you could not check.
```

- **Comes back:** ranked steps with their cost, the rules that forbid
  the tempting ones, and one to try first.
- **Learned:** rules and prices of other companies change by the month,
  so an answer from memory is worthless here.

## Keeping it moving

### Is it still true

When there are more open issues than anyone reads.

```text
Go through the open issues. Which are still relevant, which are solved
already, which were never a problem? Close what is done, correct what has
changed and say what is left to do. Then show me the overview first: what
is worth doing soon, what is bigger, what can go. Do not start working on
any of them.
```

- **Comes back:** a short grouped list, then the single questions.
- **Learned:** the last sentence matters. A look over the list is not a
  go to work it off.

### What moves the needle

When you want to work on something and the list does not say on what.

```text
Read all open issues and tell me which <three> bring us closest to <one
aim>. For each, what would a person notice once it is done? Say too what
would bring us closer and is not on the list at all.
```

- **Comes back:** a pick with reasons, and the gaps in the list.
- **Learned:** name one aim. A priority says how bad a thing is, not
  where it leads. What is missing from the list can be the better half.

### Work it off side by side

When the list is good and it is time to shrink it.

```text
Start <three> agents. Each takes <three> issues labelled <bugs,
performance, reliability, tests>, the <most important, oldest> that nobody
is working on. Make sure they do not get in each other's way. Each hands
over one pull request with all of its issues in it.
```

- **Comes back:** as many pull requests as agents, each tested and
  reviewed.
- **Learned:** split by the part of the code the issues touch, so two
  agents never change the same file.

### Did it work

When a lot was changed, and nobody looked back.

```text
Here are <the logs and reports> from after the last changes. Everybody
whose work is waiting to be judged: check whether it did what it was
supposed to do, with the numbers from before next to the numbers from
now. Tell me what helped, what did nothing and what made something else
worse. Take out what did nothing.
```

- **Comes back:** a verdict for each change, not a summary.
- **Learned:** easy to skip, since everything looks done. It is where an
  approach that cannot work shows itself.

### Does this hold here

When another project, or its agent, found something out.

```text
An agent in another project came to this verdict: <the verdict>. Check
whether it is right, and whether it holds for us too. If it does, show me
where we have the same problem and what we should do about it. If it does
not, tell me why.
```

- **Comes back:** the verdict confirmed or refuted from this project's
  own code and runs, then the places it touches.
- **Learned:** treat it as a claim, not an order. What was right there
  can rest on something that is different here.

### Turn it into a rule

When the same thing had to be explained twice.

```text
We talked about <this principle> several times. Find every place where I
explained it or where it was missed, and work out the general idea behind
it. Write it down where every agent reads it before it can go wrong again,
in words that hold for any project, with where the idea stops. Then tell
me where we break it today.
```

- **Comes back:** a rule in a few lines, its limits, and today's
  violations as a list to pick from.
- **Learned:** ask for where it stops. A rule without its limit gets
  applied to everything.

## Not tried yet

The angles above come from real rounds. These fill gaps between them and
are suggestions nobody has run. Move one up, with what was learned, once
it has brought something.

### Take something out

```text
What could we remove? Find the features, settings, steps and code that
nobody used in <the last weeks> or that cost more than they bring. For
each, tell me what a person would miss. I want this product to be better
because there is less of it.
```

### The first ten minutes

```text
Forget everything you know about this product. You are somebody who has
just heard of it. Go from nothing to the first useful result, and write
down every moment you had to guess, wait, look something up or trust us
without a reason. Fix nothing. Show me the list in the order it happened.
```

### Break it on purpose

```text
In a copy, with made-up data and keys and never on the one people use,
pull out one thing at a time while it is working: the network, the disk
space, a key, an outside service, the power. What does a person see each
time, what is lost, and does it come back by itself? Rank what
you find by how bad the day would be.
```

### It failed, tell me why

```text
It is a year from now, and this product has failed. Write the story of
how it happened, five times, with five different causes. Which of them has
already begun? What is the cheapest thing we could do this week against
each?
```

### If they were gone tomorrow

```text
List everything we depend on that belongs to somebody else: services,
models, libraries, accounts, prices, permissions. For each: what stops if
it is gone tomorrow, how likely is that, and what would we do on that day?
Prepare only for the ones that would end us.
```

### What does one cost

```text
Work out what one <result> costs us, in money, in computing and in my own
minutes. Where does most of it go, and which part of that does nobody
notice? Bring it to half without anybody seeing a difference.
```
