package quality

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ethertimes/internal/store"
)

var update = flag.Bool("update", false, "write what the preview shows of the briefs again")

// made is one made up story of the preview: its headline, where it came
// from, its area, whether the user kept the headline, the words they put in
// the place of others, and what the fact check found.
type made struct {
	headline, kind, area, from string
	rewrote                    bool
	typed                      int
	mended, red                int
}

// tenBriefs are ten made up briefs, with something of every kind to see in
// them: one with a story told of before, one from hardly two sources, one
// with a story of the user's own, and the last three with their sentences
// checked.
func tenBriefs() []store.Brief {
	days := [][]made{
		{{"Fusaka's second blob fork is live", "article", "protocol", "Ethereum Blog", false, 2, 0, 0}, {"Deposits at Morpho double", "finding", "defi", "defillama.com", false, 11, 0, 0}, {"Wallets warn of a fake Metamask update", "article", "security", "The Block", true, 6, 0, 0}, {"Base sets a date for its own client", "article", "layer2", "The Block", false, 0, 0, 0}, {"Italy taxes staking as income", "article", "governance", "The Block", false, 9, 0, 0}, {"Fees at Lighter halve in a week", "finding", "layer2", "growthepie.com", false, 14, 0, 0}},
		{{"Glamsterdam gets its last devnet", "article", "protocol", "Ethereum Blog", false, 0, 0, 0}, {"Users of Drift are paid back", "article", "security", "The Block", false, 5, 0, 0}, {"Borrowing at Aave falls", "finding", "defi", "defillama.com", true, 17, 0, 0}, {"A judge ends the case against Tornado Cash", "post", "governance", "coincenter", false, 8, 0, 0}, {"Starknet opens its sequencer", "article", "layer2", "The Block", false, 3, 0, 0}, {"Clients agree on slots of six seconds", "topic", "protocol", "Ethereum Magicians", false, 12, 0, 0}, {"Paxos moves its gold to Ethereum", "article", "defi", "The Block", false, 4, 0, 0}},
		{{"Reth finds a bug in its own cache", "release", "protocol", "github.com", false, 1, 0, 0}, {"Lending at Spark reaches a record", "finding", "defi", "defillama.com", false, 10, 0, 0}, {"Ronin leaves its old bridge", "article", "layer2", "The Block", false, 7, 0, 0}, {"France asks for reserves at banks", "article", "governance", "The Block", true, 15, 0, 0}, {"Phantom adds a delay for large sums", "post", "security", "phantom", false, 6, 0, 0}, {"Unichain turns to its own proofs", "article", "layer2", "The Block", false, 2, 0, 0}},
		{{"Optimism shortens its withdrawals", "article", "layer2", "The Block", false, 6, 0, 0}, {"Linea counts more users than ever", "finding", "layer2", "growthepie.com", false, 13, 0, 0}, {"Users of Aave wait for a vote", "post", "defi", "aave", false, 9, 0, 0}, {"Scroll changes who may stop it", "article", "layer2", "The Block", true, 11, 0, 0}, {"Validators at Kiln were not harmed", "article", "security", "The Block", false, 0, 0, 0}, {"Arbitrum pays for faster proofs", "article", "layer2", "The Block", false, 4, 0, 0}, {"Mantle ends its points", "article", "layer2", "The Block", false, 8, 0, 0}, {"Fees at Zora fall by half", "finding", "layer2", "growthepie.com", false, 16, 0, 0}},
		{{"Prysm ships the next fork", "release", "protocol", "github.com", false, 3, 0, 0}, {"Visa settles in dollars on Ethereum", "bookmark", "defi", "VisaCrypto", false, 5, 0, 0}, {"Deposits at Pendle recover", "finding", "defi", "defillama.com", false, 12, 0, 0}, {"Safe explains its lost keys", "bookmark", "security", "safe", false, 7, 0, 0}, {"Korea writes a law for issuers", "article", "governance", "The Block", false, 1, 0, 0}, {"Polygon retires its first chain", "article", "layer2", "The Block", false, 10, 0, 0}, {"Blobs are full for the first time", "finding", "protocol", "blobscan.com", true, 18, 0, 0}},
		{{"Ledger tests signing for agents", "bookmark", "security", "Ledger", false, 4, 0, 0}, {"Rollups share one bridge", "topic", "protocol", "Ethereum Magicians", false, 6, 0, 0}, {"Circle freezes a stolen million", "article", "security", "The Block", false, 0, 0, 0}, {"Trading at Uniswap doubles", "finding", "defi", "defillama.com", false, 9, 0, 0}, {"The SEC drops a rule on wallets", "article", "governance", "The Block", false, 13, 0, 0}, {"Celo moves its data to blobs", "article", "layer2", "The Block", false, 2, 0, 0}, {"Our reader survey", "own", "", "", false, 0, 0, 0}},
		{{"Geth cuts its disk by a third", "release", "protocol", "github.com", false, 2, 0, 0}, {"Ondo lists shares at night", "bookmark", "defi", "OndoFinance", false, 8, 0, 0}, {"Stakers of Lido may leave at once", "article", "defi", "The Block", false, 5, 0, 0}, {"Fewer blocks go missing", "finding", "protocol", "ethproofs.org", false, 14, 0, 0}, {"A flaw in Vyper found in time", "bookmark", "security", "samczsun", false, 3, 0, 0}, {"Taiko names its council", "article", "governance", "Decrypt", false, 6, 0, 0}},
		{{"Nimbus runs on a phone", "bookmark", "protocol", "ethnimbus", false, 4, 1, 0}, {"Deposits at Ether.fi pass a billion", "finding", "defi", "defillama.com", false, 7, 2, 0}, {"Hackers turn to house keys", "article", "security", "Decrypt", true, 10, 0, 0}, {"Soneium pays its fees back", "article", "layer2", "The Block", false, 1, 1, 0}, {"Brazil lets banks hold ether", "article", "governance", "The Block", false, 0, 0, 0}, {"Ink opens to every wallet", "bookmark", "layer2", "inkonchain", false, 5, 2, 0}, {"Slots of Gloas are drawn anew", "topic", "protocol", "ethresear.ch", false, 9, 0, 0}},
		{{"Teku reads the new blocks", "release", "protocol", "github.com", false, 3, 0, 0}, {"The rsETH market of Aave is paused", "article", "security", "The Block", false, 6, 1, 1}, {"Tokenized treasuries pass $9 billion", "finding", "defi", "rwa.xyz", false, 11, 3, 0}, {"The sequencer of Base moves to its own client", "bookmark", "layer2", "base", false, 2, 0, 0}, {"Japan sorts tokens in two", "article", "governance", "Decrypt", false, 8, 0, 0}, {"Swarm comes to every node", "bookmark", "protocol", "ethswarm", false, 5, 1, 0}, {"Weekly blobs reach a record", "finding", "protocol", "blobscan.com", false, 12, 0, 0}, {"The old bridge of Metis closes", "article", "layer2", "The Block", true, 4, 2, 0}},
		{{"Glamsterdam has its date on mainnet", "article", "protocol", "Ethereum Blog", false, 1, 0, 0}, {"Lenders at Aave are made whole", "article", "defi", "The Block", false, 7, 2, 0}, {"Gnosis Chain is as busy as in 2023", "finding", "layer2", "growthepie.com", false, 9, 1, 0}, {"A wallet is emptied through its browser", "bookmark", "security", "zachxbt", false, 3, 0, 0}, {"Trading at Fluid jumps", "finding", "defi", "defillama.com", true, 13, 3, 1}, {"Banks ask for clearer rules", "article", "governance", "Decrypt", false, 0, 0, 0}, {"Researchers draw a wallet for 2030", "bookmark", "protocol", "VitalikButerin", false, 5, 0, 0}, {"Users of Metis choose a new bridge", "article", "layer2", "The Block", false, 2, 1, 0}},
	}
	briefs := make([]store.Brief, len(days))
	for i, stories := range days {
		at := noon.AddDate(0, 0, i+5)
		b := store.Brief{ID: at.Format("2006-01-02"), Step: store.StepSent, Window: store.Window{To: at}}
		for j, m := range stories {
			b.Stories, b.Items = append(b.Stories, m.story(j, i >= 7)), append(b.Items, m.item(j))
			b.Order = append(b.Order, b.Stories[j].ID)
		}
		briefs[i] = b
	}
	return briefs
}

// openers are the words the headlines open with that are no names.
var openers = strings.Fields("A Banks Blobs Borrowing Clients Deposits Fees Fewer Hackers Lenders Lending Our Researchers Rollups Slots Stakers The Tokenized Trading Users Validators Wallets Weekly")

// item is what m was told from, by its source or, a post, its author.
func (m made) item(at int) store.Item {
	it := store.Item{ID: fmt.Sprint("i", at), Kind: m.kind, URL: "https://" + strings.ReplaceAll(m.from, " ", "") + "/" + fmt.Sprint(at), Source: sourceOf(m.from)}
	// The item writes the names of the headline inside a sentence, which
	// says that they are names.
	first, rest, _ := strings.Cut(m.headline, " ")
	if slices.Contains(openers, first) {
		first = strings.ToLower(first)
	}
	it.Title = "We hear that " + first + " " + rest
	if m.kind == "bookmark" || m.kind == "post" {
		it.Kind, it.Author, it.URL, it.ByBookmark = "post", m.from, "https://x.com/"+m.from+"/"+fmt.Sprint(at), m.kind == "bookmark"
	}
	return it
}

// previewSources are the sources that have a name, by their IDs.
var previewSources = map[int64]store.Source{1: {ID: 1, Name: "The Block"}, 2: {ID: 2, Name: "Ethereum Blog"}, 3: {ID: 3, Name: "Ethereum Magicians"}, 4: {ID: 4, Name: "Decrypt"}}

func sourceOf(name string) int64 {
	for id, s := range previewSources {
		if s.Name == name {
			return id
		}
	}
	return 0
}

// story is the story m, whose blurb has 48 words of which the last typed
// are the user's.
func (m made) story(at int, checked bool) store.Story {
	s := store.Story{ID: fmt.Sprint("s", at), Items: []string{fmt.Sprint("i", at)}, Section: m.area, Headline: m.headline}
	if m.kind == "own" {
		s.ID, s.Items = store.OwnPrefix+fmt.Sprint(at), nil
	}
	const long = 48
	words := func(from string, n int) string {
		var b bytes.Buffer
		for i := range n {
			fmt.Fprint(&b, from, i, " ")
		}
		return b.String()
	}
	d := store.Draft{Headline: m.headline, Blurb: words("word", long)}
	if checked {
		d.Checked = 18 + at%3
		for i := range m.mended {
			if i > 0 {
				d.Mended += "\n"
			}
			d.Mended += "a sentence"
		}
		if m.red > 0 {
			d.Unstated = "word1"
		}
	}
	s.Drafts = []store.Draft{d}
	if m.typed > 0 || m.rewrote {
		mine := d
		mine.Blurb = words("word", long-m.typed) + words("mine", m.typed)
		if m.rewrote {
			s.Drafts[0].Headline = "Another headline"
		}
		s.Mine, s.HandEdit = true, &mine
	}
	return s
}

// The preview shows the briefs from what Go counts of ten made up ones,
// never from numbers written by hand, so it draws what the app would. After
// a change to the page, write them again with
//
//	go test ./internal/quality -run Preview -update
//
// On the real disk: the file is the preview's own source.
func TestThePreviewShowsWhatGoCounts(t *testing.T) {
	path := filepath.Join("..", "..", "frontend", "preview", "briefs.json")
	var counted []Brief
	for _, b := range tenBriefs() {
		counted = append(counted, Of(&b, func(int64) bool { return false }))
	}
	var got bytes.Buffer
	if err := json.NewEncoder(&got).Encode(PageOf(counted, previewSources, 10)); err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(path, got.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	was, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(was, got.Bytes()) {
		t.Error("the preview shows other numbers than Go counts, write them again: go test ./internal/quality -run Preview -update")
	}
}
