# Each brief a thread on Farcaster

## The problem

The user asked on 14 December 2026 for Publish to send the brief through
Kit and to Farcaster too, each place reconciled on its own, so a retry of
one never sends the other again. On 19 December 2026 they asked for
Farcaster to be a tile under Publish to in Settings, like Kit, Substack
and X, switched off until they have the account, since Farcaster's
sign-up never sent them its code. They also said they plan to leave Kit:
a brief is made every day, and each place switched on gets it by its
own rules.

[Each brief a thread on X](2026-12-18-each-brief-a-thread-on-x.md)
already built the part every social network shares: `publish.Network`,
`brief.Thread` for the words, `Brief.Threads` for what was asked and what
went out, and `publish.Share`, which posts after the email and never
twice. That record named Farcaster as "a second package under
`publish/` and nothing else". This record checks that it is, against
what Farcaster and Neynar do differently from X.

What was read on 19 December 2026, from GitHub, since docs.neynar.com
and api.neynar.com cannot be reached from where this was written:
Neynar's API reference (github.com/neynarxyz/OAS, of 2 December 2026)
and Farcaster's node (github.com/farcasterxyz/snapchain). Not checked by
a call: whether Neynar casts a text over 320 bytes as a long cast by
itself, and what /ethereum asks of an account before it may cast there.

- A cast is `POST /v2/farcaster/cast` with the API key in `x-api-key`
  and `signer_uuid`, a key Neynar keeps that casts in the account's name
  once the user approved it. A signer UUID works only with the API key
  that made it. Sign In With Neynar is deprecated for Neynar's own
  signers.
- A cast answers a cast, `parent`, or goes into a channel,
  `channel_id`, never both. So the first cast of a thread goes into the
  channel and each reply answers the cast before it.
- A cast carries `idem`, a key of about 16 letters: the same key asked
  for again is the same cast.
- A cast holds 320 bytes, and a long cast 1,024 bytes for every
  account. Embeds are left out, the thread has no links.
- The account's own casts, replies too, are `GET
  /v2/farcaster/feed/user/casts?fid=…&include_replies=true`, and its
  FID is the signer's, `GET /v2/farcaster/signer`.

## Five simulations

### 1. Who may know about whom: a package beside X's

`internal/publish/farcaster/` knows Neynar's API and nothing of briefs,
beside `internal/publish/x/`, and is a `publish.Network`. The app's
`networks()` adds it while its switch is on and its key and signer are
saved. The reader of casts as a source, `internal/sources/farcaster/`,
stays apart: it reads, this one writes, and they share only the API
key. Nothing in `publish/` changes. Costs one package.

### 2. What changes together: one Farcaster package for reading and casting

Both call Neynar, so one package could hold both. But the reader is a
`sources.Reader` with a budget and a schedule of its own, and casting
is a step of publishing. A change to how casts are read would make a
publishing change to review. Rejected.

### 3. Where state lives: the signer as a key, the channel as a setting

The signer UUID, with the API key, casts in the user's name, so it is
kept as a key is, a file of mode 0600 through `internal/keys`, never
shown again, `keys.FarcasterSigner`. The channel is no secret and the
user may change it, so it is a setting beside the switch,
`farcaster_channel`, `ethereum` until changed, kept as the channel's
ID however it was typed, `store.ChannelID`. The thread itself is
`Brief.Threads` as for X, under `store.NetworkFarcaster`. Costs a key
file and two settings.

### 4. What runs together: the same Share, nothing of its own

A Farcaster thread is posted by `publish.Share` after the email, as X's
is, with Post again for a brief sent at a set time. A lost answer is
found again by `Find` among the account's latest casts, by its words
and the cast it answers, and Neynar's `idem`, from the words and the
cast answered, keeps a cast asked for again to one even before `Find`
runs. Neynar's plan is paid by the month, not per cast, so a cast costs
no budget of the app's, `Cost` 0, which `Share` already allows. A
refusal as too long is cast again cut to 320 bytes, which `Share`
already does with a network's short form. Costs nothing new.

### 5. What a test has to build: a fake Neynar

A fake Neynar in a test server checks the key, approves one signer and
not another, keeps casts with their parent, channel and `idem`, loses
an answer on purpose, and lists the account's casts. The answers are
read by one parser that is fuzzed. Cutting by bytes is a table test,
letters of two bytes included. The app's wiring is tested against a
server that records what it was asked. Nothing needs the network.

## What converges

All five keep Farcaster where the record for X put it: a package under
`publish/`, a `Network`, and no change to `Share`. The only new homes
are a key kind and two settings, which are what every place under
Publish to has.

## The decision

- `internal/publish/farcaster/`, a `publish.Network` through Neynar's
  API v2: the first cast into the channel, each reply to the cast
  before, `idem` from the words and the parent, `Find` among the
  account's 25 latest casts, a text cut by bytes, 320 and 1,024, at the
  last whole word with three dots, as X's.
- `keys.FarcasterSigner`, the signer UUID, beside the Neynar API key
  the sources already use.
- Settings `publish_farcaster`, off, and `farcaster_channel`,
  `ethereum`, on a tile of its own under Publish to.
- The Publish box names Farcaster among the places, and Post again's
  box names every thread left.

## What follows

When the user has the account, they make or pick the signer in Neynar's
developer portal, under their app's Agents and bots, save its UUID
under Keys, and switch Farcaster on. Whether /ethereum takes casts from
a new account, and whether Neynar casts a long text by itself, is seen
on the first brief. A cast refused for either says so in the thread's
line under Publish, with Post again.
