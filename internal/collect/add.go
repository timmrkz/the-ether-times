package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ethertimes/internal/store"
)

// ErrThere is a source added twice.
var ErrThere = errors.New("this source is there already")

// Add adds what Tim typed or pasted in Sources as an active source, added
// at now: Recognise, or for a link no kind knows, Probe through client.
// A source the app lists already, of the same kind at the same address,
// is refused, one removed is brought back as it was, and one the app
// suggested is taken in, active, and given as it was in suggested too,
// for the decision log, nil for any other. The next collection reads it
// for the brief's whole window.
func (k Kinds) Add(ctx context.Context, client *http.Client, st *store.Store, text string, now time.Time) (src store.Source, suggested *store.Source, err error) {
	src, err = k.Recognise(text)
	if err != nil {
		return store.Source{}, nil, err
	}
	if src.Kind == "" {
		if src, err = k.Probe(ctx, client, src.Address); err != nil {
			return store.Source{}, nil, err
		}
	}
	src.State, src.Added = store.Active, now
	err = st.Update(func(d *store.Data) error {
		for _, have := range d.Sources {
			if have.Kind != src.Kind || !strings.EqualFold(have.Address, src.Address) {
				continue
			}
			// One the app suggested is the user's now, typed in as
			// one added by hand is.
			if have.State == store.Suggested {
				was := *have
				suggested = &was
				have.State, have.Since, have.Why = store.Active, now, ""
				src = *have
				return nil
			}
			if have.State != store.Removed {
				return fmt.Errorf("%s: %w", k.Title(*have), ErrThere)
			}
			back, err := d.PutBackSource(have.ID)
			if err == nil && back.State == store.Suggested {
				was := back
				suggested = &was
				have.State, have.Since, have.Why = store.Active, now, ""
				back = *have
			}
			src = back
			return err
		}
		src.ID = d.NewID()
		d.Sources = append(d.Sources, &src)
		return nil
	})
	if err != nil {
		return store.Source{}, nil, err
	}
	return src, suggested, nil
}

// SetReplies lets the replies of source id in, or leaves them out again,
// from the next collection on, and gives the source before and after. A
// source of a kind without replies refuses.
func (k Kinds) SetReplies(st *store.Store, id int64, on bool) (before, after store.Source, err error) {
	err = st.Update(func(d *store.Data) error {
		src := d.Source(id)
		if src == nil || src.State == store.Removed {
			return fmt.Errorf("there is no source %d", id)
		}
		if !k[src.Kind].Replies {
			return fmt.Errorf("%s has no replies to let in", k.Title(*src))
		}
		before = *src
		src.Replies = on
		after = *src
		return nil
	})
	return before, after, err
}
