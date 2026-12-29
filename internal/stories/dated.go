package stories

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"ethertimes/internal/store"
)

// A day in a sentence counts for everybody the sentence names. "Ondo signed
// with Asset Management One and Hanwha on December 23" went out on 26
// December 2026, issue 653: one page gives that day to Asset Management One
// alone, another tells of Hanwha and gives no day. Each half of the sentence
// has its source, so the fact check, which reads the facts of all pages
// together, let it through.
//
// So Go holds a day and the names beside it to one page: a name that is told
// of, but on no page that gives the day, was joined to it by the model, and
// the day goes out of the sentence. A missing day is no mistake, and a wrong
// one is. Of the 420 sentences with a day in what the app wrote from 14 to 26
// December 2026 it finds the two that were wrong.
//
// Only days are held to it. A number stands by the one name it belongs to,
// and a sentence often tells two, each from a page of its own: the $15,000
// from TheDAO and the $25,000 from the Ethereum Foundation. Held to one page
// too, 18 of 766 sentences were found, and nearly all of them were right.

// page is the words one page of a story has, and the days it gives.
type page struct {
	words map[string]bool
	days  map[monthDay]bool
	// weekday says it names a day of the week, so it may give the day in
	// other words.
	weekday bool
}

// monthDay is a day without its year, which a draft and a page often leave
// out.
type monthDay struct {
	month time.Month
	day   int
}

// Paged is what each page of a story tells, for what has to stand together on
// one of them, see Undated.
type Paged struct {
	pages map[string]*page
	// names are the words a page writes with a capital after one in small
	// letters. The first word of a sentence has its capital either way, and
	// is a name only when it is one of them.
	names map[string]bool
	// happened is the day the news of a story happened that was old already,
	// which every draft is to say, see oldRule, zero for any other.
	happened time.Time
}

// PagedOf is what the pages of items, the story's, of its research and of
// linked, the pages a note links to, tell. The note is a page of its own: its
// facts are as good.
func PagedOf(items []store.Item, found *store.Research, note string, linked []store.Linked) Paged {
	var facts []store.Fact
	var happened time.Time
	if found != nil {
		facts = found.Facts
		if found.Happened != nil {
			happened = found.Happened.On
		}
	}
	t := Paged{pages: map[string]*page{}, names: map[string]bool{}, happened: happened}
	for _, it := range items {
		t.add(it.URL, it.Title+"\n"+it.Text)
		if it.Kind == "finding" && found != nil {
			// What the app worked out from the number's own days, and who
			// moved it, is as good as the dashboard it read.
			t.add(it.URL, found.Course+"\n"+found.Who)
		}
		// What it says of today or of yesterday it says of a day too.
		if on := t.pages[it.URL]; on != nil && !it.At.IsZero() {
			for _, at := range []time.Time{it.At.UTC(), it.At.UTC().AddDate(0, 0, -1)} {
				on.days[monthDay{at.Month(), at.Day()}] = true
			}
		}
		t.linked(it.Linked)
	}
	for _, f := range facts {
		for _, link := range append([]string{f.Page}, f.Also...) {
			t.add(link, f.Before+"\n"+f.Quote+"\n"+f.Says)
		}
	}
	if found != nil && found.Known != nil {
		k := found.Known
		t.add(k.Page, k.Before+"\n"+k.Quote)
		if on := t.pages[k.Page]; on != nil && !k.Day.IsZero() {
			on.days[monthDay{k.Day.UTC().Month(), k.Day.UTC().Day()}] = true
		}
	}
	t.linked(linked)
	t.add("", note)
	return t
}

func (t Paged) linked(pages []store.Linked) {
	for _, p := range pages {
		t.add(p.URL, p.Title+"\n"+p.Text)
	}
}

// add puts text among what the page at link tells.
func (t Paged) add(link, text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	on := t.pages[link]
	if on == nil {
		on = &page{words: map[string]bool{}, days: map[monthDay]bool{}}
		t.pages[link] = on
	}
	for _, w := range Words(text) {
		on.words[w] = true
	}
	on.weekday = on.weekday || weekday.MatchString(text)
	small := false
	for w := range strings.FieldsSeq(text) {
		r, _ := utf8.DecodeRuneInString(w)
		if small && unicode.IsUpper(r) {
			t.names[strings.ToLower(bareName(w))] = true
		}
		small = unicode.IsLower(r) && !endsPart(w)
	}
	for _, d := range daysIn(text) {
		on.days[d.on] = true
	}
}

// weekday is a day of the week.
var weekday = regexp.MustCompile(`(?i)\b(?:mon|tues|wednes|thurs|fri|satur|sun)day\b`)

// tells says the page has every word of name.
func (p *page) tells(name []string) bool {
	return !slices.ContainsFunc(name, func(w string) bool { return !p.words[w] })
}

// mayDate says the page may give the day on to name: it gives that day or
// says a day of the week, and has the first word of the name, since Lido
// Finance is Lido on many a page.
func (p *page) mayDate(name []string, on monthDay) bool {
	return p.words[name[0]] && (p.days[on] || p.weekday)
}

// dayIn is a day a text names, and where the text writes it.
type dayIn struct {
	on       monthDay
	from, to int
}

// writtenDay is a day as a text writes it, 23 December 2026 or Dec. 23, and
// nothing that stands after it.
var writtenDay = regexp.MustCompile(`(?i)\b(?:(\d{1,2})(?:st|nd|rd|th)?(?:\s+of)?\s+` + monthName + `\b(?:,?\s+20\d\d\b)?|` + monthName + `\b\.?\s+(\d{1,2})(?:st|nd|rd|th)?\b(?:,?\s+20\d\d\b)?)`)

// daysIn is every day text names.
func daysIn(text string) []dayIn {
	var out []dayIn
	add := func(month time.Month, day string, at []int) {
		if d := atoi(day); month >= time.January && month <= time.December && d >= 1 && d <= 31 {
			out = append(out, dayIn{monthDay{month, d}, at[0], at[1]})
		}
	}
	for _, at := range writtenDay.FindAllStringSubmatchIndex(text, -1) {
		m := make([]string, 7)
		for i := range 4 {
			if at[2*i+2] >= 0 {
				// The year stands in dateIn's third and sixth place.
				m[i+1+i/2] = strings.ToLower(text[at[2*i+2]:at[2*i+3]])
			}
		}
		day, month, _ := dateIn(m)
		add(month, day, at)
	}
	for _, at := range isoDay.FindAllStringSubmatchIndex(text, -1) {
		add(time.Month(atoi(text[at[4]:at[5]])), text[at[6]:at[7]], at)
	}
	return out
}

// everywhere are names nearly every page has, so one that leaves them out
// says nothing by it.
var everywhere = strings.Fields("ethereum ether bitcoin crypto defi")

// writtenMonth is a month alone.
var writtenMonth = regexp.MustCompile(`^` + monthName + `$`)

// namesTold is the names the sentence text writes, each as its words in small
// letters: the words side by side that start with a capital. One in capitals
// alone, TVL or AMMs, and a month are none.
func (t Paged) namesTold(text string) [][]string {
	var out [][]string
	var now []string
	end := func() {
		if len(now) > 0 {
			out = append(out, now)
		}
		now = nil
	}
	for i, w := range strings.Fields(text) {
		bare := bareName(w)
		r, _ := utf8.DecodeRuneInString(bare)
		low := strings.ToLower(bare)
		if one := strings.TrimSuffix(bare, "s"); !unicode.IsUpper(r) || strings.ToUpper(one) == one || writtenMonth.MatchString(low) ||
			slices.Contains(everywhere, low) || i == 0 && !t.names[low] {
			end()
			continue
		}
		now = append(now, Words(bare)...)
		if endsPart(w) {
			end()
		}
	}
	end()
	return out
}

// bareName is the word w without the marks around it and the 's of an owner.
func bareName(w string) string {
	w = strings.TrimFunc(w, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	return strings.TrimSuffix(strings.TrimSuffix(w, "'s"), "’s")
}

// endsPart says a mark after the word w ends a name.
func endsPart(w string) bool { return strings.ContainsAny(w[len(w)-1:], ".,:;!?)") }

// misdated is the days of the sentence text that it gives to a name some page
// tells of, and no page that gives the day. A day no page gives is another
// matter, one the model may have counted out, and the day old news happened
// stays, whoever it names, see Paged.happened.
func (t Paged) misdated(text string) []dayIn {
	days := daysIn(text)
	if len(days) == 0 {
		return nil
	}
	names := t.namesTold(text)
	return slices.DeleteFunc(days, func(d dayIn) bool {
		if t.happened.Month() == d.on.month && t.happened.Day() == d.on.day && !t.happened.IsZero() {
			return true
		}
		given := false
		for _, p := range t.pages {
			given = given || p.days[d.on]
		}
		return !given || !slices.ContainsFunc(names, func(name []string) bool {
			known := false
			for _, p := range t.pages {
				if p.mayDate(name, d.on) {
					return false
				}
				known = known || p.tells(name)
			}
			return known
		})
	})
}

// Undated is text without the days its sentences give to a name on no page of
// t together with it, see misdated. Only a day a sentence can lose is taken
// out, "on December 23" and what sets it off, see without.
func (t Paged) Undated(text string) string {
	sentences, cut := Sentences(text), false
	for i, was := range sentences {
		if d := t.misdated(was); len(d) == 1 {
			sentences[i] = without(was, d[0])
		}
		cut = cut || sentences[i] != was
	}
	if !cut {
		return text
	}
	return strings.Join(sentences, " ")
}

// undated is drafts without such days, each sentence that lost one kept in
// Mended as it was, and how many they are.
func (t Paged) undated(drafts []store.Draft) ([]store.Draft, int) {
	drafts = slices.Clone(drafts)
	n := 0
	for i := range drafts {
		d := &drafts[i]
		for _, text := range []*string{&d.Headline, &d.Blurb} {
			for _, s := range Sentences(*text) {
				if t.Undated(s) != s {
					d.Mended = wrote(d.Mended, s)
					n++
				}
			}
			*text = t.Undated(*text)
		}
	}
	return drafts, n
}

var (
	// onDay is what stands before a day a sentence can lose.
	onDay = regexp.MustCompile(`(?i)(^|,?\s+)on\s+$`)
	// needsDay are words that say nothing without the day after them, "voting
	// closes" and "based on December 20 prices".
	needsDay = regexp.MustCompile(`(?i)\b(?:is|are|was|were|be|been|opens?|opened|opening|closes?|closed|closing|begins?|began|starts?|started|starting|ends?|ended|ending|expires?|expired|falls?|fell|lands?|due|based|effective|scheduled|set|slated|planned|expected|held|occurs?|occurred|happens?|happened|died|dated|lives?|live)$`)
	// afterDay is what may stand after one that goes: the end of the sentence
	// or of a part of it, or a word that goes on from what stood before it. A
	// thing the day belongs to, December 20 prices, is none, nor is a span.
	afterDay = regexp.MustCompile(`(?i)^(?:$|[.!?;:)]|,\s*[^\d\s]|\s+(?:and|but|to|for|with|in|at|by|after|before|as|that|which|while|when|where|because|amid|under|from|via|through|over|despite|following)\s+[^\d\s])`)
	// newPart is the sentence going on after a day it begins with.
	newPart = regexp.MustCompile(`^\s+\p{Lu}`)
)

// without is the sentence s without its day d, or s where it cannot lose it,
// so one that names a second day, "opens on December 20 and closes on December
// 27", stays whole.
func without(s string, d dayIn) string {
	at := onDay.FindStringIndex(s[:d.from])
	if at == nil || len(daysIn(s)) > 1 || !afterDay.MatchString(s[d.to:]) && (at[0] > 0 || !newPart.MatchString(s[d.to:])) || needsDay.MatchString(s[:at[0]]) {
		return s
	}
	before, after := s[:at[0]], s[d.to:]
	if before != "" {
		// Set off by commas, or by the one after its year.
		if strings.HasPrefix(s[at[0]:], ",") || strings.ContainsAny(s[d.from:d.to], ",") {
			after = strings.TrimPrefix(after, ",")
		}
		return before + after
	}
	after = strings.TrimLeft(after, ", ")
	r, n := utf8.DecodeRuneInString(after)
	return string(unicode.ToUpper(r)) + after[n:]
}
