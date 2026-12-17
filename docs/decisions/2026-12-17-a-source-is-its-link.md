# A source is its link

17 December 2026.

## The problem

The user pasted `https://x.com/etheconomiczone` into the search on
Sources and found nothing, though the app reads that account. He said:
"we designated this @profile name signifier and associated it with just
one specific platform", and "Twitter shouldn't just have the sovereignty
over this @profile name designation. So let's make sure that sources are
just URLs."

On main at ddb3e87:

- `x.Recognise` kept an account as `@name`, and `farcaster.Recognise` an
  account as `@name` and a channel as `/name`. Every other kind kept a
  link, and a search its words.
- Sources' search matches what is typed inside a row's name, kind or
  address, so a link never matched an account kept as `@name`.
- The address is in `ethertimes.json`, which an older and a newer build
  both read, a written Boundary. The wider search for sites like a
  source is keyed by `"like "` and the source's kind and address, in
  `Data.Searches`, `Data.Looked` and `Source.Search`.
- The decision log names a source by its ID, never by its address.

## Five simulations

1. **Who may know about whom: each kind owns its links.** `Recognise`
   gives the page as the address, and the app writes an older address as
   the link its kind's `Older` gives, when it opens. Only
   `internal/collect` and the kind packages change. Nothing above them
   learns a new name. A new kind of account needs nothing more.
2. **Where state lives: a versioned migration in `internal/store`.** The
   store would rewrite addresses by a file version. It would have to know
   that `@` means X and `/` Farcaster, the one thing ARCHITECTURE.md says
   only `collect.Readers` knows. Dropped.
3. **What changes together: keep `@name`, show the link.** Sources would
   show and search the page while the file keeps `@name`. Two names for
   one thing, and the @ still belongs to X in the file. Every new site
   with accounts would need a notation of its own. Dropped.
4. **A notation of our own: `x:@name`, `farcaster:@name`.** It removes
   the clash between sites but is still no link, cannot be opened or
   pasted, and is a second way to write what a link already says.
   Dropped.
5. **What a test has to build: key everything by source ID.** The wider
   search could be keyed by the source's ID, so a new address changes no
   key. Right for new keys, but the keys already in the user's file would
   still need renaming once, so it adds a change without saving one.
   Kept as the way to go if a source's address ever changes again.

## What converges

Every simulation that keeps working keeps the address in the kind's
hands (1, 5). The keys made from an address are renamed with it, in the
store, where their one spelling now lives, `store.LikeKey`, beside
`store.LookedKey`. An older build that adds `@name` beside a link is
undone on the next open by keeping the source added first.

## The decision

Simulation 1, with the store renaming the keys.

```
internal/collect   AddStarting: asLink, then Data.Readdress, then remove a second source at one address
internal/sources/x, internal/sources/farcaster   Recognise, Handle and ParseAddress read links alone, Older reads the old forms
internal/store     LikeKey, Readdress
```

An @ or a / means nothing anywhere else. Typed `@name` or `/name` is
words like any other, which narrow the list and name no source, as the
user asked once more on 17 December 2026: "a source is added by its
URL. Full stop." The old forms are read in one place, each kind's
`Older`, which only `AddStarting` asks, so a folder written before is
rewritten once. Sources' search also matches the address
Go makes of what is typed, `SourceAddress`, so a link pasted from
twitter.com or with a share's `?s=` finds its account.

## What follows

- An older build reads the new file: its X and Farcaster readers read
  links already, and Sources shows the whole link. Typing `@name` there
  adds a second source, which this build removes when it opens.
- The email still credits a post as `@author`. That is the label of the
  post's link, not a source, so it stays.
- It was wrong if a kind ever needs an address that is no page, like a
  search. Then that kind keeps words, as Exa does, and says why.
