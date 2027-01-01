# The brief as it goes out, and publishing it

The service, Kit, was replaced by Ghost, see
[The brief goes out through Ghost](2026-12-24-the-brief-goes-out-through-ghost.md).

11 December 2026, for the spec's batch 3, the brief.

## The problem

The user, 10 December 2026: "Please start an agent to get going on batch
3." The spec's batch 3 is "the brief: drafts and redraft, hand edits
kept, the checks, the preview, Paragraph draft, test email, publish and
schedule, never twice, the Briefs page". It is done when "a hand edit
survives a redraft, each check fails on a fixture made to fail it, the
preview equals the Markdown, a retry against a fake Paragraph sends
nothing twice, then one real test email to the user." The user chose Kit
over Paragraph on 10 December 2026, since Paragraph no longer emails for
free, so the brief goes out through Kit, behind one interface, so that a
switch is one file.

The user's rules for the drafts, 10 December 2026: the drafts are the
main output, cards of variants for each story that can be picked and
rewritten by hand. A headline is a couple of words a reader understands.
A blurb is 30 words or fewer and explains the headline, how the thing
works or what it is, with no fluff. The brief links each story's source.
On 11 December 2026 the length became Settings' Blurb words, a target a
blurb lands within a tenth of, 45 to 55 of 50, not a most, after blurbs
asked for 50 words at most came back with half of that.

Measured on main at ae15771:

- `store.Story` already has `Drafts`, `Picked` and `HandEdit`, and
  `store.Brief` has `Title`, `Opening`, `Post`, `Step` and `Link`.
  Nothing fills them. `Brief.Sent` counted a brief with a `Post` as sent,
  so a draft in the newsletter service would have closed the brief to
  the next collection.
- The record of batch 2,
  [2026-12-10-stories-and-review.md](2026-12-10-stories-and-review.md),
  already says where two things go: the drafts are the model's, in
  `internal/stories`, and hand edits and redraft instructions are the
  user's, in `internal/review`. It names publishing a third writer, of
  the brief's post and step, with a package of its own. It also names
  what would show it wrong: a redraft that has to change both packages.
- Nothing yet says what a brief is as it goes out: its Markdown, the
  email, its reading time, its links and its checks. Three places would
  read it: the preview, the checks and publishing.

What this record decides is that last part, and where publishing lives.

## Five simulations

### 1. Who may know about whom: the brief as a part of its own under the review

A new package, `internal/brief`, turns a brief into what goes out:
Markdown, the email's HTML from that Markdown, the reading time of each
story and of the whole, the title and the links. It knows the store and
the stories' sections and nothing above. Publishing, `internal/publish`,
sends what `internal/brief` made, through a `Service`, with Kit in
`internal/publish/kit`.

- Layers: the app's Go side, then review and publish, then brief, then
  stories and the store.
- Names that cross: from brief `Markdown`, `HTML`, `Seconds`, `Title`,
  `Links`, `Check`, about 8. From publish `Service`, `Publisher` and its
  four acts, about 6.
- Next changes: a second service is one file under `internal/publish`. A
  new check is one function in brief.
- Cost: two packages, each with one job.

### 2. What changes together: the preview and the email in the interface

The window renders the Markdown it is sent into the preview, and Go
renders it again for the email.

- Layers: as today, with a Markdown renderer in `frontend/src/lib/`.
- Names that cross: one, the Markdown.
- Next changes: every change to how a brief looks is made twice, in
  TypeScript and in Go.
- Cost: two renderers that drift, and the spec's "the preview equals the
  Markdown" can no longer be proved by one test. Dropped. The preview
  shows the very HTML Go sends, in a sandboxed frame.

### 3. Fewest parts: publishing in the app's Go side, no package

The bindings in `cmd/ethertimes-app` call Kit themselves and write the
step into the brief before each call, as the collection's binding once
did its own work.

- Layers: one fewer, the app's Go side straight over the store.
- Names that cross: none new.
- Next changes: a second service is an edit of the bindings, and every
  step that makes a send happen once is tested only through the
  bindings, with the whole app built around it.
- Cost: the one rule that must never break, nothing sent twice, is the
  hardest to test. Dropped.

### 4. Where state lives: Kit's progress in the decision log

Each step of publishing is a line of `decisions.jsonl`, appended before
the call, and how far a brief got is read back from the log, as Undo
reads the user's acts.

- Next changes: the log is only appended to already, so a step is never
  lost.
- Cost: the log is the user's acts, which the selection is measured and
  later trained on, and a step the app takes on its own is not one.
  Reading how a brief stands becomes a scan of the log, and two writers,
  publishing and the review, would append to one file for two
  purposes. Dropped: the step is a field of the brief, `Brief.Step`,
  written before each call, and only the publish itself is a line of
  the log, with the Markdown that went out.

### 5. What changes together: the brief rendered inside the review

`internal/review` already gives the brief as Today shows it, so it makes
the Markdown, the HTML and the checks too, and publishing sends what the
review made.

- Layers: publishing over the review.
- Names that cross: the review's, about 10 more.
- Next changes: a change to how the brief reads and a change to a key
  on Today land in one package, and publishing depends on every act
  the user can take.
- Cost: the review grows by the brief's whole rendering, and the checks,
  which are about the brief and not about the user's acts, sit among
  the acts. Dropped: the brief is a package of its own under the review
  and publishing, and both read it.

## What converges

- `internal/brief` from 1, against 2 and 5: one renderer of Markdown and
  HTML, so the preview and the email are one function, and the test of
  "the preview equals the Markdown" is that the preview is
  `HTML(Markdown(b))`. It sits under the review and publishing, so
  neither depends on the other.
- `internal/publish` with a `Service` from 1, against 3, the user's
  switch from Paragraph to Kit being the reason: the steps that make it
  never send twice are the same for any service, are tested against a
  fake Kit, an `httptest.Server` that counts the emails it would send,
  and only the calls differ.
- One writer per field, against 4. The model's fields and the drafts
  are written by `internal/stories`. The user's, the
  round shown, the draft picked, the hand edit, the title
  as typed and the brief's note, by `internal/review`. The checks by
  `internal/brief`, and the post, its step, its link and its send time
  by `internal/publish`. A redraft is two writes: the stories add a
  round of drafts, only ever adding, and the review makes it the round
  shown, as the user's act that Z takes back. Neither changes what the
  other writes, which is the test the record of batch 2 set.
- No new queue. The first drafts of each story in the brief are a
  stage of `stories.Editor`, after the vote. The
  chain runs again, with no collection, after an act that takes a story
  into the brief, once for each story, so a story pulled in gets its
  drafts the way a collected one does. A redraft is the user's and runs
  on the button it was pressed on.

## The decision

```
cmd/ethertimes-app            bindings, the chain, publishing on its goroutine
  internal/publish            the steps, never twice, Service
    internal/publish/kit      Kit's API v4
  internal/review             the user's acts, picks, hand edits, notes
  internal/brief              Markdown, HTML, reading time, links, checks
  internal/stories            grouping, judging, simulations, votes, drafts
internal/store                the brief, the log
engine                        Ask, the model on this Mac
```

## What follows

- Two new packages, with a line each in ARCHITECTURE.md. In the
  drawing `internal/publish` is a box of its own over the stories and
  the review, and `internal/brief` joins their box, since it sits
  between the two and a box of its own would have to split theirs.
- `Brief.Sent` becomes `Brief.Out`: a brief is out once a send or a
  schedule is asked for, never for a draft in the service.
- Kit has no call for a test email. The app sends the test as a
  broadcast of its own to the subscribers with a tag the user names in
  Settings, and the user tags their own address in Kit once. Kit lists it
  beside the briefs, marked as a test in its description. The test is
  made as a draft for the tag first and read back, and sent only when
  Kit holds that tag alone, so a filter Kit read another way never
  sends the test to everyone.
- Tried in the app, the opening line and the reading time were noise
  in the email, so both went, and each headline became the link to
  its story's first source. The checks moved from over the email to
  each story's pane, and the preview shows the email and its subject
  alone.
- A brief of only the stories most editors pick came out shorter than
  the fewest Settings asks for, with the rest waiting as close calls.
  So the vote now fills the brief up from the close calls, the most
  votes first, to that number, `fill` in `internal/stories/vote.go`.
  A story the votes left out never fills it.
- Words typed into a draft take that draft's card, `Story.EditOf`,
  rather than a card of their own beside it, and the card switches
  between them and the model's original. Two cards saying nearly the
  same read as a variation nobody asked for.
- The language model's check that a blurb says only what its sources
  say was taken out. It read the user's own words as unbacked, quoted
  whole blurbs back in red, and judged a post that links an article it
  never read. The user reads the sources themself. The checks left read
  the brief and ask the web: wording, repeats, length, a source to
  link, and links that answer.
- The preview's frame has an origin of its own and runs one script of
  ours, which sends a click on a link of the email out of the frame, to
  be opened in the browser only when the email has that link,
  `review.EmailLink`. Followed inside the frame, a link left the
  preview blank. A frame that runs no script hears no click on the
  Mac, since WebKit calls no listener in it. A content security policy
  with a nonce holds the frame to that one script and to no network
  but its pictures, so a slip in Go's escaping would still run
  nothing.
- Work after a collection can change the brief while the confirm box is
  open. Publish carries the version of the brief the box showed,
  `brief.Version`, and a brief that changed since is refused, so what
  goes out is only ever what the user saw.
- What would show it wrong: a check or a preview that has to render the
  brief its own way, or a second service that needs more than its file.

## Later: Today in tabs, and the email without sections

The user tried the brief with sections and found them noise, in the
email and on Today, and asked for the lists to be sorted by hand and
for every part of the email to be theirs to see and change. They chose
layout A of three on the mockup: one list at a time under a tab,
Brief, Undecided and Rejected, as Sources already shows its lists.

- The brief has no sections any more. The order is the user's, by
  drag or by U and D, and a story new to the brief joins it by its
  rank, `stories.Order`. Sections stay on a story, since the judge
  still names one, but nothing on screen or in the email shows them.
- Moving between lists is a drop on a tab, and each is an act of the
  log like a key: Brief is `take_in`, in the brief and not done, a
  pull in from Rejected, Rejected `reject`, Undecided the new
  `undecide`, and a Done or a Reject pressed again is `reopen`. Each
  is undone with Z.
- A story's main source is what its headline links to, in the pane
  and in the email: one the user picked, `Story.Main` set by the act
  `main`, then the post they bookmarked on X, since 31 December 2026, or
  else the original over what was said of it, a release or
  an issue first, then a forum topic, then an article, then a post,
  the earliest on a tie, `brief.Main`.
- The email's subject, its heading at the top and the line under it are
  settings, beside the footer, with `{number}`, `{date}`, `{day}`,
  `{weekday}`, `{minutes}` and `{headline}` filled in, `brief.Title`.
  The heading and the line under it may be empty, the subject may not.
  Since 11 December 2026 the subject is the day's brief by default,
  Friday's brief · No. 12 · 11 December, with no heading and no line under it,
  since the sender already names the newsletter, see `brief.Email`. No
  banner either: Gmail cannot swap a picture between a light and a dark
  theme, so one would look wrong for some readers.
- The search looks in what a story says, its headline, its items'
  titles, authors and sources, and its draft, `Row.Find`, made by the
  Go side so the window keeps no second copy of the items.
- What would show it wrong: a list that has to know about a fourth
  place a story can be, or a part of the email that is not a setting.

## Later: links open in one browser profile

Every link the app opens, a source's page, an item, a link in the
email, a brief that went out, landed in whichever profile of the
browser was used last. The user keeps several Chrome profiles, and a
source like an X account only reads right where they are logged in.
Speaker Trail already solved this for LinkedIn, tested on a Mac, see
its `docs/open-in-profile.md`: name the profile, not the window, with
`open -n -a "Google Chrome" --args --profile-directory=<folder> <link>`,
and only ever a folder read from the browser's `Local State`, because
an unknown folder makes Chrome create a new, logged out profile.

Five ways to place it, each from a principle of its own:

1. Fewest parts: the command in the app's Go side, next to the
   bindings. It reads a file outside the app's folder and starts a
   program, which is a boundary of its own, so it would hide in a file
   about the window.
2. Ported as it is: Speaker Trail's `internal/browser`, the profiles
   read and the command made, as a small library of its own, with the
   one Mac-only step, starting `open`, in `open_darwin.go`.
3. What changes together: in `internal/sources`, beside each source's
   page. But items and the email's links open the same way, and none
   of them is a source.
4. Where state lives: the profile chosen kept by the browser, asked
   for each time. Chrome keeps no such choice for another app.
5. The interface decides: the window picks the profile and hands Go
   the command. The window never says what runs on the Mac.

Two and the bindings converge: `internal/browser` is Speaker Trail's
package with the browsers' files read through an `afero.Fs`, so the
tests stay off the disk, and starting the browser in a file only a Mac
builds. The profile chosen is `ethertimes.json`'s `links_open`, chosen
in Settings, and every binding that opens a link goes through one
`openWeb` in `cmd/ethertimes-app/links.go`. With one browser of one
profile it is used without asking. An https link opens in the profile,
anything else, or no profile chosen, opens where the Mac opens links,
as before. It is the one read outside the app's folder, and it reads
only the names of the profiles.

## Later: the browser profile is pasted, never read

From macOS 27 on the Mac refuses every app the browsers' folders until
the user allows it under Files & Folders in System Settings, and it does
not ask. The user's Mac was updated on 23 December 2026, and from then
on no link of the app opened, since the profile was looked up before
each one. They asked why the app looks there at all. Allowing it did not
hold on their Mac, most likely because each build made there is signed
ad hoc and is a new app to macOS.

Five ways to choose a profile, each from a principle of its own:

1. Least change: read the browsers only as the list in Settings opens.
   Built first, and the list stayed empty for as long as macOS refused.
2. Ask the owner: a row of that list that opens System Settings. Built
   too, and the switch there was off again after each try.
3. Widest right: Full Disk Access, which other apps ask for. It opens
   every file of the user's to an app that needs one name.
4. The hand that opens a folder allows it: an open panel on Chrome's
   folder. Nothing says macOS 27 takes that as leave, and the folder is
   hidden.
5. Read nothing: the browser shows the path of the profile itself, on
   `chrome://version`, and the user pastes it.

They converge on the fifth, which the user chose on 24 December 2026. It
needs no leave, holds for every build, and takes away the one read
outside the app's folder, with the code that parsed it. The path is a
setting like the others, `links_profile`, checked by `browser.Profile`
and kept as `links_open`, its browser and folder, as builds before it
kept the one picked, so nobody chooses again. A line under its name says
what the path stands for.

What it gives up: the profile is said by its folder, Profile 1, and not
by its name. One removed in Chrome is made anew by Chrome, empty, on the
next link. And with no profile chosen a link opens where the Mac opens
links, also where there is only one profile. What would show it wrong:
Chrome no longer showing the path, or macOS asking again.

## Later: one recording for one field

A report of 11 December showed a report being dictated stop the moment
the space bar was pressed on Today: the words went into the story's
note. `Listen` handed the recording running to whoever asked, so the
note took the report's, and letting go of the key stopped it. Now
every field asks with a name of its own, `report#…` or `note#…`, and
`Listen` refuses a second field while the first one records, saying
where dictation is on. The space bar on Today marks the story done,
and M held dictates, so the key the user reaches for most no longer
starts the microphone.

## Later: Done pressed again leaves a story in the brief

A report of 11 December, 17:14, found the space bar throwing stories
out of the brief. Done pressed again was Reopen, which leaves a story
to the votes, and a story the user had taken in from Undecided or
Rejected went back there. A toggle that moves the thing it toggles is
no toggle. So `store.StateBrief` is a story in the brief by hand and
not done, and Reopen gives it to a story that was done and that the
votes would not keep in the brief. Reject pressed again still leaves
the story to the votes. It is a state of the story like the others,
logged by the same act, and Z takes it back like any act.

The same report had Draft give two cards where Settings asks for four:
the rules left two out. A round now asks the model again for the
drafts it is short of, at most twice, and keeps a round still short
as it is.

## Later: a story taken in is not done, and an email sent now says today

The second review of the pull request found two things the user would
meet. A story dropped on Brief's tab, or taken in with A, was marked
done, though Done is the user's own mark that the work on a story is
done. A drop on Brief and A now take a story in as `StateBrief`, the
act `take_in`, and only Done, its button or the space bar, marks it
done.

The date of the email came from the end of the last collection, so a
collection after the send time dated the brief the next weekday, and
Send now went out with tomorrow's date. The email is now dated the day
it goes out, `publish.PostAt`. The preview carries a version for each
answer of the confirm box, the send time's and now's, `VersionNow`,
and Publish holds to the one pressed.

## Later: the confirm box names each subject, and the sent brief stays

The user's first send showed the confirm box with Send now running
past its edge, and the subject dated Monday over a Send now that dates
the email today. A button for a day within the week now says only the
day's name, the row of buttons wraps before it runs past the box, and
the box names the subject each button sends, `Preview.TitleNow` beside
`VersionNow`.

After the send, Today emptied to a page saying the brief went out, with
Preview and a greyed Sent still in its bar. The user chose to keep the
brief on Today, read only, until the next collection opens the next
one. `stories.Shown` is the brief Today shows, the newest, sent or not,
and the app reads and acts on it alone. The store holds the rule:
`Store.UpdateOpen`, which every change of the work on a brief goes
through, the model's, the checks' and the user's, refuses a brief that
went out with `store.ErrOut`. A redraft or a drafting still running
when the user presses Send now then writes nothing into what went out,
and no act on it reaches the decision log. Only publishing writes a
brief that is out. The window offers no act on it either: no Reject,
Draft or Done, no other draft, no note, no drag and no keys but moving,
Preview and Escape. Publish gives way to Sent and its time, as the user
picked, and On the web once Kit gives its page. The preview shows the
email as it went out, `Brief.Sent`, written with the send, not one made
again from today's Settings.

## Later: who the button sends to is a kept choice

Testing the brief, the user had no way to send it again once it went
out. They asked for a choice beside Publish of what kind of send the
button makes, kept until they change it. It is `Pick.svelte` beside the
button, Test or Everyone, kept in the webview as the sidebar's state is,
and Test at first, so nothing reaches a subscriber until Everyone is
picked, and that still asks first. With Test the button is Send a test:
it sends the brief to the test tag in Kit at once, with no box, since
only the user gets it, and the bar says when the last test went. A
brief that went out is tested as it went, `Brief.Sent`, as often as the
user likes, and is still never sent to the subscribers twice. The
preview's own Send a test is gone, one control for one act.

The app also no longer collects as it opens. The user wants every
collection in the log to be one they started with Collect, so a log
they send matches a run they saw. The hour between collections at start
and its setting went with it.

Seen in the app, the choice beside the button was two controls for one.
The user asked for one button that can be switched, the way GitHub's
merge button is: Publish is a split button, its arrow half is
`Pick.svelte` with `split`, and the pick, Send a test or Publish, is
what the main half does. A brief that went out shows Sent and its time
on the main half, and the arrow still switches to Send a test.

The arrow and its list went on 22 December 2026. A list of
two was one click too many and the arrow said nothing, so the second
half wears the icon of what the button does and one click turns it over,
`Split.svelte`, the same for Draft and Polish and on Updates. The icon
first stood on the right everywhere, and moved from under the pointer as
the words changed length. Since later that day it stands at the end of
the button that stays put, on the left on Publish and Draft.

A test the user sent read 14 December on the 11th, because a test was
dated by the send day in Settings, while the brief they had published
was dated the day it went. A test is now the very email Send now sends,
dated today, and for a brief that went out, the email as it went, dated
the day it went where the app sent it before it kept the email. Only
the subject's Test and where it goes differ.

## Later: the arrows and the calendar in the title bar

The Briefs page listed every brief that went out as a card, with its
stories, the agreement of the default with the user's picks, a note on
the brief as a whole and its acts. The user found it ugly and its
numbers of no use yet. They asked for arrows beside the date in the
title bar, to the brief before and after, and a calendar to go to the
brief of a day, in place of the page: Today already shows a brief that
went out, read only, so it can show any earlier one the same way.

Five ways to hold which brief Today shows were worked through.

1. **The window holds it** and passes the brief's ID to every call.
   Every binding that reads or acts on Today would take an ID, and the
   window would decide what a call goes to. Background work, which
   tells the window Today by itself after a collection or a check,
   would not know which brief to tell, and would pull Today back to the
   newest under the user's eyes.
2. **The store keeps it**, as a field of `ethertimes.json`. It would
   outlive a restart, so the app could open on a brief from last week,
   and every restart would have to be told to come back. A choice of
   what is on screen is no setting.
3. **The app's Go side holds it in memory**, one field beside the
   others the window shares, read by `shown` where Today is read and
   refused by `open` where an act is made. Background work tells the
   window the brief it shows. A restart opens on the newest.
4. **Today takes a day for every read and holds none**, the way a web
   page holds its address. It is option 1 with the date as the ID, and
   the same trouble with what tells the window by itself.
5. **A second screen for an earlier brief**, a copy of Today that only
   reads. It is the page the user asked to remove, in Today's clothes,
   and a copy that drifts from Today the day either changes.

The review of the pull request found two of these weaker than they
look. 4 is 1 with a date, and 5 is the page the user asked to remove.
And it named the candidate the list missed, which is about a second
question, not what is shown but what takes work:

6. **The store closes every brief but the newest**, as it closes a
   brief that went out. One rule, where the data is, for every writer:
   an act, a note, a check, a drafting, a retitle.

The first round put that rule in the app's Go side, in a wrapper round
every act, and two reads went round it: opening a story or the email of
an earlier brief ran the checks into it. So the two questions are
answered apart, each where it belongs. What Today shows is 3, the
choice in `viewing` in `cmd/ethertimes-app/today.go`. `ShowBrief`
checks the ID against the briefs there are, never taking it from the
window as it is. A newer brief opened since, by a collection, ends the
choice, so Today goes on to the new work by itself. What takes work is
6: `Store.UpdateOpen` refuses a brief that is not the newest with
`ErrEarlier`, beside `ErrOut`, under the lock it holds, and
`Store.Newest` refuses it for what only logs, a note done or a hand
edit done. Story IDs come from an item's address, so the same story can
stand in two briefs, and an act is never sent to the newest brief in
place of the one shown. Redraft and Publish ask first, before the slow
work they start, and the checks run only for the newest brief, so its
links are never fetched for one that is only read.

Today carries `View`, a count of the choices made, so the window drops
a Today told before the latest choice, which would show the newest
brief while the app shows an earlier one. A click on an arrow saves the
note being typed first, as every act does.

`review.Today` gives the briefs before and after the one it shows,
`Prev` and `Next`, and `Earlier` when it is not the newest, so the
arrows need no call of their own. `review.Days` lists every brief with
its day for the calendar, which is bits-ui's, the grid, the roles and
the arrow keys the Mac's date picker has, and the tokens of the app for
its look. The arrows step from brief to brief, not from calendar day to
calendar day, so a day with no brief is passed over. The title bar
says the day of the brief shown, and today's date only before the
first brief.

The day of a brief is the day of its latest collection in Berlin,
`store.Brief`'s `Day`, not the day it goes out. The first build said
the day it goes out, and a brief collected on a Saturday showed Monday,
14 December, while the user worked on it on the 12th and found no way
to it in the calendar. The user then had every rule of weekdays taken
out, 12 December 2026: a brief goes out every day, the news of the 24
hours before it, and `brief.SendDay` no longer moves a weekend to
Monday. A brief takes no collection once it is out, so
its day stays and a newer brief never has an earlier day. The email is
still dated the day it goes out, `brief.SendDay`.

On 12 December the user asked for H and L to step to the brief before
and after, as the arrows do, and for a click on the date to open the
calendar in place of its icon. H and L are acts of Today's shortcuts
like any other, so Settings lists them and can change them, and they
work on an earlier brief, which takes no other key.

Later on 12 December the user saw the date and its arrows over every
page, Sources and Settings too, where they mean nothing, and asked for
them in the head of Today's list, first in its row, left of the search.
A Mac hides the title bar in full screen too. So `DayStep.svelte` is one
control of that row, as tall as the others, and the title bar of the
app's window holds only the window buttons. The calendar hangs from the
left edge of the date and its arrows, the edge of the list's column.
The heading of this section keeps its name, for the links to it.

`review.Past`, the `briefs` event and the bindings and branches for the
note on the brief as a whole went with the page. A note already kept
stays in the brief and the log for the briefs that have one.


## Later: no check of repeats, and a fact check of the model's drafts

On 14 December 2026 the user had the check of a repeat taken out of a
story's pane and of the box Publish asks in: the marks it read were
wrong both ways, false alarms and misses, "always wrong". The checks
before publishing are now wording, length, a source to link and links
that answer.

The marks went the same day. Grouping took a story that shares a link
or near words with one a recent brief ran for that story, and the
judge, told what the last seven briefs ran, named a story it repeats.
Every mark in the user's logs came from the judge, 42 of 42, and the
ones the user looked at were wrong, like a test of privacy tools taken
for an Aztec skill. A marked story waited in Rejected or Undecided
and its pane said "Ran as". The user does not want the guesses: news a
recent brief ran is now a story like any other, which the user rejects
on Today when it is old. What has to be right is that one piece of
news is one story, which joining does, see
`2026-12-13-stories-that-tell-the-same-news.md`. Briefs written before
keep their marks in their files, and nothing reads them. The judge
reads no list of what ran, so each story is judged once again.

The same day the user asked for a review of the drafts against their
sources, since drafts made up what no source said. It is not the check
taken out on 11 December. It runs on the model's drafts before the user
sees them, never on the user's own wording, it takes the facts of the
user's note as sources, and it shows nothing: a draft it cannot back is
written again, see `checked` in `internal/stories/backed.go`.

## Later: the email is typed into where it stands

On 22 December 2026 the user read the email that was about to go out,
saw words to change and had no way from it to the story. Of four
mockups they chose the one where the email itself takes the caret,
with only the field typed into changed. It has the line under it the
subject has, and no icon and no frame.

Five ways to keep what is typed were worked through.

1. **The email becomes its own copy of the words**, kept beside the
   drafts. The email and the card of a story then say different things,
   and the next draft or tag has two places to change.
2. **The window works the draft out from the email's words.** It would
   need the rules of tags, which are Go's, a second time.
3. **The email is drawn from the cards**, by components of the app, and
   Kit gets the HTML. What is read is then no longer what is sent, which
   is what the preview is for.
4. **The frame's page is made again after every key**, as it was after
   every change. The caret and the place scrolled to go each time.
5. **The page in the frame takes typing, and Go puts it in the draft.**
   The email stays the HTML Kit sends. The frame says what a headline
   and a blurb read now and what they read when they were kept last,
   `brief.Typed` finds what changed between the two and changes that in
   the draft, so a tag shown as a name stays a tag, and
   `review.EditEmail` is the edit of a card, with its line in the log
   and its Undo. What was read before has to come from the window: made
   again now, the email can read otherwise, since a word typed a moment
   ago can turn a tag into a name, or a name into a tag.

The fifth was built. The frame keeps its opaque origin and its one
script, which now also hears the email in a message, so a new email is
put in place without a new page. No new email comes while a story is
typed into or on its way into its draft, see `lib/typing.svelte.ts`.
The list of names after an @ and dictation stay on the story's page.

## Later: Publish is taken back rather than asked about

On 29 December 2026 the user had enough of the box that asked before every
Publish, and asked for what Gmail does with an email: the press does it,
a little later, and until then it can be taken back. The button says Undo
for five seconds, its time running down along its foot, then Sending, and
then Sent. They also saw the rule of its work end while the button still
said Sending: it followed the call to the Go side, which answers once Ghost
took the email, and not the brief.

- **The countdown is in the window,** `press`, `undo` and `due` in
  `lib/preview.svelte.ts`, not in the Go side. Nothing is asked of the Go
  side before its end, so there is no send to call back, no state of a brief
  that is neither open nor out, and a crash or a quit in it sends nothing. It
  is in the store and not on the button, so it goes on, and can be taken
  back, with the preview closed. Today's dot and ring in the sidebar show it
  then, with a stop. To take it back on leaving was the other way, and
  whoever presses Publish and turns to something else believes it went.
- **A correction takes it back.** A key typed into the subject, the email or
  a card takes the press back at once, since words are saved a moment after
  the last key and would be left out. Escape in the preview does too, as it
  cancelled the box.
- **Closing the app says so.** Go hears that something waits, so closing the
  window asks first as Cmd+Q does. Closed all the same, on a Relaunch or by a
  crash, the app says as it opens that nothing was sent. It never sends on
  the way out.
- **What goes out is the brief of the press.** Its version is read then, and
  the Go side refuses one that changed since, as it did for the box.
- **A Mac that slept sends nothing as it wakes,** since the hour of a send is
  the user's to choose. More than 15 seconds late, the countdown ends in a
  toast.
- **What the box warned of is said nowhere beside Publish.** Shown on the
  mockup as a count with its list, the user did not need it, 30 December 2026.
  A story's pane still says that a link of it does not work, that words are
  missing or that it has no source, and cashtags too many are red and hold
  Publish. How long the brief is stands beside the button as its reading time,
  and the breaks of Brief show the least and the most stories.
- **The preview shows the email dated today,** `brief.GoesOut`. It showed the
  day of the send time in Settings, which past that hour is the next one,
  while Publish sent today's.
- **Sending at a set time is gone from the window** with the box, whose second
  button it was. The Go side still takes a time.
- What would show it wrong: a brief sent by a press the user did not mean,
  noticed only after the five seconds.
