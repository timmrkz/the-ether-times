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

// MaxLinks is the most links one paste adds, so a page pasted by mistake
// does not ask the web a thousand times.
const MaxLinks = 100

// Links is text pasted in Sources split into its links, when it is two
// or more links and nothing else, as Tim asked on 21 December 2026 to
// add a list of X accounts at once, nil for any other text, which is
// added as one source. Links are parted by spaces, line breaks or commas,
// and a link that starts right where another ends, as a text field
// joins the lines of a paste, is parted at its https://. More than
// MaxLinks gives the first MaxLinks.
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
	return out[:min(len(out), MaxLinks)]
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
