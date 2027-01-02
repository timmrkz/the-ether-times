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

	"ethertimes/internal/lab/memory"
)

// The small memory is tried with no story and without a turn of research, and
// what came of it is kept under its name, the curves of how it learned too.
func TestTheSmallMemoryIsTriedWithoutAStory(t *testing.T) {
	t.Parallel()
	st, _ := opened(t)
	body := []byte(strings.Repeat("the battle of wilson's creek was the first battle that took place west of the mississippi river.\n", 3))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	sum := sha256.Sum256(body)
	text := memory.Text{Name: "a.txt", From: srv.URL, Size: int64(len(body)), Sum: hex.EncodeToString(sum[:])}
	l := &Lab{Store: st, Texts: memory.Library{Files: afero.NewMemMapFs(), Dir: "/caches/texts", Client: srv.Client()},
		Turn: func(context.Context) (func(), error) { return nil, errors.New("a turn of research was asked for") }}
	tests := []Test{smallMemory(memory.Shapers, text, text, memory.Plan{Guessed: 5, Judged: 4, Checked: 2, Window: 4})}
	if err := l.Run(t.Context(), tests, Kept{}, func(Kept) {}); err != nil {
		t.Fatal(err)
	}
	came := Last(st).Came["memory"]
	if len(came) != 1 || came[0].Headline != tests[0].Cases[0].Name || came[0].Came != Told || !strings.Contains(came[0].Said, "Small network, order 2") || came[0].Live == nil || len(came[0].Live.Curves) != 2*len(memory.Shapers)-1 {
		t.Errorf("kept %+v", came)
	}
}
