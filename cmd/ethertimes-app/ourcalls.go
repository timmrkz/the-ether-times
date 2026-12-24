package main

import (
	"net/http"

	"github.com/rs/zerolog"
)

// runtimeCalls is where the interface sends every call to the Go side, and
// callerHeader the header Wails' runtime puts on each of them.
const (
	runtimeCalls = "/wails/runtime"
	callerHeader = "X-Wails-Client-Id"
)

// callsOfOurs lets only the app's own page call the Go side. Wails asks
// nothing of a call on a desktop, and takes one from the address alone, so
// a web page that came into the window could save a key or send a brief,
// with a picture whose address is a call. What such a page cannot do is
// put a header of its own on a request to another origin: the browser
// first asks whether it may, with OPTIONS, which is refused here too, and
// a request sent without asking carries none. The app's page is of the
// same origin, so it is never asked. See issue 569.
func callsOfOurs(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == runtimeCalls && (r.Method != http.MethodPost || r.Header.Get(callerHeader) == "") {
			theLog.line(zerolog.ErrorLevel, "app").Str("method", r.Method).Msg("a call that was not the app's own page's was refused")
			http.Error(w, "only the app's own page may call the app", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}
