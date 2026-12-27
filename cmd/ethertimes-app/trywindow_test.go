package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// What the Laboratory says of its window is what the window's own log says: it
// came up drawn only when it was out of sight until then and whole after, and
// one that never said it was drawn is work that went wrong.
func TestTheWindowTriedIsReadFromItsLog(t *testing.T) {
	t.Parallel()
	line := func(window string) string {
		return `{"msg":"` + drawnSaid + `","empty_ms":1611,"frame_ms":1577,"screen_ms":22,"window":"` + window + `"}` + "\n"
	}
	for name, c := range map[string]struct {
		log      string
		compiled float64
		hidden   bool
		said     string
		fails    bool
	}{
		"out of sight until it was drawn": {`{"msg":"started"}` + "\nnot JSON\n" + line(veilSaid(veilOn)), 903.6, true,
			"1.6 s: 1577 ms for WebKit's first frame, 22 ms for the screen. macOS compiled for the graphics chip for 904 ms", false},
		"up already":           {line(veilSaid(veilTooLate)), -1, false, "1.6 s: 1577 ms for WebKit's first frame, 22 ms for the screen", false},
		"not whole afterwards": {`{"msg":"` + notWholeSaid + `"}` + "\n" + line(veilSaid(veilOn)), -1, false, "1.6 s: 1577 ms for WebKit's first frame, 22 ms for the screen", false},
		"never drawn":          {`{"msg":"started"}` + "\n", -1, false, "", true},
	} {
		d, err := triedDrawn([]byte(c.log), c.compiled)
		if d.Hidden != c.hidden || d.Said != c.said || (err != nil) != c.fails {
			t.Errorf("%s: %+v, %v", name, d, err)
		}
	}
}

// A report carries where the processes were, and neither the addresses nor
// the paths of files on the Mac.
func TestASampleKeepsTheFunctionsAlone(t *testing.T) {
	t.Parallel()
	got := triedStacks(`Analysis of sampling WebKit.GPU (pid 7) every 5 milliseconds
Path:            /Users/somebody/WebKit.GPU

Call graph:
    400 Thread_1   DispatchQueue_1: com.apple.main-thread  (serial)
    + 400 start  (in dyld) + 6076  [0x18f2a1d54]
    +   398 mach_msg2_trap  (in libsystem_kernel.dylib) + 8  [0x18f6,0x18f7]

Total number in stack (recursive counted multiple, when >=5):

Binary Images:
       0x1 - 0x2 /Users/somebody/WebKit.GPU
`)
	want := []string{
		"    400 Thread_1   DispatchQueue_1: com.apple.main-thread  (serial)",
		"    + 400 start  (in dyld) + 6076",
		"    +   398 mach_msg2_trap  (in libsystem_kernel.dylib) + 8",
	}
	if !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}
	if got := triedStacks("sample cannot examine process 7"); len(got) != 1 {
		t.Errorf("a sample refused gave %q", got)
	}
}

// The page of the window has the app's own styles, and its moments reach the
// timing of the start.
func TestThePageTriedSaysItsMoments(t *testing.T) {
	t.Parallel()
	heard := make(chan PageOpened, 1)
	files := fstest.MapFS{
		"dist/app/index.html":   {Data: []byte(`<head><script type="module" src="/a.js"></script><link rel="stylesheet" crossorigin href="/assets/a.css"></head>`)},
		"dist/app/assets/a.css": {Data: []byte("body{}")},
	}
	page := triedPage(files, func(p PageOpened) { heard <- p })
	ask := func(at string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		page.ServeHTTP(w, httptest.NewRequest(http.MethodGet, at, nil))
		return w
	}
	if got := ask("/").Body.String(); !strings.Contains(got, `href="/assets/a.css"`) || strings.Contains(got, "/a.js") {
		t.Errorf("the page is %s", got)
	}
	if got := ask("/assets/a.css"); got.Code != http.StatusOK {
		t.Errorf("its styles answer %d", got.Code)
	}
	if got := ask("/opened?at=no"); got.Code != http.StatusBadRequest {
		t.Errorf("no moments answer %d", got.Code)
	}
	ask("/opened?at=" + url.QueryEscape(`{"asked":1,"loaded":2,"seen":3,"painted":4,"today":5,"frame":6}`))
	if got := <-heard; got != (PageOpened{Asked: 1, Loaded: 2, Seen: 3, Painted: 4, Today: 5, Frame: 6}) {
		t.Errorf("heard %+v", got)
	}
}
