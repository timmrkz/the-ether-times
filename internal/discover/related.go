package discover

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"ethertimes/internal/collect"
	ikeys "ethertimes/internal/keys"
	"ethertimes/internal/sources"
	"ethertimes/internal/store"
)

// ByGitHub is a repository of the same owner as one the app reads or
// suggests.
const ByGitHub = "GitHub"

// The steps after the searches: StepGitHub asks for the other sources of
// the people behind those the app has, and StepRead reads each source
// found once before it is suggested.
const (
	StepGitHub Step = "github"
	StepRead   Step = "read"
)

// MaxRelated is how many sources one run asks for the others of the
// people behind them, those not asked longest first, each once in
// Asked. Pushed is how recently a related source must have been active.
const (
	MaxRelated = 20
	Pushed     = 30 * 24 * time.Hour
)

// relatedKey is how Data.Looked names a source asked for its related.
func relatedKey(s store.Source) string {
	return "related " + keyOf(s.Kind, s.Address)
}

// related asks the kinds that can tell, Kinds.Related, for the other
// sources of the people behind the sources the app reads, at most
// MaxRelated a run, each once in Asked, and gives each as a candidate
// pointed at enough to suggest. A source only suggested is not asked,
// so a suggestion never brings more of its own before the user took it
// in. A source asked is noted in probed, and a failed ask in res. It
// stops at a missing key.
func (f *Finder) related(ctx context.Context, have []store.Source, looked, probed map[string]time.Time, res *Result, told func(Progress)) []Candidate {
	if f.Keys == nil {
		return nil
	}
	now := f.Store.Now()
	var ask []store.Source
	for _, s := range have {
		if f.Kinds[s.Kind].Related == nil || (s.State != store.Active && s.State != store.Probation) {
			continue
		}
		if at, ok := looked[relatedKey(s)]; ok && now.Sub(at) < Asked {
			continue
		}
		ask = append(ask, s)
	}
	// Never asked first, then those asked longest ago, so every source
	// takes its turn when there are more than MaxRelated.
	slices.SortStableFunc(ask, func(a, b store.Source) int { return looked[relatedKey(a)].Compare(looked[relatedKey(b)]) })
	ask = ask[:min(len(ask), MaxRelated)]
	var out []Candidate
	done := 0
	for i, s := range ask {
		if ctx.Err() != nil {
			break
		}
		if told != nil {
			told(Progress{Step: StepGitHub, Done: i, Total: len(ask)})
		}
		got, err := f.Kinds.Related(ctx, f.Keys, s, now.Add(-Pushed))
		if errors.Is(err, ikeys.ErrNoKey) || ctx.Err() != nil {
			break
		}
		if err != nil {
			res.fail(ByGitHub, err)
			continue
		}
		done++
		res.Related++
		probed[relatedKey(s)] = now
		why := "Same team as " + f.Kinds.Title(s) + ", which you read"
		for _, address := range got {
			out = append(out, Candidate{Source: store.Source{Kind: s.Kind, Address: address, Why: why, By: ByGitHub}, Weight: f.Kinds[s.Kind].Suggest, noted: []string{relatedKey(s)}})
		}
	}
	if told != nil && done > 0 {
		told(Progress{Step: StepGitHub, Done: len(ask), Total: len(ask)})
	}
	return out
}

// Read is how far back a source found is read before it is suggested.
const Read = 90 * 24 * time.Hour

// ahead is how far past the moment it is read an item may be dated and
// still count. A day leaves room for a time zone written wrong. A post
// dated months ahead, like a page of notes the site dated for later,
// says nothing of when the site last published, and would make one
// that publishes no news look alive.
const ahead = 24 * time.Hour

// newest reads src once, through its kind's reader, from Read back, and
// gives its newest item, and whether it is worth suggesting: it gave an
// item dated no later than ahead from now, or it cannot be read here, a
// kind without its key, which the person adding it then gives, or a kind
// that costs money to read, an account on X, which is suggested unread,
// held to its budget, see room.
func (f *Finder) newest(ctx context.Context, src store.Source) (*store.Newest, []string, bool) {
	table := f.Reading
	if table == nil {
		table = collect.Readers(f.Client)
	}
	k := table[src.Kind]
	if k.Reader == nil || k.Paid != "" {
		return nil, nil, true
	}
	now := f.Store.Now()
	req := sources.Request{Source: src, Since: now.Add(-Read)}
	if k.Key != "" {
		if f.Keys == nil {
			return nil, nil, true
		}
		key, err := f.Keys.Get(k.Key)
		if err != nil {
			return nil, nil, true
		}
		req.Key = key
	}
	rctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	res, err := read(rctx, k.Reader, req)
	if err != nil {
		return nil, nil, false
	}
	items := slices.DeleteFunc(slices.Clone(res.Items), func(it store.Item) bool { return it.At.After(now.Add(ahead)) })
	if len(items) == 0 {
		return nil, nil, false
	}
	slices.SortStableFunc(items, func(a, b store.Item) int { return b.At.Compare(a.At) })
	var titles []string
	for _, it := range items {
		if t := strings.TrimSpace(it.Title); t != "" {
			titles = append(titles, t)
		}
	}
	last := items[0]
	// A post dated a few hours ahead is newest as of now, as Collect
	// dates it, see collect's fresh.
	if last.At.After(now) {
		last.At = now
	}
	// Only its title, never a post's text, which is a person's words
	// kept as long as the source.
	return &store.Newest{Title: last.Title, At: last.At, URL: last.URL}, titles, true
}

// read asks a reader behind a recover, so a reader's fault leaves its
// source out and not the run.
func read(ctx context.Context, r sources.Reader, req sources.Request) (res sources.Result, err error) {
	defer func() {
		if p := recover(); p != nil {
			err = errors.New("the reader failed")
		}
	}()
	return r.Read(ctx, req)
}

// forget takes out of looked what no longer counts: a story asked where
// it started once its brief is past Accepted, which toAsk never reads
// again, and a source asked for its related once Asked has passed. A
// wider search and one of the user's stay, since their turn comes again
// by the briefs sent since, see again.
func forget(looked map[string]time.Time, now time.Time) {
	for k, at := range looked {
		switch {
		case strings.HasPrefix(k, originKey("like ")) || strings.HasPrefix(k, originKey("yours ")) || strings.HasPrefix(k, originKey("built ")) || strings.HasPrefix(k, originKey("home ")):
		case strings.HasPrefix(k, "origin ") && now.Sub(at) > Accepted,
			strings.HasPrefix(k, "related ") && now.Sub(at) >= Asked:
			delete(looked, k)
		}
	}
}
