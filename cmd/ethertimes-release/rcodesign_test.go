package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tarred is a release file of apple-codesign as its project packs it: a
// folder named for the release, with the program and its licence.
func tarred(t *testing.T, folder string, program []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, f := range []struct {
		name string
		data []byte
	}{{folder + "/COPYING", []byte("licence")}, {folder + "/rcodesign", program}} {
		if err := w.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.data)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(f.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// rcodesign is put on the runner only as the file whose SHA-256 is
// written in the tool, from the release named there, and anything else
// the address sends is refused and never written.
//
// On the real disk: get-rcodesign writes the program for the workflow
// to run.
func TestRcodesignIsTakenOnlyByItsSHA256(t *testing.T) {
	folder := "apple-codesign-" + rcodesignVersion + "-x86_64-unknown-linux-musl"
	genuine := tarred(t, folder, []byte("the program"))
	sum := sha256.Sum256(genuine)
	b := rcodesignBuild{name: "x86_64-unknown-linux-musl", sha256: hex.EncodeToString(sum[:])}
	var served []byte
	var asked string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.EscapedPath()
		_, _ = w.Write(served)
	}))
	defer srv.Close()
	cases := []struct {
		name   string
		served []byte
		want   string
	}{
		{"the release", genuine, ""},
		{"another file", tarred(t, folder, []byte("another program")), "is not the release named here"},
		{"nothing", nil, "is not the release named here"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			served = c.served
			out := filepath.Join(t.TempDir(), "bin", "rcodesign")
			err := getRcodesign(srv.Client(), srv.URL, b, out)
			if c.want != "" {
				if err == nil || !strings.Contains(err.Error(), c.want) {
					t.Errorf("it said %v, want %q", err, c.want)
				}
				if _, err := os.Stat(out); !os.IsNotExist(err) {
					t.Errorf("it wrote the program all the same: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := "/apple-codesign%2F" + rcodesignVersion + "/" + folder + ".tar.gz"; asked != want {
				t.Errorf("it asked for %s, want %s", asked, want)
			}
			got, err := os.ReadFile(out)
			if err != nil || string(got) != "the program" {
				t.Errorf("it wrote %q, %v", got, err)
			}
			if info, err := os.Stat(out); err != nil || info.Mode().Perm() != 0o755 {
				t.Errorf("the program is not one to run: %v", err)
			}
		})
	}
}

// The system the tool is built for has its build of rcodesign, named by
// its SHA-256.
func TestRcodesignIsNamedForThisSystem(t *testing.T) {
	if rcodesignHere.name == "" || len(rcodesignHere.sha256) != 64 {
		t.Errorf("rcodesign is named here as %+v", rcodesignHere)
	}
}
