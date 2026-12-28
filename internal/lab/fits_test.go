package lab

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/spf13/afero"

	"ethertimes/internal/store"
)

// A lesson that fits says its memory and time, one that would not says what it
// would have taken, and a training that goes wrong says why, each at its length
// and none of them at a story.
func TestALessonSaysWhetherItFits(t *testing.T) {
	t.Parallel()
	st, err := store.Open(afero.NewMemMapFs(), "/app", func() time.Time { return noon })
	if err != nil {
		t.Fatal(err)
	}
	prints := map[string]string{
		"512":  `{"room": 26.8, "loaded": 14.9, "foreseen": 15.6, "lesson": {"length": 512, "gb": 15.52, "seconds": 2.04, "off": [12.5, 9, 6.125]}}`,
		"4096": `{"room": 26.8, "loaded": 14.9, "foreseen": 30.02}`,
		"8192": "Killed",
	}
	l := &Lab{Store: st, Train: func(_ context.Context, program string, args ...string) ([]byte, error) {
		if program != "fit.py" || len(args) != 1 {
			t.Errorf("the training ran %s with %v", program, args)
		}
		if args[0] == "6144" {
			return nil, errors.New("the training stopped: no more memory")
		}
		return []byte(prints[args[0]]), nil
	}}
	test := fits
	test.Cases = lengths(512, 4096, 6144, 8192)
	if err := l.Run(t.Context(), []Test{test}, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	came := Last(st).Came[test.Key]
	for i, want := range []Outcome{
		{Came: Told, Headline: "A lesson of 512 tokens", Said: "15.5 of 26.8 GB, 2.0 seconds, off by 12.50 and then 6.12"},
		{Came: Whole, Headline: "A lesson of 4096 tokens", Said: "would take 30.0 of 26.8 GB, the model alone takes 14.9"},
		{Came: Failed, Headline: "A lesson of 6144 tokens", Why: "the training stopped: no more memory"},
		{Came: Failed, Headline: "A lesson of 8192 tokens", Why: "the training said nothing the test can read: invalid character 'K' looking for beginning of value"},
	} {
		if got := came[i]; got.Came != want.Came || got.Headline != want.Headline || got.Said != want.Said || got.Why != want.Why {
			t.Errorf("case %d came to %+v, want %+v", i+1, got, want)
		}
	}
}
