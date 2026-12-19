package main

import (
	"ethertimes/internal/keys"
	"ethertimes/internal/publish/farcaster"
	"ethertimes/internal/sources"
	istore "ethertimes/internal/store"
)

// Casting on Farcaster: the user saves the Neynar API key and the UUID
// of the signer Neynar keeps for the account under Keys in Settings, and
// switches Farcaster on under Publish to, where it is off until they
// have the account, as they asked on 19 December 2026. The brief is then
// cast as a thread once its email went out, as it is posted on X, see
// publish.Share.

// theFarcaster is Farcaster in the name of the account whose signer is
// saved, reading the key, the signer and the channel at each call, so a
// change in Settings counts from the next cast.
func (s *EtherTimes) theFarcaster() *farcaster.Farcaster {
	client := s.neynar
	if client == nil {
		client = sources.Client()
	}
	return &farcaster.Farcaster{
		Client: client, Base: s.neynarAt,
		Key:    func() (string, error) { return s.store.keys.Get(keys.Neynar) },
		Signer: func() (string, error) { return s.store.keys.Get(keys.FarcasterSigner) },
		Channel: func() string {
			var c string
			s.store.data.Read(func(d *istore.Data) { c = d.Text(istore.FarcasterChannel) })
			return c
		},
	}
}

// farcasterOn says Farcaster is switched on under Publish to, with the
// Neynar key and the signer saved.
func (s *EtherTimes) farcasterOn() bool {
	var on bool
	s.store.data.Read(func(d *istore.Data) { on = d.On(istore.PublishFarcaster) })
	return on && s.store.keys.Has(keys.Neynar) && s.store.keys.Has(keys.FarcasterSigner)
}
