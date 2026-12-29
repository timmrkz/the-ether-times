package events

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/sources"
	"ethertimes/internal/sources/data"
)

// Index is DefiLlama's lists as research looks a thing up in them: every
// project it lists, for what a name of the news is, every hack, for the day of
// one told again as new, and with growthepie's list of the chains the names a
// question may be looked up by. Each is asked for when the first
// story needs it and kept in memory for Relist, in no file, so an app that
// researches nothing reads neither. With no Client it knows nothing and asks
// nobody. It is safe for runs at once.
type Index struct {
	Client *http.Client
	// Now is the clock, time.Now when nil.
	Now func() time.Time

	projects list[[]Listing]
	hacks    list[[]Hack]
	chains   list[[]byte]
	names    list[data.Names]
}

// list is one list as it was last read.
type list[T any] struct {
	// turn is held by the one that reads or asks, see list.of.
	turn turn
	// read is when it was read, and failed when it last could not be.
	read, failed time.Time
	all          T
}

// turn is a lock that a caller who is stopped no longer waits for.
type turn struct {
	once sync.Once
	free chan struct{}
}

func (t *turn) take(ctx context.Context) error {
	t.once.Do(func() { t.free = make(chan struct{}, 1) })
	select {
	case t.free <- struct{}{}:
		return nil
	case <-ctx.Done():
		return context.Cause(ctx)
	}
}

func (t *turn) give() { <-t.free }

// How long a list may take to come, and how long after it could not be read
// nobody asks for it again: it buys a story one sentence or one date, so no
// research waits long for it, nor each one after the other.
const (
	listTimeout = 10 * time.Second
	listAgain   = 10 * time.Minute
)

// of is the list, read again once it is Relist old. A run that needs it
// while another reads it waits for that one, until it is stopped. A list that
// cannot be read is given as it was, with why it could not.
func (l *list[T]) of(ctx context.Context, x *Index, address string, parse func([]byte) (T, error)) (T, error) {
	if err := l.turn.take(ctx); err != nil {
		var none T
		return none, err
	}
	defer l.turn.give()
	if x.Client == nil {
		return l.all, nil
	}
	now := time.Now()
	if x.Now != nil {
		now = x.Now()
	}
	within := func(since time.Time, d time.Duration) bool {
		return !since.IsZero() && !since.After(now) && now.Sub(since) < d
	}
	if within(l.read, Relist) || within(l.failed, listAgain) {
		return l.all, nil
	}
	all, err := fetched(ctx, x.Client, address, parse)
	if err != nil {
		// One who was stopped says nothing of the list.
		if ctx.Err() == nil {
			l.failed = now
		}
		return l.all, err
	}
	l.all, l.read = all, now
	return all, nil
}

// fetched is the list at address as it stands there now.
func fetched[T any](ctx context.Context, client *http.Client, address string, parse func([]byte) (T, error)) (T, error) {
	ctx, stop := context.WithTimeout(ctx, listTimeout)
	defer stop()
	ans, err := sources.Fetch(ctx, client, sources.Call{Address: address, Most: maxIndex})
	if err != nil {
		var none T
		return none, err
	}
	return parse(ans.Body)
}

// Hacks is every hack DefiLlama lists, the newest first.
func (x *Index) Hacks(ctx context.Context) ([]Hack, error) {
	return x.hacks.of(ctx, x, hacksAPI, ParseHacks)
}

// lockedAPI is DefiLlama's list of what is locked in every protocol, 7 MB and a
// second or two.
const lockedAPI = "https://api.llama.fi/lite/protocols2"

// Names is the chains and the apps there are, by what a story may call them.
// Without either list there are none, and the next one who asks tries again.
func (x *Index) Names(ctx context.Context) (data.Names, error) {
	chains, err := x.chains.of(ctx, x, data.GrowthepieMaster, func(doc []byte) ([]byte, error) { return doc, nil })
	if chains == nil {
		return data.Names{}, err
	}
	return x.names.of(ctx, x, lockedAPI, func(doc []byte) (data.Names, error) { return data.ReadNames(chains, doc) })
}

// Project is the one project DefiLlama lists by exactly name, its capitals
// too, false for none and for a name two share, which says of neither which
// is meant. A name's first word is not enough: about half of those found by
// it were another project, Titan Locker for Titan Builder.
func (x *Index) Project(ctx context.Context, name string) (Listing, bool, error) {
	all, err := x.projects.of(ctx, x, protocolsAPI, func(doc []byte) ([]Listing, error) {
		all, err := ParseListings(doc)
		for i := range all {
			// What it holds is not looked up here, and is most of the list.
			all[i].Locked = nil
		}
		return all, err
	})
	var found Listing
	n := 0
	for _, l := range all {
		if l.Name == name {
			found = l
			n++
		}
	}
	return found, n == 1 && !slices.Contains(noThing, found.Category), err
}

// noThing are the kinds of rows that say nothing of what a reader asks: an
// exchange is known by its name, and a chain's own bridge is listed by the
// name of the chain, so Manta Pacific would be a bridge.
var noThing = []string{"CEX", "Canonical Bridge"}

// Page is DefiLlama's page of the project.
func (l Listing) Page() string { return "https://defillama.com/protocol/" + l.Slug }

// Is says what the project is, and that it is one, since "lists Midas RWA under
// RWA" was told as Midas being a real world asset: the kind DefiLlama lists it under and the
// first sentences of its own account of itself there. A project writes that
// account itself, and the drafts and the fact check read it as a source, so
// praises leaves out each sentence that says how good it is. "" for one with
// neither.
func (l Listing) Is(praises func(string) bool) string {
	var says string
	for _, s := range strings.SplitAfter(l.Text, ". ") {
		if praises(s) {
			continue
		}
		if len([]rune(says+s)) > maxAccount {
			break
		}
		says += s
	}
	says = strings.TrimSpace(says)
	switch {
	case says == "" && l.Category == "":
		return ""
	case says == "":
		return "DefiLlama lists the project " + l.Name + " in its category " + l.Category + "."
	case l.Category == "":
		return l.Name + " says of itself: " + says
	}
	return "DefiLlama lists the project " + l.Name + " in its category " + l.Category + ". It says of itself: " + says
}

// maxAccount is the most letters of a project's own account that are used.
const maxAccount = 260

// Page is the page that says so: DefiLlama's of what was hacked, or its list
// of hacks.
func (h Hack) Page() string {
	if h.page != "" {
		return h.page
	}
	return Hacks
}
