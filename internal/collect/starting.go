package collect

import (
	"slices"
	"time"

	"ethertimes/internal/sources/data"
	"ethertimes/internal/store"
)

// Starting are the free sources the spec names by name: the two forums,
// ethereum/pm, merged EIPs and ERCs, the releases of a client and of the
// consensus specs, the EF blog and the Farcaster ethereum channel. The
// app adds them the first time it opens, so its first collection reads
// something before Tim has added anything. X accounts and searches cost
// money and are Tim's to choose, so none are among them.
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
// else Tim has, and the dashboards, data.Starting, once, which came
// later, so a folder made before them reads them too. One he removed
// later does not come back.
func AddStarting(st *store.Store, at time.Time) error {
	return st.Update(func(d *store.Data) error {
		if !d.Started {
			d.Started = true
			addEach(d, Starting, at)
		}
		if !d.StartedDashboards {
			d.StartedDashboards = true
			addEach(d, data.Starting(), at)
		}
		// A dashboard the reader no longer knows, a series of a build
		// before the sites were walked, is removed, never read again.
		for _, s := range d.Sources {
			if s.Kind == store.KindData && s.State != store.Removed && !data.Known(s.Address) {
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
