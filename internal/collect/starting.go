package collect

import (
	"maps"
	"slices"
	"time"

	"ethertimes/internal/store"
)

// Starting are the free sources the spec names by name: the two forums,
// ethereum/pm, merged EIPs and ERCs, a client and the consensus specs,
// their releases, issues and merged pull requests, the EF blog and the
// Farcaster ethereum channel. The app adds them the first time it opens,
// so its first collection reads something before Tim has added anything.
// X accounts and searches cost money and are Tim's to choose, so none are
// among them.
var Starting = []store.Source{
	{Kind: store.KindForum, Address: "https://ethresear.ch"},
	{Kind: store.KindForum, Address: "https://ethereum-magicians.org"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/EIPs/pulls"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/ERCs/pulls"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/go-ethereum"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/consensus-specs"},
	{Kind: store.KindFeed, Address: "https://blog.ethereum.org/feed.xml"},
	{Kind: store.KindFarcaster, Address: "/ethereum"},
}

// AddStarting adds the starting sources once, as at, before anything
// else Tim has, and the starting sources of each kind, Kind.Starting,
// whenever the app has none of them in any state, so a folder made before
// a kind came reads them too, and one Tim removed stays removed. It
// removes a source whose kind's reader no longer knows its address,
// Kind.Knows, which an older build added.
func AddStarting(st *store.Store, kinds Kinds, at time.Time) error {
	return st.Update(func(d *store.Data) error {
		if !d.Started {
			d.Started = true
			addEach(d, Starting, at)
		}
		for _, k := range slices.Sorted(maps.Keys(kinds)) {
			addEach(d, kinds[k].Starting, at)
		}
		for _, s := range d.Sources {
			if k, ok := kinds[s.Kind]; ok && k.Knows != nil && s.State != store.Removed && !k.Knows(s.Address) {
				s.Was, s.State = s.State, store.Removed
			}
		}
		return nil
	})
}

// addEach adds each of srcs as an active source, as at, but for one the app
// has already, of any state.
func addEach(d *store.Data, srcs []store.Source, at time.Time) {
	for _, src := range srcs {
		if slices.ContainsFunc(d.Sources, func(s *store.Source) bool { return s.Kind == src.Kind && s.Address == src.Address }) {
			continue
		}
		src.ID, src.State, src.Added = d.NewID(), store.Active, at
		d.Sources = append(d.Sources, &src)
	}
}
