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
// A source the app has already, of the same kind at the same address, is
// refused. The next collection reads it for the brief's whole window.
func (k Kinds) Add(ctx context.Context, client *http.Client, st *store.Store, text string, now time.Time) (store.Source, error) {
	src, err := k.Recognise(text)
	if err != nil {
		return store.Source{}, err
	}
	if src.Kind == "" {
		if src, err = k.Probe(ctx, client, src.Address); err != nil {
			return store.Source{}, err
		}
	}
	src.State, src.Added = store.Active, now
	err = st.Update(func(d *store.Data) error {
		for _, have := range d.Sources {
			if have.Kind == src.Kind && strings.EqualFold(have.Address, src.Address) {
				return fmt.Errorf("%s: %w", k.Title(*have), ErrThere)
			}
		}
		src.ID = d.NewID()
		d.Sources = append(d.Sources, &src)
		return nil
	})
	if err != nil {
		return store.Source{}, err
	}
	return src, nil
}
