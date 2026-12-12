package discover

import (
	"context"
	"errors"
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
// sources of the people behind the sources the app reads or suggests,
// at most MaxRelated a run, each once in Asked, and gives each as a
// candidate pointed at enough to suggest. A source asked is noted in
// probed. It stops at a missing key.
func (f *Finder) related(ctx context.Context, have []store.Source, looked, probed map[string]time.Time, told func(Progress)) []Candidate {
	if f.Keys == nil {
		return nil
	}
	now := f.Store.Now()
	var ask []store.Source
	for _, s := range have {
		if len(ask) == MaxRelated {
			break
		}
		if f.Kinds[s.Kind].Related == nil || (s.State != store.Active && s.State != store.Probation && s.State != store.Suggested) {
			continue
		}
		if at, ok := looked[relatedKey(s)]; ok && now.Sub(at) < Asked {
			continue
		}
		ask = append(ask, s)
	}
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
			continue
		}
		done++
		probed[relatedKey(s)] = now
		why := "Same owner as " + f.Kinds.Title(s) + ", which you read"
		if s.State == store.Suggested {
			why = "Same owner as " + f.Kinds.Title(s) + ", which is suggested"
		}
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

// newest reads src once, through its kind's reader, from Read back, and
// gives its newest item, and whether it is worth suggesting: it gave an
// item, or it cannot be read here, a kind without its key, which the
// person adding it then gives.
func (f *Finder) newest(ctx context.Context, src store.Source) (*store.Newest, bool) {
	table := f.Reading
	if table == nil {
		table = collect.Readers(f.Client)
	}
	k := table[src.Kind]
	if k.Reader == nil || k.Paid != "" {
		return nil, k.Paid == ""
	}
	req := sources.Request{Source: src, Since: f.Store.Now().Add(-Read)}
	if k.Key != "" {
		if f.Keys == nil {
			return nil, true
		}
		key, err := f.Keys.Get(k.Key)
		if err != nil {
			return nil, true
		}
		req.Key = key
	}
	rctx, cancel := context.WithTimeout(ctx, probeTime)
	defer cancel()
	res, err := read(rctx, k.Reader, req)
	if err != nil || len(res.Items) == 0 {
		return nil, false
	}
	last := res.Items[0]
	for _, it := range res.Items[1:] {
		if it.At.After(last.At) {
			last = it
		}
	}
	title := last.Title
	if title == "" {
		title = sources.Plain(last.Text, 80)
	}
	return &store.Newest{Title: title, At: last.At}, true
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
