# Each brief a thread on X

## The problem

The user, 15 December 2026, looking for ways to grow the newsletter: "Let's
figure out how we can make posting on Twitter as seamless as possible
... I wouldn't even add a link. I would just do the title and the blurb.
No links ... maybe we could even automate this for Twitter. Using the
API." On the card that followed they chose "X thread through the API":
Publish also posts the brief on X, one post per story.

Their choices since, on the mockups of 17 December 2026:

- A story longer than X allows is cut at the last whole word that fits
  and ends in three dots, on X only. The email stays whole.
- No bold: it is X Premium's text formatting, and Unicode bold letters
  count double and break search and screen readers. The headline is a
  plain line of its own.
- The first post ends "Full newsletter: link in bio."
- What X did shows nowhere while all went well. Only when posting
  stopped does the status in the head of the preview, "Sent today at
  13:02", carry it, "X stopped at 4 of 9", and it opens a panel over the
  email, not pushing it down.

On 18 December: "Okay, let's start building that."

On 19 December the user took X Premium's Plus plan for the account:
"That means the character limit is gone and we have the formatting for
the headlines available." So a story is posted whole, up to X's long
limit, and cut to 280 only when X refuses a post as too long, which an
account without the plan gets. The headline stays plain: X's API takes
no bold or italic in a post, as far as could be found, since the long
post's `note_tweet` field is only read, never written, and the
formatting is the composer's alone.

What was found on the code and on X as they are.

- `internal/publish/` is the one writer of a brief's post, its step, its
  link and its send time. Every call that cannot be taken back is
  written into the brief, `Brief.Step`, before it is made, and after a
  failure the service is asked how the brief stands before anything is
  tried again.
- The X key in `internal/keys/` is an app-only Bearer token. It reads
  and cannot post. Posting for an account takes a sign-in in its name.
  X turned OAuth 1.0a, four values pasted from the console, off for apps
  made from 1 December 2026, and turns it off for every app on 31 March
  2027. What is left is OAuth 2.0's authorization code flow with PKCE:
  the app, a Native App with no secret, opens X's page in the browser,
  the user lets it post, X sends them back to an address on the Mac
  written exactly in the console, `http://127.0.0.1:47817/x`, and the
  code it carries becomes an access token good for two hours and a
  refresh token that makes the next pair, once. Any account can sign
  in, not only the one that owns the developer app. Found on 18
  December, after the first version of this pull request was written
  on OAuth 1.0a, from search results quoting X's docs, which cannot be
  opened from the cloud.
- A thread is a post and replies to it, each naming the one before in
  `reply.in_reply_to_tweet_id` of `POST /2/tweets`. The call takes no
  key that makes a repeat a no-op. X refuses a post that says the same
  as a recent one of the account's, which stops a repeat from showing
  twice, but not from failing.
- X counts a post's length by weight, in
  `twitter-text/config/v3.json`, read on 18 December 2026: 280 at most,
  one for every code point up to U+10FF and a few punctuation ranges,
  two for everything else, the three dots `…` included, and 23 for a
  link, whatever its length. An account with X Premium posts up to
  25,000 through `POST /2/tweets`, as guides read on 19 December 2026
  say, with no field to ask for it: the same call, refused as too long
  for an account without the plan. docs.x.com could not be read from
  where this was written, so the thread keeps each post's 280 form
  beside it and falls back to it on that refusal.
- X takes at most one cashtag in a post, `$ETH`, and refused the last
  post of the brief of 21 December 2026 for a second one. The app never
  changes the words for it, as the user asked the same day. A story's
  cashtags are coloured as its tag is, those past the first in red, on
  its cards and in the preview, and while the brief is posted on X it is
  not published until none is red, `Network.Takes`. The first post, which
  the app words itself, names fewer headlines instead.
- Prices, from guides and not seen in X's console: $0.015 a post, $0.20
  a post with a link, $0.005 a post read. A brief of eight stories is
  nine posts, $0.135, about $4 a month, in the monthly X budget of
  Settings.

## Five simulations

### 1. Who may know about whom: X under publishing, as Kit is

`internal/publish/x/` knows X's API and nothing of briefs, beside
`internal/publish/kit/`. `internal/publish/` gains `Network`, what a
place to post a thread can do: post a text, as a reply to an ID or not,
find a post the account already made with a text, and fit a text to its
length. The words of the thread come from `internal/brief/`, which
already makes the subject, the Markdown and the email from the stored
brief. Names crossing: `publish.Network`, `brief.Thread`. A second
network, Farcaster, is a second package under `publish/` and nothing
else. Costs one interface with one implementation for now.

### 2. What changes together: the thread inside Kit's package

The thread goes with the email, so `kit.Send` posts it after the send.
No new boundary. But X then fails a send to Kit, a retry of Kit's send
posts again, and Kit's package learns OAuth. Two services that fail
apart are tied together. Rejected in every other simulation.

### 3. Where state lives: the thread as a record in the brief

The brief already keeps how its email went, `Post`, `Step`, `Sent`. The
thread is kept beside it, `Brief.Threads`, one per network: the texts as
they were made when Publish was pressed, and for each post whether it
was asked for and the ID X gave it. A post is marked asked before the
call and gets its ID after it. A post asked for with no ID is first
looked for, and only posted when it is not found: a reply as the
account's own reply to the post before, among the posts made since it,
since X rewrites a word it takes for a link and a thread answers each
post once, and a first post by its words, those links aside. Post again goes on from the first post with no ID, so
nothing is posted twice and nothing is posted that the user did not see
as Publish was pressed. The decision log is not the place: it records
the user's acts, and the email's publish line is already there. Costs
one field in `brief.json`, read by older builds as nothing.

### 4. What runs together: posting after the email, apart from it

The email is what matters, and X is a place it is told about. So the
thread starts once Kit took the send, never before and never in place of
it, runs as work of its own, and a failure on X never touches the
email's step or the brief's state. A scheduled brief posts once it went
out. Post again on the same button the email went from. Costs a second
step after Publish that the interface has to show when it stops.

### 5. What a test has to build: words, counting and calls apart

The words of the thread, root and stories, are a pure function of
`brief.Brief`, tested by table. Counting and cutting to X's weight are
pure functions of a string, tested with hand-counted cases and the
weights of `v3.json`. The sign-in's hash is tested against RFC 7636's
own example. The calls go to a fake X in a test
server, the answers are read by one parser that is fuzzed, and posting a
thread with an answer lost is tested on the fake that keeps what it
took. Nothing needs Kit, a model or the network. This simulation asks
for the same parts as 1 and 3.

## What converges

- Four of five keep X apart from Kit, and apart from the email's step: a
  failure on X never touches what went out by email. Only 2 tied them,
  and it fails the rule that a send is never made twice.
- 1, 3 and 5 put the words in `internal/brief/`, the counting and the
  calls in `internal/publish/x/`, and the order of the calls, with what
  is written before each, in `internal/publish/`, the way the email
  already goes.
- 3 and 4 keep the thread in the brief, made when Publish is pressed,
  each post written as asked before its call and with its ID after.
- Only 1 names `Network` as an interface now. Casting each brief to
  Farcaster is designed beside this, so a second network is in sight,
  and the interface costs little. It came in the publishing pull
  request: `internal/publish/x` already imports `internal/publish`, so
  the publisher can only reach X through an interface, and its tests
  post on a fake network with no server.
- The review asked for three alternatives the simulations did not draw:
  the thread in a file of its own beside `brief.json`, posting as a job
  of the queue, and finding a lost post by its place in the thread. The
  third is taken, see 3. The first splits one brief's publishing over two
  files written apart. The second is how the email is not sent either,
  so a post would wait behind a collection.

## The decision

```
interface   the status in the preview's head, its panel over the email,
            Publish's Post again
app         the binding that starts the thread after the email went
publish     Publisher.Share: one thread per network, a post at a time,
            Brief.Threads written before each call and after it
brief       Thread: the first post, fewer headlines when it is long,
            and one per story, whole
publish/x   Count and Fit to X's weight, the sign-in, Post and Find
keys        the X sign-in: the app's Client ID and the refresh token
```

It is built in four pull requests, each one self-contained:

1. The words and the calls: `brief.Thread`, `internal/publish/x/` with
   its counting, cutting, posting and finding, the sign-in's page, code
   and tokens, and this record. Nothing calls it yet.
2. Connect X in Settings: the Client ID pasted, X's page opened in the
   browser profile links open in, the one answer taken on the callback
   address, and the sign-in kept in a key file of its own,
   `keys.XPosting`, refreshed once when it runs out, the new pair kept
   before it is used. Nothing posts yet.
3. Publishing: `Brief.Threads`, `Publisher.Share` and `publish.Network`,
   with the posts and the look ups counted in the X budget. No setting
   turns it on: a brief is posted on X while X is connected in
   Settings, and Remove there stops it, since a switch beside the
   sign-in would say the same thing twice. Publish's box names the
   account and the posts, so the one click that posts says so. Only a
   brief sent now is posted by itself, at once. One scheduled keeps its
   thread for Post again, by hand, since nothing runs on a timer, as
   the user chose on 18 December 2026. Each post is kept long and
   short, `ThreadPost.Short`, and the first refusal as too long posts
   that post and every post after it short.
4. The interface: the status and its panel, shown only when posting
   stopped, and Post again. `review.Preview` carries each thread's
   posts by their first line, why it stopped and whether it posts now,
   and the app tells the window each post as it goes,
   `Publisher.Posted`. The status says "X stopped at 2 of 6" in red, or
   "Not on X yet" for a brief sent at a set time, and opens a panel of
   the posts. Publish says Post again whatever its arrow picked, so a
   stopped thread is never behind Send a test, `PostAgain` posts what
   is left, and a toast says once that it stopped. Since 22 December
   2026 the button says Post the rest, because Post again read as the
   whole brief going out twice.
5. X is a tile under Publish to in Settings, beside Kit and Substack,
   as the user asked on 19 December 2026 once the tiles came with
   Substack, so its switch, `publish_x`, now turns posting on and off,
   which step 3 left to the sign-in. It is on by default, so a Mac
   connected before posts as it did. A brief sent through Substack keeps
   its thread as its email is copied, as one sent through Kit keeps it
   as Publish is pressed, and Mark sent posts it at once. One a
   collection finds sent keeps it for Post again. Publish's box names X
   among the places, and no longer the account or the posts.

## What follows

- It costs about $4 a month in posts. A post looked for after its answer
  was lost costs a look up of the account and up to ten posts read,
  $0.010 and $0.005 each. The budget is charged the most, $0.06, since
  how many posts X read is not counted. These count in the X budget
  too, shared with collecting: a month collecting spent stops the
  thread, which says so.
- It buys every brief on X with no work by hand, story by story, each
  one liked, reposted and answered on its own.
- A word in a blurb that X takes for a link, `ethereum.org`, makes that
  post a post with a link, counted as 23 and paid as a link. It is
  counted that way here, so the cut stays right. Whether to break such
  words waits until one is seen in a brief.
- The callback address is plain http, the one such address the app
  uses. It never leaves the Mac, and X allows no https on 127.0.0.1. Only
  the code comes back on it, which is worth nothing without the
  verifier the app alone holds.
- X comes back to the app through a listener on 127.0.0.1 rather than
  a URL scheme of the app's own, `ethertimes://`. X's guide for native
  apps names the loopback address, a scheme would need the bundle to
  claim it in `Info.plist` and the signed build to reach the user before
  Connect works, and any app may claim the same scheme. The listener is
  there only while Connect waits, ten minutes at most, and takes only
  the answer with its own state.
- It is less safe, by a bounded trade the user said yes to on 18 December 2026: for
  up to ten minutes any program on the Mac, or a page in its browser,
  can reach that address, and the worst it can do is end the sign-in.
  The key file keeps a refresh token that posts as the user, mode 0600
  like every key, and Remove tells X to take it back.
- It would show wrong if X refused replies to the account's own posts
  in a row, or if a lost answer were common enough that the reads cost
  more than the posts. The log says each post's outcome, never its
  text.

## Later: social networks with no email

Simulation 4 put the thread after the email, never in place of it. On
19 December 2026 the user planned to leave Kit and said each place
switched on gets the brief, whether an email goes out or not. With no
place that emails switched on, Publish now posts the threads alone,
now, through `publish.PostOnly`, see
[each brief a thread on Farcaster](2026-12-19-each-brief-a-thread-on-farcaster.md#later-social-networks-with-no-email).
With an email, the thread still follows it.

## Later: the post it stopped at can be reworded

On 21 December 2026 X refused the last post of a thread for its words,
and nothing in the app could change them. The panel of the
stopped thread now holds that post in a field, whole, and what the user
types there is what Post the rest posts, `publish.Reword`. Only that
post: those before it are out, and those after it go as the brief said
them until one of them stops too. The email and the brief stay as they
went.

A post whose answer was lost may be out in its old words, so those are
kept beside the new ones, `ThreadPost.Was`, and looked for first. The
same words a network refuses to take twice, new ones it does not. So a
post that went unanswered, `ThreadPost.Unanswered`, and is not found goes
out in new words only when the look up saw every post that could be it.
Otherwise the thread stops and says so. A post the network refused was
never out, `publish.ErrNotOut`, and is reworded freely.

The app never cuts what the user typed: refused as too long, the thread
stops. Post the rest ends a dictation in the field, waits for its last
words, and posts nothing when they were not kept.

Words the network is known to refuse are kept as typed and said under the
post, and stop the thread before a call that costs money. Nothing of
this is in the decision log, as nothing of a thread is: the publish line
keeps what the brief said.

## Later: the first story opens the thread

On 26 December 2026 the user asked why anybody would click the first
post, which named the brief, three headlines and "Full newsletter: link
in bio": "So I would prefer to just post the stories from top to bottom."
A feed shows one post of a thread, so that post is now the brief's first
story, whole, and each story after it is a reply. They spoke of X. The
session gave Farcaster the same thread, since the words are made in one
place for both, and a summary is no better a start there.
No post names the brief, says how many stories follow or where the
newsletter is. What the user puts on top of the brief opens the thread:
they chose to keep picking it themselves over the app picking it for
them.

What the first post needed goes with it. The subject may hold any number
of cashtags again, since no post says it, and `brief.Thread` no longer
asks a network what fits, so `Network.Fits` says only whether the user's
own words are too long. A brief of eight stories is eight posts, about
$0.12 in place of $0.135. A thread kept in a brief before this goes out
as it was kept.
