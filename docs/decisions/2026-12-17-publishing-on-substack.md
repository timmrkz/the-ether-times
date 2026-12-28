# The brief is handed to Substack by the clipboard

17 December 2026, for publishing on Substack while Kit may block sending.

## The problem

The user's ask of 17 December 2026, 23:52 Berlin: "And could you work on
making publishing on Substack as simple as possible? We might have to
migrate off of Kit." On a card the same night the user picked "Copy,
paste, mark sent" over a draft made through Substack's private API and
over staying on Kit.

On 18 December 2026, 16:01 Berlin, the user asked why the brief goes
through one service picked in Settings, and not through every place
there is, each one switched on or off, Kit, Substack, and later X and
Farcaster. From the mockups the user picked a tile for each place in
Settings, copy buttons that show on the subject and the email while the
pointer is on them in place of steps on Publish, and a quieter box.

What was found, by web search, since substack.com cannot be reached from
a cloud session:

- Substack has no API that posts. Its developer API returns public
  profile data only, and its terms bar automated access. Tools that post
  use the login cookie on private endpoints, which the user turned down.
- Every publication has a public RSS feed at `/feed`, the one way
  Substack lets an app read what it published.
- Pasted HTML keeps headings and links in Substack's editor, by users'
  reports, not tried here.

Read from the code on main at c9cb41a:

- `internal/publish` sends through `Service`, which makes a draft, reads
  it, sends it and sends a test, and writes each step into the brief
  before its call, so nothing is sent twice. Kit is its one service.
- `Brief.Step`, `Brief.Link`, `Brief.SendAt` and `Brief.Sent` are written
  by `internal/publish` alone. `Brief.Out` turns on with a step of sending
  or a link, and from then on the next Collect opens the next brief.
- The app's clipboard is Wails', `Clipboard.SetText`, text only.

## Five simulations

**1. Who may know about whom: Substack behind `Service`.** A
`publish/substack` service whose Create and Update keep the post in
memory, whose Send puts it on the clipboard and whose Read asks the feed.
No new names cross into `publish`. But Send would claim a send that
never happened, Read would turn a brief sent from a draft that was never
sent, and the test email would have nothing to do. Every rule `Publisher`
keeps would hold for a service that does none of it.

**2. What changes together: the hand-off in `publish`, a finder beside
it.** `Publisher` gains `CopySubject`, `CopyEmail` and `MarkSent`, and
one step, `StepEmailCopied`, not out.
`MarkSent` takes a `Finder`, which `publish/substack` gives from the feed,
as `kit` gives `Service`. Three names cross from the app into `publish`,
one from `publish/substack`. The window gets one field, `Preview.Places`.
The next change, another service with no API, is a second finder.
Costs one pull request.

**3. Where state lives: the window keeps the hand-off.** The window
copies from the preview it holds and remembers how far it got in its
own storage. No Go change but Mark sent. But a restart forgets the
step, the clipboard needs a press that WebKit honours only while the
press lasts, and the email copied, not the brief now, is what was sent:
only the Go side has it.

**4. What runs together: Mark sent with no feed.** Like 2, but Mark sent
only marks, with no link. Simpler by one package, but the brief has no
page, On the web has nothing to open, and a brief never sent can be
marked sent by a slip.

**5. What a test has to build: a service of its own kind.** A second
interface, `Handed`, beside `Service`, with Copy and Find, and
`Publisher` taking either. Tests build a fake of each. Two kinds of
service, and every place that publishes asks which it holds.

## What converges

Four of the five keep the steps in the brief, written by `publish`
alone, since only the Go side knows what was copied and a restart must
not lose it. Four read the feed for the post's page. Only 1 pretends
Substack can send, dropped. Only 3 keeps state in the window, dropped.
5's second kind of service is 2's `Finder` with a name more, dropped
for 2.

## The decision

Simulation 2, drawn as layers, each using only the ones under it:

    window      BriefPreview, Publish, Settings   the copy buttons, Publish, the tiles, by Preview.places
    bindings    cmd/ethertimes-app/briefing.go    CopySubject, CopyEmail, MarkSent, the clipboard
    publish     handoff.go                        the steps, the email kept as copied, the log line
    finder      publish/substack                  the publication's feed, read by sources/feed
    store       Brief.Step, Sent, SendAt, Link    StepEmailCopied, the switches publish_kit and publish_substack

Under Publish to in Settings each place has a tile with its switch: Kit
with the tag a test goes to, Substack with the address of the
publication. Publish goes to every place switched on. With Kit on it
sends through Kit, and with only Substack on it marks the brief sent,
once the email was copied, keeping the post's page when the feed shows
it. The box says only where the brief goes, a check that fails, and,
with both on, that a reader on both lists gets it twice. The email goes on the Mac's clipboard as HTML with its
Markdown beside it, `clipboard_darwin.go`.

## What follows

It costs two copies, two pastes and a window switch for each brief, and
Substack's own Send. It buys publishing with no key, nothing stored that Substack
could turn down, and nothing that breaks when Substack changes its site.
It would be wrong if Substack's editor dropped the links or headings of
the pasted email, or if the feed came to name posts by something other than the
title they were sent under.

A brief whose email was copied may have gone out on Substack before the
app hears of it. When its day is over, see `Brief.Over`, the next brief
starts without the stories it took in, so none is sent twice, and Mark
sent and the next Collect's look at the feed still reach it on its own
day. A brief copied but never sent keeps its stories there, read only,
and the next brief does not get them back: the cost, rare, of never
sending a story twice.

## Later: the stories copied are the stories sent

22 December 2026, found in a review. Between Copy email and Mark sent the brief
still takes every act, and a story rejected or queued in between counted
as not sent, though it was in the email pasted, so a later brief could
send it again. The email now keeps the stories in it, `Email.Order`, and
Mark sent makes the brief hold those, `Brief.WentAsCopied`: one taken out
in between is in the brief again, and one taken in after the copy is
queued for the next brief, also when that brief starts before Mark sent. The other way, closing the brief to acts from
the copy on, as `Store.Hold` does for Kit's send, was left out: a mistake
seen while pasting could then not be put right and copied again.

## Later: Substack alone does not send a brief Kit has yet to send

23 December 2026, found in a review. With Kit and Substack both switched
on, a brief pasted into Substack before Publish was found on the feed by
the next Collect and marked sent, and Kit's subscribers never got it. The
look before a Collect, `Publisher.Look`, now keeps the page found,
`Brief.Substack`, and leaves the brief open until Kit has sent it. It is
a field beside `Brief.Link`, since a brief with a link is out. Once the
brief's day is over the next one begins and Kit sends the old one no
more, so it is marked sent then, by what went out on Substack.

A send Kit refuses puts the brief back where it was, at the email copied,
with that email and when it was copied, `Brief.Copied`. The send wrote
over them before, and a brief already out on Substack was forgotten.

## Later: the copy buttons are for every brief

28 December 2026. The user asked for the copy buttons of the subject and
the email whatever Settings publishes to. A copy hands the brief over,
as above, only with Substack on and for the newest brief while it is not
out, `Publisher.Hands`. Every other copy, `Publisher.Shown`, is what the
preview shows, what went out once it is out, and it writes nothing, so a
copy made for a chat or a post elsewhere never counts as a send.
