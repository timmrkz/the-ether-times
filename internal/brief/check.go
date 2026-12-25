package brief

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ethertimes/internal/store"
)

// The checks before publishing, see the spec's Checks before publishing.
// Those that only read the brief run each time it is read. The one that
// asks the web, links, runs when the preview opens and before a send,
// and their findings are kept in the brief, Brief.Checks, each with what
// it checked, so only what changed since is checked again.
const (
	CheckDrafts  = "drafts"
	CheckWords   = "words"
	CheckLinks   = "links"
	CheckLength  = "length"
	CheckCredits = "credits"
	// CheckCashtags is the one check Publish does not go past: a story
	// with more cashtags than a post on X takes.
	CheckCashtags = "cashtags"
)

// Bounds is what the length check holds the brief to, the story count
// from Settings, and Cashtags how many a post may hold where the brief is
// posted, 0 for as many as it likes, see store.CashtagsAPost.
type Bounds struct {
	Least, Most int
	Cashtags    int
}

// Finding is one check as the preview and Publish show it.
type Finding struct {
	Kind  string `json:"kind"`
	Story string `json:"story,omitempty"`
	// Headline names the story for the reader.
	Headline string `json:"headline,omitempty"`
	Says     string `json:"says"`
	// Waiting says it has not run on the brief as it is yet.
	Waiting bool `json:"waiting,omitempty"`
}

// Findings is every check of the brief out that failed or has not run
// yet, in the order of the brief. None means every check passed.
func Findings(b *store.Brief, out Brief, bounds Bounds) []Finding {
	found := []Finding{}
	all := out.Stories()
	if n := len(all); n < bounds.Least || n > bounds.Most {
		found = append(found, Finding{Kind: CheckLength, Says: fmt.Sprintf("%d stories, Settings asks for %d to %d", n, bounds.Least, bounds.Most)})
	}
	if out.Cap > 0 && out.Seconds > out.Cap {
		found = append(found, Finding{Kind: CheckLength, Says: fmt.Sprintf("%d seconds to read, Settings allows %d", out.Seconds, out.Cap)})
	}
	if n := len(store.Cashtags(out.Title)); tooMany(n, bounds) {
		// The title is in the first post, see Thread.
		found = append(found, Finding{Kind: CheckCashtags, Says: fmt.Sprintf("%d cashtags in the subject, X takes %d a post", n, bounds.Cashtags)})
	}
	byID := map[string]*store.Story{}
	for i := range b.Stories {
		byID[b.Stories[i].ID] = &b.Stories[i]
	}
	kept := map[string]store.Check{}
	for _, c := range b.Checks {
		kept[c.Kind+"/"+c.Story+"/"+c.Of] = c
	}
	for _, e := range all {
		s := byID[e.Story]
		// A story with an empty headline is named by the one it had
		// before its drafts.
		name := e.Headline
		if name == "" && s != nil {
			name = s.Headline
		}
		say := func(kind, says string) {
			found = append(found, Finding{Kind: kind, Story: e.Story, Headline: name, Says: says})
		}
		if !e.Drafted {
			say(CheckDrafts, "")
		} else if says := empty(e); says != "" {
			say(CheckWords, says)
		}
		if n := len(store.Cashtags(e.Headline)) + len(store.Cashtags(e.Blurb)); tooMany(n, bounds) {
			say(CheckCashtags, fmt.Sprintf("%d, X takes %d a post", n, bounds.Cashtags))
		}
		// The check that a story repeats news a recent brief ran was
		// taken out on 14 December 2026: the marks it read were wrong
		// both ways, false alarms and misses, and Tim found it useless.
		// The marks went too: nothing tells a story is news a brief ran.
		if len(e.Links) == 0 {
			say(CheckCredits, "")
		}
		// The model's check that a blurb says only what its sources do
		// was taken out on 11 December 2026: it read the user's own words
		// as unbacked and quoted whole blurbs back as noise.
		if s != nil && len(e.Links) > 0 {
			c, ok := kept[CheckLinks+"/"+e.Story+"/"+of(CheckLinks, e)]
			switch {
			case !ok:
				found = append(found, Finding{Kind: CheckLinks, Story: e.Story, Headline: name, Says: "Not checked yet", Waiting: true})
			case c.Says != "":
				say(CheckLinks, c.Says)
			}
		}
	}
	return found
}

// empty is what of a story's wording has no words, which the email would
// show as a gap, "" for a wording with both.
func empty(e Entry) string {
	var none []string
	if strings.TrimSpace(e.Headline) == "" {
		none = append(none, "no headline")
	}
	if strings.TrimSpace(e.Blurb) == "" {
		none = append(none, "no blurb")
	}
	return strings.Join(none, ", ")
}

// tooMany says n cashtags are more than one post may hold.
func tooMany(n int, bounds Bounds) bool { return bounds.Cashtags > 0 && n > bounds.Cashtags }

// of is what a check of e checks, as a fingerprint: the addresses for
// links.
func of(kind string, e Entry) string {
	parts := []string{kind}
	for _, l := range e.Links {
		parts = append(parts, l.URL)
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// Get asks for one web page and says whether it answered with a page,
// after its redirects. The app's answers from the web, a test's from a
// table.
type Get func(ctx context.Context, link string) error

// Checker runs the check that asks the web.
type Checker struct {
	Store *store.Store
	Get   Get
}

// Run checks what of the brief id has not been checked as it is now,
// story by story, and keeps each finding in the brief as it comes, so
// the preview shows them as they land.
func (c *Checker) Run(ctx context.Context, id string, is Issue, told func()) error {
	b, err := c.Store.Brief(id)
	if err != nil {
		return err
	}
	out := Of(&b, is)
	for _, f := range Findings(&b, out, Bounds{Least: 0, Most: 1 << 30}) {
		if !f.Waiting {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		var e Entry
		for _, x := range out.Stories() {
			if x.Story == f.Story {
				e = x
			}
		}
		says := c.links(ctx, e)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		check := store.Check{Kind: f.Kind, Story: f.Story, Says: says, Of: of(f.Kind, e)}
		if err := store.AfterSend(ctx, func() error {
			return c.Store.UpdateOpen(id, func(b *store.Brief) error {
				b.Checks = slices.DeleteFunc(b.Checks, func(k store.Check) bool { return k.Kind == check.Kind && k.Story == check.Story })
				b.Checks = append(b.Checks, check)
				return nil
			})
		}); errors.Is(err, store.ErrOut) {
			// Sent meanwhile: what went out is checked no more.
			return nil
		} else if err != nil {
			return err
		}
		if told != nil {
			told()
		}
	}
	return nil
}

// links asks for every link of e, and says which did not answer.
func (c *Checker) links(ctx context.Context, e Entry) string {
	var bad []string
	for _, l := range e.Links {
		if c.Get == nil {
			continue
		}
		lctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := c.Get(lctx, l.URL)
		cancel()
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %s", l.Name, short(err.Error())))
		}
	}
	return strings.Join(bad, ". ")
}

func short(s string) string {
	if utf8.RuneCountInString(s) <= 120 {
		return s
	}
	return string([]rune(s)[:119]) + "…"
}

// Passed says no check of the brief failed or waits.
func Passed(found []Finding) bool { return len(found) == 0 }

// Says is the findings in words, one line each, as Publish asks with
// them.
func Says(found []Finding) string {
	lines := make([]string, 0, len(found))
	for _, f := range found {
		lines = append(lines, cmp.Or(f.Headline, "The brief")+": "+f.Says)
	}
	return strings.Join(lines, "\n")
}
