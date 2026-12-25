package collect

import (
	"maps"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// Starting are the free sources the spec names by name: the two forums,
// ethereum/pm, merged EIPs and ERCs, a client and the consensus specs,
// their releases and security advisories, the EF blog and the
// Farcaster ethereum channel. The app adds them the first time it opens,
// so its first collection reads something before Tim has added anything.
// X accounts and searches cost money and are Tim's to choose, so none are
// among them. The X accounts Tim took on 21 December 2026 are among the
// starting sources of their kind, see Picked.
var Starting = []store.Source{
	{Kind: store.KindForum, Address: "https://ethresear.ch"},
	{Kind: store.KindForum, Address: "https://ethereum-magicians.org"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/pm/issues"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/EIPs/pulls"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/ERCs/pulls"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/go-ethereum"},
	{Kind: store.KindGitHub, Address: "https://github.com/ethereum/consensus-specs"},
	{Kind: store.KindFeed, Address: "https://blog.ethereum.org/feed.xml"},
	{Kind: store.KindFarcaster, Address: "https://farcaster.xyz/~/channel/ethereum"},
}

// AddStarting adds the starting sources once, as at, before anything
// else Tim has, and the starting sources of each kind, Kind.Starting,
// whenever the app has none of them in any state, so a folder made before
// a kind came reads them too, and one Tim removed stays removed. It
// removes a source whose kind's reader does not know its address,
// Kind.Knows, one an older build added that this one no longer reads, or
// one a newer build added that this one does not read yet, and marks it
// Unknown, so it comes back once a build knows it again, issue 241. It
// writes an address an older build kept in a site's own way as the link
// it stands for, see asLink, makes a forum an older build kept as its
// feed the forum, see forum.Recognise, and removes a source that is then
// a second one at the address of another, which an older build adds when
// the account is typed there or suggested again.
func AddStarting(st *store.Store, kinds Kinds, at time.Time) error {
	return st.Update(func(d *store.Data) error {
		for _, s := range d.Sources {
			s.Readdress(s.Kind, asLink(kinds[s.Kind], s.Address))
			// A forum an older build kept as its feed is read as the
			// forum, see forum.Recognise.
			if s.Kind == store.KindFeed {
				if f := kinds[store.KindForum]; f.Recognise != nil {
					if address, _ := f.Recognise(s.Address); address != "" {
						s.Readdress(store.KindForum, address)
					}
				}
			}
		}
		if !d.Started {
			d.Started = true
			addEach(d, Starting, at)
		}
		for _, k := range slices.Sorted(maps.Keys(kinds)) {
			addEach(d, kinds[k].Starting, at)
		}
		for i, s := range d.Sources {
			k, ok := kinds[s.Kind]
			knows := !ok || k.Knows == nil || k.Knows(s.Address)
			if s.State == store.Removed {
				// One an older build removed comes back as it was once
				// its kind knows it again, unless it is listed already,
				// at the same address.
				if s.Unknown && knows && !listedAt(d, s) {
					s.State, s.Was, s.Unknown = s.Was, "", false
					if s.State == "" {
						s.State = store.Active
					}
				}
				continue
			}
			if !knows {
				s.Was, s.State, s.Unknown = s.State, store.Removed, true
				continue
			}
			if slices.ContainsFunc(d.Sources[:i], func(o *store.Source) bool { return same(o, s) }) {
				s.Was, s.State = s.State, store.Removed
			}
		}
		return nil
	})
}

// same says o is listed at the address of s, of its kind.
func same(o, s *store.Source) bool {
	return o != s && o.State != store.Removed && o.Kind == s.Kind && strings.EqualFold(o.Address, s.Address)
}

// listedAt says another source of d is listed at the address of s.
func listedAt(d *store.Data, s *store.Source) bool {
	return slices.ContainsFunc(d.Sources, func(o *store.Source) bool { return same(o, s) })
}

// readdress gives s, which moved, the address it is at now. Where another
// source is listed there already the two are one: the one that is read
// stays, s when both are not, and the other is removed, so nothing is
// read twice. One the user removed while it was read stays as it was.
func readdress(d *store.Data, s *store.Source, address string) {
	if s.State == store.Removed {
		return
	}
	at := *s
	at.Readdress(s.Kind, address)
	for _, o := range d.Sources {
		if o == s || !same(o, &at) {
			continue
		}
		if o.Due() {
			s.Was, s.State = s.State, store.Removed
			return
		}
		o.Was, o.State = o.State, store.Removed
	}
	s.Address = at.Address
}

// asLink is a source's address as a link. Every source is one, as Tim
// asked on 17 December 2026, so a source is named the same way on every
// site. A build before then kept an X account as @name and a Farcaster
// account or channel as @name or /name, which its kind's Older writes
// as the link it stands for. Any other address is kept as it is.
func asLink(k Kind, address string) string {
	if k.Older == nil {
		return address
	}
	if link := k.Older(address); link != "" {
		return link
	}
	return address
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
