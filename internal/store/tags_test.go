package store

import (
	_ "embed"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

// A pasted link to a profile names the network and the handle, and a
// link to anything else on X or Farcaster, or elsewhere, is refused.
func TestAProfileLinkNamesItsAccount(t *testing.T) {
	cases := []struct{ link, network, handle string }{
		{"https://x.com/austingriffith", PaidX, "austingriffith"},
		{"x.com/Uniswap/status/1", PaidX, "Uniswap"},
		{"https://twitter.com/VitalikButerin?lang=en", PaidX, "VitalikButerin"},
		{"https://www.x.com/lido_finance/", PaidX, "lido_finance"},
		{"https://farcaster.xyz/vitalik.eth", NetworkFarcaster, "vitalik.eth"},
		{"https://warpcast.com/dwr", NetworkFarcaster, "dwr"},
		{"https://x.com/i/status/1", "", ""},
		{"https://x.com/search?q=eth", "", ""},
		{"https://x.com/", "", ""},
		{"https://example.com/austin", "", ""},
		{"https://user@x.com/austin", "", ""},
		{"ftp://x.com/austin", "", ""},
		{"https://x.com/a-very-long-handle-indeed", "", ""},
	}
	for _, c := range cases {
		network, handle, err := ParseProfile(c.link)
		if c.network == "" {
			if !errors.Is(err, ErrNotProfile) {
				t.Errorf("%s: %s %s, %v, want it refused", c.link, network, handle, err)
			}
			continue
		}
		if err != nil || network != c.network || handle != c.handle {
			t.Errorf("%s: %s %s, %v, want %s %s", c.link, network, handle, err, c.network, c.handle)
		}
	}
}

func tagsOf() Tags {
	return Tags{
		{ID: 1, Name: "Austin Griffith", X: "austingriffith"},
		{ID: 2, Name: "Vitalik Buterin", X: "VitalikButerin", Farcaster: "vitalik.eth"},
		{ID: 3, Name: "Dan Romero", Farcaster: "dwr"},
		{ID: 4, Name: "Uniswap", X: "Uniswap", Never: true},
		{ID: 5, Name: "Uniswap Labs", X: "Uniswap_Labs"},
	}
}

// A token is a tag only when it is the handle of a tag Tim keeps, as a
// word of its own: X's handle where there is one, Farcaster's where
// there is not, in any case, and never the end of an address. The cases
// are shared with the interface's lib/tags.test.ts, so both read a
// draft the same, review finding 3 of PR 361.
func TestATokenIsATagOnlyOfATagKept(t *testing.T) {
	var shared struct {
		Tags  Tags
		Cases []struct {
			Text string
			Want []string
		}
	}
	if err := json.Unmarshal(tagTokens, &shared); err != nil {
		t.Fatal(err)
	}
	for _, c := range shared.Cases {
		var got []string
		for _, s := range shared.Tags.Find(c.Text) {
			got = append(got, c.Text[s.Start:s.End])
		}
		if strings.Join(got, "|") != strings.Join(c.Want, "|") {
			t.Errorf("%q: tokens %q, want %q", c.Text, got, c.Want)
		}
	}
}

// A cashtag is a $ with a letter after it, never money and never within a
// word, read the same by the interface, from the same cases.
func TestACashtagIsADollarAndAName(t *testing.T) {
	var shared struct {
		Cashtags []struct {
			Text string
			Want []string
		}
	}
	if err := json.Unmarshal(tagTokens, &shared); err != nil {
		t.Fatal(err)
	}
	if len(shared.Cashtags) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range shared.Cashtags {
		var got []string
		for _, at := range Cashtags(c.Text) {
			got = append(got, c.Text[at[0]:at[1]])
		}
		if strings.Join(got, "|") != strings.Join(c.Want, "|") {
			t.Errorf("%q: cashtags %q, want %q", c.Text, got, c.Want)
		}
	}
}

//go:embed testdata/tag-tokens.json
var tagTokens []byte

// What the model reads and what goes out untagged carries the names,
// the one tag kept only once, and only the first token can be it.
func TestATagNotKeptIsItsName(t *testing.T) {
	ts := tagsOf()
	text := "@austingriffith and @dwr met @austingriffith."
	if got, want := ts.Named(text), "Austin Griffith and Dan Romero met Austin Griffith."; got != want {
		t.Errorf("named: %q, want %q", got, want)
	}
	all := func(Tag) bool { return true }
	got, kept := ts.Out(text, all)
	if want := "@austingriffith and Dan Romero met Austin Griffith."; got != want || kept == nil || kept.Name != "Austin Griffith" {
		t.Errorf("one kept: %q, %v, want %q", got, kept, want)
	}
	dwr := func(t Tag) bool { return t.Farcaster == "dwr" }
	if got, kept := ts.Out(text, dwr); kept != nil || got != "Austin Griffith and Dan Romero met Austin Griffith." {
		t.Errorf("a second token kept: %q, %v", got, kept)
	}
}

// A token in another case goes out in the tag's own, so every place
// finds it, and a token no tag has, one removed or one the model copied
// from an item, goes out with no @, as a word: nothing goes out as a
// mention the app did not choose. Review finding 1 and 2 of PR 361.
func TestATokenGoesOutInItsTagsCaseOrAsAWord(t *testing.T) {
	ts := tagsOf()
	all := func(Tag) bool { return true }
	got, kept := ts.Out("@AUSTINGRIFFITH ships, says @vitalik and @gone.", all)
	if want := "@austingriffith ships, says vitalik and gone."; got != want || kept == nil {
		t.Errorf("out: %q, %v, want %q", got, kept, want)
	}
	never := Tags{{ID: 1, Name: "Dan Romero", Farcaster: "dwr", Never: true}}
	if got, kept := never.Out("@dwr says so", all); got != "dwr says so" || kept != nil {
		t.Errorf("a tag never kept: %q, %v", got, kept)
	}
}

// A tag is free again TagDays after a brief tagged it.
func TestATagWaitsItsDays(t *testing.T) {
	now := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
	tag := Tag{X: "AustinGriffith"}
	if !Free(tag, nil, now) {
		t.Error("never tagged is not free")
	}
	if Free(tag, map[string]time.Time{"austingriffith": now.AddDate(0, 0, -3)}, now) {
		t.Error("tagged 3 days ago is free")
	}
	if !Free(tag, map[string]time.Time{"austingriffith": now.AddDate(0, 0, -TagDays)}, now) {
		t.Error("tagged 10 days ago is not free")
	}
	if Free(Tag{X: "a", Never: true}, nil, now) {
		t.Error("a tag Tim removed is free")
	}
}

// Adding, editing, removing and taking back keep one record an account,
// with its rules said where Tim typed.
func TestATagIsAddedEditedAndRemoved(t *testing.T) {
	now := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
	d := &Data{}
	a, err := d.AddTag("https://x.com/austingriffith", false, now)
	if err != nil || a.Name != "austingriffith" || a.X != "austingriffith" || a.Never {
		t.Fatalf("added %+v, %v", a, err)
	}
	if _, err := d.AddTag("x.com/AustinGriffith", false, now); !errors.Is(err, ErrTagExists) {
		t.Errorf("the same account again: %v", err)
	}
	if _, after, err := d.EditTag(a.ID, " Austin  Griffith ", "@austingriffith", "Austin"); err != nil || after.Name != "Austin Griffith" || after.Farcaster != "austin" {
		t.Errorf("edited %+v, %v", after, err)
	}
	b, _ := d.AddTag("https://warpcast.com/dwr", true, now)
	for _, bad := range [][3]string{{"", "a", ""}, {"Name", "", ""}, {"Name", "has space", ""}, {"Name", "", "UPPER_case"}, {"@name", "a", ""}, {"Name", "", "dwr"}} {
		if _, _, err := d.EditTag(a.ID, bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
	if _, err := d.AddTag("https://warpcast.com/dwr", false, now); err != nil || d.Tag(b.ID).Never {
		t.Errorf("a rejected account added: %v, never %v", err, d.Tag(b.ID).Never)
	}
	if _, err := d.NeverTag(a.ID, true); err != nil || len(d.Tags.Live()) != 1 {
		t.Errorf("removed: %v, %d live", err, len(d.Tags.Live()))
	}
	d.ForgetTag(b.ID)
	if d.Tag(b.ID) != nil || len(d.Tags) != 1 {
		t.Errorf("forgotten, still %d tags", len(d.Tags))
	}
}

// A handle is one account on X and another on Farcaster, maybe two
// people's: a tag rejected or removed on one says nothing of the other,
// issue 389. Two kept would be one token in a draft, which could name
// the wrong one, so the second is refused with who has it, by every act
// that keeps a tag, and taken as the second account of the first.
func TestTheSameHandleOnTheOtherNetworkIsAnotherAccount(t *testing.T) {
	now := time.Date(2026, 12, 20, 13, 0, 0, 0, time.UTC)
	const onX, onFarcaster = "https://x.com/dwr", "https://farcaster.xyz/dwr"
	for _, c := range []struct{ first, second, says string }{
		{onFarcaster, onX, "@dwr is Dan on Farcaster already, and a draft can't tell the two apart. If they are the same, add the X account to the tag of Dan"},
		{onX, onFarcaster, "@dwr is Dan on X already, and a draft can't tell the two apart. If they are the same, add the Farcaster account to the tag of Dan"},
	} {
		d := &Data{}
		first, err := d.AddNamedTag(c.first, "Dan", true, now)
		if err != nil {
			t.Fatal(err)
		}
		second, err := d.AddNamedTag(c.second, "Dora", false, now)
		if err != nil || second.ID == first.ID || second.Name != "Dora" || !d.Tag(first.ID).Never {
			t.Fatalf("%s beside the rejected one: %+v, %v", c.second, second, err)
		}
		if got := d.Tags.Named("Says @DWR."); got != "Says Dora." {
			t.Errorf("the token of the one kept reads %q", got)
		}

		// Both kept is refused, whichever act would keep the second.
		if _, err := d.NeverTag(first.ID, false); err == nil || !d.Tag(first.ID).Never {
			t.Errorf("put back beside it: %v", err)
		}
		if _, err := d.AddTag(c.first, false, now); err == nil || !d.Tag(first.ID).Never {
			t.Errorf("added again beside it: %v", err)
		}
		if _, err := d.NeverTag(second.ID, true); err != nil {
			t.Fatal(err)
		}
		if _, err := d.NeverTag(first.ID, false); err != nil {
			t.Fatal(err)
		}
		if _, err := d.AddTag(c.second, false, now); err == nil || err.Error() != c.says {
			t.Errorf("added beside the one kept: %v, want %s", err, c.says)
		}
		third, err := d.AddTag("https://x.com/dora", false, now)
		if err != nil {
			t.Fatal(err)
		}
		x, farcaster := "dwr", ""
		if c.second == onFarcaster {
			x, farcaster = "", "dwr"
		}
		if _, _, err := d.EditTag(third.ID, "Dora", x, farcaster); err == nil || d.Tag(third.ID).X != "dora" {
			t.Errorf("edited to it: %v", err)
		}
		// The rejected one gone, the first takes both accounts.
		d.ForgetTag(second.ID)
		if _, after, err := d.EditTag(first.ID, "Dan", "dwr", "dwr"); err != nil || after.X != "dwr" || after.Farcaster != "dwr" {
			t.Errorf("both accounts on one tag: %+v, %v", after, err)
		}
	}
}

// The briefs that went out say when each handle was last tagged, but
// the brief asked about itself.
func TestTaggedIsReadFromTheBriefsThatWentOut(t *testing.T) {
	s, _, c := open(t)
	at := c.now()
	out := oldBrief(t, s, at.AddDate(0, 0, -2), at.AddDate(0, 0, -2), true)
	sent := at.AddDate(0, 0, -2)
	if err := s.UpdateBrief(out, func(b *Brief) error {
		b.SendAt, b.Sent = sent, &Email{Tags: []string{"austingriffith"}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Tagged(at.AddDate(0, 0, -TagDays), "")
	if err != nil || !got["austingriffith"].Equal(sent) || len(got) != 1 {
		t.Errorf("tagged %v, %v", got, err)
	}
	if got, _ := s.Tagged(at.AddDate(0, 0, -TagDays), out); len(got) != 0 {
		t.Errorf("the brief counted against itself: %v", got)
	}
}

// A tag waits its ten days by either handle, so one that gained an X
// handle after a brief tagged it on Farcaster still waits. Review
// finding 11 of PR 361.
func TestATagWaitsByEitherHandle(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, Berlin)
	tagged := map[string]time.Time{"dwr": now.AddDate(0, 0, -3)}
	both := Tag{Name: "Dan Romero", X: "dwr_x", Farcaster: "dwr"}
	if Free(both, tagged, now) {
		t.Error("tagged three days ago on Farcaster, free by its new X handle")
	}
	if at, ok := LastTagged(both, tagged); !ok || !at.Equal(now.AddDate(0, 0, -3)) {
		t.Errorf("last tagged %v, %v", at, ok)
	}
	if !Free(both, tagged, now.AddDate(0, 0, 8)) {
		t.Error("not free eleven days after")
	}
}

// A profile opens only on X or Farcaster, for a handle that network
// allows, so a click in a tag's menu can lead nowhere else.
func TestAProfileOpensOnlyOnItsNetwork(t *testing.T) {
	cases := []struct{ network, handle, want string }{
		{PaidX, "arbitrum", "https://x.com/arbitrum"},
		{NetworkFarcaster, "vitalik.eth", "https://farcaster.xyz/vitalik.eth"},
		{PaidX, "evil.com/x", ""},
		{PaidX, "../settings", ""},
		{NetworkFarcaster, "Vitalik", ""},
		{"mail", "arbitrum", ""},
		{PaidX, "", ""},
	}
	for _, c := range cases {
		got, err := ProfileOf(c.network, c.handle)
		if got != c.want || (err == nil) != (c.want != "") {
			t.Errorf("%s %q: %q %v, want %q", c.network, c.handle, got, err, c.want)
		}
	}
}

// A pasted link is untrusted: any text reads, and a link it takes names
// a handle the network allows.
func FuzzParseProfile(f *testing.F) {
	for _, s := range []string{"https://x.com/austingriffith", "farcaster.xyz/@Vitalik.eth", "x.com/i/status/1", "https://u:p@x.com/a", "http://[::1", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, link string) {
		network, handle, err := ParseProfile(link)
		if err != nil {
			if network != "" || handle != "" {
				t.Fatalf("%q: refused but named %q %q", link, network, handle)
			}
			return
		}
		switch network {
		case PaidX:
			if !xHandle.MatchString(handle) {
				t.Fatalf("%q: X handle %q", link, handle)
			}
		case NetworkFarcaster:
			if !fcHandle.MatchString(handle) {
				t.Fatalf("%q: Farcaster handle %q", link, handle)
			}
		default:
			t.Fatalf("%q: network %q", link, network)
		}
	})
}

// A blurb is the model's words, untrusted: any text reads, every token
// stands in the text, and what goes out holds no @ of a handle the app
// did not choose.
func FuzzTagsOut(f *testing.F) {
	f.Add("Met @austingriffith and @Vitalik.eth, then @nobody.")
	f.Add("@@a @ @_ x@y @base-chain- @-")
	f.Add("")
	tags := Tags{
		{Name: "Austin Griffith", X: "austingriffith"},
		{Name: "Vitalik Buterin", X: "VitalikButerin", Farcaster: "vitalik.eth"},
		{Name: "Uniswap", X: "Uniswap", Never: true},
	}
	f.Fuzz(func(t *testing.T, text string) {
		for _, s := range tags.Find(text) {
			if s.Start < 0 || s.End > len(text) || s.Start >= s.End || text[s.Start] != '@' {
				t.Fatalf("%q: span %d-%d", text, s.Start, s.End)
			}
		}
		out, kept := tags.Out(text, func(Tag) bool { return true })
		named := tags.Named(out)
		if left := tokens(named); len(left) > 0 {
			t.Fatalf("%q: named %q keeps %q", text, named, named[left[0].Start:left[0].End])
		}
		if kept != nil && len(tags.Find(out)) == 0 {
			t.Fatalf("%q: kept %s, but %q tags nobody", text, kept.Name, out)
		}
	})
}

// What was typed over a suggestion is kept as long as an item's words, so
// the file does not grow with accounts no story names any more.
func TestWhatWasTypedOverASuggestionIsForgotten(t *testing.T) {
	d := &Data{}
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	for handle, at := range map[string]time.Time{"old": now.Add(-EditedKept - time.Hour), "young": now.Add(-EditedKept + time.Hour)} {
		if err := d.EditSuggested("https://x.com/"+handle, handle, TagName, "Named", at); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.EditSuggested("https://x.com/new", "new", TagName, "Named", now); err != nil {
		t.Fatal(err)
	}
	if got, want := slices.Sorted(maps.Keys(d.Edited)), []string{"x new", "x young"}; !slices.Equal(got, want) {
		t.Errorf("kept %q, want %q", got, want)
	}
}

// Only the check of a suggestion, which gives the name its row shows,
// takes what was typed over it. A link pasted on Tags or in a draft is the
// account it names.
func TestALinkPastedIsItsOwnAccountWhateverWasTypedOverTheSuggestion(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	alice := "https://x.com/alice"
	for given, want := range map[string]string{"": "alice", "Alice": "bob"} {
		d := &Data{}
		if err := d.EditSuggested(alice, "Alice", PaidX, "bob", now); err != nil {
			t.Fatal(err)
		}
		got, err := d.AddNamedTag(alice, given, false, now)
		if err != nil || got.X != want {
			t.Errorf("added with the name %q, the tag is @%s, %v, want @%s", given, got.X, err, want)
		}
	}
}

// What the check would refuse is refused as it is typed: a draft carries
// only @ and the handle, so two people may not share one.
func TestAHandleOfAnotherNetworksTagIsRefusedOverASuggestion(t *testing.T) {
	now := time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)
	d := &Data{}
	if _, err := d.AddTag("https://farcaster.xyz/bob", false, now); err != nil {
		t.Fatal(err)
	}
	if err := d.EditSuggested("https://x.com/alice", "Alice", PaidX, "bob", now); err == nil {
		t.Error("the handle of a tag on Farcaster was kept over a suggestion on X")
	}
}
