// Package updates is how the app finds, checks and fetches a newer build of
// itself. The swap is Wails' updater's, pkg/updater: this package is the
// source it reads from, the entries of the channels, and the signing the
// build workflow does on the other end. See docs/UPDATES.md.
//
// A channel is main or one pull request. The build workflow publishes each
// channel's newest build of the app as a zip, and one small public file
// beside it, the channel's entry, says which build that is, where it is,
// and its checksum and signature. The app fetches the entry of each
// channel it names. This package never asks GitHub's API, updates/github
// does.
//
// An entry is untrusted: anybody on the way could change it. What makes a
// build safe to install is the signature, made with a key only the build
// workflow holds, over the SHA-256 of the zip. The public half is built
// into the app and Wails' updater checks it before anything is unpacked,
// so an entry that points somewhere else can only point at a file that
// fails.
package updates

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Repository is where the app's code and its builds live.
const Repository = "https://github.com/timmrkz/the-ether-times"

// EntriesURL is the folder of the release called dev, where each channel
// has its own entry, channel-<channel>.json, uploaded with its build. The
// app reads every build there is from these, see Source.fetchEntries.
const EntriesURL = Repository + "/releases/download/dev/"

// CommitURL is the page of a commit of this repository, or empty when
// what it is given is not a commit.
func CommitURL(commit string) string {
	if !commitPattern.MatchString(commit) {
		return ""
	}
	return Repository + "/commit/" + commit
}

// ChangesURL is the page of what the build of version to has and the one
// of version from has not, commit by commit. What the older one had alone,
// like the pull request it was a build of, is not on it. It is empty when either was
// built by make, whose version names no commit, or when they are of one.
func ChangesURL(from, to string) string {
	was, is := builtFrom.FindStringSubmatch(from), builtFrom.FindStringSubmatch(to)
	if was == nil || is == nil || was[1] == is[1] {
		return ""
	}
	return Repository + "/compare/" + was[1] + "..." + is[1]
}

// MaxRead is the most a file read whole, an entry or a parts file, may
// weigh. An entry is a few hundred bytes, so this is room to spare.
const MaxRead = 1 << 20

// MaxBuild is the most a build may weigh. The app with llama-server and
// the speech libraries in it is a few hundred megabytes.
const MaxBuild = 2 << 30

// Build is one channel's newest build, as its entry has it.
type Build struct {
	// Channel is main or pr- and the number of the pull request.
	Channel string `json:"channel"`
	// Name is what the app shows for the channel: main, or the pull
	// request's number and title.
	Name    string `json:"name"`
	Version string `json:"version"`
	Commit  string `json:"commit"`
	// URL is where the zip is, which holds the app and nothing else.
	URL  string `json:"url"`
	Size int64  `json:"size"`
	// SHA256 is the checksum of the zip, in hex.
	SHA256 string `json:"sha256"`
	// Signature is Ed25519 over the SHA-256 of the zip, the raw 32 bytes,
	// in base64. That is what Wails' updater checks. Sparkle signs the
	// file itself, so the two cannot share a signature.
	Signature string `json:"signature"`
	// Claim is Ed25519 over what the entry says the build is: its channel,
	// version, commit, size and SHA-256 together, see ClaimMessage. The
	// signature above says only that a zip is one of ours, so any zip ever
	// signed could be offered under any channel and any version, an old
	// build of main as the newest, a pull request's as main. With the claim
	// it can only be offered as what it was signed as. Empty in an entry
	// from before claims were made, which an app that checks claims does
	// not install.
	Claim     string    `json:"claim,omitempty"`
	Published time.Time `json:"published"`
	// Made is when the run that built it was created, which a run made
	// again keeps, and Order is Ed25519 over the claim of the build as it
	// is installed and that time together, see OrderMessage. So a build
	// is known to be newer or older than another of its channel, and an
	// older one, an entry put back on the release, is never taken in
	// place of a newer one, see Order. Both empty in an entry from before
	// they were signed.
	Made  time.Time `json:"made,omitzero"`
	Order string    `json:"order,omitempty"`
	// Stored is the same build as a zip that stores its files as they
	// are, signed and claimed on its own. An app that knows it installs
	// that zip, put together from its parts and the files it has, or
	// downloaded packed with zstd, see parts.go and whole.go. An app from
	// before it reads only the fields above, and downloads the zip at URL
	// as it always did. Nil for a build published without parts.
	Stored *Stored `json:"stored,omitempty"`
}

// Stored is a build as the zip that stores its files. Its parts are at
// PartsURL and the zip packed with zstd at PackedURL of the build's URL,
// beside the zip there.
type Stored struct {
	Size int64 `json:"size"`
	// SHA256, Signature and Claim are what they are for the build, of
	// this zip.
	SHA256    string `json:"sha256"`
	Signature string `json:"signature"`
	Claim     string `json:"claim"`
	// PackedSize is the size of the zip packed with zstd.
	PackedSize int64 `json:"packedSize"`
}

// AsStored is the build as the zip that stores its files, with that zip's
// size, checksum, signature and claim, when it was published with one.
// That is the zip an app that knows parts installs.
func (b Build) AsStored() (Build, bool) {
	if b.Stored == nil {
		return b, false
	}
	s := b
	s.Size, s.SHA256, s.Signature, s.Claim = b.Stored.Size, b.Stored.SHA256, b.Stored.Signature, b.Stored.Claim
	return s, true
}

// List is the builds there are, the newest of each channel, read from
// their entries, see Source.Fetch.
type List struct {
	Channels []Build `json:"channels"`
	// NoBuild names the channels whose entry was looked for and is not
	// there, so no build of them is published. A channel in neither was
	// not looked for, or its entry could not be read, and nothing is
	// known of it.
	NoBuild []string `json:"-"`
}

var (
	channelPattern = regexp.MustCompile(`^(main|pr-[1-9][0-9]{0,5})$`)
	versionPattern = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+-]{0,63}$`)
	// builtFrom is a version VersionOf made, with its commit.
	builtFrom     = regexp.MustCompile(`^[0-9.]+-(?:main|pr[1-9][0-9]{0,5})\.([0-9a-f]{7})$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{7,40}$`)
	sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidChannel says whether a name is one a channel can have.
func ValidChannel(channel string) bool { return channelPattern.MatchString(channel) }

// Check says what is wrong with a build as its entry describes it, or nil.
// It says nothing about whether the zip is really ours: that is the
// signature's job, and it is checked against the file, not the entry.
func (b Build) Check() error {
	if !channelPattern.MatchString(b.Channel) {
		return fmt.Errorf("the channel %q is not main or a pull request", b.Channel)
	}
	if b.Name == "" || len(b.Name) > 200 || strings.ContainsAny(b.Name, "\x00\n\r") {
		return fmt.Errorf("channel %s has no name that can be shown", b.Channel)
	}
	if !versionPattern.MatchString(b.Version) {
		return fmt.Errorf("channel %s has no version", b.Channel)
	}
	if !commitPattern.MatchString(b.Commit) {
		return fmt.Errorf("channel %s has no commit", b.Channel)
	}
	u, err := url.Parse(b.URL)
	if err != nil || u.Scheme != "https" || u.Host == "" || !strings.HasSuffix(u.Path, ".zip") {
		return fmt.Errorf("channel %s is not a zip on https", b.Channel)
	}
	if b.Size <= 0 || b.Size > MaxBuild {
		return fmt.Errorf("channel %s has a size of %d bytes", b.Channel, b.Size)
	}
	if st := b.Stored; st != nil && (st.Size <= 0 || st.Size > MaxBuild || !sha256Pattern.MatchString(st.SHA256) ||
		st.PackedSize <= 0 || st.PackedSize > packedBound(st.Size) || !isSignature(st.Signature) || !isSignature(st.Claim)) {
		return fmt.Errorf("channel %s has a stored zip of sizes it cannot have, or with no checksum, signature or claim", b.Channel)
	}
	if !sha256Pattern.MatchString(b.SHA256) {
		return fmt.Errorf("channel %s has no checksum", b.Channel)
	}
	if !isSignature(b.Signature) {
		return fmt.Errorf("channel %s has no signature", b.Channel)
	}
	if b.Claim != "" && !isSignature(b.Claim) {
		return fmt.Errorf("channel %s has a claim that is no signature", b.Channel)
	}
	return nil
}

// isSignature says whether text is an Ed25519 signature in base64.
func isSignature(text string) bool {
	sig, err := base64.StdEncoding.DecodeString(text)
	return err == nil && len(sig) == ed25519.SignatureSize
}

// ParseEntry reads a channel's own entry, channel-<channel>.json, the
// build the channel has, and checks it is a build of that channel. It is
// untrusted, and its claim is checked before it is installed, see
// Source.Check.
func ParseEntry(data []byte, channel string) (Build, error) {
	if len(data) > MaxRead {
		return Build{}, fmt.Errorf("the entry of %s is too large", channel)
	}
	var b Build
	if err := json.Unmarshal(data, &b); err != nil {
		return Build{}, fmt.Errorf("the entry of %s is not readable: %w", channel, err)
	}
	if err := b.Check(); err != nil {
		return Build{}, err
	}
	if b.Channel != channel {
		return Build{}, fmt.Errorf("the entry of %s is of the channel %q", channel, b.Channel)
	}
	return b, nil
}

// Find returns the build of a channel, if there is one.
func (l List) Find(channel string) (Build, bool) {
	for _, b := range l.Channels {
		if b.Channel == channel {
			return b, true
		}
	}
	return Build{}, false
}

// putUp is how long a build takes from its signature, when its entry is
// written, until that entry is on the release, the median of 149 publishes
// of 25 to 27 December 2026.
const putUp = 30 * time.Second

// Usual is how long a build takes from the start of its run until the app
// can find it, the median of the builds there are, one a channel, so it
// keeps up with builds as they get slower or faster and asks nothing more
// of GitHub. Zero when none says. A build that took less than a minute or
// more than half an hour was published again or its times are wrong, and
// is left out. The times are only ever said on the page: which build is
// newer goes by Made and its own signature, see Order.
func (l List) Usual() time.Duration {
	var took []time.Duration
	for _, b := range l.Channels {
		if d := b.Published.Sub(b.Made); !b.Made.IsZero() && d >= time.Minute && d <= 30*time.Minute {
			took = append(took, d+putUp)
		}
	}
	if len(took) == 0 {
		return 0
	}
	slices.Sort(took)
	return (took[(len(took)-1)/2] + took[len(took)/2]) / 2
}

// Follow is the build of the channel followed: the one picked, or with
// none picked the one the running build came from. A channel that is not
// on the list any more, a pull request merged or closed, is followed by
// nothing until another is picked. It never falls back to main by itself:
// a build downloading that nobody picked, the moment the pull request they
// were following was merged, is a surprise, and choosing what to follow
// next is the person's.
func (l List) Follow(picked, own string) (Build, bool) {
	wanted := Followed(picked, own)
	if wanted == "" {
		return Build{}, false
	}
	return l.Find(wanted)
}

// VersionOf is a build's version: the engine's, the channel's tag and the
// commit, shortened the way git and GitHub shorten it, so the version
// says what is in the build. builds.yml and publish.yml both name a build
// by it, and so does a build made on the Mac, so what the app says it is
// and what the list says it is are one, wherever it was built.
func VersionOf(engine, channel, commit string) string {
	tag := strings.ReplaceAll(channel, "-", "")
	return engine + "-" + tag + "." + commit[:min(len(commit), 7)]
}

// Followed is the channel followed, whether or not it is still there.
func Followed(picked, own string) string {
	if picked != "" {
		return picked
	}
	return own
}

// Digest is the SHA-256 of what r reads, and how many bytes that was.
func Digest(r io.Reader) ([]byte, int64, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return nil, 0, err
	}
	return h.Sum(nil), n, nil
}

// Sign signs a digest the way Wails' updater checks it.
func Sign(key ed25519.PrivateKey, digest []byte) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, digest))
}

// ClaimMessage is what a claim signs: everything an entry says about which
// build it is, one line each, under a first line that says what the message
// is for, so a signature made for anything else can never pass for one.
// The name and the time are not in it: the name is a pull request's title,
// which can change after the build, and neither decides what is installed.
func ClaimMessage(b Build) []byte {
	return fmt.Appendf(nil, "ethertimes build claim 1\nchannel %s\nversion %s\ncommit %s\nsize %d\nsha256 %s\n",
		b.Channel, b.Version, b.Commit, b.Size, strings.ToLower(b.SHA256))
}

// SignClaim signs what an entry says the build is.
func SignClaim(key ed25519.PrivateKey, b Build) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, ClaimMessage(b)))
}

// VerifyClaim checks that an entry is signed as the build it says it is.
func VerifyClaim(public ed25519.PublicKey, b Build) error {
	if b.Claim == "" {
		return fmt.Errorf("the build of %s was published without a claim, the signature that "+
			"says which build it is, so it is not installed. Every build published once claims "+
			"are signed on main carries one", b.Channel)
	}
	sig, err := base64.StdEncoding.DecodeString(b.Claim)
	if err != nil || !ed25519.Verify(public, ClaimMessage(b), sig) {
		return fmt.Errorf("the build of %s is not signed as what its entry says it is, "+
			"so it is not installed", b.Channel)
	}
	return nil
}

// OrderMessage is what an order signs: the claim of the build as it is
// installed, the stored zip when there is one, and when its run was made,
// under a first line of its own, so the time cannot be moved to another
// build and no other signature passes for it.
func OrderMessage(b Build) []byte {
	installed, _ := b.AsStored()
	return fmt.Appendf(nil, "ethertimes build order 1\n%smade %s\n",
		ClaimMessage(installed), b.Made.UTC().Format(time.RFC3339))
}

// SignOrder signs when a build was made, with what it is.
func SignOrder(key ed25519.PrivateKey, b Build) string {
	return base64.StdEncoding.EncodeToString(ed25519.Sign(key, OrderMessage(b)))
}

// errNoOrder is an entry from before orders were signed.
var errNoOrder = errors.New("was published without the signature that says when it was made")

// VerifyOrder checks that an entry is signed as made when it says.
func VerifyOrder(public ed25519.PublicKey, b Build) error {
	if b.Order == "" || b.Made.IsZero() {
		return errNoOrder
	}
	sig, err := base64.StdEncoding.DecodeString(b.Order)
	if err != nil || !ed25519.Verify(public, OrderMessage(b), sig) {
		return fmt.Errorf("the build of %s is not signed as made when its entry says, "+
			"so it is not installed", b.Channel)
	}
	return nil
}

// Verify checks a build's signature against a public key. The app leaves
// this to Wails' updater, which checks the file as it arrives. The
// workflow checks every build it publishes with it, so a key that does
// not match the app's is found before anybody downloads anything.
func Verify(public ed25519.PublicKey, b Build) error {
	digest, err := hex.DecodeString(b.SHA256)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(b.Signature)
	if err != nil {
		return err
	}
	if !ed25519.Verify(public, digest, sig) {
		return fmt.Errorf("the build of %s is not signed with this key", b.Channel)
	}
	return nil
}

// PublicKey reads a public key as it is kept in the repository: base64 of
// the 32 bytes, on one line. Empty text is no key, which is what a
// repository has before the key is made.
func PublicKey(text string) (ed25519.PublicKey, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil || len(raw) != ed25519.PublicKeySize {
		return nil, errors.New("the update key is not 32 bytes of base64")
	}
	return ed25519.PublicKey(raw), nil
}

// PrivateKey reads a private key as it is kept in the workflow's secret:
// base64 of the 32 byte seed.
func PrivateKey(text string) (ed25519.PrivateKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil || len(raw) != ed25519.SeedSize {
		return nil, errors.New("the private update key is not 32 bytes of base64")
	}
	return ed25519.NewKeyFromSeed(raw), nil
}
