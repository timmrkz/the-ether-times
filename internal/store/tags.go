package store

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// A tag is somebody a story names, a person or an organisation, with
// their accounts on X and on Farcaster, so the brief tags them where it
// goes out: @handle on X and on Farcaster, and the handle linked to the
// profile in the email, as Tim chose on 20 December 2026. Tags are
// kept in ethertimes.json, apart from the sources, since they live
// another life: a source is read, a tag is named, see
// docs/decisions/2026-12-20-tags-in-the-brief.md.
//
// In a draft a tag is its token, @ and its handle, the X handle when
// there is one and the Farcaster one when there is not, in the blurb
// itself, so Tim sees it, edits it and takes it away as words.
type Tag struct {
	ID int64 `json:"id"`
	// Name is how the brief names them in words, where a tag does not go
	// out, see TagsABrief.
	Name string `json:"name"`
	// X and Farcaster are their handles there, without the @, each
	// empty when not known. One of them always is.
	X         string `json:"x,omitempty"`
	Farcaster string `json:"farcaster,omitempty"`
	// Never is a suggestion Tim rejected or a tag he removed, kept so it
	// is never suggested again. Put back takes it back.
	Never bool      `json:"never,omitempty"`
	Added time.Time `json:"added"`
}

// TagDays is how long one tag waits before the brief tags them again,
// and TagsABrief how many a brief tags at most, as Tim asked on 20
// December 2026: nobody twice in about ten days, one or two a brief.
const (
	TagDays    = 10
	TagsABrief = 2
)

// MaxTagName is how long a tag's name may be, in runes.
const MaxTagName = 60

// Handle is the handle the tag's token carries in a draft: on X when
// there is one, else on Farcaster.
func (t Tag) Handle() string {
	if t.X != "" {
		return t.X
	}
	return t.Farcaster
}

// Token is the tag as a draft carries it, @ and its Handle.
func (t Tag) Token() string { return "@" + t.Handle() }

// On is the tag's handle on the network of the store's name for it,
// PaidX or NetworkFarcaster, empty when they have none there.
func (t Tag) On(network string) string {
	switch network {
	case PaidX:
		return t.X
	case NetworkFarcaster:
		return t.Farcaster
	}
	return ""
}

// Profile is the page of the tag's Handle: on X, or on Farcaster.
func (t Tag) Profile() string {
	if t.X != "" {
		return "https://x.com/" + t.X
	}
	return "https://farcaster.xyz/" + t.Farcaster
}

// ProfileOf is the page of handle on network, PaidX or NetworkFarcaster,
// for a handle that network allows, so it never leads anywhere but to a
// profile there.
func ProfileOf(network, handle string) (string, error) {
	switch {
	case network == PaidX && xHandle.MatchString(handle):
		return "https://x.com/" + handle, nil
	case network == NetworkFarcaster && fcHandle.MatchString(handle):
		return "https://farcaster.xyz/" + handle, nil
	}
	return "", ErrNotProfile
}

// Key is how a handle is compared: X and Farcaster both take a handle
// in any case.
func Key(handle string) string { return strings.ToLower(strings.TrimPrefix(handle, "@")) }

var (
	xHandle  = regexp.MustCompile(`^[A-Za-z0-9_]{1,15}$`)
	fcHandle = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,19}(\.eth)?$`)
)

// The paths of X that are no account, which a link to x.com may lead to.
var notAccounts = []string{"i", "home", "search", "explore", "intent", "share", "hashtag", "settings", "messages", "notifications", "compose", "login", "signup", "tos", "privacy"}

// ErrNotProfile is a link that is not to an account on X or Farcaster.
var ErrNotProfile = errors.New("paste a link to a profile on X or Farcaster, like x.com/name or farcaster.xyz/name")

// Profile reads a link to an account on X or on Farcaster, and gives
// the network, PaidX or NetworkFarcaster, and the handle.
func ParseProfile(link string) (network, handle string, err error) {
	link = strings.TrimSpace(link)
	if !strings.Contains(link, "://") {
		link = "https://" + link
	}
	u, perr := url.Parse(link)
	if perr != nil || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil {
		return "", "", ErrNotProfile
	}
	first, _, _ := strings.Cut(strings.Trim(u.Path, "/"), "/")
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	switch host {
	case "x.com", "twitter.com", "mobile.twitter.com", "mobile.x.com":
		if xHandle.MatchString(first) && !slices.Contains(notAccounts, strings.ToLower(first)) {
			return PaidX, first, nil
		}
	case "farcaster.xyz", "warpcast.com":
		first = strings.ToLower(strings.TrimPrefix(first, "@"))
		if fcHandle.MatchString(first) {
			return NetworkFarcaster, first, nil
		}
	}
	return "", "", ErrNotProfile
}

// Tags is every tag, as Data keeps them.
type Tags []*Tag

// Of is the tag whose X or Farcaster handle is handle, in any case.
func (ts Tags) Of(handle string) (*Tag, bool) {
	k := Key(handle)
	if k == "" {
		return nil, false
	}
	for _, t := range ts {
		if Key(t.X) == k || Key(t.Farcaster) == k {
			return t, true
		}
	}
	return nil, false
}

// Live is the tags Tim keeps, those not Never.
func (ts Tags) Live() Tags {
	var out Tags
	for _, t := range ts {
		if !t.Never {
			out = append(out, t)
		}
	}
	return out
}

// Span is where a tag's token stands in a text, in bytes.
type Span struct {
	Tag        Tag
	Start, End int
}

// Find is every token in text of a tag Tim keeps, in order. A token
// of a handle no tag has is words like any other.
func (ts Tags) Find(text string) []Span {
	var out []Span
	for _, tok := range tokens(text) {
		if t, ok := ts.tagOf(text[tok.Start+1 : tok.End]); ok {
			out = append(out, Span{Tag: *t, Start: tok.Start, End: tok.End})
		}
	}
	return out
}

// tagOf is the tag kept whose token handle is, in any case.
func (ts Tags) tagOf(handle string) (*Tag, bool) {
	t, ok := ts.Of(handle)
	if !ok || t.Never || !strings.EqualFold(handle, t.Handle()) {
		return nil, false
	}
	return t, true
}

// tokens is where every @ and handle in text stands, where a word
// starts: after no letter, digit, _, @, point, slash or dash. A point
// or a dash at its end ends the sentence, not the handle. It is read
// by hand, not by a regexp, since the preview reads every blurb, and
// lib/tags.ts reads the same, held to it by testdata/tag-tokens.json.
func tokens(text string) []Span {
	var out []Span
	for i := 0; i < len(text); {
		at := strings.IndexByte(text[i:], '@')
		if at < 0 {
			break
		}
		start := i + at
		i = start + 1
		if !startsWord(text[:start]) {
			continue
		}
		end := start + 1
		for end < len(text) && handleByte(text[end], end == start+1) {
			end++
		}
		if end == start+1 {
			continue
		}
		i = end
		for end > start+2 && (text[end-1] == '.' || text[end-1] == '-') {
			end--
		}
		out = append(out, Span{Start: start, End: end})
	}
	return out
}

// startsWord says whether a token may start after before.
func startsWord(before string) bool {
	r, size := utf8.DecodeLastRuneInString(before)
	if size == 0 {
		return true
	}
	return !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune("_@./-", r)
}

// handleByte says whether c may stand in a handle, first or later.
func handleByte(c byte, first bool) bool {
	switch {
	case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '_':
		return true
	}
	return !first && (c == '.' || c == '-')
}

// First is the first token in text of a tag Tim keeps, the one tag a
// draft has: any other token in it goes out as the name.
func (ts Tags) First(text string) (Span, bool) {
	found := ts.Find(text)
	if len(found) == 0 {
		return Span{}, false
	}
	return found[0], true
}

// Named is text with every token of a tag Tim keeps put back to the
// tag's name, and every other token its handle without the @. It is
// what the language model reads of a draft, so a tag never steers its
// words, see Out.
func (ts Tags) Named(text string) string {
	named, _ := ts.Out(text, nil)
	return named
}

// Out is text as it goes out, and the tag it keeps: the first token of
// a tag Tim keeps stays, in the case of the tag's own handle, when keep
// says so of its tag, and every other token of a tag is its name. A
// token of a handle no tag has, one removed since, or one the model
// copied from an item, loses its @, so nothing goes out as a mention
// the app did not choose, and the two a brief and ten days hold.
func (ts Tags) Out(text string, keep func(Tag) bool) (string, *Tag) {
	found := tokens(text)
	if len(found) == 0 {
		return text, nil
	}
	var b strings.Builder
	var kept *Tag
	first, last := true, 0
	for _, tok := range found {
		b.WriteString(text[last:tok.Start])
		last = tok.End
		t, ok := ts.tagOf(text[tok.Start+1 : tok.End])
		switch {
		case !ok:
			b.WriteString(text[tok.Start+1 : tok.End])
		case first && keep != nil && keep(*t):
			kept = new(*t)
			b.WriteString("@" + t.Handle())
		default:
			b.WriteString(t.Name)
		}
		if ok {
			first = false
		}
	}
	b.WriteString(text[last:])
	return b.String(), kept
}

// Mark is a blurb the model wrote with its first name of a tag that is
// free put as the tag's token, the first time it is named, as Tim chose
// on 20 December 2026: a draft tags whom it names first. A blurb with a
// token already, or naming no free tag, stays as it is. A name counts
// only as whole words, in its case.
func (ts Tags) Mark(blurb string, free func(Tag) bool) string {
	if _, ok := ts.First(blurb); ok {
		return blurb
	}
	best, at := (*Tag)(nil), -1
	for _, t := range ts {
		if t.Never || strings.TrimSpace(t.Name) == "" || !free(*t) {
			continue
		}
		if i := wordAt(blurb, t.Name); i >= 0 && (at < 0 || i < at || i == at && len(t.Name) > len(best.Name)) {
			best, at = t, i
		}
	}
	if best == nil {
		return blurb
	}
	return blurb[:at] + best.Token() + blurb[at+len(best.Name):]
}

// wordAt is where name first stands in text as whole words, -1 for
// nowhere.
func wordAt(text, name string) int {
	for from := 0; from <= len(text); {
		i := strings.Index(text[from:], name)
		if i < 0 {
			return -1
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(text[:i])
		after, _ := utf8.DecodeRuneInString(text[i+len(name):])
		if !wordRune(before) && !wordRune(after) {
			return i
		}
		from = i + 1
	}
	return -1
}

func wordRune(r rune) bool {
	return r != utf8.RuneError && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '@')
}

// Free says a tag may be tagged now: Tim keeps it and no brief tagged it
// in the TagDays before now, by either of its handles, so a tag that
// gained an X handle since still waits. tagged is when each handle was
// last tagged, by Key, see Store.Tagged.
func Free(t Tag, tagged map[string]time.Time, now time.Time) bool {
	if t.Never {
		return false
	}
	for _, h := range []string{t.X, t.Farcaster} {
		if at, ok := tagged[Key(h)]; h != "" && ok && at.After(now.AddDate(0, 0, -TagDays)) {
			return false
		}
	}
	return true
}

// LastTagged is when a brief last tagged t by either handle, and
// whether one ever did.
func LastTagged(t Tag, tagged map[string]time.Time) (time.Time, bool) {
	var last time.Time
	for _, h := range []string{t.X, t.Farcaster} {
		if at, ok := tagged[Key(h)]; h != "" && ok && at.After(last) {
			last = at
		}
	}
	return last, !last.IsZero()
}

// ErrTagExists is a tag Tim adds that he has already.
var ErrTagExists = errors.New("that account is tagged already")

// Tag is the tag of id, nil when there is none.
func (d *Data) Tag(id int64) *Tag {
	for _, t := range d.Tags {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// AddTag adds the account of a link to a profile, as a tag Tim keeps,
// or as one he rejected, never, named by its handle until he names it.
// An account he removed or rejected before is taken back.
func (d *Data) AddTag(link string, never bool, now time.Time) (Tag, error) {
	network, handle, err := ParseProfile(link)
	if err != nil {
		return Tag{}, err
	}
	if t, ok := d.Tags.Of(handle); ok {
		if !t.Never && !never {
			return Tag{}, ErrTagExists
		}
		t.Never = never
		return *t, nil
	}
	t := &Tag{ID: d.NewID(), Name: handle, Never: never, Added: now}
	if network == PaidX {
		t.X = handle
	} else {
		t.Farcaster = handle
	}
	d.Tags = append(d.Tags, t)
	return *t, nil
}

// EditTag gives the tag of id the name and the handles Tim typed, and
// gives it as it was and as it is.
func (d *Data) EditTag(id int64, name, x, farcaster string) (before, after Tag, err error) {
	t := d.Tag(id)
	if t == nil {
		return Tag{}, Tag{}, fmt.Errorf("there is no tag %d", id)
	}
	name = strings.Join(strings.Fields(name), " ")
	x = strings.TrimPrefix(strings.TrimSpace(x), "@")
	farcaster = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(farcaster), "@"))
	switch {
	case name == "":
		return Tag{}, Tag{}, errors.New("a tag needs a name, as the brief names them in words")
	case utf8.RuneCountInString(name) > MaxTagName:
		return Tag{}, Tag{}, fmt.Errorf("a name is at most %d characters", MaxTagName)
	case strings.ContainsRune(name, '@'):
		return Tag{}, Tag{}, errors.New("a name is words, without an @")
	case x == "" && farcaster == "":
		return Tag{}, Tag{}, errors.New("a tag needs an account on X or on Farcaster")
	case x != "" && !xHandle.MatchString(x):
		return Tag{}, Tag{}, fmt.Errorf("%q is no handle on X: letters, digits and _, at most 15", x)
	case farcaster != "" && !fcHandle.MatchString(farcaster):
		return Tag{}, Tag{}, fmt.Errorf("%q is no name on Farcaster: small letters, digits and -, or a name.eth", farcaster)
	}
	for _, h := range []string{x, farcaster} {
		if other, ok := d.Tags.Of(h); ok && other.ID != id {
			return Tag{}, Tag{}, fmt.Errorf("@%s is the account of %s already", h, other.Name)
		}
	}
	before = *t
	t.Name, t.X, t.Farcaster = name, x, farcaster
	return before, *t, nil
}

// NeverTag removes the tag of id, never true, so it is never tagged nor
// suggested again, or puts it back, and gives it as it was.
func (d *Data) NeverTag(id int64, never bool) (Tag, error) {
	t := d.Tag(id)
	if t == nil {
		return Tag{}, fmt.Errorf("there is no tag %d", id)
	}
	before := *t
	t.Never = never
	return before, nil
}

// ForgetTag takes the tag of id out of the store, as an Accept or a
// Reject of a suggestion is taken back, so it is suggested again.
func (d *Data) ForgetTag(id int64) {
	d.Tags = slices.DeleteFunc(d.Tags, func(t *Tag) bool { return t.ID == id })
}
