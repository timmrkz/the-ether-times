package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/rs/zerolog"
)

// runtimeCalls is where the interface sends every call to the Go side.
// passName is the name of the pass in the app's page, and passHeader the
// header it comes back in, see frontend/src/lib/pass.ts.
const (
	runtimeCalls = "/wails/runtime"
	passName     = "ethertimes-pass"
	passHeader   = "X-Ethertimes-Pass"
)

// pass is what the app's own page shows with every call to the Go side: a
// word of chance made at each start, written into the page as it is
// served. Wails asks nothing of a call on a desktop, and takes one from
// the address alone, so any web page that came into the window could make
// one. Such a page can send a request here, but not read an answer from
// here, so it never learns the pass. See issue 569.
type pass string

func newPass() pass { return pass(rand.Text()) }

// calls lets a call through that shows the pass.
func (p pass) calls(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == runtimeCalls && (r.Method != http.MethodPost || subtle.ConstantTimeCompare([]byte(r.Header.Get(passHeader)), []byte(p)) != 1) {
			theLog.line(zerolog.ErrorLevel, "app").Str("method", r.Method).Msg("a call that was not the app's own page's was refused")
			http.Error(w, "only the app's own page may call the app", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// page serves the built interface's page with the pass in its head, and
// leaves every other file of it to next. No script of the interface holds
// the pass, since a script can be run from any page.
func (p pass) page(built fs.FS, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			next.ServeHTTP(w, r)
			return
		}
		page, err := fs.ReadFile(built, "index.html")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		head := fmt.Appendf(nil, "<head>\n    <meta name=%q content=%q />", passName, string(p))
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// A page kept from an earlier start would show an old pass.
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(bytes.Replace(page, []byte("<head>"), head, 1))
	})
}
