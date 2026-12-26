package updates

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"slices"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/updater"
)

// Source is what Wails' updater reads releases from. It reads each
// channel's own entry, and
// offers the build of the channel being followed whenever that
// build is not the one running, newer or not. Moving from one pull request
// to another is a step sideways rather than up, and a channel's version
// only ever says which build it is, not whether it is better.
type Source struct {
	Client *http.Client
	// Own is the channel the running build came from, empty for a build
	// made by make.
	Own string
	// Picked says which channel was picked in the app, if any.
	Picked func() string
	// Seen is told the builds every look read, so the app can show the
	// channels.
	Seen func(List)
	// Progress is told how far a download has come.
	Progress func(written, total int64)
	// Key is the public key the build's claim is checked against, see
	// Build.Claim. A build is offered to the updater only once the entry
	// is signed as the build it says it is. Nil checks no claim, which is
	// only for the tests of what does not depend on it.
	Key ed25519.PublicKey
	// Order keeps when the newest build of each channel taken was made,
	// and refuses one made before it, see order.go. Nil refuses nothing.
	Order *Order
	// Cache is the folder the builds already downloaded are kept in, so
	// a channel picked again has its build at once. Empty keeps nothing.
	// See cache.go.
	Cache string
	// Entries is the folder each channel's own entry is in, as
	// channel-<channel>.json, see fetchEntries.
	Entries string
	// Channels names the channels whose entries are read, and whether
	// they are every channel there is, see fetchEntries. The app names
	// main and the open pull requests GitHub's API says are of this
	// repository, see docs/decisions/2026-12-18-the-app-asks-github.md.
	// Nil reads only the channel followed.
	Channels func() (channels []string, all bool)
	// Behind is told when the entry of the running build's own channel
	// names a build made before the newest this app took of it. GitHub
	// may serve an older copy of a file of the release for a while after
	// it is replaced, so Tim, who took a build and relaunched, saw the
	// next check fail on 15 December. Check offers nothing then, the way
	// it does when the entry names the build running.
	Behind func(listed Build, newest time.Time)
	// App is the folder of the running app, The Ether Times.app, whose files
	// a build put together from its parts takes when they are the same,
	// see assemble.go. Nil downloads every piece.
	App fs.FS
	// Pieced is told how a build was put together from its parts, or why
	// it could not be and was downloaded whole.
	Pieced func(Pieced)
	// Here says the build running was made on this Mac, by Build on this
	// Mac on Updates. It carries the version GitHub's build of the same
	// commit carries, so with Here GitHub's build of the version running
	// is offered all the same: it is signed with the Developer ID, so
	// macOS keeps the app's permissions, which a build made here does
	// not, as Tim asked on 19 December 2026. Nil is a build from GitHub.
	Here func() bool

	// had is the build of each channel the last look read from its entry,
	// see fetchEntries.
	hadMu sync.Mutex
	had   map[string]Build

	// fetches are the builds on their way into the cache, by SHA-256, see
	// fetch.go.
	fetchMu sync.Mutex
	fetches map[string]*fetching
}

// statusError is a file of the release that answered anything but 200.
type statusError struct {
	code   int
	status string
}

func (e *statusError) Error() string { return "GitHub answered " + e.status }

// Name implements updater.Provider.
func (s *Source) Name() string { return "channels" }

// Fetch reads the builds there are, each from its channel's entry, see
// fetchEntries.
func (s *Source) Fetch(ctx context.Context) (List, error) {
	return s.fetchEntries(ctx)
}

// fetchEntries is the list of the builds there are, read from each
// channel's own entry, the channels the app names and the one followed:
// each a file of the release, read through github.com's downloads, which
// take no token and count against no limit of GitHub's API. A channel
// whose entry is not there has no build yet and is left out, unless the
// look before read a build of it: the publish workflow deletes an entry
// before the new one takes its name, as GitHub cannot replace a file in one
// step, and a look in that moment keeps the build it had. So does one
// whose entry could not be read. A channel followed that the app's
// channels, read whole, no longer name has ended: its entry missing is
// gone for good, and its build is not kept. The entry of the channel followed with
// no build kept has to be read, or the look fails, since what is
// installed is decided by it. A look that kept a build, or read no entry
// of a channel, leaves the cache as it is, since its list does not say
// every build there is. See prune.
func (s *Source) fetchEntries(ctx context.Context) (List, error) {
	var chans []string
	all := false
	if s.Channels != nil {
		chans, all = s.Channels()
	}
	// Whether the app knows every channel there is, and which they are,
	// before the one followed is added: a followed pull request that is
	// not among them has ended, and its entry is gone for good.
	known, named := all, slices.Clone(chans)
	picked := ""
	if s.Picked != nil {
		picked = s.Picked()
	}
	wanted := Followed(picked, s.Own)
	if ValidChannel(wanted) && !slices.Contains(chans, wanted) {
		chans = append(slices.Clone(chans), wanted)
	}
	builds := make([]Build, len(chans))
	errs := make([]error, len(chans))
	var wg sync.WaitGroup
	for i, ch := range chans {
		if !ValidChannel(ch) {
			errs[i] = fmt.Errorf("%q is not a channel", ch)
			continue
		}
		// No recover: entry recovers by itself.
		wg.Go(func() { builds[i], errs[i] = s.entry(ctx, ch) })
	}
	wg.Wait()
	s.hadMu.Lock()
	var list List
	for i, ch := range chans {
		var status *statusError
		missing := errors.As(errs[i], &status) && status.code == http.StatusNotFound
		had, ok := s.had[ch]
		// An entry missing of a channel that ended is gone for good, not
		// being replaced, so its build is not kept and the cache can let
		// it go.
		ended := missing && known && !slices.Contains(named, ch)
		switch {
		case errs[i] == nil:
			list.Channels = append(list.Channels, builds[i])
		case ok && !ended:
			list.Channels = append(list.Channels, had)
			all = false
		case missing:
			// No build of it yet, or none any more.
			list.NoBuild = append(list.NoBuild, ch)
		case ch == wanted:
			s.hadMu.Unlock()
			return List{}, errs[i]
		default:
			all = false
		}
	}
	s.had = map[string]Build{}
	for _, b := range list.Channels {
		s.had[b.Channel] = b
	}
	s.hadMu.Unlock()
	if all {
		s.prune(list)
	}
	if s.Seen != nil {
		s.Seen(list)
	}
	return list, nil
}

// entry reads the entry of channel, see ParseEntry. It is read on a
// goroutine of its own, before anybody checked a byte of it, so a fault
// in it is its error and not the end of the app.
func (s *Source) entry(ctx context.Context, channel string) (b Build, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			b, err = Build{}, fmt.Errorf("reading the entry of %s panicked: %v", channel, caught)
		}
	}()
	data, err := s.read(ctx, s.Entries+"channel-"+channel+".json")
	if err != nil {
		return Build{}, err
	}
	return ParseEntry(data, channel)
}

// read reads a file of the release, an entry or a parts file, no more
// than MaxRead of it, so a reader can tell one that is too large.
func (s *Source) read(ctx context.Context, addr string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("the list of builds could not be fetched: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &statusError{code: resp.StatusCode, status: resp.Status}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxRead+1))
	if err != nil {
		return nil, fmt.Errorf("the list of builds could not be read: %w", err)
	}
	return data, nil
}

// Check implements updater.Provider.
func (s *Source) Check(ctx context.Context, req updater.CheckRequest) (*updater.Release, error) {
	list, err := s.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	picked := ""
	if s.Picked != nil {
		picked = s.Picked()
	}
	b, ok := list.Follow(picked, s.Own)
	if !ok || (b.Version == req.CurrentVersion && (s.Here == nil || !s.Here())) {
		return nil, nil
	}
	// A build with a stored zip is installed as that zip, so that is
	// whose claim says which build it is.
	installed, _ := b.AsStored()
	if s.Key != nil {
		if err := VerifyClaim(s.Key, installed); err != nil {
			return nil, err
		}
		// Never a build of a channel made before one already taken.
		if s.Order != nil {
			if err := s.Order.Take(s.Key, b); err != nil {
				// An entry of the running build's own channel that names
				// an older build has not caught up with one this app
				// took: nothing newer is there, and the check did get
				// through. The older build is still not installed.
				var older *OlderError
				if errors.As(err, &older) && b.Channel == s.Own {
					if s.Behind != nil {
						s.Behind(b, older.Newest)
					}
					return nil, nil
				}
				return nil, err
			}
		}
	}
	return Release(b)
}

// Release is a build as Wails' updater takes it. A build with a stored
// zip is that zip, put together from its parts or downloaded packed, see
// fetch.go, and Wails checks that zip's signature.
func Release(b Build) (*updater.Release, error) {
	if err := b.Check(); err != nil {
		return nil, err
	}
	meta := map[string]any{"url": b.URL, "commit": b.Commit}
	if st, ok := b.AsStored(); ok {
		meta["parts"], meta["packed"], meta["packedSize"] = PartsURL(b.URL), PackedURL(b.URL), b.Stored.PackedSize
		b = st
	}
	digest, err := hex.DecodeString(b.SHA256)
	if err != nil {
		return nil, err
	}
	sig, err := base64.StdEncoding.DecodeString(b.Signature)
	if err != nil {
		return nil, err
	}
	u, _ := url.Parse(b.URL)
	return &updater.Release{
		Version:     b.Version,
		Channel:     b.Channel,
		Name:        b.Name,
		PublishedAt: b.Published,
		Artifact: updater.Artifact{
			// The extension is what tells the updater to unpack it.
			Filename: path.Base(u.Path),
			Filetype: "zip",
			Size:     b.Size,
		},
		Verification: &updater.Verification{
			DigestAlgo:    "sha256",
			Digest:        digest,
			SignatureAlgo: "ed25519",
			Signature:     sig,
		},
		Metadata: meta,
	}, nil
}

// Download implements updater.Provider. A build kept in the cache is
// handed over at once. Any other goes into the cache first, and from there
// to the updater, so a download that is waited for no more still arrives,
// see fetch.go.
func (s *Source) Download(ctx context.Context, r *updater.Release, dst io.Writer, onProgress func(written, total int64)) error {
	where, _ := r.Metadata["url"].(string)
	if where == "" {
		return errors.New("the build has no address")
	}
	report := func(written, total int64) {
		onProgress(written, total)
		if s.Progress != nil {
			s.Progress(written, total)
		}
	}
	sum := ""
	if r.Verification != nil {
		sum = hex.EncodeToString(r.Verification.Digest)
	}
	total := r.Artifact.Size
	if found, err := s.fromCache(sum, total, dst, report); found {
		return err
	}
	// A build with parts is the stored zip, which is not at its address:
	// that is the zip an app from before parts downloads.
	from := from{whole: where}
	from.parts, _ = r.Metadata["parts"].(string)
	from.packed, _ = r.Metadata["packed"].(string)
	from.packedSize, _ = r.Metadata["packedSize"].(int64)
	if from.parts != "" {
		from.whole = ""
	}
	if from.packedSize <= 0 {
		from.packed = ""
	}
	if f := s.fetchOf(sum, from, total); f != nil {
		return s.await(ctx, f, sum, dst, report)
	}
	// With no cache to put a build together in, it is downloaded straight
	// to the updater, packed when it is published packed.
	if from.packed != "" {
		return s.unpackWhole(ctx, from.packed, from.packedSize, total, writerSink{dst}, func(got int64) { report(got, from.packedSize) })
	}
	if from.whole == "" {
		return errors.New("the build has neither a packed zip nor a zip at its address")
	}
	return s.stream(ctx, where, total, writerSink{dst}, func(written int64) { report(written, total) })
}

func (s *Source) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return http.DefaultClient
}
