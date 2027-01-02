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
	Newer Newer     `json:",embed"`
}

// TagField is one thing of a tag Tim types over on Tags: its name, or
// its handle on PaidX or on NetworkFarcaster.
type TagField string

// TagName is the field of a tag's name. Its handles are named by their
// networks.
const TagName TagField = "name"

// With is t with words typed over its field, as typed, which EditTag and
// EditSuggested then check.
func (t Tag) With(field TagField, words string) (Tag, error) {
	switch field {
	case TagName:
		t.Name = words
	case PaidX:
		t.X = words
	case NetworkFarcaster:
		t.Farcaster = words
	default:
		return Tag{}, fmt.Errorf("a tag has no %q", field)
	}
	return t, nil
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
// profile there: x.com/i or x.com/home is X's own page, no account's,
// and "@i" in a post no mention, as ParseProfile reads them.
func ProfileOf(network, handle string) (string, error) {
	switch {
	case network == PaidX && xHandle.MatchString(handle) && !slices.Contains(notAccounts, strings.ToLower(handle)):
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

// Of is the tag of the account handle on network, PaidX or
// NetworkFarcaster, in any case. The same handle on the other network
// may be somebody else's, so it is no match.
func (ts Tags) Of(network, handle string) (*Tag, bool) {
	k := Key(handle)
	if k == "" {
		return nil, false
	}
	for _, t := range ts {
		if Key(t.On(network)) == k {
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

// tagOf is the tag kept whose token handle is, in any case. A token
// names no network, so no two tags kept have the same one, see
// Data.tokenTaken.
func (ts Tags) tagOf(handle string) (*Tag, bool) {
	for _, t := range ts {
		if !t.Never && strings.EqualFold(handle, t.Handle()) {
			return t, true
		}
	}
	return nil, false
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

// Swap is a token of a text, from Start to End in bytes, and the words
// that stand in its place where the text is shown.
type Swap struct {
	Start, End int
	Words      string
}

// Shown is every token of text with what it reads in shown, which is
// text as it stood in a brief: a tag there is its handle or its name,
// see Out, and a handle just typed is still as it was typed. False when
// shown is no such reading of text, and then nothing is known of its
// tokens.
func (ts Tags) Shown(text, shown string) ([]Swap, bool) {
	found := tokens(text)
	out := make([]Swap, len(found))
	// from reads the tokens from the place i on, with last where the one
	// before ends in text and at where it ends in shown.
	var from func(i, last, at int) bool
	from = func(i, last, at int) bool {
		if i == len(found) {
			return shown[at:] == text[last:]
		}
		tok := found[i]
		if !strings.HasPrefix(shown[at:], text[last:tok.Start]) {
			return false
		}
		at += tok.Start - last
		raw := text[tok.Start:tok.End]
		reads := []string{raw}
		if t, ok := ts.tagOf(raw[1:]); ok {
			reads = append(reads, "@"+t.Handle(), t.Name)
		} else {
			reads = append(reads, raw[1:])
		}
		for j, words := range reads {
			if slices.Contains(reads[:j], words) || !strings.HasPrefix(shown[at:], words) {
				continue
			}
			out[i] = Swap{Start: tok.Start, End: tok.End, Words: words}
			if from(i+1, tok.End, at+len(words)) {
				return true
			}
		}
		return false
	}
	if !from(0, 0, 0) {
		return nil, false
	}
	return out, true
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
// An account he removed or rejected before is taken back, and one he has
// comes with ErrTagExists.
func (d *Data) AddTag(link string, never bool, now time.Time) (Tag, error) {
	return d.AddNamedTag(link, "", never, now)
}

// AddNamedTag is AddTag naming the tag name, the account's own name a
// suggestion shows, see AccountName, or its handle when name is empty
// or no name a tag may have. Only the check of a suggestion gives a name,
// so with one what Tim typed over the suggestion before comes first, see
// EditSuggested, and a link pasted is the account it names.
func (d *Data) AddNamedTag(link, name string, never bool, now time.Time) (Tag, error) {
	network, handle, err := ParseProfile(link)
	if err != nil {
		return Tag{}, err
	}
	if t, ok := d.Tags.Of(network, handle); ok {
		if !t.Never && !never {
			return *t, ErrTagExists
		}
		if !never {
			if err := d.tokenTaken(*t); err != nil {
				return Tag{}, err
			}
		}
		t.Never = never
		return *t, nil
	}
	if typed, ok := d.Edited[AccountKey(network, handle)]; ok && name != "" && !never {
		return d.AddTypedTag(typed.Name, typed.X, typed.Farcaster, now)
	}
	t := met(network, handle, name)
	t.Never, t.Added = never, now
	if !never {
		if err := d.tokenTaken(t); err != nil {
			return Tag{}, err
		}
	}
	t.ID = d.NewID()
	d.Tags = append(d.Tags, &t)
	return t, nil
}

// met is the tag a suggestion would be: the account handle on network,
// named by its own name, or by its handle when that is no name a tag may
// have.
func met(network, handle, name string) Tag {
	if name = AccountName(name); name == "" || strings.ContainsRune(name, '@') {
		name = handle
	}
	if network == PaidX {
		return Tag{Name: name, X: handle}
	}
	return Tag{Name: name, Farcaster: handle}
}

// EditedKept is how long what Tim typed over a suggestion is kept: as
// long as the words of an item, since an account no story names again
// for that long is suggested no more.
const EditedKept = 60 * 24 * time.Hour

// EditSuggested keeps words, which Tim typed over one field of the
// suggestion of the account of link, named name, and adds no tag: the
// suggestion shows it from then on, and its check adds it so, as Tim
// asked on 24 December 2026. What a tag may not have is refused as
// EditTag refuses it, and leaves the suggestion as it was.
func (d *Data) EditSuggested(link, name string, field TagField, words string, now time.Time) error {
	network, handle, err := ParseProfile(link)
	if err != nil {
		return err
	}
	t, ok := d.Edited[AccountKey(network, handle)]
	if !ok {
		t = met(network, handle, name)
	}
	if t, err = t.With(field, words); err != nil {
		return err
	}
	if t, err = d.checked(t); err != nil {
		return err
	}
	if err := d.tokenTaken(t); err != nil {
		return err
	}
	t.Added = now
	for account, old := range d.Edited {
		if old.Added.Before(now.Add(-EditedKept)) {
			delete(d.Edited, account)
		}
	}
	if d.Edited == nil {
		d.Edited = map[string]Tag{}
	}
	d.Edited[AccountKey(network, handle)] = t
	return nil
}

// AccountKey is an account as Data.Edited names it.
func AccountKey(network, handle string) string { return network + " " + Key(handle) }

// tokenTaken is the error when a tag Tim keeps has the token of t, an
// account of the same handle on the other network: a draft carries only
// @ and the handle, so it could name the wrong one of two people. It
// says who has it, since they are mostly the same person, whose tag then
// takes the second account.
func (d *Data) tokenTaken(t Tag) error {
	other, ok := d.Tags.tagOf(t.Handle())
	if !ok || other.ID == t.ID {
		return nil
	}
	has, gains := "X", "Farcaster"
	if other.X == "" {
		has, gains = gains, has
	}
	return fmt.Errorf("@%s is %s on %s already, and a draft can't tell the two apart. If they are the same, add the %s account to the tag of %s", other.Handle(), other.Name, has, gains, other.Name)
}

// EditTag gives the tag of id the name and the handles Tim typed, and
// gives it as it was and as it is.
func (d *Data) EditTag(id int64, name, x, farcaster string) (before, after Tag, err error) {
	t := d.Tag(id)
	if t == nil {
		return Tag{}, Tag{}, fmt.Errorf("there is no tag %d", id)
	}
	typed, err := d.checked(Tag{ID: id, Name: name, X: x, Farcaster: farcaster})
	if err != nil {
		return Tag{}, Tag{}, err
	}
	if !t.Never {
		if err := d.tokenTaken(typed); err != nil {
			return Tag{}, Tag{}, err
		}
	}
	before = *t
	t.Name, t.X, t.Farcaster = typed.Name, typed.X, typed.Farcaster
	return before, *t, nil
}

// checked is t with its name and handles as they are kept, or why a tag
// may not have them.
func (d *Data) checked(t Tag) (Tag, error) {
	name := strings.Join(strings.Fields(t.Name), " ")
	x := strings.TrimPrefix(strings.TrimSpace(t.X), "@")
	farcaster := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(t.Farcaster), "@"))
	switch {
	case name == "":
		return Tag{}, errors.New("a tag needs a name, as the brief names them in words")
	case utf8.RuneCountInString(name) > MaxTagName:
		return Tag{}, fmt.Errorf("a name is at most %d characters", MaxTagName)
	case strings.ContainsRune(name, '@'):
		return Tag{}, errors.New("a name is words, without an @")
	case x == "" && farcaster == "":
		return Tag{}, errors.New("a tag needs an account on X or on Farcaster")
	case x != "" && !xHandle.MatchString(x):
		return Tag{}, fmt.Errorf("%q is no handle on X: letters, digits and _, at most 15", x)
	case farcaster != "" && !fcHandle.MatchString(farcaster):
		return Tag{}, fmt.Errorf("%q is no name on Farcaster: small letters, digits and -, or a name.eth", farcaster)
	}
	for _, a := range [][2]string{{PaidX, x}, {NetworkFarcaster, farcaster}} {
		if other, ok := d.Tags.Of(a[0], a[1]); ok && other.ID != t.ID {
			return Tag{}, fmt.Errorf("@%s is the account of %s already", a[1], other.Name)
		}
	}
	t.Name, t.X, t.Farcaster = name, x, farcaster
	return t, nil
}

// AddTypedTag adds a tag Tim keeps with the name and the handles he
// typed, as EditTag gives them, or nothing when it refuses them.
func (d *Data) AddTypedTag(name, x, farcaster string, now time.Time) (Tag, error) {
	id := d.NewID()
	d.Tags = append(d.Tags, &Tag{ID: id, Added: now})
	_, after, err := d.EditTag(id, name, x, farcaster)
	if err != nil {
		d.ForgetTag(id)
	}
	return after, err
}

// NeverTag removes the tag of id, never true, so it is never tagged nor
// suggested again, or puts it back, and gives it as it was.
func (d *Data) NeverTag(id int64, never bool) (Tag, error) {
	t := d.Tag(id)
	if t == nil {
		return Tag{}, fmt.Errorf("there is no tag %d", id)
	}
	if !never {
		if err := d.tokenTaken(*t); err != nil {
			return Tag{}, err
		}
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
