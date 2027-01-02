package lab

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"

	"github.com/spf13/afero"

	"ethertimes/engine/fileio"
)

// Library keeps the texts a run learns from. It fetches each once and keeps it
// in Dir, a folder of the Mac's caches that belongs to no build, so switching
// to another pull request fetches nothing again. A file that is not the one
// expected, to the byte, is fetched anew and never read.
type Library struct {
	Files  afero.Fs
	Dir    string
	Client *http.Client
}

// Text is a file of the library: where it is fetched from, how long it is, and
// the sum its bytes have to have.
type Text struct {
	Name, From string
	Size       int64
	Sum        string
}

// source is the training set of BabyLM, a standard set for small learners, at one commit, so every run learns from the same
// bytes. The Tsetlin machine of another pull request learns from it too, and both keep it in the same folder.
const source = "https://huggingface.co/datasets/cambridge-climb/BabyLM/resolve/cc97294c35939b99347da1c60090d7994de7076f/"

// SimpleWikipedia is Simple English Wikipedia as BabyLM has it before it was cleaned: 11,382 articles as they were
// written, with their capitals, each a title and its lines, one blank line between two.
var SimpleWikipedia = Text{"simple-wikipedia-original.txt", source + "original/10M/simple_wikipedia.txt", 9111863, "dcafb12e5d3cd123f23dc7f0dac7d89214a07a9f627c9bf2397477e3c4518e66"}

// is says whether body is the text, to the byte.
func (t Text) is(body []byte) bool {
	sum := sha256.Sum256(body)
	return int64(len(body)) == t.Size && hex.EncodeToString(sum[:]) == t.Sum
}

// Read gives the bytes of t, from the folder, or fetched and kept there.
func (l Library) Read(ctx context.Context, t Text) ([]byte, error) {
	if l.Files == nil || l.Dir == "" {
		return nil, errors.New("this Mac names no folder for caches to keep the texts in")
	}
	path := filepath.Join(l.Dir, t.Name)
	if body, err := afero.ReadFile(l.Files, path); err == nil && t.is(body) {
		return body, nil
	}
	body, err := l.fetch(ctx, t)
	if err != nil {
		return nil, fmt.Errorf("the text to learn from could not be fetched: %w", err)
	}
	if err := l.Files.MkdirAll(l.Dir, 0o755); err != nil {
		return nil, err
	}
	if err := fileio.WriteAtomic(l.Files, path, body); err != nil {
		return nil, err
	}
	return body, nil
}

func (l Library) fetch(ctx context.Context, t Text) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.From, nil)
	if err != nil {
		return nil, err
	}
	res, err := l.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", req.URL.Host, res.Status)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, t.Size+1))
	if err != nil {
		return nil, err
	}
	if !t.is(body) {
		return nil, fmt.Errorf("%s gave other bytes than the ones expected", req.URL.Host)
	}
	return body, nil
}
