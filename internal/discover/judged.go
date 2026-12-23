package discover

import (
	"context"
	"errors"

	"ethertimes/internal/sources"
	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// What the local model does in a run of Find sources, see
// docs/decisions/2026-12-13-the-model-in-find-sources.md. Each takes the
// run's model by its address: when asking it fails, not an answer that
// did not fit but the model itself, the run says so once, asks Exa
// nothing more and suggests no site unread, since sites suggested
// unread were how the news wires came in. What it found is left for the
// next run.

// opening is what a's search asks Exa with: for a story, the opening
// of the page that would have told it first, as the model writes it,
// with who the model says made it and the kind of page it is, and
// otherwise, or with no model, a's words alone. It has no lines for a gap
// the model says no page would answer, see stories.NoPage, which is asked
// no more.
func (f *Finder) opening(ctx context.Context, m *stories.Model, a asking, res *Result) stories.Opening {
	if *m == nil || a.opening == nil {
		return stories.Opening{Lines: a.words}
	}
	o, err := stories.WriteOpening(ctx, *m, *a.opening)
	if err != nil {
		f.gone(m, err, res)
		return stories.Opening{Lines: a.words}
	}
	return o
}

// home is the pages of got the model reads as maker's own site, the
// first of them, in Exa's order, the closest first, since a maker's
// search takes one page. A page of a site the app reads already, skip,
// is passed over unread. With the model gone halfway, none: only the
// model tells a maker's own page from a page about it.
func (f *Finder) home(ctx context.Context, m *stories.Model, maker string, got []sources.Origin, skip func(link string) bool, res *Result) []sources.Origin {
	for _, o := range got {
		if *m == nil {
			return nil
		}
		if skip(o.Link) {
			continue
		}
		h, err := stories.JudgeHome(ctx, *m, maker, stories.Page{Link: o.Link, Title: o.Title, At: o.At, Text: o.Text})
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			f.gone(m, err, res)
			continue
		}
		if h.Own {
			return []sources.Origin{o}
		}
	}
	return nil
}

// started is the pages of got the model reads as where the news of
// headline started, earliest first as got is, and who wrote the first.
// It reads them earliest first and stops at the first origin, since a
// story's search takes one page. A page whose answer does not fit is
// passed over. With the model gone halfway, the pages not read are
// taken as before, unread.
func (f *Finder) started(ctx context.Context, m *stories.Model, headline string, got []sources.Origin, res *Result) ([]sources.Origin, string) {
	for i, o := range got {
		if *m == nil {
			return got[i:], ""
		}
		j, err := stories.JudgePage(ctx, *m, headline, stories.Page{Link: o.Link, Title: o.Title, At: o.At, Text: o.Text})
		if ctx.Err() != nil {
			return nil, ""
		}
		if err != nil {
			if f.gone(m, err, res) {
				return got[i:], ""
			}
			continue
		}
		if j.Verdict == stories.Origin {
			return []sources.Origin{o}, j.By
		}
	}
	return nil, ""
}

// fits gives the tests the model reads src as failing by its newest
// titles, none when it is a good source: first-hand, about Ethereum and
// news, or for one found on a wire's trail, news about crypto. A source the
// run could not read for want of a key gave no titles, and is taken as
// before, unjudged. A site whose answer does not fit is left out,
// NoAnswer, since the run cannot say why it would be worth reading, and
// so is one the model went before it read.
func (f *Finder) fits(ctx context.Context, m *stories.Model, src store.Source, titles []string, res *Result) []string {
	if len(titles) == 0 {
		return nil
	}
	fit, err := stories.JudgeSite(ctx, *m, f.Kinds.Page(src), titles)
	if err != nil {
		f.gone(m, err, res)
		return []string{NoAnswer}
	}
	// A site found on a wire's trail is welcome if it writes about
	// crypto, a regulator or another wire too, as the user asked on 16
	// December 2026: the trail goes on from it. What it writes has to be
	// news all the same, not documentation, as the user
	// said on 23 December 2026.
	tests := map[string]bool{"firsthand": fit.FirstHand, "ethereum": fit.Ethereum, "news": fit.News}
	order := []string{"firsthand", "ethereum", "news"}
	if src.By == ByWires {
		tests, order = map[string]bool{"crypto": fit.Crypto, "news": fit.News}, []string{"crypto", "news"}
	}
	var failed []string
	for _, name := range order {
		if !tests[name] {
			failed = append(failed, name)
		}
	}
	return failed
}

// gone notes err from asking the model. An answer that did not fit is
// that page's or site's alone, and a stop is the run's. Any other error
// is the model's: the run says so once, and asks the rest with no
// model. It says whether the model went.
func (f *Finder) gone(m *stories.Model, err error, res *Result) bool {
	// A run stopped by hand stops the question too: the model did not
	// fail, and the run ends as stopped.
	if errors.Is(err, stories.ErrNoFit) || errors.Is(err, context.Canceled) {
		return false
	}
	res.fail(ByModel, err)
	*m = nil
	return true
}
