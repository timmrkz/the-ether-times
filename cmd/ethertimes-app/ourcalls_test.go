package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// A web page that came into the app's window reaches no call of the app,
// whichever way it asks: a picture's address, a form, and a fetch that
// sets the very headers Wails sets, which WebKit sends on to the app's
// address without asking first. Issue 569.
func TestOnlyTheAppsPageCallsTheApp(t *testing.T) {
	const call = `{"object":0,"method":0}`
	const ours = pass("the-pass")
	wails := map[string]string{"X-Wails-Client-Id": "a", "Content-Type": "application/json"}
	for name, c := range map[string]struct {
		method, address, body, pass string
		header                      map[string]string
		want                        int
	}{
		"the app's own call":               {"POST", "/wails/runtime", call, "the-pass", wails, http.StatusOK},
		"a call with Wails' headers":       {"POST", "/wails/runtime", call, "", wails, http.StatusForbidden},
		"a call with a guess":              {"POST", "/wails/runtime", call, "the-past", wails, http.StatusForbidden},
		"a picture's address":              {"GET", "/wails/runtime?object=0&method=0", "", "", nil, http.StatusForbidden},
		"a form":                           {"POST", "/wails/runtime", call, "", map[string]string{"Content-Type": "text/plain"}, http.StatusForbidden},
		"a form with the call in its link": {"POST", "/wails/runtime?object=0&method=0", "", "", nil, http.StatusForbidden},
		"the question before a header":     {"OPTIONS", "/wails/runtime", "", "", map[string]string{"Access-Control-Request-Headers": "x-ethertimes-pass"}, http.StatusForbidden},
		"the interface itself":             {"GET", "/index.html", "", "", nil, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			reached := false
			r := httptest.NewRequest(c.method, "wails://localhost"+c.address, strings.NewReader(c.body))
			for k, v := range c.header {
				r.Header.Set(k, v)
			}
			if c.pass != "" {
				r.Header.Set(passHeader, c.pass)
			}
			w := httptest.NewRecorder()
			ours.calls(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(w, r)
			if w.Code != c.want || reached != (c.want == http.StatusOK) {
				t.Errorf("answered %d and reached the app %v, want %d", w.Code, reached, c.want)
			}
		})
	}
}

// The pass is in the page of both windows and in nothing else that is
// served, no answer lets another page read it, and every start has
// another one.
func TestThePassIsInThePageAlone(t *testing.T) {
	built := fstest.MapFS{"index.html": {Data: []byte("<html><head><title>x</title></head></html>")}, "assets/app.js": {Data: []byte("run()")}}
	p := newPass()
	if p == newPass() || len(p) < 26 {
		t.Fatalf("the pass %q is not made by chance", p)
	}
	h := p.page(built, http.FileServerFS(built))
	for path, want := range map[string]bool{"/": true, "/?window=report": true, "/index.html": true, "/assets/app.js": false} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if got := strings.Contains(w.Body.String(), `<meta name="`+passName+`" content="`+string(p)+`" />`); w.Code != http.StatusOK || got != want {
			t.Errorf("%s answered %d with the pass %v, want %v: %s", path, w.Code, got, want, w.Body)
		}
		if w.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("%s may be read by another page", path)
		}
	}
}

// Both sides name the pass alike, or the app would refuse every call.
//
// On the real disk: what is read is the interface's own source.
func TestTheInterfaceShowsThePass(t *testing.T) {
	src, err := os.ReadFile("../../frontend/src/lib/pass.ts")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{`"` + passName + `"`, `"` + passHeader + `"`, `"` + runtimeCalls + `"`} {
		if !strings.Contains(string(src), name) {
			t.Errorf("pass.ts does not name %s", name)
		}
	}
	page, err := os.ReadFile("../../frontend/index.html")
	if err != nil || !strings.Contains(string(page), "<head>") {
		t.Errorf("index.html has no <head> to write the pass into: %v", err)
	}
	main, err := os.ReadFile("../../frontend/src/main.ts")
	if err != nil || !strings.HasPrefix(string(main), `import "./lib/pass";`) {
		t.Errorf("main.ts does not take the pass before anything else: %v", err)
	}
}
