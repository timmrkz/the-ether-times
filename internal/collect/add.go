package collect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"ethertimes/internal/store"
)

// ErrThere is a source added twice.
var ErrThere = errors.New("this source is there already")

// Add adds what Tim typed or pasted in Sources as a source in the state
// as, added at now: the source Find finds, kept as Keep keeps it.
func (k Kinds) Add(ctx context.Context, client *http.Client, st *store.Store, text string, as store.SourceState, now time.Time) (src store.Source, suggested *store.Source, err error) {
	if src, err = k.Find(ctx, client, text); err != nil {
		return store.Source{}, nil, err
	}
	return k.Keep(st, src, as, now)
}

// Find is the source text names: Recognise, or for a link no kind knows,
// Probe through client.
func (k Kinds) Find(ctx context.Context, client *http.Client, text string) (store.Source, error) {
	src, err := k.Recognise(text)
	if err != nil || src.Kind != "" {
		return src, err
	}
	return k.Probe(ctx, client, src.Address)
}

// finding is how many links FindAll asks at once: a paste of 20 blogs
// waits about as long as its slowest few rather than the sum of 20.
const finding = 8

// FindAll finds the source of each link, as Find does, finding at a time,
// so each probe's wait runs beside the others. The sources and errors are
// in the order of links.
func (k Kinds) FindAll(ctx context.Context, client *http.Client, links []string) ([]store.Source, []error) {
	found, errs := make([]store.Source, len(links)), make([]error, len(links))
	turn := make(chan struct{}, finding)
	var wg sync.WaitGroup
	for i, link := range links {
		turn <- struct{}{}
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					errs[i] = fmt.Errorf("%s could not be read: %v", link, r)
				}
				<-turn
			}()
			found[i], errs[i] = k.Find(ctx, client, link)
		})
	}
	wg.Wait()
	return found, errs
}

// Keep adds src, as Find found it, added at now in the state as: Active,
// or Wire for a link added on the Wires tab. A source the app lists
// already, of the same kind at the same address, is refused, saying where
// it is when a wire was asked for and it is none. One removed is brought
// back as it was, but a wire only as a wire and a source as a source, and
// one the app suggested is taken in, and given as it was in suggested
// too, for the decision log, nil for any other. The next collection
// reads it for the brief's whole window.
func (k Kinds) Keep(st *store.Store, src store.Source, as store.SourceState, now time.Time) (_ store.Source, suggested *store.Source, err error) {
	src.State, src.Added = as, now
	if as == store.Wire {
		// Wires says since when each is one.
		src.Since = now
	}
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
				have.State, have.Since, have.Why = as, now, ""
				src = *have
				return nil
			}
			if have.State != store.Removed {
				if as == store.Wire && have.State != store.Wire {
					return fmt.Errorf("%s is on %s already, where the link mark on its row makes it a wire", k.Title(*have), tabOf(have.State))
				}
				return fmt.Errorf("%s: %w", k.Title(*have), ErrThere)
			}
			back, err := d.PutBackSource(have.ID)
			if err != nil {
				return err
			}
			if back.State == store.Suggested {
				was := back
				suggested = &was
			}
			// A wire and a source are each what they are added as now,
			// so the row shows on the tab it was added on.
			if back.State == store.Suggested || (back.State == store.Wire) != (as == store.Wire) {
				have.State, have.Since, have.Why, have.Resumes, have.Paused = as, now, "", "", time.Time{}
				back = *have
			}
			src = back
			return nil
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

// tabOf is the tab of Sources that lists a source in state, one that is
// no wire and no suggestion.
func tabOf(state store.SourceState) string {
	if state == store.Retired {
		return "Retired"
	}
	return "Sources"
}

// MaxLinks is the most links one paste adds, so a page pasted by mistake
// does not ask the web a thousand times. The rest stay in the field.
const MaxLinks = 100

// TooMany says why the links of a paste after MaxLinks, left of them,
// were not added.
func TooMany(left int) string {
	return fmt.Sprintf("One paste adds at most %d links, so the last %d are left to add.", MaxLinks, left)
}

// Links is text pasted in Sources or Tags split into its links, when it is two
// or more links and nothing else, as Tim asked on 21 December 2026 to
// add a list of X accounts at once, nil for any other text, which is
// added as one. Links are parted by spaces, line breaks or commas,
// and a link that starts right where another ends, as a text field
// joins the lines of a paste, is parted at its https://.
func Links(text string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(text, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\t' || r == '\n' || r == '\r' }) {
		for _, l := range joined(f) {
			if !strings.HasPrefix(strings.ToLower(l), "https://") && !strings.HasPrefix(strings.ToLower(l), "http://") && !looksLikeLink(l) {
				return nil
			}
			out = append(out, l)
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

// joined parts links run together, at each http:// or https:// after
// the first letter that ends a name, not one a link holds in its path or
// its query, like an archive's https://web.archive.org/web/2020/https://
// or a share's ?u=https://.
func joined(s string) []string {
	var out []string
	for {
		lower := strings.ToLower(s)
		at := -1
		for _, scheme := range []string{"https://", "http://"} {
			for i := 1; i < len(lower); {
				j := strings.Index(lower[i:], scheme)
				if j < 0 {
					break
				}
				if j += i; !strings.ContainsRune("/=?&:%", rune(lower[j-1])) {
					if at < 0 || j < at {
						at = j
					}
					break
				}
				i = j + 1
			}
		}
		if at < 0 {
			return append(out, s)
		}
		out, s = append(out, s[:at]), s[at:]
	}
}
