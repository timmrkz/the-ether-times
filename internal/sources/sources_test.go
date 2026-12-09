package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestGet(t *testing.T) {
	big := strings.Repeat("x", MaxAnswer+1)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/doc":
			if r.Header.Get("If-Modified-Since") == "Mon, 08 Dec 2026 14:00:00 GMT" {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			if r.Header.Get("Authorization") != "Bearer secret" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Last-Modified", "Mon, 08 Dec 2026 14:00:00 GMT")
			_, _ = w.Write([]byte("hello"))
		case "/big":
			_, _ = w.Write([]byte(big))
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
		case "/plain":
			http.Redirect(w, r, "http://example.org/feed", http.StatusFound)
		}
	}))
	defer srv.Close()
	client := srv.Client()
	client.CheckRedirect = checkRedirect
	ctx := context.Background()
	auth := http.Header{"Authorization": {"Bearer secret"}}

	t.Run("a document, with what to send next time", func(t *testing.T) {
		a, err := Get(ctx, client, srv.URL+"/doc", Validators{}, auth)
		if err != nil || string(a.Body) != "hello" || a.Unchanged || a.Validators.Modified != "Mon, 08 Dec 2026 14:00:00 GMT" {
			t.Fatalf("got %+v, %v", a, err)
		}
		again, err := Get(ctx, client, srv.URL+"/doc", a.Validators, auth)
		if err != nil || !again.Unchanged || again.Body != nil || again.Validators != a.Validators {
			t.Errorf("asked again: %+v, %v, want unchanged with the same validators", again, err)
		}
	})
	t.Run("an error says the status and never the token", func(t *testing.T) {
		_, err := Get(ctx, client, srv.URL+"/gone", Validators{}, auth)
		if err == nil || !strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "secret") {
			t.Errorf("error %v", err)
		}
	})
	t.Run("an answer over the limit is refused, not cut short", func(t *testing.T) {
		if a, err := Get(ctx, client, srv.URL+"/big", Validators{}, nil); err == nil {
			t.Errorf("read %d bytes", len(a.Body))
		}
	})
	t.Run("a redirect off https is not followed", func(t *testing.T) {
		if _, err := Get(ctx, client, srv.URL+"/plain", Validators{}, nil); err == nil || !strings.Contains(err.Error(), "not https") {
			t.Errorf("error %v", err)
		}
	})
}

func TestValidatorsAsACursor(t *testing.T) {
	v := Validators{ETag: `W/"abc"`, Modified: "Mon, 08 Dec 2026 14:00:00 GMT"}
	if got := ParseValidators(v.Cursor()); got != v {
		t.Errorf("read back %+v, want %+v", got, v)
	}
	for _, cursor := range []string{"", "not json", "1234567890"} {
		if got := ParseValidators(cursor); got != (Validators{}) {
			t.Errorf("cursor %q gave %+v, want none, so everything is asked for", cursor, got)
		}
	}
	if (Validators{}).Cursor() != "" {
		t.Error("no validators should be no cursor")
	}
}

func TestPlain(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"<p>One</p><p>Two</p>", "One Two"},
		{"a &amp; b &lt;c&gt;", "a & b <c>"},
		{"before<script type=\"x\">alert(1)</script>after", "before after"},
		{"<style>p{}</style>text", "text"},
		{"<scripted>kept</scripted>", "kept"},
		{"  lines\n\n\tand   space ", "lines and space"},
		{"cut <b", "cut"},
		{"bad \xff byte", "bad byte"},
		{"a\x00b", "ab"},
	} {
		if got := Plain(c.in, 100); got != c.want {
			t.Errorf("Plain(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	if got := Plain(strings.Repeat("é", 50), 10); utf8.RuneCountInString(got) != 10 || !strings.HasSuffix(got, "…") {
		t.Errorf("cut to %q, want 10 runes ending in an ellipsis", got)
	}
}

func FuzzPlain(f *testing.F) {
	f.Add("<p>The <b>Fusaka</b> upgrade &amp; more</p><script>x</script>", 50)
	f.Add("\xff\x00<style", 3)
	f.Fuzz(func(t *testing.T, s string, most int) {
		if most < 1 || most > 5000 {
			return
		}
		got := Plain(s, most)
		if !utf8.ValidString(got) || strings.ContainsAny(got, "\n\r\t") || utf8.RuneCountInString(got) > most {
			t.Fatalf("Plain gave %q, more than %d runes or not one line", got, most)
		}
		if strings.HasPrefix(got, " ") || strings.HasSuffix(got, " ") {
			t.Fatalf("Plain gave %q, with space at an end", got)
		}
	})
}
