package core

import (
	"context"
	"os"
	"strings"
	"sync"
)

// news is sixty whole articles of Wikinews, each its headline and then a sentence a line. Nothing the memory learns from or
// is judged by is made up, in its tests neither.
//
// On the real disk, since the articles are a file of this package.
var news = sync.OnceValue(func() []Text {
	raw, err := os.ReadFile("testdata/wikinews.txt")
	if err != nil {
		panic(err)
	}
	var out []Text
	for article := range strings.SplitSeq(string(raw), "\n\n") {
		title, lines, ok := strings.Cut(strings.TrimSpace(article), "\n")
		if title, ok = strings.CutPrefix(title, "# "); ok {
			for range 2 { // its day and its address
				title = title[:strings.LastIndex(title, ", ")]
			}
			out = append(out, append(Text{title}, strings.Split(lines, "\n")...))
		}
	}
	return out
})

// poured is a web of all of it. Tests read it and change nothing in it.
var poured = sync.OnceValue(func() *Web {
	w := New(Learn(context.Background(), news()))
	w.Pour(news()...)
	return w
})
