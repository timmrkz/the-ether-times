package store

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The links of a page that lead to an account are its profiles, each
// once and written one way, and a share button, a post or another site
// is none.
func TestAPagesProfilesAreTheLinksToAccounts(t *testing.T) {
	t.Parallel()
	got := Profiles([]string{
		"https://twitter.com/LidoFinance",
		"https://x.com/lidofinance/status/1",
		"https://x.com/intent/tweet?text=hi",
		"https://warpcast.com/dwr.eth",
		"https://farcaster.xyz/dwr.eth",
		"https://blog.example.org/x.com/nobody",
		"https://x.com/home",
	})
	want := []string{"https://x.com/LidoFinance", "https://farcaster.xyz/dwr.eth"}
	if !slices.Equal(got, want) {
		t.Errorf("profiles %q, want %q", got, want)
	}
	many := make([]string, 50)
	for i := range many {
		many[i] = "https://x.com/account" + string(rune('a'+i%26)) + string(rune('a'+i/26))
	}
	if n := len(Profiles(many)); n != MaxProfiles {
		t.Errorf("a page of 50 accounts gives %d, want %d", n, MaxProfiles)
	}
}

// A post's mentions are the handles where a word starts, on the post's
// network, each once: an address, a handle the network allows not and
// a point after the handle are no mention of more.
func TestAPostsMentionsAreItsHandles(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		text, network string
		want          []string
	}{
		{"Thanks @VitalikButerin and @vitalikbuterin, mail me at me@example.org.", PaidX, []string{"https://x.com/VitalikButerin"}},
		{"Live with @aztecnetwork. Built by @OpenZeppelin's team", PaidX, []string{"https://x.com/aztecnetwork", "https://x.com/OpenZeppelin"}},
		{"cc @dwr.eth and @Jesse", NetworkFarcaster, []string{"https://farcaster.xyz/dwr.eth"}},
		{"@a_handle_far_too_long_for_x", PaidX, nil},
		{"No one at all", PaidX, nil},
	} {
		if got := Mentions(c.text, c.network); !slices.Equal(got, c.want) {
			t.Errorf("Mentions(%q) = %q, want %q", c.text, got, c.want)
		}
	}
}

// An account's own name is one plain line no longer than a tag's name,
// and what a story would say of it stops at its emoji and is nothing for
// a name every story says.
func TestAnAccountsNameIsWhatAStorySays(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, plain, said string }{
		{"Lido 🏝️", "Lido 🏝️", "Lido"},
		{"  Hayden\nAdams 🦄 ", "Hayden Adams 🦄", "Hayden Adams"},
		{"sassal.eth 🦇🔊", "sassal.eth 🦇🔊", "sassal.eth"},
		{"Ethereum", "Ethereum", ""},
		{"Al", "Al", ""},
		{"OpenZeppelin | Security", "OpenZeppelin | Security", "OpenZeppelin"},
		{"a\x00b\u200bc", "abc", "abc"},
		{"𝗛𝗮𝘆𝗱𝗲𝗻 𝗔𝗱𝗮𝗺𝘀", "Hayden Adams", "Hayden Adams"},
		{"", "", ""},
	} {
		if got := AccountName(c.name); got != c.plain {
			t.Errorf("AccountName(%q) = %q, want %q", c.name, got, c.plain)
		}
		if got := NameSaid(AccountName(c.name)); got != c.said {
			t.Errorf("NameSaid(%q) = %q, want %q", c.name, got, c.said)
		}
	}
	if got := AccountName(strings.Repeat("long name ", 20)); utf8.RuneCountInString(got) > MaxTagName {
		t.Errorf("a long name is %d letters", utf8.RuneCountInString(got))
	}
}

// A source is named by its name as whole words in its own case, or its
// handle in any case, never inside another word. A name of one word and
// a handle count only in what the story itself says, its headline and
// draft, since an article says "base fees" of no Base, and a name of
// words in the titles of its items too, never in their texts. Ethereum
// names no story.
func TestASourceIsNamedByWholeWords(t *testing.T) {
	t.Parallel()
	story := Story{ID: "s", Headline: "Ethereum: Lido's stake grows after an openzeppelin audit", Items: []string{"i"}}
	items := map[string]Item{"i": {ID: "i", Kind: "article", Title: "As Danny Ryan said", Text: "Base fees fall. Lidocaine is no drug of Aztec's. Vitalik Buterin agrees."}}
	x := func(handle, name string) Account { return Account{Network: PaidX, Handle: handle, Name: name} }
	got := MetIn(story, items, []Account{
		x("LidoFinance", "Lido"),
		x("OpenZeppelin", ""),
		x("Lidocaine_", "Lido Caine"),
		x("base", "Base"),
		x("ethereum", "Ethereum"),
		x("aztecnetwork", "Aztec"),
		x("dannyryan", "Danny Ryan 🦇"),
		x("VitalikButerin", "Vitalik Buterin"),
	})
	want := []Met{
		{Link: "https://x.com/LidoFinance", Name: "Lido", How: MetNamed},
		{Link: "https://x.com/OpenZeppelin", How: MetNamed},
		{Link: "https://x.com/dannyryan", Name: "Danny Ryan 🦇", How: MetNamed},
	}
	if !slices.Equal(got, want) {
		t.Errorf("met %+v, want %+v", got, want)
	}
}

// An item in another language gives no account, not its author, nor whom
// it mentions or links to. One in English beside it still does, and so
// does a source the story names, by the title of either.
func TestAnItemInAnotherLanguageGivesNoAccount(t *testing.T) {
	t.Parallel()
	story := Story{ID: "s", Headline: "A yen stablecoin comes to Ethereum", Items: []string{"ja", "en"}}
	items := map[string]Item{
		"ja": {ID: "ja", Kind: "post", Author: "@sbivc_official", Title: "Danny Ryan", Text: "国内初の信託型円建てステーブルコインの取扱いを開始します。 @startale_jp",
			Links: []string{"https://x.com/sbi_holdings"}, Linked: []Linked{{Profiles: []string{"https://x.com/onpage"}}}},
		"en": {ID: "en", Kind: "post", Author: "@startale", Text: "The first yen stablecoin is live on Ethereum, with @circle"},
	}
	got := MetIn(story, items, []Account{{Network: PaidX, Handle: "dannyryan", Name: "Danny Ryan"}})
	want := []Met{
		{Link: "https://x.com/startale", How: MetPosted},
		{Link: "https://x.com/circle", How: MetMentioned},
		{Link: "https://x.com/dannyryan", Name: "Danny Ryan", How: MetNamed},
	}
	if !slices.Equal(got, want) {
		t.Errorf("met %+v, want %+v", got, want)
	}
}

// A post of a link alone tells its language by its title.
func TestATitleTellsTheLanguageOfAnItem(t *testing.T) {
	t.Parallel()
	for title, want := range map[string]bool{"国内初の信託型円建てステーブルコイン": true, "The first yen stablecoin": false} {
		if got := notEnglish(Item{Title: title, Text: "https://sbivc.example/news"}); got != want {
			t.Errorf("%q is in another language: %v, want %v", title, got, want)
		}
	}
}

func FuzzMentions(f *testing.F) {
	f.Add("Thanks @VitalikButerin and @dwr.eth.", PaidX)
	f.Add("@@a.-@b", NetworkFarcaster)
	f.Fuzz(func(t *testing.T, text, network string) {
		got := Mentions(text, network)
		if len(got) > MaxProfiles {
			t.Fatalf("%d mentions", len(got))
		}
		for _, l := range got {
			if n, _, err := ParseProfile(l); err != nil || n != network {
				t.Fatalf("mention %q of %q is no profile on %s", l, text, network)
			}
		}
	})
}

func FuzzAccountName(f *testing.F) {
	f.Add("Lido 🏝️")
	f.Add("a\x00\n\tb\xff")
	f.Fuzz(func(t *testing.T, name string) {
		got := AccountName(name)
		if AccountName(got) != got || strings.ContainsAny(got, "\n\r\t") || !utf8.ValidString(got) || utf8.RuneCountInString(got) > MaxTagName {
			t.Fatalf("AccountName(%q) = %q", name, got)
		}
		if said := NameSaid(got); !strings.HasPrefix(got, said) {
			t.Fatalf("NameSaid(%q) = %q", got, said)
		}
	})
}
