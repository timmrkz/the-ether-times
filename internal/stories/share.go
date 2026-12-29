package stories

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"ethertimes/internal/store"
)

// News of a whole part of the industry, stablecoins or tokenized stocks,
// is Ethereum's story where most of that part runs on Ethereum, though
// its text never names it, as Tim said on 22 December 2026: "it's not
// just about reading the text and looking for the word Ethereum. It's
// about understanding the context". So the judge says which part of the
// industry a story is news of, beside a list of Ethereum's share of
// each, see store.Share, and weighs the news by it. The story keeps its
// share, so its drafts say where Ethereum stands, also where another chain
// leads, and research looks for it where no dashboard counts it. See the
// decision record 2026-12-22-ethereums-share-of-the-industry.md,
// issue 451.

// Subject is one part of the industry a story may be news of: Key is
// what the judge answers, and Name what the model is told it is.
type Subject struct{ Key, Name string }

// subjectTokenized is the subject no dashboard counts for the app, whose
// share research looks for, see ShareQuestion.
const subjectTokenized = "tokenized"

// Subjects are the parts of the industry the judge knows, in the order
// it is told them. Each but the last has its share from a dashboard,
// while one was read.
var Subjects = []Subject{
	{store.ShareDeFi, "DeFi as a whole"},
	{store.ShareStablecoins, "stablecoins"},
	{store.ShareLending, "lending on chain"},
	{store.ShareExchanges, "decentralized exchanges"},
	{store.ShareStaking, "liquid staking"},
	{store.SharePredictions, "prediction markets"},
	{subjectTokenized, "tokenized stocks, funds, bonds and gold"},
}

// subjectName is what the subject key is called, "" for none.
func subjectName(key string) string {
	for _, s := range Subjects {
		if s.Key == key {
			return s.Name
		}
	}
	return ""
}

// SubjectEnum is the answers for the subject, as a schema has them, with
// more after them.
func SubjectEnum(more ...string) string {
	var keys []string
	for _, s := range Subjects {
		keys = append(keys, `"`+s.Key+`"`)
	}
	for _, m := range more {
		keys = append(keys, `"`+m+`"`)
	}
	return "[" + strings.Join(keys, ",") + "]"
}

// SubjectsSaid is the subjects on one line, each key with its name.
func SubjectsSaid() string {
	said := make([]string, len(Subjects))
	for i, s := range Subjects {
		said[i] = s.Key + " (" + s.Name + ")"
	}
	return strings.Join(said, ", ")
}

// ShareIn is what the story keeps of the subject key the judge answered:
// Ethereum's share of it from shares, only the subject where none counts
// it, and nil for no subject.
func ShareIn(key string, shares []store.Share) *store.Share {
	if subjectName(key) == "" {
		return nil
	}
	if i := slices.IndexFunc(shares, func(s store.Share) bool { return s.Subject == key }); i >= 0 {
		s := shares[i]
		return &s
	}
	return &store.Share{Subject: key}
}

// percentSaid is a share as a text says it, a whole percent.
func percentSaid(p float64) string {
	if p < 0.5 {
		return "under 1 %"
	}
	return fmt.Sprintf("%.0f %%", math.Round(p))
}

// standing is where Ethereum stands in a subject a dashboard counts:
// its share, its layer 2s' and the next chain's.
func standing(s store.Share) string {
	text := "Ethereum " + percentSaid(s.Ethereum)
	if s.Layer2 >= 0.5 {
		text += ", its layer 2s " + percentSaid(s.Layer2)
	}
	if s.Next != "" {
		text += ", " + s.Next + " " + percentSaid(s.NextShare)
	}
	return text
}

// subjectAsk is what the judge is told of the subjects: what counts as
// news of one, and the list with Ethereum's share of each. It leaves the
// subject out for most stories: made to answer none for them, a smaller
// Gemma named one for every story of 22, a hack and a proposal of one
// protocol among them, and each answer was 8 tokens longer. Told that
// most stories have none, it left it out of the tokenized stocks of 17
// December 2026 too, so it is told when to name one first. Like the rest
// of the system turn it is the same for every story of a run, so the
// model reads it once.
func subjectAsk(shares []store.Share) string {
	var b strings.Builder
	b.WriteString("subject: only for news of a whole part of the industry, wherever it runs: its size or growth, a law, a rule or a licence for it, or a company or product that brings it to more people. " +
		"Name the part whenever the news is of one, though the items name no chain. Leave subject out for news of one chain or one protocol, of a hack or of a token's price, and for all else. " +
		"One of the list below, with how much of it runs on Ethereum")
	if i := slices.IndexFunc(shares, store.Share.Counted); i >= 0 {
		b.WriteString(", by the value it holds, as " + shares[i].By + " counts it")
	}
	b.WriteString(":\n")
	for _, s := range Subjects {
		fmt.Fprintf(&b, "- %s: %s", s.Key, s.Name)
		if share := ShareIn(s.Key, shares); share.Counted() {
			b.WriteString(". " + standing(*share))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// subjectScore is how the judge weighs news of a subject, after the
// scale. Tokenized assets, which nothing counts for the app, are
// Ethereum's where the items do not say either: it holds the most of
// them, and Tim said so of tokenization on 22 December 2026. Of any
// other subject whose share was not read nothing is assumed.
const subjectScore = "News of a subject is Ethereum's own news where Ethereum and its layer 2s hold the most of it, though the items never name Ethereum: score it by how much it says of where the industry goes, as you would news of Ethereum. " +
	"Where another chain holds more, by the list or by the items, score it one lower, unless the news is how Ethereum gains or loses there. Where neither says, count " + subjectTokenized + " as Ethereum's, and score any other by the items alone."

// shareText is what the drafting and the fact check of news of a subject
// read after its sources: Ethereum's share of it, with who counts it and
// when. "" where no dashboard counts it, and for any other story but one
// whose note asks what the news means for Ethereum, see noteShare.
func shareText(s store.Story) string {
	if share := noteShare(s); share != nil && share.Counted() {
		// The sentence the drafts are given, so the check finds the one
		// they tell in what it reads: listed as the numbers alone, it
		// doubted one of four that told them.
		return fmt.Sprintf("\n%s, as of %s: %s\n", noteHead, share.At.Format("2 January 2006"), shareSaid(*share))
	}
	if s.Share == nil || !s.Share.Counted() {
		return ""
	}
	return fmt.Sprintf("\nEthereum's share of %s, by the value held, as %s counts it on %s: %s.\n",
		subjectName(s.Share.Subject), cut(s.Share.By, 80), s.Share.At.Format("2 January 2006"), standing(*s.Share))
}

// shareSaid is Ethereum's share as the sentence a draft of a story whose
// note asks for it tells, see noted.
func shareSaid(s store.Share) string {
	text := "Of the value held in " + subjectName(s.Subject) + ", Ethereum has " + percentSaid(s.Ethereum)
	if s.Layer2 >= 0.5 {
		text += " and its layer 2s " + percentSaid(s.Layer2)
	}
	if s.Next != "" {
		text += ", against " + percentSaid(s.NextShare) + " on " + s.Next
	}
	return text + ", as " + cut(s.By, 80) + " counts it."
}

// noteShare is Ethereum's share of what the news is about, where the note
// of s asks what it means for Ethereum, nil otherwise. Asked that of South
// Korean banks going into stablecoins on 24 December 2026, all four drafts
// ended on a guess of what it could do for Ethereum, the fact check took
// each out, and none said a word of Ethereum, while the brief held that 47 %
// of all stablecoins are on it. The judge had named no subject.
func noteShare(s store.Story) *store.Share {
	r := s.Found()
	if r == nil {
		return nil
	}
	for _, q := range r.Questions {
		if q.Asked() && q.Share != nil {
			return q.Share
		}
	}
	return nil
}

// shareRule is what the drafting of news of a subject is told, after its
// sources: that its readers learn where Ethereum stands in it, also
// where it falls behind, and only as a source states it. The judge names
// a subject for news of one project now and then, a new lender or a new
// stablecoin, whose readers need no share of the whole, so the rule says
// which news it is for. "" for any other story.
func shareRule(s store.Story) string {
	// What answers the note is every draft's to tell, see noted.
	if noteShare(s) != nil {
		return ""
	}
	if s.Share == nil || subjectName(s.Share.Subject) == "" {
		return ""
	}
	return "\nThe readers follow Ethereum. Where the news is of " + subjectName(s.Share.Subject) + " as a whole, " +
		"each draft also says where Ethereum stands in it as the sources state it: its share or its size, and which chain leads or comes next. Say it plainly when another chain leads or Ethereum's share falls. " +
		"Leave it out where the news is of one project, and where the sources say nothing of Ethereum's part. Never guess it.\n"
}

// shareAsked is ShareQuestion's words.
var shareAsked = "How much of all " + subjectName(subjectTokenized) + " is on Ethereum, which chain leads, and is Ethereum's share growing or falling?"

// ShareQuestion is what research asks of news of a subject no dashboard
// counts, beside the questions of Settings, "" for every other story:
// one whose share is known needs no page read for it. Only a fact that
// names Ethereum answers it, see AsksShare.
func ShareQuestion(s store.Story) string {
	if s.Share == nil || s.Share.Counted() || s.Share.Subject != subjectTokenized {
		return ""
	}
	return shareAsked
}

// AsksShare says the question text of research is ShareQuestion's.
func AsksShare(text string) bool { return text == shareAsked }
