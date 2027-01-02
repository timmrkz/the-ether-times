package lab

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/spf13/afero"
)

// A text is fetched once and read from the folder after that, whatever build asks. One that was damaged there is
// fetched again, and bytes that are not the ones expected are never kept.
func TestATextIsFetchedOnce(t *testing.T) {
	t.Parallel()
	held := articles
	var asked atomic.Int32
	gives := held
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = w.Write(gives)
	}))
	defer srv.Close()
	sum := sha256.Sum256(held)
	text := Text{Name: "articles.txt", From: srv.URL, Size: int64(len(held)), Sum: hex.EncodeToString(sum[:])}
	files := afero.NewMemMapFs()
	read := func() ([]byte, error) {
		return Library{Files: files, Dir: "/caches/texts", Client: srv.Client()}.Read(t.Context(), text)
	}
	for _, step := range []struct {
		name  string
		spoil bool
		asked int32
	}{{"first", false, 1}, {"again", false, 1}, {"damaged", true, 2}, {"after that", false, 2}} {
		if step.spoil {
			if err := afero.WriteFile(files, "/caches/texts/articles.txt", held[:100], 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if body, err := read(); err != nil || !slices.Equal(body, held) || asked.Load() != step.asked {
			t.Errorf("%s: %d bytes, %v, asked %d times, want %d", step.name, len(body), err, asked.Load(), step.asked)
		}
	}
	files, gives = afero.NewMemMapFs(), held[:200]
	if _, err := read(); err == nil {
		t.Error("other bytes were taken for the text")
	}
	if there, _ := afero.Exists(files, "/caches/texts/articles.txt"); there {
		t.Error("other bytes were kept")
	}
}

// articles are the first of Simple English Wikipedia, see testdata/README.md.
//
//go:embed testdata/articles.txt
var articles []byte
