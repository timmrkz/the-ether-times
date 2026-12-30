package research

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"ethertimes/internal/store"
	"ethertimes/internal/stories"
)

// How far what a run has read is looked through for a question nobody answered:
// againQuestions questions, those the web would be asked for first, and as the
// run ends againLast, those its last pages were most likely read for. A passage is
// at most againMost letters.
const (
	againQuestions = 4
	againLast      = 2
	againMost      = 260
)

// again is one passage of what the run has: a fact of the file, by its ID,
// or words of a page it read that no note kept, the how manieth from 1.
type again struct {
	fact int
	at   int
	page string
	// title is its page's.
	title string
	words string
	// pressed is how near the user said it comes to the question, 0 for nothing
	// said, see store.Press.
	pressed int
	// looked says a tool gave it for this very question, so it is shown whatever
	// words the two share: how many users Arbitrum has is told as its addresses.
	looked bool
	// story says it is about the story, as every passage of what the run read is.
	story bool
	// day is when the page was published, of one from memory alone: how a thing stood
	// weeks ago may answer nothing today.
	day time.Time
}

// mayAnswer says of a passage whether it is about what q asks, and of the same
// news.
func (st *state) mayAnswer(q store.Question) func(again) bool {
	same := map[string]bool{}
	return func(p again) bool {
		if asks(p.words) || !st.about(store.Fact{Quote: p.words, Page: p.page}, q) || timeless(q.Text, p.words) {
			return false
		}
		if _, known := same[p.page]; !known {
			same[p.page] = st.sameNews(q.Text, p.page)
		}
		return same[p.page]
	}
}

// asks says that a sentence of a page is a question itself, which answers none.
func asks(sentence string) bool { return strings.HasSuffix(strings.TrimSpace(sentence), "?") }

// amounts are the numbers of a text exact enough to tell one event from
// another, 4,408 BTC. A score of 68.5 or 17 models are not, and how EthBench
// makes its index stood on a page that gives no score.
var amounts = regexp.MustCompile(`\d{1,3}(?:,\d{3})+`)

// sameNews says page, as far as it is at hand, names what the headline
// does, or states an amount question names, or question names none. A
// story whose headline names nobody has only its amounts to be known by,
// whatever its other items name: a whale who swapped 4,408 BTC used the
// exchange another whale had used for 18,367 ETH.
func (st *state) sameNews(question, page string) bool {
	asked := amounts.FindAllString(question, -1)
	if len(asked) == 0 {
		return true
	}
	text := st.titles[page]
	for _, f := range st.res.Facts {
		if f.Page == page {
			text += "\n" + f.Quote
		}
	}
	for _, h := range st.had {
		if h.Link == page {
			text += "\n" + cmp.Or(h.Whole, h.Text)
		}
	}
	if subjectOf(withoutLinks(st.headline), st.headline, false, st.written).in(st.titles[page], page, text) {
		return true
	}
	in := amounts.FindAllString(text, -1)
	return slices.ContainsFunc(asked, func(n string) bool { return slices.Contains(in, n) })
}

// timed is what says when: a year, a day, an hour, or a word for one.
var timed = regexp.MustCompile(`(?i)\b(?:19|20)\d\d\b|\d:\d\d|\bmay \d|\b(?:in|by|on|early|mid|late|since|until) may\b|\b(?:jan|feb|mar|apr|jun|jul|aug|sep|sept|oct|nov|dec|january|february|march|april|june|july|august|september|october|november|december|monday|tuesday|wednesday|thursday|friday|saturday|sunday|today|tomorrow|yesterday|tonight|quarter|q[1-4]|(?:next|last|this|within|in|over)\b.{0,20}\b(?:hours?|days?|weeks?|months?|years?))\b`)

// timeless says question asks when and words say no time: borrowing opens
// again after the votes of the DAO.
func timeless(question, words string) bool {
	return strings.HasPrefix(strings.ToLower(question), "when ") && !timed.MatchString(words)
}

// answeredBy marks question id answered by the passage p, which becomes a
// fact of the file where none holds all of it: the address of the contract
// that was exploited stood behind the words a fact had kept. It gives the
// number of the fact.
func (st *state) answeredBy(id int, p again) int {
	fact := st.factFor(p)
	st.stateFor(id, fact)
	st.closeStated(st.question(id))
	return fact
}

// factFor is the number of the fact of the file that holds all of p, which becomes one
// where none does.
func (st *state) factFor(p again) int {
	if i := slices.IndexFunc(st.res.Facts, func(f store.Fact) bool {
		return f.Page == p.page && f.Beside == "" && strings.Contains(f.Quote, p.words)
	}); p.fact == 0 && i >= 0 {
		p.fact = st.res.Facts[i].ID
	}
	if p.fact == 0 {
		f := st.factOf(p.page, p.words)
		f.ID = st.nextID()
		p.fact = f.ID
		st.res.Facts = append(st.res.Facts, f)
	}
	return p.fact
}

// titled is the title of p's page, and its day where it has one, before what it says, so a passage that names
// nobody is read as its page's: the swaps of one whale through CoW Protocol
// answered which exchange another had used. Empty for a page with neither.
func (p again) titled() string {
	t := oneLine(p.title, 80)
	if !p.day.IsZero() {
		t = strings.TrimPrefix(t+", "+p.day.UTC().Format("2 January 2006"), ", ")
	}
	if t == "" {
		return ""
	}
	return "[" + t + "] "
}

// passages is everything the run has that may answer a question: the facts
// of its file about the story, and the lines of the pages it read, as facts, see
// linesOf. A run of text too long to be one, a release's list in one line, is
// told in pieces, but for a table's: nothing says whose its numbers are.
func (st *state) passages() []again {
	var out []again
	for _, f := range st.res.Facts {
		if f.Beside == "" {
			out = append(out, again{fact: f.ID, page: f.Page, title: st.titles[f.Page], words: f.Words(), story: true})
		}
	}
	for i, page := range st.had {
		// A page searched for is about the story by what its question names.
		lead := st.led[page.Link]
		lead.Link = page.Link
		for _, l := range linesOf(page.Title, cmp.Or(page.Whole, page.Text)) {
			told := []string{l.fact}
			if l.fact == "" && !store.Tabled(l.text) {
				told = pieces(l.text)
			}
			for _, words := range told {
				if words = factOf(words); words != "" && st.tells(lead, page, words) {
					out = append(out, again{at: i + 1, page: page.Link, title: st.titles[page.Link], words: words, story: true})
				}
			}
		}
	}
	return out
}

// pieces is text in its sentences, a longer one, as a dashboard's row of
// numbers with no full stop, in parts of againMost letters that overlap by
// a third.
func pieces(text string) []string {
	var out []string
	for _, s := range stories.Sentences(text) {
		if utf8.RuneCountInString(s) <= againMost {
			out = append(out, s)
			continue
		}
		words := strings.Fields(s)
		for from := 0; from < len(words); {
			to, n := from, 0
			for to < len(words) && n+utf8.RuneCountInString(words[to])+1 <= againMost {
				n += utf8.RuneCountInString(words[to]) + 1
				to++
			}
			to = max(to, from+1)
			out = append(out, strings.Join(words[from:to], " "))
			if to == len(words) {
				break
			}
			from = max(from+1, to-(to-from)/3)
		}
	}
	return out
}
