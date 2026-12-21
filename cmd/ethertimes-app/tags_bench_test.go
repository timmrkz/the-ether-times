package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"ethertimes/internal/collect"
	istore "ethertimes/internal/store"
)

// BenchmarkTags is the Tags page read on a brief as large as one gets:
// 9 stories in Brief holding 271 items, posts, casts and articles of
// about 3,000 letters, and 81 X sources, half of them named in words,
// review finding 4 of the tags suggested from what the app reads.
func BenchmarkTags(b *testing.B) {
	s := &EtherTimes{store: memoryStore(), kinds: collect.Readers(http.DefaultClient)}
	brief, err := s.store.data.OpenBrief(s.store.data.Now())
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat("The fork moves the gas limit for every client team, said @someone of Lido. ", 40)
	if err := s.store.data.UpdateBrief(brief.ID, func(br *istore.Brief) error {
		for i := range 271 {
			kind := []string{"post", "cast", "article"}[i%3]
			br.Items = append(br.Items, istore.Item{ID: fmt.Sprint("i", i), Kind: kind, Author: fmt.Sprint("@author", i), URL: fmt.Sprint("https://blog.example.org/", i),
				Title: "A fork", Text: text, Links: []string{"https://x.com/linked" + fmt.Sprint(i)},
				Linked: []istore.Linked{{URL: "https://blog.example.org/page", Profiles: []string{"https://x.com/onpage"}}}})
		}
		for st := range 9 {
			story := istore.Story{ID: fmt.Sprint("s", st), Headline: "Lido and the fork"}
			for i := st; i < 271; i += 9 {
				story.Items = append(story.Items, fmt.Sprint("i", i))
			}
			br.Stories = append(br.Stories, story)
			br.Order = append(br.Order, story.ID)
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	if err := s.store.data.Update(func(d *istore.Data) error {
		for i := range 81 {
			name := fmt.Sprint("Account", i)
			if i%2 == 0 {
				name = fmt.Sprint("Person Number", i)
			}
			d.Sources = append(d.Sources, &istore.Source{ID: int64(i + 1), Kind: istore.KindX, Address: fmt.Sprint("https://x.com/source", i), State: istore.Active,
				Cursor: fmt.Sprintf(`{"user":"%d","name":%q}`, i+1, name)})
		}
		return nil
	}); err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if _, err := s.Tags(); err != nil {
			b.Fatal(err)
		}
	}
}
