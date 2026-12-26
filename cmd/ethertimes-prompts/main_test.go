package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"ethertimes/internal/prompts"

	"github.com/spf13/afero"
)

// On the real disk: the command is about a report on it, and the files one
// version hands another.
//
// Asked about a report, the command prints a table of how the judge does and
// no word of a story, says that a report without Settings' words is asked with
// the app's own, and as the version before writes its answers for the other.
func TestTheCommandTestsTheJudgeOnAReport(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		score := "2"
		if strings.Contains(string(body), "The fork is dated") {
			score = "5"
		}
		for _, piece := range []string{`{"chain":"","section":"defi","score":`, score, `}`} {
			event, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{
				"delta":    map[string]any{"content": piece},
				"logprobs": map[string]any{"content": []any{map[string]any{"token": piece, "top_logprobs": []any{map[string]any{"token": score, "logprob": 0}}}}},
			}}})
			fmt.Fprintf(w, "data: %s\n\n", event)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer server.Close()

	dir := t.TempDir()
	report := filepath.Join(dir, "a-report-by-its-id")
	file, err := os.Create(report)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(file)
	for name, body := range map[string]string{
		"settings.json": `{"llmModel":"","asrModel":""}`,
		"sources.json":  `{"sources":[]}`,
		"briefs/2026-12-22.json": `{"version":1,"id":"2026-12-22","window":{"to":"2026-12-22T12:00:00Z"},"step":"sent","order":["a"],
			"items":[{"id":"1","kind":"post","title":"The fork is dated"},{"id":"2","kind":"post","title":"A token rose"}],
			"stories":[{"id":"a","items":["1"],"headline":"The fork is dated","judged":"x","score":4},{"id":"b","items":["2"],"headline":"A token rose","judged":"x","score":4}]}`,
	} {
		w, err := z.Create("The Ether Times report/" + name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(w, body)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()

	var said strings.Builder
	o := options{prompt: "judge", from: report, url: server.URL}
	if err := run(context.Background(), &said, o); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1 briefs, 1 of them sent", "not of your editorial brief", "2 stories from 1 days", "| 100 % |", "Only this version was run"} {
		if !strings.Contains(said.String(), want) {
			t.Errorf("the command does not say %q:\n%s", want, said.String())
		}
	}
	if strings.Contains(said.String(), "fork") {
		t.Errorf("the table holds a story's words:\n%s", said.String())
	}

	// Other words for an item leave only the stories told from it.
	o.texts = filepath.Join(dir, "texts.json")
	if err := write(o.texts, map[string]prompts.Reworded{"2": {Title: "A token fell"}}); err != nil {
		t.Fatal(err)
	}
	said.Reset()
	if err := run(context.Background(), &said, o); err != nil || !strings.Contains(said.String(), "1 stories from 1 days") {
		t.Errorf("with other words for one item the command gives %v and says:\n%s", err, said.String())
	}
	o.texts = ""

	// This report does not say how long a blurb is, so Write is refused where it
	// is asked for, and left out where every prompt is, as the plan is, since no story
	// was researched.
	said.Reset()
	if err := run(context.Background(), &said, options{prompt: "write", from: report, url: server.URL}); !errors.Is(err, prompts.ErrNoTest) || strings.Contains(said.String(), "questions are made") {
		t.Errorf("Write alone ends with %v and says:\n%s", err, said.String())
	}
	said.Reset()
	if err := run(context.Background(), &said, options{from: report, url: server.URL}); err != nil || !strings.Contains(said.String(), "| 100 % |") || !strings.Contains(said.String(), "write is left out: this report") || !strings.Contains(said.String(), "plan is left out: this report") {
		t.Errorf("every prompt ends with %v and says:\n%s", err, said.String())
	}

	// As the version before is asked, by a set and for a file.
	o.set, o.out, o.times = filepath.Join(dir, "set.json"), filepath.Join(dir, "answers.json"), 1
	if err := write(o.set, json.RawMessage(`{"prompt":"judge","stories":[{"brief":"2026-12-22","id":"a","sent":true}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), io.Discard, o); err != nil {
		t.Fatal(err)
	}
	var answers []map[string]any
	if err := read(o.out, &answers); err != nil || len(answers) != 1 || fmt.Sprint(answers[0]["odds"]) != "[0 0 0 0 1]" {
		t.Errorf("the version before answers %v, %v", answers, err)
	}
	// A prompt only a newer version tests is no answer, and no failure.
	if err := write(o.set, json.RawMessage(`{"prompt":"poem","stories":[{"brief":"2026-12-22","id":"a"}]}`)); err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), io.Discard, o); err != nil {
		t.Errorf("a prompt this version does not test ends it with %v", err)
	}
	if err := read(o.out, &answers); err != nil || answers != nil {
		t.Errorf("a prompt this version does not test is answered %v, %v", answers, err)
	}
	if err := run(context.Background(), io.Discard, options{prompt: "poem", from: report, url: server.URL}); err == nil {
		t.Error("a prompt there is none of was tested")
	}
}

// On the real disk: the answers are told apart by the file of the model that
// gave them.
//
// The folder a session names is where its answers are kept, whole, so the
// version before, run in a folder of its own, finds the same one.
func TestAnswersAreKeptWhereTheSessionSays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	model, server := filepath.Join(dir, "model.gguf"), filepath.Join(dir, "llama-server")
	for _, path := range []string{model, server} {
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	report := filepath.Join(dir, "report")
	if err := os.CopyFS(report, fstest.MapFS{
		"sources.json":           {Data: []byte(`{"sources":[]}`)},
		"settings.json":          {Data: []byte(`{"llmModel":"","asrModel":""}`)},
		"briefs/2026-12-22.json": {Data: []byte(`{"version":1,"id":"2026-12-22","step":"sent"}`)},
	}); err != nil {
		t.Fatal(err)
	}
	o := options{from: report, model: model, server: server, keep: "answers"}
	if _, err := open(&o); err != nil {
		t.Fatal(err)
	}
	r := &prompts.Runner{Files: afero.NewOsFs()}
	if err := keep(r, o, "build 7"); err != nil {
		t.Fatal(err)
	}
	// Built in another folder it is another file, and the same server.
	elsewhere := *r
	if err := os.WriteFile(server, []byte("longer"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := keep(&elsewhere, o, "build 7"); err != nil || elsewhere.Model != r.Model {
		t.Errorf("the same server gives answers of %q and of %q, %v", r.Model, elsewhere.Model, err)
	}
	if err := keep(&elsewhere, o, "build 8"); err != nil || elsewhere.Model == r.Model {
		t.Errorf("another server gives answers of %q too, %v", r.Model, err)
	}
	if want, _ := filepath.Abs("answers"); r.Kept != want {
		t.Errorf("the answers are kept in %q, want %q", r.Kept, want)
	}
}
