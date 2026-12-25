package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
	report := filepath.Join(dir, "a report.zip")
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
	if err := run(context.Background(), io.Discard, options{prompt: "poem", from: report, url: server.URL}); err == nil {
		t.Error("a prompt there is none of was tested")
	}
}
