package main

// harden signs with rcodesign, from apple-codesign, which reads and
// writes Apple's code signatures on any system, so publishing needs no
// Mac. get-rcodesign puts the release named here on the runner, and only
// when it is the file whose SHA-256 is written here: one version, one
// file a system, taken from its project's own releases on GitHub: for
// Linux, where publish.yml signs, in rcodesign_other.go, and for a Mac,
// where mac-nightly.yml checks what it wrote with Apple's codesign, in
// rcodesign_darwin.go, each with its SHA-256 as the release publishes it
// beside the file. A newer one is taken by changing the version below
// and both files, in a pull request that starts mac-nightly.yml on its
// branch, see hardened_real_darwin_test.go.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

// rcodesignVersion is the release of apple-codesign harden signs with.
const rcodesignVersion = "0.29.0"

// rcodesignBuild is one file of the release: the system it is named
// for and its SHA-256.
type rcodesignBuild struct{ name, sha256 string }

// rcodesignMost is the most a release file may be: the one for a Mac,
// for both processors, is about 19 MB.
const rcodesignMost = 64 << 20

// getRcodesignCommand is the command.
//
//	get-rcodesign -out F
//	    download rcodesign for this runner, check its SHA-256 and write
//	    the program to F
func getRcodesignCommand(args []string) error {
	fs := flag.NewFlagSet("get-rcodesign", flag.ExitOnError)
	out := fs.String("out", "", "where the program goes")
	_ = fs.Parse(args)
	if *out == "" {
		return errors.New("get-rcodesign needs -out")
	}
	c := &http.Client{Timeout: 2 * time.Minute}
	return getRcodesign(c, "https://github.com/indygreg/apple-platform-rs/releases/download", rcodesignHere, *out)
}

// getRcodesign downloads the release file b from the releases at base,
// refuses it unless its SHA-256 is b's, and writes the program in it to
// out.
func getRcodesign(c *http.Client, base string, b rcodesignBuild, out string) error {
	folder := "apple-codesign-" + rcodesignVersion + "-" + b.name
	file := base + "/" + url.PathEscape("apple-codesign/"+rcodesignVersion) + "/" + folder + ".tar.gz"
	r, err := c.Get(file)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", file, r.Status)
	}
	data, err := io.ReadAll(io.LimitReader(r.Body, rcodesignMost+1))
	if err != nil {
		return err
	}
	if len(data) > rcodesignMost {
		return fmt.Errorf("%s is larger than %d bytes", file, rcodesignMost)
	}
	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); got != b.sha256 {
		return fmt.Errorf("%s has SHA-256 %s, not %s, so it is not the release named here", file, got, b.sha256)
	}
	z, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	t := tar.NewReader(z)
	for {
		h, err := t.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("%s holds no %s/rcodesign", file, folder)
		}
		if err != nil {
			return err
		}
		if h.Name != folder+"/rcodesign" || h.Typeflag != tar.TypeReg {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		w, err := os.OpenFile(out, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		_, err = io.Copy(w, io.LimitReader(t, rcodesignMost))
		if cerr := w.Close(); err == nil {
			err = cerr
		}
		return err
	}
}
