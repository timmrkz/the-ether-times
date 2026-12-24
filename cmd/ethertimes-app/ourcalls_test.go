package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A web page that came into the app's window reaches no call of the app,
// whichever way a page can ask another origin without its leave: a
// picture's address, a form, a fetch that carries nothing of its own, and
// the question whether it may carry more. Issue 569.
func TestOnlyTheAppsPageCallsTheApp(t *testing.T) {
	const call = `{"object":0,"method":0}`
	for name, c := range map[string]struct {
		method, address, body string
		header                map[string]string
		want                  int
	}{
		"the app's own call":               {"POST", "/wails/runtime", call, map[string]string{"x-wails-client-id": "a", "Content-Type": "application/json"}, http.StatusOK},
		"a picture's address":              {"GET", "/wails/runtime?object=0&method=0", "", nil, http.StatusForbidden},
		"a form":                           {"POST", "/wails/runtime", call, map[string]string{"Content-Type": "text/plain"}, http.StatusForbidden},
		"a form with the call in its link": {"POST", "/wails/runtime?object=0&method=0", "", nil, http.StatusForbidden},
		"the question before a header":     {"OPTIONS", "/wails/runtime", "", map[string]string{"Access-Control-Request-Headers": "x-wails-client-id"}, http.StatusForbidden},
		"the interface itself":             {"GET", "/index.html", "", nil, http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			reached := false
			r := httptest.NewRequest(c.method, "wails://localhost"+c.address, strings.NewReader(c.body))
			for k, v := range c.header {
				r.Header.Set(k, v)
			}
			w := httptest.NewRecorder()
			callsOfOurs(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true })).ServeHTTP(w, r)
			if w.Code != c.want || reached != (c.want == http.StatusOK) {
				t.Errorf("answered %d and reached the app %v, want %d", w.Code, reached, c.want)
			}
		})
	}
}
