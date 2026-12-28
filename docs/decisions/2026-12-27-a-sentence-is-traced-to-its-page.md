# A sentence is traced to its page

27 December 2026.

## The problem

The user asked how wrong facts are "addressed in principle and how the app can
learn that, because we are not going to tinker with prompts alone".

Research keeps single sentences. "The operation targeted DevOps personnel, using
malicious coding assignments" does not say whose operation it was, and nothing
kept beside it did. In a story on one group of hackers, 12 of 30 facts came from
two pages that never name it, since they tell of another group. Two of its four
drafts gave the other group's coding assignments to the first, and the fact check
was 100 % sure of it.

Both pages came in because they name the FBI, which the headline names too. A page
counts as about a story when it names one of those, and that is right for finding
pages.

## Five simulations

### 1. Who may know about whom: the page is asked who did it

A bridge's name is left out of its sentence, and the model fills it in from the
page alone. Go compares the two names.

- Layers: `internal/stories` words the ask, `internal/research` asks it.
- What moves: one more ask for each bridge.
- Next changes: the drafts and the sides need an ask each.
- Cost: tried on 7 bridges. It found one wrong one, and called two right ones wrong,
  "The Bank of Korea" for South Korea.

### 2. What changes together: every reader of a fact is told whom its page leaves out

A line over the facts, "From a page that never names FaceStealer:".

- Layers: the list of facts of the drafts, the bridges and both fact checks.
- What moves: a line in every ask.
- Next changes: none.
- Cost: built and tried. The check stayed 98 to 100 % sure of the false sentences.
  With the page's title in the line as well it fell to 17 %, in one run, which is
  luck with words and nothing to build on.

### 3. What runs together: the check never sees such pages

The facts of a page that never names the story's one are taken out of what the
check reads, so a sentence that rests on them has nothing under it.

- Layers: the fact check alone.
- What moves: a second ask for each story with such a page, 36 of 62.
- Next changes: none.
- Cost: tried on 3 stories. It found what no source says in two, and was still 97 to 99 %
  sure that the first group used coding assignments, though no word it could read spoke
  of one.

### 4. What a test has to build: no such page is read

A page has to name all a story is about.

- Layers: `state.aboutStory` alone.
- What moves: what research finds.
- Next changes: a page dropped is gone.
- Cost: a quarter of the facts, most of them right ones: what the Treasury decided
  in a story on the OCC.

### 5. Where state lives and how long: the fact keeps whom its page leaves out, and Go counts words

Go reads the whole page once, as it comes in, and the fact keeps which of the two
names the story is most about are not on it. Go then traces a finished sentence:
does it name one of them, and tell of it what stands on such a page alone?

- Layers: `internal/research` notes it, the store keeps it, `internal/stories`
  traces.
- What moves: one field, `Fact.Unnamed`, and no ask.
- Next changes: whoever writes a sentence from the facts asks `Lent.In`.
- Cost: a sentence worded with nothing of the page's own words passes.

## What converges

- **Go can say for sure what the model has to guess**, in 4 and 5: whether a name is
  on a page, and whether a word is.
- **Nothing is thrown away before it is written**, in 1, 2 and 5. Most such facts are
  good background, and stay for the sentences that give them to nobody wrong.
- **The model is no judge of this**, by 2 and 3.

## The decision

The fifth.

```
internal/research/   neverNamed reads the page, subject.missing holds it to the names
internal/store/      Fact.Unnamed
internal/stories/    Lent traces a sentence to its page
```

- **The names are the two the story's items write most**, of those its headline
  names. A headline names a venue or a partner thanked too. A name and its parts are
  one, so a page that says Buterin names Vitalik Buterin.
- **Three words from one fact and nowhere else** make a sentence that fact's. The
  items, the note, the pages it links to and every fact of a page that names the
  one are elsewhere.
- **It goes before the model is asked**, as a day given to the wrong one does, see
  `Paged`. First it went the way of a sentence the check doubts, and stayed on the card
  whenever the mending could not be used or did not come. No mending puts one back.
- **A draft whose headline is one, or that has nothing else, goes whole** while
  another is left. The last one stays and is told in the line of research. It is never
  red by this, since a right one in red confuses.
- **A story researched before this learns it from the pages kept of it** when Research
  is pressed again, since no run reads a page twice. What is kept is what the model was
  shown of a page, about its first 3,000 letters. Not known is kept apart from names
  everybody, and is no reason to doubt.

## What it gave

Replayed with the app's own code on the 157 stories the user's app kept from 10 to 27
December, 3,954 sentences and bridges. Of 3,496 facts 2,063 had their page kept, and only
those can be found out. One reader judged what was found. A page read from now on is read
whole, so a name far down in it counts, and a few of these would then not be found.

| | Found | Wrong | Not wrong |
| --- | ---: | ---: | ---: |
| 23 to 27 December, 62 stories, which the three words were chosen on | 9 | 7 | 2 |
| 10 to 22 December, 95 stories | 3 | 3 | 0 |

The seven are the coding assignments, three times, and four times the reason another
proposal gives for itself, told as the Swarm Meeting Protocol's. The three are what
the Swarm Entropy Framework does, in one story on Swarm, the storage network, so they say
little about how often it is wrong. The two are bridges and are lost: why the CLARITY Act
failed, in a story on who brings a part of it back, and what passive liquidity earns, in
one on Titan Builder. That is its cost, a right sentence that names both sides goes too.

It asks the model nothing. Tracing the drafts of a story with 60 facts took under a
millisecond, reading a page of 50 kB for the names 6 ms, both in a cloud session.

## What follows

- **It is a guard, and learns nothing.** It says whom a fact is not about. The cause is
  that a fact does not say whom it is about. A fact that keeps the name its page gives,
  held to the page by Go, would treat that, and could be kept under that name for every
  later story on it. That is how the app can learn from its own reading without the user's
  notes, and it was not tried here.
- **Without that, its own mistakes come back.** Research reads the app's own briefs, and
  one of the two pages was the brief of six days before.
- **It does not see a page that names both** and tells of the other one, a sentence that
  calls the story's one "the group", or one with nothing of the page's own words.
- It was wrong if right sentences go from drafts because their page calls the story's
  one by another name. The log counts what it finds, `lent`.
