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
  account. Casts of 10,000 bytes and chained casts are open to every
  account since 23 October 2026, but Neynar's cast call cannot make
  either. Embeds are left out, the thread has no links.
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
key and the rule of a channel's name, `store.ChannelName`. Nothing in
`publish/` changes. Costs one package.

### 2. What changes together: one Farcaster package for reading and casting

Both call Neynar, so one package could hold both. But the reader is a
`sources.Reader` with a budget and a schedule of its own, and casting
is a step of publishing. A change to how casts are read would make a
publishing change to review. Rejected.

### 3. Farcaster's own thread: chained casts sent to a node

Farcaster's node takes chained casts since 23 October 2026
(snapchain, `ChainCast` in `proto/definitions/message.proto`), its own
form of a thread, made at once. The app would sign casts itself with a
key it holds for the account and send them to a node or a hub, with no
Neynar between. But the app would then keep an Ed25519 key of the
account, register it on chain, and know a node's API, which is far more
to hold safe than a signer UUID Neynar keeps, and Neynar's
`PostCastReqBody` has no chain and no type of cast to reach it through.
Rejected while Neynar cannot make one.

### 4. The whole brief as one cast

Every account may cast 10,000 bytes since the same date (snapchain
`version.rs`). One cast would be one call, nothing to chain and nothing
to find again halfway. But Farcaster's apps show a long cast folded,
the stories would not each be a cast people answer or recast, as on X,
and Neynar's body has no type of cast for 10,000 bytes either. Rejected
for the same thread on every network.

### 5. Where state lives: the signer as a key, the channel as a setting

The signer UUID, with the API key, casts in the user's name, so it is
kept as a key is, a file of mode 0600 through `internal/keys`, never
shown again, `keys.FarcasterSigner`. An address that holds it is never
said in an error, `publish.Call`. The channel is no secret and the user
may change it, so it is a setting beside the switch,
`farcaster_channel`, `ethereum` until changed, kept as the channel's
name, `store.ChannelID`. The thread itself is `Brief.Threads` as for X,
under `store.NetworkFarcaster`, posted by `publish.Share` after the
email, with Neynar's `idem` keeping a cast asked for again to one even
before `Find` runs. Costs a key file and two settings.

## What converges

The designs that stay keep Farcaster where the record for X put it: a
package under `publish/`, a `Network`, and no change to `Share`. The
only new homes are a key kind and two settings, which are what every
place under Publish to has. Farcaster's own thread and the one long
cast wait until Neynar can make them.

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
line under Publish, with Post again, beside X's when both stopped.

## Later: social networks with no email

On 19 December 2026 the user made it plain that each place switched on
gets the brief, whether an email goes out or not. So with Kit and
Substack both off, Publish posts the brief on the social networks
alone, now, through `publish.PostOnly`, beside `Send` and `MarkSent`:
the brief is marked sent with no email, `Email.NoEmail`, its publish
line logged once and its threads frozen, and `Share` posts them by the
same rules.
