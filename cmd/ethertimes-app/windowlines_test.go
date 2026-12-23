package main

import (
	"bytes"
	"compress/gzip"
	"testing"
	"testing/fstest"
)

// kept is what the build keeps for one script, as lines in
// frontend/vite.config.ts writes it.
func keptLines(t *testing.T, script, text string) fstest.MapFS {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, err := z.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return fstest.MapFS{"dist/lines/" + script + ".map.gz": {Data: b.Bytes()}}
}

// An error in the window names a place in the one script the build made,
// and the log says which of our files and lines that is, in the words
// WebKit writes a stack in and in Chromium's. The script here is two
// lines: the first from line 3 of Story.svelte, and from column 10 from
// line 41 of said.ts, the second, from column 4, from line 40 there.
func TestAnErrorInTheWindowNamesItsFileAndLine(t *testing.T) {
	w := &windowLines{files: keptLines(t, "index-a_1.js", `{"sources":["src/components/Story.svelte","src/lib/said.ts"],"mappings":"AAEA,UCsCA;IADA"}`)}
	for said, want := range map[string]string{
		"boom\nf@wails://localhost/assets/index-a_1.js:1:5\n@wails://localhost/assets/index-a_1.js:1:11": "boom\nf@src/components/Story.svelte:3\n@src/lib/said.ts:41",
		"at f (http://127.0.0.1:9/assets/index-a_1.js:2:9)":                                              "at f (src/lib/said.ts:40)",
		// What the build kept nothing for stays as it was said.
		"f@wails://localhost/assets/index-a_1.js:2:2":        "f@wails://localhost/assets/index-a_1.js:2:2",
		"f@wails://localhost/assets/index-a_1.js:0:0":        "f@wails://localhost/assets/index-a_1.js:0:0",
		"f@wails://localhost/assets/index-a_1.js:9:1":        "f@wails://localhost/assets/index-a_1.js:9:1",
		"f@wails://localhost/assets/other.js:1:1":            "f@wails://localhost/assets/other.js:1:1",
		"the page /assets/index-a_1.js:1:1 is no address":    "the page /assets/index-a_1.js:1:1 is no address",
		"calls: Queue failed after 3 ms: the brief went out": "calls: Queue failed after 3 ms: the brief went out",
	} {
		if got := w.in(said); got != want {
			t.Errorf("%q is said as %q, want %q", said, got, want)
		}
	}
}

// A file of the build that is cut short or not one names nothing, and
// stops nothing.
func TestLinesThatCannotBeReadNameNothing(t *testing.T) {
	const said = "f@wails://localhost/assets/index-a_1.js:1:5"
	for _, text := range []string{"", "{", `{"sources":[],"mappings":"AAEA"}`, `{"sources":["a.ts"],"mappings":"!!!!"}`, `{"sources":["a.ts"],"mappings":"gggggggggggggA"}`, `{"sources":["a.ts"],"mappings":"ADEA"}`} {
		w := &windowLines{files: keptLines(t, "index-a_1.js", text)}
		if got := w.in(said); got != said {
			t.Errorf("%q names %q", text, got)
		}
	}
}
