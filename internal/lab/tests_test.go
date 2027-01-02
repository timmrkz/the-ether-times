package lab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/afero"

	"ethertimes/internal/lab/spaces"
)

// The small memory is tried with no story and without a turn of research, and
// what came of each trial is kept under its name.
func TestTheSmallMemoryIsTriedWithoutAStory(t *testing.T) {
	t.Parallel()
	st, _ := opened(t)
	body := []byte(strings.Repeat("the battle of wilson's creek was the first battle that took place west of the mississippi river.\n", 3))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	sum := sha256.Sum256(body)
	text := spaces.Text{Name: "a.txt", From: srv.URL, Size: int64(len(body)), Sum: hex.EncodeToString(sum[:])}
	l := &Lab{Store: st, Texts: spaces.Library{Files: afero.NewMemMapFs(), Dir: "/caches/texts", Client: srv.Client()},
		Turn: func(context.Context) (func(), error) { return nil, errors.New("a turn of research was asked for") }}
	tests := []Test{smallMemory(spaces.Shapers, text, text, spaces.MemoryPlan{Guessed: 5, PourEvery: 1, Judged: 4})}
	if err := l.Run(t.Context(), tests, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	came := Last(st).Came["spaces"]
	if len(came) != 3 || came[0].Headline != tests[0].Cases[0].Name || came[2].Headline != tests[0].Cases[2].Name || came[0].Came != Told || !strings.Contains(came[0].Said, "Graph and bubbles shaped by a small network") {
		t.Errorf("kept %+v", came)
	}
}
