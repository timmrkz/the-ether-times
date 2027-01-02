# Changing the interface of this app

The interface is TypeScript and Svelte in `frontend/`, run in a webview by
Wails: WebKit on a Mac and on Linux, Chromium on Windows. A cloud session
cannot open the app, so only the user can look at it. This page is where
the [interface skill](../.claude/skills/interface/SKILL.md) meets this
repository: the harness, the bench, and what went wrong in the video app
this one began as, each a round of the user's testing that still holds
here. How the tests of the interface run is in [TESTING.md](TESTING.md).

## The interface skill in this project

| The skill says | Here it is |
| --- | --- |
| a harness that renders the real interface | the preview, `frontend/preview/`, see [The harness](#the-harness) |
| the real back end, where it can be reached | not yet: the bridge was left out of the port and comes back with the walks, see [TESTING.md](TESTING.md#the-walks-to-come-back) |
| the stub and its modes | `frontend/preview/wails-stub.ts`, see [The modes](#the-modes) |
| a bench page for a shared component | `make motion`, see [The motion bench](#the-motion-bench) |
| a test of the boundary typed on one side | `cmd/ethertimes-app/bindings_test.go` and `cmd/ethertimes-app/channel_test.go` |
| one component for each mark of work in hand | `Rule.svelte`, `Count.svelte` and `RunDown.svelte`, and on Today's rows `Mark.svelte`, whose strokes are the rule's |
| one list to pick from | `Pick.svelte` |
| one table of rows | `Table.svelte`, its columns and their order in `lib/table.ts` |
| one player of a story's light | `LightPlay.svelte`, played by `lib/lightplay.svelte.ts`, on Light of Memory and in the Laboratory, and each space it draws is `Light.svelte` |
| one way to show the rows of one value | `ValuePill.svelte`, what it writes in the search in `lib/narrow.ts` |
| one field typed over in a row | `Typed.svelte`, what it saves in `lib/typed.ts` |
| one button that does one of two things | `Split.svelte` |
| one place for all the app works on | `AtWork.svelte`, what it says in `lib/working.ts` |
| one drag, of whatever is held and carried | `lib/drag.svelte.ts` |
| the type check and the unit tests | `make interface` |
| the rules of the layout | Interface rules in `CLAUDE.md` |

## The harness

`frontend/preview/` builds the interface against a fake Go side, which a
headless browser then opens.

```
npx vite build --config frontend/preview/vite.config.ts
```

Serve `frontend/preview/dist/` over http, with `/` answered by
`index.html`, open it in Playwright's Chromium or WebKit, and measure the
one thing the change is about. Wait on what the page shows, never with
`waitForTimeout`. A probe that hangs: run it with `DEBUG=pw:api`, and the
last wait Playwright prints is the one that hung.

`frontend/preview/dist/` is build output, never committed. Write one-off
probes outside the checkout.

### The modes

The query of the page tells the fake Go side what to pretend,
`frontend/preview/wails-stub.ts`:

| mode | what it pretends |
| --- | --- |
| *(none)* | a Mac with both models installed, no keys saved, the updates following main |
| `?mac` | the title bar of a Mac, 28 px with the window buttons, and `?full` the same in fullscreen |
| `?linux` | the app on Linux |
| `?keys` | every key saved, and X connected as @ethertimes |
| `?downloads` | a download of each model running, over three seconds |
| `?nohelper` | the language model here, its helper still to download |
| `?models` | a second language model here, not in use |
| `?setup` | what is still to be set up holds Collect, Find, Research and Write, as in the app. Otherwise nothing does, though the embedding and the reading model are not here |
| `?denied` | the clipboard refuses what it is given |
| `?deaf` | Dictate hears nothing, and `?ends` stops by itself once the sentences are said |
| `?makebuild` | a build made by make, which follows nothing until a channel is picked |
| `?prgone` | a build of a pull request that was merged since, and is not on the list any more |
| `?unbuilt` | a build to update to that is still being made, `?unbuilt=waiting` for a Mac at GitHub, `?unbuilt=late` for longer than usual |
| `?listfails` | the list of builds cannot be read |
| `?updatesoff` | updating turned off |
| `?canbuild` | a Mac with what a build needs, so the icon beside Check turns it over to Build on this Mac, and `?buildmode` that mode picked, a look building for a few seconds |
| `?openfew` | hardly any open question was answered lately, so the first card of Searches says how few are searched, `?openfirst` the first week of them alone and `?opennone` none searched yet. Otherwise there are eight |
| `?untimed` | Performance has nothing timed yet. Otherwise it shows a week worked out by Go, `frontend/preview/performance.json`, written again by `go test ./internal/timings -run Preview -update` |
| `?lost` | a source no Collect could read for days, and `?failing` research that failed twice, the first tiles of Overview on Performance |
| `?unsent` | no brief went out yet, so Briefs on Performance has none to count. Otherwise it shows ten made up ones counted by Go, `frontend/preview/briefs.json`, written again by `go test ./internal/quality -run Preview -update` |
| `?laboratory` | a build with a test of seven stories, one tried every quarter of a second. Otherwise the build has none and the Laboratory is not in the sidebar |
| `?laboratory=light` | the same test telling its stories by their light, in words made up |
| `?laboratory=hidden` | the same test hiding words in sentences of Wikinews |
| `?atwork` | two stories are researched and one waits, words are checked, the language model loads and a run of Find waits. `window.__working` sets what runs, and `?afterfind` has the run of Find after a Collect go |
| `?nosources` | no sources added yet. Otherwise Sources shows the sources under the table |
| `?nostories` | no brief yet on Today. Otherwise Today has eleven stories, of all three kinds: six in the brief, each with four drafts, and five in Rejected, and every act undoes from a stack |
| `?dropped` | the last Collect took three stories out of Queued, so they stand at its foot |
| `?failing` | the pane of every story of the brief says that a link of it does not work |
| `?sent` | Today shows a brief that went out, read only but for Queue and Reject on a story it did not send, and the time it went out opens the panel of where it is out, its page on Ghost first |
| `?substack` | Ghost is switched off and Substack on, so a copy of the email hands the brief over, and Publish marks the brief sent once the email was copied, with the post's page from the feed when `?onfeed` |
| `?xstopped` | with `?sent`, the brief's thread on X stopped at its fourth post, so the head of the preview says so, its panel holds that post in a field, and Publish offers Post the rest, which posts one post every 0.4 s |
| `?xwaits` | with `?sent`, the brief's thread on X never posted, so Publish offers Post the rest, which can be taken back for five seconds |
| `?nobriefs` | there is no brief before the one of the day. Otherwise two went out before it, which the arrows and the calendar of the date in the head of Today go to |

Without `?nosources`, Sources lists the mockup's eleven, the costliest X
account suggested for removal, two suggested sources, both found in the
briefs, one on probation, a wire, one retired and one paused,
and a dashboard, growthepie, whose Places opens its map with a place that
could not be read and parts of the site no reader reads. Collect reads
one every quarter of a second, then judges four stories. Find asks Exa where six stories started and
four sites, reads five found and suggests two.

A new argument of a Go call goes in `api.ts`, in whatever passes it down,
and in `wails-stub.ts`, or the harness cannot reach it.
`cmd/ethertimes-app/bindings_test.go` parses both sides and walks the
boundary, since a call with one argument too few was once found by hand
with every test green.

## The motion bench

`make motion` shows the Controls and motion artboard,
`docs/mockups/motion.py`, built from the app's own buttons and marks on
one page: the buttons in every state, the rule waiting and working, the
count, the run-down and the mark of a story on Today, with work landing as unevenly as the
artboard's own. It is built from `frontend/preview/motion/` by
`frontend/preview/motion.config.ts` with the app's own `app.css` and
components. For a probe:

```
npx vite build --config frontend/preview/motion.config.ts
```

A new mark, or a change to one, goes on that page in the same change.

## What happened before

Each of these cost at least one round of the user's testing in the video
app this one began as. The parts they were about are gone, the lessons
are not.

### Measuring

- Info marks that stepped as they faded in kept a still
  `getBoundingClientRect`, and the bug was wrongly called unreproducible.
  A screenshot's pixels, read back per row, showed it: every bar
  straddled two pixels.
- Three names reported the same right edge to the hundredth of a pixel,
  and the one too long for its box ended four pixels short on screen.

### Proving

- The raster shift that made the info marks step never reproduced in
  headless Chromium, and only the cause being gone could be proved.
- Twice in one session a fix looked proved, and reverting showed the
  harness had never produced the state.
- A probe passed against broken code until the stub was made as slow as
  the real Go side. A stub that answers at once hides every bug of order.

### Same kind, same look

- The head of a settings group and the head of a list share size and
  weight.
- A second copy of a mark of work in hand drifts from the first, and the
  user sees it at once. A place that shows work puts `Rule` in the
  button the work was started from, and `Count` on its numbers.
- What is done on the rule is the artboard's 22 % of the ink, `--done`,
  with a hard edge, full or not. It starts at the
  rule's head, `--rule-head`, a tenth of the way along and never inside
  a corner, so begun work shows at once. A 20 GB model one percent in
  was under a pixel of a Cancel button.
- Work that comes out of waiting does not jump from strokes to what is
  done. The strokes that waited run off to the right, then what is done
  slides in from nothing to where the work stands, never past it, then
  follows the work. A bounce past it read as going backwards.
  Changing straight over looked like a stutter to the user. See
  `leaving` in `lib/rule.ts`.
- A rule that is off waits for nothing. A run's button rests at -1,
  Collect and Find, and its run starts with its share known, so
  what is done slides in from the button's left edge at once. Taken for
  waiting, Collect showed strokes for the whole run, waiting for strokes
  to leave that were never drawn, found by the user. The same button
  goes back to -1 as its run ends, so a rule turned off keeps the last
  share it was given and what is done fades out with the line. See
  `follow` in `lib/rule.ts`.
- A run of several steps fills its rule once, from the start of the
  run to its end, and its line says which step it is on, Asking the sites,
  step 2 of 3. Each step takes the share of the time it took the last
  run, kept with how that run ended, `store.Took`, and an equal share
  before any run was timed. A rule that filled again for each step told
  the user how far one step was and never how long the whole run would
  take, and equal shares raced through reading and crawled through
  judging. See `wholeRun` in `lib/rule.ts`.
- The last step of a piece of work fills its rule and ends the work at
  once, so a button that reads its word from its state goes to its last
  word with its rule cut short. Publish did at four fifths, and Collect,
  Research, Write and Updates did where nobody saw it. Work in a button
  goes through `ButtonWork` in `lib/buttonwork.svelte.ts`, the one
  sequence there is: the work ends, the button keeps what it showed, what
  is done reaches the end, the strokes on their way run off to the right,
  the line fades, and only then the button says what comes next. Work
  stopped or failed ends from where it stands, and work whose length
  nobody knew has only its strokes to run off. A press of the button or its
  key does nothing until then, and a button that took a press while it
  worked is not disabled for it, since it would let go of the keyboard. With
  no rule on the page nothing would say it ended, so the work is over at
  once. `buttonwork.svelte.test.ts` fails on a rule that goes its own way.
- The end of the rule asks the browser what still moves,
  `getAnimations`, and goes on once that has ended. It waited for
  `transitionend` first, which never comes for a transition that had no way
  to go or was cut short, and then the button kept its word for good.
- A full rule once turned solid ink and slid off whole. It looked wrong to
  the user, and a full rule ends as every other does.
- An element taken off the page in the middle of a CSS transition gets
  `transitioncancel` after its component is gone. A handler that then reads the component's `$derived` state
  warns `derived_inert`. A handler reads plain copies of what it needs,
  kept up to date in an `$effect.pre`, see `Rule.svelte`.
- The rule comes and goes eased, never in one frame: the waiting strokes
  come in from the left and run out to the right, and the line fades in,
  and out once they are gone. A button that stays after its work holds its rule with
  `on`, so the rule runs out inside it, and a button that gives way to
  another takes its rule with it at once. Global Svelte transitions did
  this first, and a transition going out kept its whole button on screen
  beside the one that replaced it, Starting beside Cancel. Nothing in
  `Rule.svelte` may hold what holds it, and `lib/rule.test.ts` says so.
- An element with `tabindex` took focus on a click, and a
  `:focus-visible` ring stayed after the first arrow key. Probe by
  clicking, pressing a key, and listing what matches `:focus-visible`.
- Between the rail and the screen is `--gap`, and only the side on the
  app's own border is `--edge`.
- A row of the rail wears a dot in the corner of its icon while its page
  has work in hand or an outcome waiting, in the colour the page shows it
  in: the pulse for work running, `.dot.busy` in `app.css`, the accent
  for something ready, red for a failure. Updates has `updatesDot`, which
  its page wears too. Every other page pulses while the app works on
  something of it, from the press on, `inHand` in `lib/working.ts`, which
  puts together the runs Go tells of and what each page knows of its own. The dot
  on Settings also stands, red or amber, for the worst of what its rows warn
  about.
- What is still to be set up is worked out in one place,
  `cmd/ethertimes-app/setup.go`, and heard in `lib/setup.svelte.ts`. A row
  of Settings that warns, the dot on Settings and `Held.svelte`, which keeps
  Collect, Find, Research and Write from being pressed and says why, all
  read it there. `setup.test.ts` knows every warning drawn on Settings by
  its words and fails on a new one, until it is drawn from the setup and
  named there. Red is what the app does no work without, amber the rest, as the
  user asked on 30 December 2026. A field that was typed wrong is said at
  the field alone.
- In the open sidebar the ring of `AtWork.svelte` stands at the right end
  of the row in place of the pulse, and a click on it opens the panel of
  what that page works on. Nobody has to hit it on the rail, since the
  pointer that comes for the dot opens the sidebar. The sidebar stays open
  while the panel is, `hold` in `App.svelte`, and Escape closes both. How
  long the work of a page still takes is one number, `leftOf`, at the head of
  the panel and beside the ring, from what is usual for each kind of run,
  `timings.Usual`, or from what the Laboratory, a download or a build says of
  itself. What stops work there is its ring, `Mark.svelte` in a button. A row
  that leads nowhere is no button and is not lit. A new kind of run is a line in
  `runsSaid`, with the page it belongs to.
- New work is started with `startTimed` and a `job`,
  `cmd/ethertimes-app/working.go`, and then shows by itself. Work in a plain
  goroutine that does neither and asks no language model is seen nowhere,
  and no test fails, so whoever writes a `go` statement asks for it. Its wait
  in line is a step of its own, or a research that has just begun says 26
  minutes.
- A bare `<button>` gets a button's face, hover and press from `app.css`.
  One that is a row of a list takes the class `item` and brings its own
  hover, or a box stands inside the lit row, as the user found in the panel
  of `AtWork.svelte`.

### Against a real window

The title bar looked wrong for round after round of tuning, and was fixed
in one change once it was put next to Terminal. A traffic light 28 pixels
wide means a 2x shot:

| | down from the window top | in from its left |
| --- | --- | --- |
| ours | 26.0 pt | 26.0 pt |
| VS Code | 17.0 pt | 18.0 pt |
| Terminal | 16.0 pt | 16.0 pt |
| Chrome | 20.0 pt | 20.0 pt |

Six to ten points out both ways, on every window: the whole bug,
invisible until written down. The cause was `UseToolbar: true` inside
`MacTitleBarHiddenInset`: a toolbar makes the bar taller, and macOS
insets the buttons to centre them in it. `chrome_darwin.go` reads the
frame of `standardWindowButton:`, and the user asked how VS Code does
it, which ended it.

### WebKit

The app on a Mac is WebKit. A removed row's fill grew back under the
pointer for two rounds, as WebKit plays a paused animation on from its
timeline's last frame and Chromium from now. A probe of anything that
moves runs in Playwright's WebKit too.

WebKit draws no highlight of the page, `CSS.highlights`, on words that
cannot be selected, and Chromium does. `#app` says none can be, so the
drafts not picked showed no tag in blue, no unstated number in red and no
wash of a polish in WebKitGTK 2.52, with every walk in Chromium green.
What wears a highlight is `.selectable`. And WebKit clears a selection when what
holds it loses the focus, where Chromium keeps it, so nothing takes the
focus off a card whose words are selected.

Words typed into where they stand, a draft and the email, are the other
way round: when a script lets go of them, WebKit leaves the caret
blinking there, and a key that is nobody's is typed in and takes the
keyboard back. Chromium keeps the selection too, but draws no caret and
types nothing. The user pressed Escape in a draft, saw the caret, and the
second Escape closed the story, with every walk in Chromium green.
`caretLeaves` in `lib/keys.ts` takes the caret away with the keyboard,
however it leaves.

WebKit puts no line under a misspelled word in an app that does not ask,
whatever the page's `spellcheck` says, so "halfed" stood in a headline
unmarked. The app asks in `spelling_darwin.go`, for spelling and for
grammar, and asks it not to correct words by itself. Every field says
whether it is checked, `spellcheck`, and `spelling.test.ts` fails on one
that does not: `spelling.on` for words written to be read, no for a link, a
name, a key or a search. `lib/spelling.svelte.ts` holds Check spelling and
grammar of Settings, so turning that over needs no restart. The same choice in
the menu of a right click holds until the app closes, so Settings never says
on where nothing is checked. WebKit checks what is typed and the sentence the caret
leaves, never a whole draft nobody touched. The lines stand on the words of
the page, so they go once these are drawn anew, in the email as a field is
left and on a card as its story is opened again. The line under grammar
tells its reason in the system's tooltip, the one the app
opens, since WebKit has no other place for it.

New story under Today's list stayed in sight after the pointer had left
it, as WebKit on a Mac takes no move of the pointer while another app is
in front, so what the pointer was on when the app went to the back keeps
`:hover`. What shows only while the pointer is on it reads the hand's moves,
`lib/hand.ts`, and goes on any leave and when the window loses the
focus, as the sidebar and New story do, never on `:hover` alone. A
click that moves the thing out from under a still pointer is a leave
too, which a browser need not tell: New story and Cmd+N put the slot away, since the
row it adds takes its place.

WebKit tells a frame nothing when the pointer goes from it onto something
of the app that lies over it. The email's copy button lies over the
email's frame, so the frame never said the pointer had left, and the
button stayed on over the subject and the list. Where the pointer is, is
read from the one thing under it, `pointerover` on the window, which names
the frame too in both engines, never put together from what each part says
of its own enter and leave.

On macOS 27.3 a split button showed no icon: it stood a frame into its
roll, clipped at the foot of its half. The page's own numbers were right
in every engine a session can run, WebKit 27.2 included. The best
explanation, never seen in a session: since 27.3 WebKit moves a transform
and an opacity on a thread of its own, so what is drawn can part from what
the page says. The icon is now moved by the page, by `top` in
`Split.svelte`.

### What a hand feels

- Escape takes away one thing per press, in this order: the question of
  Cmd+Q, then a box, a list or a field being typed in, the sidebar the
  pointer opened, an info bubble that was clicked, the preview or the story,
  and last the search. It went wrong in four places, see One press closes one
  layer in the interface skill for what a new listener has to do.
  `settings.mjs` and `today.mjs` hold the order. The question of Cmd+Q is
  asked for by name, `leaving` in `App.svelte`.
- The first drawing of Memory mixed questions and answers, storylines and
  posts in one run of cards. The user, on 29 December 2026: "this is just
  super hard for my brain to like context switch". Each kind has a tab
  now, and the walk `memory.mjs` holds every card to the kind of its tab.
- The first Memory explained a tab only on a card, so an empty tab said next to
  nothing, and nothing said what a press did. The user, the same day: "now I
  don't know what comes of it". A page that asks for work says what the work is
  for before there is any, and what each piece of it did.
- Continue left a Stopped row empty for six frames, and Cancel said
  Cancelling at once while the row said the old state for a second. The
  rule covers the control, the row and the fill, and a probe reads them
  frame by frame after the click, against a stub that takes as long to
  stop as the Go side does.
- An effect that mentions a job is rebuilt about once a second, as every
  job event replaces the job object, see `CLAUDE.md`.
- A story's row, a source's pill and a sentence of a draft each had a
  drag of their own, copied from the one before, and they drifted. Only a
  sentence was called off by Escape, and a pill pressed near its edge and
  let go of just beside it stayed held and followed an empty hand. All
  three are the one `Drag` now, and `drag.test.ts` fails on a component
  that takes the pointer by itself.
- A drag starting on a word does not refuse the pointer, and lets the word
  go once the hand moves, or the caret never lands where the word was
  clicked.
- Nearly every control had a `title`, about a hundred of them, so a
  tooltip opened wherever the pointer rested: over the story being read,
  the note being typed and the screenshot being taken. They were taken
  out on 13 December 2026, and `frontend/src/components/hover.test.ts`
  fails on a new one. What they said that still mattered is behind an
  info mark: why the last run of Collect or Find failed and
  what its count means, at the end of its line, why a source fails, in
  its Health on Sources, what each setting of the brief and the editor
  does, and where each key is made, in their group's
  mark.

- A double click is two clicks, and on a button that starts work and
  stops it again the second stopped what the first had started: Collect
  did it, and Dictate started and stopped 10 ms apart on the user's
  Mac. Every such button, Collect, Find, Dictate, Research,
  Write and Connect, the mark of a story's row, and Cancel where it takes
  the place of Download,
  takes its clicks through `onePress` in `frontend/src/lib/press.ts`,
  which lets only the first click of one press, and `press.test.ts`
  holds them to it. So does Report in Report a Problem, whose second
  click would make a second report.
- Sources asked for its list at every source a collection read and never
  waited for the answer before, so 138 asks piled up in one Collect and
  each took 1.4 seconds. What a screen reads again at every step of a run
  goes through `asking` in `frontend/src/lib/asking.ts`: one ask at a
  time, and nothing read before an act was saved is drawn over it.
- Today said No stories yet, Sources counted 0 of everything and Updates
  was an empty page when Go could not read them, as if all were gone. A
  read that fails with nothing shown yet keeps why, and its page shows it
  in `Failed.svelte`, and a page says it is empty only once a read has
  said so. What was shown before stays when a later read fails.
- A field with the keyboard in it is the hand's until it is left. A card
  typed into was made again as drafts landed, so the next letters pressed
  Today's keys, and WebKit, which tells no field it was removed, saved an
  empty story. Settings wrote each saved setting back over the
  letters typed since. What lands meanwhile goes round the
  field, which keeps its element and its words, see `stays` in
  `Drafts.svelte` and `holds` in `Settings.svelte`. What is typed says
  which draft it was typed over, from a card and from the email alike, or
  it takes the place of the draft that landed. Cmd+Z there takes back the
  typing, in the email's frame too.
- What is typed shows everywhere at its key, not once it is left. A row's
  headline, a card's name and the reading time waited for Go to log the
  typing, and the email opened in the preview for a moment as it read
  before. Go's answer to the leaving is Today with the words in it, so
  they change places in one step and nothing flickers, see `logged` in
  `lib/today.svelte.ts`.
- What a held key does ends as the app loses the keyboard. A Mac tells
  the key coming up to the app in front, so M let go of after Cmd+Tab left
  the microphone on, and the next M ended that dictation rather than start
  one, see `toTheBack` in `Today.svelte`.
- An answer asked for before a save is older than it. A slow read of a
  story put the note's older words back into its field, and typing on
  saved them over the newer ones, see `noted` in `lib/today.svelte.ts`.

### Layout and pixels

- A layout that sized one part from another, which sized itself from the
  first, took several frames per resize: a laggy window edge.
- An edge that moved by `left` beside a mark that moved by `transform`
  stood still on 6 frames of 240 in an idle harness. Two things that move
  together move the same way.
- A draft card broke its lines elsewhere picked than not, in WebKit alone.
  A sentence of a card not picked was an element of its own, and WebKit
  took its 3 px of padding off the end of every line, and rounds words cut
  into elements otherwise than words whole. 172 of 415 real blurbs moved.
  The words of a text shown in two ways are one run of text in both, and a
  wash is boxes laid over them, `frontend/src/lib/lines.ts`.
- A fade driven by a scroll jumped in WebKit, all of it at once. With no
  duration named the build writes `0s`, so name one, `1ms`.
- `text-box: trim-both cap alphabetic` centres a name, and `overflow:
  hidden`, for the ellipsis, then clipped the descender of a `y`.
- The bar's box is twice the window buttons' middle. Fullscreen takes the
  buttons away, and a middle of 0 left the box no height.
- `width: var(--the-anchor-width)` with `min-width: max-content` was placed
  at the anchor's width, came out wider, and spilled the other way. In
  Chromium a ResizeObserver corrects the second pass, and the user saw the
  first.
- An info bubble fitted neither over nor under its mark and ran off the
  foot of the app, while probes at a comfortable height passed.
  `placeBubble` in `frontend/src/lib/bubble.ts` is the rule, with tests
  that put a mark everywhere.
- Every list is `Pick.svelte`. A menu closed the sidebar on the Mac as the
  pointer reached a row, because the probe's sidebar was pinned.
  `onopenchange` on `Pick` keeps the sidebar open.

## Before saying it is done here

- A test for the fix fails on main and passes with it, see the testing
  skill.
- `make interface`, the type check and the interface's own tests.
- Build the preview and look at what changed, in Chromium and in WebKit,
  and the motion bench if the change touches any of the five ways work in
  hand is shown.
- Say what to look at and what should happen in the app, in the order the
  user would do it.
