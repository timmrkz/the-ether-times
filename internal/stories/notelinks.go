package stories

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"ethertimes/engine/trace"
	"ethertimes/internal/store"
)

// Pages reads what a link leads to, collect.Looker.Look in the app, so
// the stories read nothing from outside themselves, see the decision
// record 2026-12-12-the-pages-a-note-links-to.md.
type Pages func(ctx context.Context, link string) (store.Linked, error)

// noteLinks is how many links of a note are read for a redraft: four
// pages of page.MaxText letters are about 3000 tokens more for the
// model to read on each of its asks.
const noteLinks = 4

// Unread is a link of Tim's note that was not read, and why.
type Unread struct {
	Link string
	Why  error
}

// ErrTooManyLinks is a link past the first noteLinks of a note.
var ErrTooManyLinks = fmt.Errorf("only the first %d links of a note are read", noteLinks)

var inNote = regexp.MustCompile(`(?i)\bhttps?://[^\s<>"'` + "`" + `]+`)

// NoteLinks are the links in Tim's note, each once, in the order he
// wrote them, made https as every link the app opens, with what ends a
// sentence or a bracket around the link left out.
func NoteLinks(note string) []string {
	var links []string
	for _, m := range inNote.FindAllString(note, -1) {
		m = strings.TrimRight(m, ".,;:!?")
		for strings.HasSuffix(m, ")") && strings.Count(m, "(") < strings.Count(m, ")") ||
			strings.HasSuffix(m, "]") || strings.HasSuffix(m, "}") {
			m = strings.TrimRight(m[:len(m)-1], ".,;:!?")
		}
		u, err := url.Parse(m)
		// A link longer than the note the model reads is no link Tim
		// wrote, and a reader refuses one too long by its own measure.
		if err != nil || u.Host == "" || u.User != nil || len(m) > noteMost {
			continue
		}
		u.Scheme = "https"
		link := u.String()
		if !slices.Contains(links, link) {
			links = append(links, link)
		}
	}
	return links
}

// pageTexts is pages as they are kept, whole, see store.TextsFile.
func pageTexts(pages []store.Linked, at time.Time) []store.Text {
	out := make([]store.Text, len(pages))
	for i, l := range pages {
		out[i] = store.TextOfPage(l, at)
	}
	return out
}

// notePages is readNote with the whole text of each page kept with brief. One that
// cannot be kept holds nothing up, since the page can be read again.
func (e *Editor) notePages(ctx context.Context, brief, note string, r *Result) ([]store.Linked, []Unread) {
	pages, unread := readNote(ctx, e.Pages, note)
	if err := e.Store.AddTexts(brief, pageTexts(pages, e.Store.Now())); err != nil {
		r.Unkept = len(pages)
	}
	return pages, unread
}

// readNote reads the pages the first noteLinks links of note lead to,
// all at once, each behind a recover, and gives what was read and what
// was not, each in the note's order.
func readNote(ctx context.Context, read Pages, note string) ([]store.Linked, []Unread) {
	links := NoteLinks(note)
	if read == nil || len(links) == 0 {
		return nil, nil
	}
	left := links[min(len(links), noteLinks):]
	links = links[:min(len(links), noteLinks)]
	got := make([]store.Linked, len(links))
	why := make([]error, len(links))
	var wg sync.WaitGroup
	for i, link := range links {
		wg.Go(func() {
			defer func() {
				if recover() != nil {
					why[i] = errors.New("the app failed reading it")
				}
			}()
			at, reading := trace.Start(ctx, "read a page")
			got[i], why[i] = read(at, link)
			reading.End(why[i])
		})
	}
	wg.Wait()
	var (
		pages  []store.Linked
		unread []Unread
	)
	for i, link := range links {
		if why[i] != nil {
			unread = append(unread, Unread{Link: link, Why: why[i]})
			continue
		}
		pages = append(pages, got[i])
	}
	for _, link := range left {
		unread = append(unread, Unread{Link: link, Why: ErrTooManyLinks})
	}
	return pages, unread
}
