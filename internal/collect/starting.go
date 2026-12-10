package collect

import (
	"time"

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
// else Tim has. One he removed later does not come back.
func AddStarting(st *store.Store, at time.Time) error {
	return st.Update(func(d *store.Data) error {
		if d.Started {
			return nil
		}
		d.Started = true
		for _, src := range Starting {
			src.ID, src.State, src.Added = d.NewID(), store.Active, at
			d.Sources = append(d.Sources, &src)
		}
		return nil
	})
}
